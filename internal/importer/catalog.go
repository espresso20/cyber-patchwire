package importer

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/gamefiles"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/storage"
)

// redsRoot is where a downloaded mod keeps its scripts inside its folder. A
// mod's Path points here, so Deploy copies the files to patchwire/<slug>/.
const redsRoot = "r6/scripts"

// Catalog is the repo's mod catalog with the downloaded mods added after it.
// This is the one catalog the build, doctor, status and both apps read, so a
// downloaded mod is deployed, listed and counted exactly like a bundled one.
// A downloaded mod that cannot be used is listed as invalid, not dropped.
func (im *Importer) Catalog() (mods.Catalog, error) {
	cat, err := mods.Discover(im.P.ModsDir, im.P.SettingsFile)
	if err != nil {
		return cat, err
	}
	taken := map[string]bool{}
	for _, m := range cat.Mods {
		taken[m.Name] = true
	}
	for _, i := range cat.Invalid {
		taken[i.Name] = true
	}
	list, bad := im.load()
	for _, b := range bad {
		cat.Invalid = append(cat.Invalid, mods.Invalid{Name: b.Slug, Reason: "downloaded mod: " + b.Reason})
	}
	for _, m := range list {
		if taken[m.Slug] {
			cat.Invalid = append(cat.Invalid, mods.Invalid{Name: m.Slug, Reason: "downloaded mod shares its name with another mod"})
			continue
		}
		mod, err := im.toMod(m)
		if err != nil {
			cat.Invalid = append(cat.Invalid, mods.Invalid{Name: m.Slug, Reason: "downloaded mod: " + err.Error()})
			continue
		}
		cat.Mods = append(cat.Mods, mod)
	}
	return cat, nil
}

// Discover is Catalog for callers that only hold the paths.
func Discover(p config.Paths) (mods.Catalog, error) { return New(p).Catalog() }

// toMod turns a manifest into the mods.Mod the build deploys: the redscript
// files and the .archive files. The stored files must still exist.
func (im *Importer) toMod(m Manifest) (mods.Mod, error) {
	dir := im.dir(m.Slug)
	var reds []string
	var archives []mods.Archive
	var gameFiles []mods.GameFile
	for _, f := range m.Files {
		if gamefiles.Allowed(f.Dest) {
			src := filepath.Join(dir, filepath.FromSlash(f.Path))
			info, err := os.Stat(src)
			if err != nil || info.Size() != f.Size {
				return mods.Mod{}, fmt.Errorf("the stored file %s is missing or changed", f.Path)
			}
			gameFiles = append(gameFiles, mods.GameFile{Rel: f.Dest, Path: src, SHA256: f.SHA256})
			continue
		}
		if strings.EqualFold(path.Ext(f.Path), ".archive") {
			src := filepath.Join(dir, filepath.FromSlash(f.Path))
			info, err := os.Stat(src)
			if err != nil || info.Size() != f.Size {
				return mods.Mod{}, fmt.Errorf("the stored file %s is missing or changed", f.Path)
			}
			archives = append(archives, mods.Archive{Name: path.Base(f.Path), Path: src, SHA256: f.SHA256})
			continue
		}
		if !strings.HasPrefix(lower(f.Path), redsRoot+"/") || !strings.HasSuffix(lower(f.Path), ".reds") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.Path))); err != nil {
			return mods.Mod{}, fmt.Errorf("the stored file %s is missing", f.Path)
		}
		reds = append(reds, f.Path[len(redsRoot)+1:])
	}
	if len(reds) == 0 && len(archives) == 0 && len(gameFiles) == 0 {
		return mods.Mod{}, errors.New("no .reds, .archive or framework files are stored")
	}
	title := m.Name
	if title == "" {
		title = m.Slug
	}
	mod, err := mods.NewExternal(m.Slug, filepath.Join(dir, filepath.FromSlash(redsRoot)), title, summary(m), m.Enabled, reds, archives)
	if err != nil {
		return mods.Mod{}, err
	}
	mod.GameFiles = gameFiles
	mod.Requires = m.Requires
	meta := &mods.DownloadMeta{
		Version: m.Version, NexusID: m.NexusID, Kind: string(m.Kind), Source: m.Source,
		InstalledAt: m.InstalledAt, Files: make([]mods.DownloadFile, 0, len(m.Files)),
	}
	for _, f := range m.Files {
		meta.Files = append(meta.Files, mods.DownloadFile{Path: f.Path, Dest: f.Dest, Size: f.Size})
		meta.GameBytes += f.Size
	}
	meta.StoredBytes = storage.DirSize(dir)
	mod.Download = meta
	return mod, nil
}

func summary(m Manifest) string {
	parts := []string{"downloaded"}
	if m.Version != "" {
		parts = append(parts, "v"+m.Version)
	}
	if m.NexusID != 0 {
		parts = append(parts, fmt.Sprintf("Nexus mod %d", m.NexusID))
	}
	return strings.Join(parts, " · ")
}

// Scan lists the candidate downloads in dir, not recursively, newest file
// first, each with its inspection. In the user's ~/Downloads only archives
// whose name has the Nexus shape count; in any other folder every archive
// does. It runs only when called and writes nothing.
func (im *Importer) Scan(dir string) ([]Report, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	nexusOnly := filepath.Clean(dir) == filepath.Clean(DefaultDownloads())
	type cand struct {
		path string
		mod  time.Time
		name NexusName
	}
	var cands []cand
	for _, e := range entries {
		if e.IsDir() || !isArchiveName(e.Name()) || (nexusOnly && !ParseFilename(e.Name()).Matched) {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		cands = append(cands, cand{filepath.Join(dir, e.Name()), info.ModTime(), ParseFilename(e.Name())})
	}
	sort.Slice(cands, func(i, j int) bool {
		if !cands[i].mod.Equal(cands[j].mod) {
			return cands[i].mod.After(cands[j].mod)
		}
		if !cands[i].name.Uploaded.Equal(cands[j].name.Uploaded) {
			return cands[i].name.Uploaded.After(cands[j].name.Uploaded)
		}
		return cands[i].path < cands[j].path
	})
	out := make([]Report, 0, len(cands))
	for _, c := range cands {
		r, err := im.Inspect(c.path)
		if err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// DefaultDownloads is the folder Scan reads when none is given.
func DefaultDownloads() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "Downloads"
	}
	return filepath.Join(home, "Downloads")
}
