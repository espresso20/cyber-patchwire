// Package mods discovers the mods in mods/, reads and writes mod.json, deploys
// enabled mods into the game's r6/scripts/patchwire folder, and creates new mods.
package mods

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// NameRE is the rule for mod folder names.
var NameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// GeneratedFile is the settings file written into each mod at deploy time.
const GeneratedFile = "zz_settings.reds"

// Mod is one valid mod folder.
type Mod struct {
	Name    string
	Path    string
	Title   string // player-facing name, the id when mod.json has none
	Summary string // rendered summary, the description when mod.json has none
	// SummaryTemplate is the summary before {value} is filled in, for a front
	// end that redraws it while a value changes. It equals Summary when the
	// summary has no {value}.
	SummaryTemplate string
	Description     string
	About           []string // player-facing paragraphs from mod.json, nil when absent
	Enabled         bool
	RedsFiles       []string // relative, slash-separated, sorted
	Settings        []Setting
	Values          map[string]Value // resolved values, one per setting
	Warnings        []string         // clamp and type notices from settings.json
	// Downloaded is set for a third-party mod the importer installed. It has no
	// mod.json and no settings; its files live under downloaded/<name>/.
	Downloaded bool
	// Archives are the loose .archive files a downloaded mod ships. The build
	// places them in the game's archive folder (archive/Mac/mod or
	// archive/pc/mod). Bundled mods have none.
	Archives []Archive
	// GameFiles are the framework files a downloaded mod ships on Linux (Cyber
	// Engine Tweaks mods, RED4ext plugins, TweakXL tweaks, ArchiveXL .xl
	// files). The build places them at their game paths. Empty on macOS.
	GameFiles []GameFile
	// Requires names the frameworks the mod needs (frameworks package names:
	// cet, red4ext, archivexl, tweakxl, codeware, mod_settings).
	Requires []string
	// Download is what the importer knows about a downloaded mod, for display.
	// Nil for bundled mods.
	Download *DownloadMeta
	SHA256   string
}

// DownloadFile is one file a downloaded mod places in the game.
type DownloadFile struct {
	Path string `json:"path"` // path in the download
	Dest string `json:"dest"` // game-relative destination after a build
	Size int64  `json:"size"`
}

// DownloadMeta describes a downloaded mod for the desktop app's detail panel.
type DownloadMeta struct {
	Version     string         `json:"version,omitempty"`
	NexusID     int            `json:"nexus_id,omitempty"`
	Kind        string         `json:"kind"`
	Source      string         `json:"source"` // the download's file name
	InstalledAt string         `json:"installed_at"`
	Files       []DownloadFile `json:"files"`
	// StoredBytes is the size of PatchWire's copy under downloaded/. GameBytes
	// is what the mod's files add to the game folder after a build.
	StoredBytes int64 `json:"stored_bytes"`
	GameBytes   int64 `json:"game_bytes"`
}

// GameFile is one framework file of a downloaded mod.
type GameFile struct {
	Rel    string // game-relative, slash-separated destination
	Path   string // the stored copy under downloaded/<mod>/
	SHA256 string // of that copy, from the manifest
}

// Archive is one .archive file of a downloaded mod.
type Archive struct {
	Name   string // file name in the game folder, as the mod ships it
	Path   string // the stored copy under downloaded/<mod>/
	SHA256 string // of that copy, from the manifest
}

// HasScripts reports whether the mod has redscript for scc to compile.
func (m Mod) HasScripts() bool { return len(m.RedsFiles) > 0 || len(m.Settings) > 0 }

// Invalid is a mod folder that is skipped, with the reason.
type Invalid struct {
	Name   string
	Reason string
}

// Catalog is the result of discovery.
type Catalog struct {
	Mods    []Mod
	Invalid []Invalid
}

// Enabled returns the enabled mods in name order.
func (c Catalog) Enabled() []Mod {
	var out []Mod
	for _, m := range c.Mods {
		if m.Enabled {
			out = append(out, m)
		}
	}
	return out
}

// Scripted returns the enabled mods that have redscript, in catalog order. An
// archive-only mod is enabled but has nothing for scc.
func (c Catalog) Scripted() []Mod {
	var out []Mod
	for _, m := range c.Enabled() {
		if m.HasScripts() {
			out = append(out, m)
		}
	}
	return out
}

// Warnings returns every settings notice across all mods.
func (c Catalog) Warnings() []string {
	var out []string
	for _, m := range c.Mods {
		out = append(out, m.Warnings...)
	}
	return out
}

// Discover lists the mods in modsDir and resolves their settings from
// settingsFile. A missing mods folder is an empty catalog.
func Discover(modsDir, settingsFile string) (Catalog, error) {
	var cat Catalog
	entries, err := os.ReadDir(modsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return cat, nil
	}
	if err != nil {
		return cat, err
	}
	values, err := LoadValues(settingsFile)
	if err != nil {
		return cat, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if !NameRE.MatchString(name) {
			cat.Invalid = append(cat.Invalid, Invalid{name, "name does not match ^[a-z0-9][a-z0-9_-]*$"})
			continue
		}
		mod, reason := loadMod(filepath.Join(modsDir, name), name, values[name])
		if reason != "" {
			cat.Invalid = append(cat.Invalid, Invalid{name, reason})
			continue
		}
		cat.Mods = append(cat.Mods, mod)
	}
	sort.Slice(cat.Mods, func(i, j int) bool { return cat.Mods[i].Name < cat.Mods[j].Name })
	return cat, nil
}

func loadMod(dir, name string, saved map[string]any) (Mod, string) {
	reds, err := redsFiles(dir)
	if err != nil {
		return Mod{}, fmt.Sprintf("cannot read folder: %v", err)
	}
	if len(reds) == 0 {
		return Mod{}, "no .reds files"
	}
	meta, err := ReadModJSON(dir)
	if err != nil {
		return Mod{}, fmt.Sprintf("mod.json is unreadable: %v", err)
	}
	settings, err := ParseSchema(meta)
	if err != nil {
		return Mod{}, fmt.Sprintf("mod.json settings are invalid: %v", err)
	}
	title, _, err := meta.text("title")
	if err != nil {
		return Mod{}, fmt.Sprintf("mod.json title or summary is invalid: %v", err)
	}
	summary, hasSummary, err := meta.text("summary")
	if err != nil {
		return Mod{}, fmt.Sprintf("mod.json title or summary is invalid: %v", err)
	}
	about, err := meta.paragraphs("about")
	if err != nil {
		return Mod{}, err.Error()
	}
	mod := Mod{
		Name:        name,
		Path:        dir,
		Title:       name,
		Description: meta.Description(),
		About:       about,
		Enabled:     meta.Enabled(),
		RedsFiles:   reds,
		Settings:    settings,
	}
	if title != "" {
		mod.Title = title
	}
	mod.Values, mod.Warnings = resolveAll(name, settings, saved)
	mod.Summary = mod.Description
	mod.SummaryTemplate = mod.Description
	if hasSummary {
		mod.Summary = summary
		mod.SummaryTemplate = summary
		if len(settings) > 0 {
			first := settings[0]
			mod.Summary = strings.ReplaceAll(summary, "{value}", FormatValue(first, mod.Values[first.Key]))
		}
	}
	if err := mod.computeHash(); err != nil {
		return Mod{}, fmt.Sprintf("cannot hash files: %v", err)
	}
	return mod, ""
}

func redsFiles(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".reds") {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// SettingsReds returns the text of zz_settings.reds, or "" when the mod
// declares no settings.
func (m Mod) SettingsReds() string {
	return SettingsSource(m.Name, m.Settings, m.Values)
}

// computeHash hashes every .reds file (relative path, NUL, content, NUL) in
// sorted order. The generated settings file counts as one more entry, so a
// changed value changes the hash. Mods without settings hash as before.
func (m *Mod) computeHash() error {
	files := map[string][]byte{}
	for _, rel := range m.RedsFiles {
		data, err := os.ReadFile(filepath.Join(m.Path, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		files[rel] = data
	}
	if len(m.Settings) > 0 {
		files[GeneratedFile] = []byte(m.SettingsReds())
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write(files[n])
		h.Write([]byte{0})
	}
	m.SHA256 = hex.EncodeToString(h.Sum(nil))
	return nil
}

// ModJSON is a JSON object that keeps its keys in file order. It is the
// mod.json document, and the settings objects inside it use the same type.
// Keys this package does not write survive a rewrite.
type ModJSON struct {
	keys []string
	vals map[string]any
}

func newModJSON() *ModJSON {
	return &ModJSON{vals: map[string]any{}}
}

// field returns the value for key, or nil when absent.
func (j *ModJSON) field(key string) any {
	if j == nil {
		return nil
	}
	return j.vals[key]
}

func (j *ModJSON) has(key string) bool {
	if j == nil {
		return false
	}
	_, ok := j.vals[key]
	return ok
}

func (j *ModJSON) set(key string, v any) {
	if !j.has(key) {
		j.keys = append(j.keys, key)
	}
	j.vals[key] = v
}

// text reads an optional string field. The bool reports whether the key is
// present. A present key that is not a string is an error.
func (j *ModJSON) text(key string) (string, bool, error) {
	if !j.has(key) {
		return "", false, nil
	}
	s, ok := j.field(key).(string)
	if !ok {
		return "", true, fmt.Errorf("%s must be a string", key)
	}
	return s, true, nil
}

// paragraphs reads an optional list of strings. A missing key gives nil. A
// present key that is not a list of strings is an error.
func (j *ModJSON) paragraphs(key string) ([]string, error) {
	if !j.has(key) {
		return nil, nil
	}
	list, ok := j.field(key).([]any)
	if !ok {
		return nil, fmt.Errorf(`"%s" must be a list of strings`, key)
	}
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf(`"%s" must be a list of strings`, key)
		}
		out = append(out, s)
	}
	return out, nil
}

// ReadModJSON reads dir/mod.json. A missing file gives an empty document.
func ReadModJSON(dir string) (*ModJSON, error) {
	data, err := os.ReadFile(filepath.Join(dir, "mod.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return newModJSON(), nil
	}
	if err != nil {
		return nil, err
	}
	return parseModJSON(data)
}

// parseModJSON reads one JSON object, keeping key order. A duplicate key in
// any object is an error.
func parseModJSON(data []byte) (*ModJSON, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the JSON document")
	}
	obj, ok := v.(*ModJSON)
	if !ok {
		return nil, errors.New("mod.json must contain a JSON object")
	}
	return obj, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch d {
	case '{':
		obj := newModJSON()
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, _ := kt.(string)
			if obj.has(key) {
				return nil, fmt.Errorf("duplicate key %q", key)
			}
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			obj.set(key, v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return obj, nil
	case '[':
		arr := []any{}
		for dec.More() {
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return arr, nil
	}
	return nil, fmt.Errorf("unexpected %v", d)
}

// Description returns the description, or "" when absent.
func (j *ModJSON) Description() string {
	v := j.field("description")
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// Enabled returns the enabled flag. A missing key means enabled. Other types
// use Python's truthiness, so the two tools agree on odd values.
func (j *ModJSON) Enabled() bool {
	if !j.has("enabled") {
		return true
	}
	return truthy(j.field("enabled"))
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case *ModJSON:
		return len(x.keys) > 0
	}
	return true
}

// topKeys and settingKeys are the fixed emit order of known keys. Anything
// else follows them in its original order.
var (
	topKeys     = []string{"description", "title", "summary", "about", "enabled", "settings"}
	settingKeys = []string{"type", "default", "min", "max", "step", "unit", "label", "help", "details", "preview", "ranges"}
)

// jsonField is one key and its rendered value. Array items have no key.
type jsonField struct {
	key   string
	value string
}

// Write saves dir/mod.json atomically in the canonical form: known keys in
// fixed order, settings in declaration order, two-space indent, a trailing
// newline and no HTML escaping. Float settings always print a decimal point.
func (j *ModJSON) Write(dir string) error {
	fields := make([]jsonField, 0, len(j.keys))
	for _, k := range ordered(j.keys, topKeys) {
		var text string
		if so, ok := j.vals[k].(*ModJSON); ok && k == "settings" {
			text = renderSettings(so, 1)
		} else {
			text = renderValue(j.vals[k], 1)
		}
		fields = append(fields, jsonField{quote(k), text})
	}
	text := renderBlock("{", "}", fields, 0) + "\n"
	return writeAtomic(filepath.Join(dir, "mod.json"), []byte(text))
}

// renderSettings writes the settings object in its declaration order.
func renderSettings(obj *ModJSON, depth int) string {
	fields := make([]jsonField, 0, len(obj.keys))
	for _, k := range obj.keys {
		var text string
		if s, ok := obj.vals[k].(*ModJSON); ok {
			text = renderSetting(s, depth+1)
		} else {
			text = renderValue(obj.vals[k], depth+1)
		}
		fields = append(fields, jsonField{quote(k), text})
	}
	return renderBlock("{", "}", fields, depth)
}

// renderSetting writes one setting with its known keys in fixed order. The
// type decides how numbers print.
func renderSetting(s *ModJSON, depth int) string {
	kind, _ := s.field("type").(string)
	fields := make([]jsonField, 0, len(s.keys))
	for _, k := range ordered(s.keys, settingKeys) {
		v := s.vals[k]
		if k == "ranges" {
			fields = append(fields, jsonField{quote(k), renderRanges(v, kind, depth+1)})
			continue
		}
		text := renderValue(v, depth+1)
		if f, ok := v.(float64); ok && numericKey(k) {
			text = numberText(kind, f)
		}
		fields = append(fields, jsonField{quote(k), text})
	}
	return renderBlock("{", "}", fields, depth)
}

// renderRanges writes the ranges list. Each up_to uses the setting's number
// style, as default, min and max do.
func renderRanges(v any, kind string, depth int) string {
	list, ok := v.([]any)
	if !ok {
		return renderValue(v, depth)
	}
	fields := make([]jsonField, 0, len(list))
	for _, e := range list {
		obj, ok := e.(*ModJSON)
		if !ok {
			fields = append(fields, jsonField{"", renderValue(e, depth+1)})
			continue
		}
		inner := make([]jsonField, 0, len(obj.keys))
		for _, k := range obj.keys {
			text := renderValue(obj.vals[k], depth+2)
			if f, ok := obj.vals[k].(float64); ok && k == "up_to" {
				text = numberText(kind, f)
			}
			inner = append(inner, jsonField{quote(k), text})
		}
		fields = append(fields, jsonField{"", renderBlock("{", "}", inner, depth+1)})
	}
	return renderBlock("[", "]", fields, depth)
}

// numberText is the canonical text of a setting number: floats always have a
// decimal point, ints have none.
func numberText(kind string, f float64) string {
	if kind == "float" {
		return floatText(f)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func numericKey(k string) bool {
	return k == "default" || k == "min" || k == "max" || k == "step"
}

// floatText is the float form with a decimal point, as 1.0 and 0.25.
func floatText(f float64) string {
	text := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return text
}

// renderValue writes any parsed value. Objects keep their key order.
func renderValue(v any, depth int) string {
	switch x := v.(type) {
	case *ModJSON:
		fields := make([]jsonField, 0, len(x.keys))
		for _, k := range x.keys {
			fields = append(fields, jsonField{quote(k), renderValue(x.vals[k], depth+1)})
		}
		return renderBlock("{", "}", fields, depth)
	case []any:
		fields := make([]jsonField, 0, len(x))
		for _, e := range x {
			fields = append(fields, jsonField{"", renderValue(e, depth+1)})
		}
		return renderBlock("[", "]", fields, depth)
	}
	return encodeScalar(v)
}

// renderBlock lays out an object or array at the given depth. An empty block
// is written as "{}" or "[]".
func renderBlock(open, closing string, fields []jsonField, depth int) string {
	if len(fields) == 0 {
		return open + closing
	}
	inner := strings.Repeat("  ", depth+1)
	var b strings.Builder
	b.WriteString(open)
	for i, f := range fields {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n")
		b.WriteString(inner)
		if f.key != "" {
			b.WriteString(f.key)
			b.WriteString(": ")
		}
		b.WriteString(f.value)
	}
	b.WriteString("\n")
	b.WriteString(strings.Repeat("  ", depth))
	b.WriteString(closing)
	return b.String()
}

// encodeScalar is the standard JSON text for a string, number, bool or null,
// without HTML escaping. parseModJSON only yields these types, so it cannot fail.
func encodeScalar(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}

func quote(s string) string {
	return encodeScalar(s)
}

// ordered lists keys with the known ones first, in the order of known, then
// the rest in their original order.
func ordered(keys, known []string) []string {
	present := map[string]bool{}
	for _, k := range keys {
		present[k] = true
	}
	isKnown := map[string]bool{}
	out := make([]string, 0, len(keys))
	for _, k := range known {
		isKnown[k] = true
		if present[k] {
			out = append(out, k)
		}
	}
	for _, k := range keys {
		if !isKnown[k] {
			out = append(out, k)
		}
	}
	return out
}

// writeAtomic writes data to a temp file beside path, then renames it.
func writeAtomic(p string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+"-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, 0o644)
	}
	if werr == nil {
		werr = os.Rename(name, p)
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}

// SetEnabled changes the enabled flag in mods/<name>/mod.json and keeps every
// other key. It returns the path written.
func SetEnabled(modsDir, name string, enabled bool) (string, error) {
	dir := filepath.Join(modsDir, name)
	if !isDir(dir) {
		return "", fmt.Errorf("no mod named '%s' in mods/", name)
	}
	j, err := ReadModJSON(dir)
	if err != nil {
		return "", err
	}
	j.set("enabled", enabled)
	if !j.has("description") {
		j.set("description", "")
	}
	if err := j.Write(dir); err != nil {
		return "", err
	}
	return filepath.Join(dir, "mod.json"), nil
}

// Files lists every file under mods/<name>, slash-separated and sorted.
func Files(modsDir, name string) ([]string, error) {
	dir := filepath.Join(modsDir, name)
	if !isDir(dir) {
		return nil, fmt.Errorf("no mod named '%s' in mods/", name)
	}
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// ValidateName returns an error when name is not a legal mod name.
func ValidateName(name string) error {
	if !NameRE.MatchString(name) {
		return fmt.Errorf("invalid mod name '%s': use lowercase letters, digits, '_' or '-', starting with a letter or digit", name)
	}
	return nil
}

// PascalName is the module name for a mod: parts split on '-' and '_', each
// capitalised. A leading digit gets an "M" prefix (2fast becomes M2fast).
func PascalName(name string) string {
	var b strings.Builder
	for _, part := range regexp.MustCompile(`[-_]`).Split(name, -1) {
		if part == "" {
			continue
		}
		b.WriteString(upperFirst(part))
	}
	result := b.String()
	if result != "" && result[0] >= '0' && result[0] <= '9' {
		result = "M" + result
	}
	return result
}

func upperFirst(s string) string {
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

const template = `// %s
// Mod: %s

module PatchWire.%s

// Example, uncomment and edit:
// @wrapMethod(PlayerPuppet)
// protected cb func OnGameAttached() -> Bool {
//   let result = wrappedMethod();
//   return result;
// }
`

// New creates mods/<name> with mod.json and <name>.reds from the template.
func New(modsDir, name, description string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	dir := filepath.Join(modsDir, name)
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("mods/%s already exists", name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	j := newModJSON()
	j.set("description", description)
	j.set("enabled", true)
	if err := j.Write(dir); err != nil {
		return "", err
	}
	header := description
	if header == "" {
		header = name
	}
	src := fmt.Sprintf(template, header, name, PascalName(name))
	if err := os.WriteFile(filepath.Join(dir, name+".reds"), []byte(src), 0o644); err != nil {
		return "", err
	}
	return dir, nil
}

// DeployResult lists what Deploy wrote and removed.
type DeployResult struct {
	Copied  []string
	Removed []string
}

// Deploy makes ownedScripts hold exactly the given mods. Entries that are not
// in the set are deleted. Each mod folder is removed and rebuilt, so stale
// files inside it are deleted too. Settings files are generated here and
// never written into mods/.
func Deploy(ownedScripts string, enabled []Mod) (DeployResult, error) {
	var res DeployResult
	if err := os.MkdirAll(ownedScripts, 0o755); err != nil {
		return res, err
	}
	wanted := map[string]bool{}
	for _, m := range enabled {
		wanted[m.Name] = true
	}
	entries, err := os.ReadDir(ownedScripts)
	if err != nil {
		return res, err
	}
	for _, e := range entries {
		if wanted[e.Name()] {
			continue
		}
		p := filepath.Join(ownedScripts, e.Name())
		if err := os.RemoveAll(p); err != nil {
			return res, err
		}
		res.Removed = append(res.Removed, p)
	}
	for _, m := range enabled {
		dst := filepath.Join(ownedScripts, m.Name)
		if err := os.RemoveAll(dst); err != nil {
			return res, err
		}
		if err := os.Mkdir(dst, 0o755); err != nil {
			return res, err
		}
		for _, rel := range m.RedsFiles {
			target := filepath.Join(dst, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return res, err
			}
			if err := copyFile(filepath.Join(m.Path, filepath.FromSlash(rel)), target); err != nil {
				return res, err
			}
			res.Copied = append(res.Copied, target)
		}
		if len(m.Settings) > 0 {
			target := filepath.Join(dst, GeneratedFile)
			if err := os.WriteFile(target, []byte(m.SettingsReds()), 0o644); err != nil {
				return res, err
			}
			res.Copied = append(res.Copied, target)
		}
	}
	return res, nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// NewExternal builds a Mod for files that live outside mods/, such as a
// downloaded mod. dir holds the .reds files, which are named by reds relative
// to it. The mod has no settings. Deploy and the build signature treat it like
// any other mod.
func NewExternal(name, dir, title, description string, enabled bool, reds []string, archives []Archive) (Mod, error) {
	sorted := append([]string(nil), reds...)
	sort.Strings(sorted)
	m := Mod{
		Name:        name,
		Path:        dir,
		Title:       title,
		Summary:     description,
		Description: description,
		Enabled:     enabled,
		RedsFiles:   sorted,
		Values:      map[string]Value{},
		Downloaded:  true,
		Archives:    archives,
	}
	m.SummaryTemplate = m.Summary
	if err := m.computeHash(); err != nil {
		return Mod{}, err
	}
	return m, nil
}
