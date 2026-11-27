// Package mods discovers the mods in mods/, reads and writes mod.json, deploys
// enabled mods into the game's r6/scripts/cp2077 folder, and creates new mods.
package mods

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// NameRE is the rule for mod folder names.
var NameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// GeneratedFile is the settings file written into each mod at deploy time.
const GeneratedFile = "zz_settings.reds"

// Mod is one valid mod folder.
type Mod struct {
	Name        string
	Path        string
	Description string
	Enabled     bool
	RedsFiles   []string // relative, slash-separated, sorted
	Settings    []Setting
	Values      map[string]Value // resolved values, one per setting
	Warnings    []string         // clamp and type notices from settings.json
	SHA256      string
}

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
	mod := Mod{
		Name:        name,
		Path:        dir,
		Description: meta.Description(),
		Enabled:     meta.Enabled(),
		RedsFiles:   reds,
		Settings:    settings,
	}
	mod.Values, mod.Warnings = resolveAll(name, settings, saved)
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

// ModJSON is the mod.json document, kept as a map so that keys this package
// does not write (such as settings) survive a rewrite.
type ModJSON map[string]any

// ReadModJSON reads dir/mod.json. A missing file gives an empty document.
func ReadModJSON(dir string) (ModJSON, error) {
	data, err := os.ReadFile(filepath.Join(dir, "mod.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return ModJSON{}, nil
	}
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("mod.json must contain a JSON object")
	}
	return m, nil
}

// Description returns the description, or "" when absent.
func (j ModJSON) Description() string {
	v, ok := j["description"]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// Enabled returns the enabled flag. A missing key means enabled. Other types
// use Python's truthiness, so the two tools agree on odd values.
func (j ModJSON) Enabled() bool {
	v, ok := j["enabled"]
	if !ok {
		return true
	}
	return truthy(v)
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
	case map[string]any:
		return len(x) > 0
	}
	return true
}

// Write saves dir/mod.json atomically with sorted keys, two-space indent and
// a trailing newline.
func (j ModJSON) Write(dir string) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(map[string]any(j)); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "mod.json"), buf.Bytes())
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
	j["enabled"] = enabled
	if _, ok := j["description"]; !ok {
		j["description"] = ""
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

module CP2077.%s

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
	j := ModJSON{"description": description, "enabled": true}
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
