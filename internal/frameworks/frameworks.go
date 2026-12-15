// Package frameworks installs, updates and removes the modding frameworks that
// run on the Windows game under Proton (Linux): Cyber Engine Tweaks, RED4ext,
// redscript for Windows, ArchiveXL, TweakXL, Codeware and Mod Settings. Each
// comes from its project's latest GitHub release. A download is used only when
// GitHub publishes a sha256 digest for it and the bytes match. Every file a
// framework puts in the game is recorded in state/frameworks.json with its
// hash, so a remove deletes exactly those files, and keeps any that changed.
package frameworks

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// Framework is one framework PatchWire can install.
type Framework struct {
	Name  string // short name used on the command line and in mod requirements
	Title string
	Repo  string // GitHub owner/name
	// Asset matches the release asset to install.
	Asset *regexp.Regexp
	// Marker is a game-relative file whose presence means it is installed, by
	// PatchWire or by anything else.
	Marker string
	// Needs are the frameworks it depends on.
	Needs []string
}

// All is every framework, in install order: a framework comes after the ones
// it needs.
var All = []Framework{
	{"cet", "Cyber Engine Tweaks", "maximegmd/CyberEngineTweaks", regexp.MustCompile(`^cet_[0-9_]+\.zip$`), "bin/x64/plugins/cyber_engine_tweaks.asi", nil},
	{"red4ext", "RED4ext", "wopss/RED4ext", regexp.MustCompile(`^red4ext-[0-9.]+\.zip$`), "red4ext/RED4ext.dll", nil},
	{"redscript", "redscript (Windows)", "jac3km4/redscript", regexp.MustCompile(`^redscript-v[0-9.]+-windows\.zip$`), "engine/tools/scc.exe", nil},
	{"archivexl", "ArchiveXL", "psiberx/cp2077-archive-xl", regexp.MustCompile(`^ArchiveXL-[0-9.]+\.zip$`), "red4ext/plugins/ArchiveXL/ArchiveXL.dll", []string{"red4ext"}},
	{"tweakxl", "TweakXL", "psiberx/cp2077-tweak-xl", regexp.MustCompile(`^TweakXL-[0-9.]+\.zip$`), "red4ext/plugins/TweakXL/TweakXL.dll", []string{"red4ext"}},
	{"codeware", "Codeware", "psiberx/cp2077-codeware", regexp.MustCompile(`^Codeware-[0-9.]+\.zip$`), "red4ext/plugins/Codeware/Codeware.dll", []string{"red4ext", "redscript"}},
	{"mod_settings", "Mod Settings", "jackhumbert/mod_settings", regexp.MustCompile(`^mod_settings_v[0-9.]+\.zip$`), "red4ext/plugins/mod_settings/mod_settings.dll", []string{"red4ext", "redscript"}},
}

// Find returns the framework called name.
func Find(name string) (Framework, bool) {
	for _, f := range All {
		if f.Name == name {
			return f, true
		}
	}
	return Framework{}, false
}

// Names lists every framework name, in install order.
func Names() []string {
	out := make([]string, len(All))
	for i, f := range All {
		out[i] = f.Name
	}
	return out
}

// Supported reports whether frameworks can run on the platform: only the
// Windows game, which Linux runs through Proton.
func Supported(p config.Paths) bool { return p.Platform == config.Linux }

// Present reports whether the framework's marker file is in the game.
func Present(p config.Paths, f Framework) bool {
	_, err := os.Stat(filepath.Join(p.GameDir, filepath.FromSlash(f.Marker)))
	return err == nil
}

// Missing returns the frameworks in requires (and the ones they need) that
// are not in the game, in install order. Unknown names are returned as-is.
func Missing(p config.Paths, requires []string) []string {
	want := map[string]bool{}
	var add func(string)
	add = func(name string) {
		if want[name] {
			return
		}
		want[name] = true
		if f, ok := Find(name); ok {
			for _, n := range f.Needs {
				add(n)
			}
		}
	}
	for _, r := range requires {
		add(r)
	}
	var out []string
	for _, f := range All {
		if want[f.Name] && !Present(p, f) {
			out = append(out, f.Name)
		}
		delete(want, f.Name)
	}
	for name := range want {
		out = append(out, name)
	}
	return out
}

// File is one file a framework put in the game.
type File struct {
	Rel    string `json:"rel"`
	SHA256 string `json:"sha256"`
}

// Record is what PatchWire installed for one framework.
type Record struct {
	Version     string   `json:"version"`
	Asset       string   `json:"asset"`
	SHA256      string   `json:"sha256"`
	InstalledAt string   `json:"installed_at"`
	Files       []File   `json:"files"`
	Dirs        []string `json:"dirs,omitempty"` // folders the install created
}

// Schema is the frameworks.json schema.
const Schema = 1

type stateFile struct {
	Schema     int               `json:"schema"`
	Frameworks map[string]Record `json:"frameworks"`
}

func statePath(p config.Paths) string { return filepath.Join(p.StateDir, "frameworks.json") }

// Records reads state/frameworks.json. A missing file is no records.
func Records(p config.Paths) (map[string]Record, error) {
	data, err := os.ReadFile(statePath(p))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s stateFile
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON", statePath(p))
	}
	if s.Schema != Schema {
		return nil, fmt.Errorf("%s has schema %d, expected %d", statePath(p), s.Schema, Schema)
	}
	if s.Frameworks == nil {
		s.Frameworks = map[string]Record{}
	}
	for name, r := range s.Frameworks {
		for _, f := range r.Files {
			if !safeRel(f.Rel) {
				return nil, fmt.Errorf("%s lists an unsafe path for %s: %q", statePath(p), name, f.Rel)
			}
		}
	}
	return s.Frameworks, nil
}

func saveRecords(p config.Paths, recs map[string]Record) error {
	data, err := json.MarshalIndent(stateFile{Schema: Schema, Frameworks: recs}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.StateDir, 0o755); err != nil {
		return err
	}
	tmp := statePath(p) + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, statePath(p))
}

// Status is one framework's state for display.
type Status struct {
	Framework
	Present bool   // the marker file is in the game
	Version string // the version PatchWire installed, "" when PatchWire did not
}

// Statuses lists every framework's state.
func Statuses(p config.Paths) ([]Status, error) {
	recs, err := Records(p)
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(All))
	for _, f := range All {
		out = append(out, Status{Framework: f, Present: Present(p, f), Version: recs[f.Name].Version})
	}
	return out, nil
}

// Release is the part of a GitHub release this package reads.
type Release struct {
	Tag    string
	Asset  string
	URL    string
	SHA256 string
	Size   int64
}

// Source finds releases and downloads them. Tests replace it.
type Source interface {
	Latest(f Framework) (Release, error)
	Get(url string, w io.Writer) error
}

// GitHub is the real Source.
type GitHub struct {
	// API is the API root. Empty means https://api.github.com.
	API string
}

var httpClient = &http.Client{Timeout: 5 * time.Minute}

func (g GitHub) api() string {
	if g.API == "" {
		return "https://api.github.com"
	}
	return g.API
}

// Latest implements Source with the GitHub releases API.
func (g GitHub) Latest(f Framework) (Release, error) {
	req, err := http.NewRequest(http.MethodGet, g.api()+"/repos/"+f.Repo+"/releases/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "patchwire")
	resp, err := httpClient.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub answered HTTP %d for %s", resp.StatusCode, f.Repo)
	}
	var body struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return Release{}, fmt.Errorf("read the %s release: %w", f.Repo, err)
	}
	for _, a := range body.Assets {
		if !f.Asset.MatchString(a.Name) {
			continue
		}
		sum, ok := strings.CutPrefix(a.Digest, "sha256:")
		if !ok || len(sum) != 64 {
			return Release{}, fmt.Errorf("GitHub publishes no sha256 for %s %s, so PatchWire will not install it", a.Name, body.TagName)
		}
		return Release{Tag: body.TagName, Asset: a.Name, URL: a.URL, SHA256: sum, Size: a.Size}, nil
	}
	return Release{}, fmt.Errorf("the latest %s release (%s) has no file matching %s", f.Repo, body.TagName, f.Asset)
}

// Get implements Source with net/http.
func (GitHub) Get(url string, w io.Writer) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "patchwire")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

// maxZip bounds a framework download and what it unpacks to.
const maxZip = 200 << 20

// Install puts the latest release of f in the game, or moves it forward when
// an older one is there. Files of the earlier version that the new one no
// longer ships are removed when unchanged. It returns the version installed,
// and says "already installed" when nothing changed.
func Install(p config.Paths, f Framework, src Source, say func(string)) (string, error) {
	if !Supported(p) {
		return "", errors.New("frameworks run on the Windows game only (Linux, through Proton), not on the macOS game")
	}
	recs, err := Records(p)
	if err != nil {
		return "", err
	}
	rel, err := src.Latest(f)
	if err != nil {
		return "", err
	}
	old, had := recs[f.Name]
	if had && old.SHA256 == rel.SHA256 && Present(p, f) {
		say(fmt.Sprintf("%s %s is already installed.", f.Title, old.Version))
		return old.Version, nil
	}
	if rel.Size > maxZip {
		return "", fmt.Errorf("%s is %d MB, more than PatchWire downloads", rel.Asset, rel.Size>>20)
	}

	staging := filepath.Join(p.Repo, "staging")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(staging, "framework-*.zip")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	say(fmt.Sprintf("Downloading %s %s (%s)", f.Title, rel.Tag, rel.Asset))
	h := sha256.New()
	cw := &countWriter{}
	err = src.Get(rel.URL, io.MultiWriter(tmp, h, cw))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("download %s: %w", rel.Asset, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != rel.SHA256 || cw.n > maxZip {
		return "", fmt.Errorf("%s failed the check: GitHub says sha256 %s, the download is %s", rel.Asset, rel.SHA256, got)
	}
	say("Checksum OK")

	files, dirs, err := extract(tmp.Name(), p.GameDir)
	if err != nil {
		return "", fmt.Errorf("unpack %s: %w", rel.Asset, err)
	}
	if had {
		now := map[string]bool{}
		for _, fl := range files {
			now[strings.ToLower(fl.Rel)] = true
		}
		for _, fl := range old.Files {
			if !now[strings.ToLower(fl.Rel)] {
				removeIfUnchanged(p, fl, say)
			}
		}
		dirs = append(dirs, old.Dirs...)
	}
	version := strings.TrimPrefix(rel.Tag, "v")
	recs[f.Name] = Record{
		Version: version, Asset: rel.Asset, SHA256: rel.SHA256,
		InstalledAt: time.Now().UTC().Format(time.RFC3339), Files: files, Dirs: uniq(dirs),
	}
	if err := saveRecords(p, recs); err != nil {
		return "", err
	}
	say(fmt.Sprintf("Installed %s %s (%d files).", f.Title, version, len(files)))
	return version, nil
}

type countWriter struct{ n int64 }

func (c *countWriter) Write(b []byte) (int, error) { c.n += int64(len(b)); return len(b), nil }

// safeRel reports whether rel is a plain relative path inside the game.
func safeRel(rel string) bool {
	if rel == "" || strings.Contains(rel, `\`) || path.IsAbs(rel) || path.Clean(rel) != rel {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." || part == "." || part == "" {
			return false
		}
	}
	return true
}

// extract writes every file of the zip into gameDir, replacing what is there.
// Each entry must be a plain relative path. It returns the files written and
// the folders it had to create.
func extract(zipPath, gameDir string) ([]File, []string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = zr.Close() }()
	for _, e := range zr.File {
		name := strings.TrimSuffix(e.Name, "/")
		if !safeRel(name) {
			return nil, nil, fmt.Errorf("unsafe entry %q", e.Name)
		}
		if e.Mode()&fs.ModeSymlink != 0 {
			return nil, nil, fmt.Errorf("the zip holds a link, %q", e.Name)
		}
	}
	var files []File
	var dirs []string
	var total int64
	for _, e := range zr.File {
		if e.FileInfo().IsDir() {
			continue
		}
		dest := filepath.Join(gameDir, filepath.FromSlash(e.Name))
		created, err := mkdirs(gameDir, path.Dir(e.Name))
		if err != nil {
			return files, dirs, err
		}
		dirs = append(dirs, created...)
		sum, n, err := writeEntry(e, dest, maxZip-total)
		if err != nil {
			return files, dirs, err
		}
		total += n
		files = append(files, File{Rel: e.Name, SHA256: sum})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })
	return files, dirs, nil
}

// mkdirs creates gameDir/rel and the folders above it, and returns the
// game-relative folders it created.
func mkdirs(gameDir, rel string) ([]string, error) {
	if rel == "." {
		return nil, nil
	}
	var created []string
	parts := strings.Split(rel, "/")
	for i := range parts {
		sub := strings.Join(parts[:i+1], "/")
		full := filepath.Join(gameDir, filepath.FromSlash(sub))
		if info, err := os.Lstat(full); err == nil {
			if !info.IsDir() {
				return created, fmt.Errorf("%s is in the way and is not a folder", full)
			}
			continue
		}
		if err := os.Mkdir(full, 0o755); err != nil {
			return created, err
		}
		created = append(created, sub)
	}
	return created, nil
}

func writeEntry(e *zip.File, dest string, budget int64) (string, int64, error) {
	rc, err := e.Open()
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = rc.Close() }()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".patchwire-*.tmp")
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, cerr := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(rc, budget+1))
	if err := tmp.Close(); cerr == nil {
		cerr = err
	}
	if cerr == nil && n > budget {
		cerr = errors.New("it unpacks to more than 200 MB")
	}
	if cerr == nil {
		cerr = os.Chmod(tmp.Name(), 0o644)
	}
	if cerr == nil {
		cerr = os.Rename(tmp.Name(), dest)
	}
	if cerr != nil {
		_ = os.Remove(tmp.Name())
		return "", 0, cerr
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// removeIfUnchanged deletes one recorded file when it still has its recorded
// hash, and says so. A changed file is kept, with a line saying why.
func removeIfUnchanged(p config.Paths, f File, say func(string)) bool {
	full := filepath.Join(p.GameDir, filepath.FromSlash(f.Rel))
	data, err := os.ReadFile(full) //nolint:gosec // a recorded path inside the game
	if err != nil {
		return false
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != f.SHA256 {
		say("Kept " + f.Rel + ": it changed after it was installed.")
		return false
	}
	return os.Remove(full) == nil
}

// Remove deletes the files PatchWire installed for f, keeping any that
// changed, then the folders the install created once they are empty.
func Remove(p config.Paths, f Framework, say func(string)) error {
	recs, err := Records(p)
	if err != nil {
		return err
	}
	rec, ok := recs[f.Name]
	if !ok {
		if Present(p, f) {
			return fmt.Errorf("%s was not installed by PatchWire, so PatchWire does not know its files and leaves it alone", f.Title)
		}
		say(f.Title + " is not installed.")
		return nil
	}
	n := 0
	for _, fl := range rec.Files {
		if removeIfUnchanged(p, fl, say) {
			n++
		}
	}
	dirs := uniq(rec.Dirs)
	sort.Slice(dirs, func(i, j int) bool { return strings.Count(dirs[i], "/") > strings.Count(dirs[j], "/") })
	for _, d := range dirs {
		_ = os.Remove(filepath.Join(p.GameDir, filepath.FromSlash(d))) // only empty ones go
	}
	delete(recs, f.Name)
	if err := saveRecords(p, recs); err != nil {
		return err
	}
	say(fmt.Sprintf("Removed %s (%d files).", f.Title, n))
	return nil
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
