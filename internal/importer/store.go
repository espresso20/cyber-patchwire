package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/gamefiles"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// ManifestSchema is the patchwire.json schema this code reads and writes.
const ManifestSchema = 1

// ManifestFile is the manifest's name inside a mod's folder.
const ManifestFile = "patchwire.json"

// ManifestEntry is one installed file.
type ManifestEntry struct {
	Path   string `json:"path"`   // relative to the mod folder, wrapper stripped
	Dest   string `json:"dest"`   // game-relative destination after a build
	SHA256 string `json:"sha256"` // of the stored file
	Size   int64  `json:"size"`
}

// Manifest is patchwire.json: everything known about one installed mod.
type Manifest struct {
	Schema       int             `json:"schema"`
	Name         string          `json:"name"`
	Slug         string          `json:"slug"`
	NexusID      int             `json:"nexus_id,omitempty"`
	Version      string          `json:"version,omitempty"`
	Source       string          `json:"source"`        // the download's file name
	SourceSHA256 string          `json:"source_sha256"` // of the download
	Kind         Kind            `json:"kind"`
	InstalledAt  string          `json:"installed_at"`
	Enabled      bool            `json:"enabled"`
	Files        []ManifestEntry `json:"files"`
	// Requires names the frameworks the mod needs (Linux only).
	Requires []string `json:"requires,omitempty"`
}

// problem is a store folder that could not be used.
type problem struct{ Slug, Reason string }

// dir is the store folder for slug.
func (im *Importer) dir(slug string) string { return filepath.Join(im.P.DownloadedDir, slug) }

// load reads every manifest in downloaded/. Folders that cannot be used are
// returned as problems; hidden folders (staging) are ignored.
func (im *Importer) load() ([]Manifest, []problem) {
	entries, err := os.ReadDir(im.P.DownloadedDir)
	if err != nil {
		return nil, nil
	}
	var out []Manifest
	var bad []problem
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		m, err := im.readManifest(name)
		if err != nil {
			bad = append(bad, problem{name, err.Error()})
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, bad
}

// readManifest reads and checks downloaded/<slug>/patchwire.json. Every path in
// it must be a plain relative path, because the build copies from them.
func (im *Importer) readManifest(slug string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(im.dir(slug), ManifestFile))
	if err != nil {
		return Manifest{}, fmt.Errorf("no readable %s", ManifestFile)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%s is not valid JSON", ManifestFile)
	}
	switch {
	case m.Schema != ManifestSchema:
		return Manifest{}, fmt.Errorf("%s has schema %d, expected %d", ManifestFile, m.Schema, ManifestSchema)
	case m.Slug != slug || !mods.NameRE.MatchString(slug):
		return Manifest{}, errors.New("the manifest slug does not match its folder")
	}
	for _, f := range m.Files {
		if p, err := cleanName(f.Path); err != nil || p != f.Path || strings.HasPrefix(p, "./") {
			return Manifest{}, fmt.Errorf("the manifest lists an unsafe path %q", f.Path)
		}
	}
	return m, nil
}

func writeManifest(dir string, m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+ManifestFile+"-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(append(data, '\n'))
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, 0o644)
	}
	if werr == nil {
		werr = os.Rename(name, filepath.Join(dir, ManifestFile))
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}

// List returns the installed downloaded mods in slug order. A store folder
// that cannot be read is left out; Catalog reports it.
func (im *Importer) List() ([]Manifest, error) {
	if _, err := os.Stat(im.P.DownloadedDir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out, _ := im.load()
	return out, nil
}

// Has reports whether slug is an installed downloaded mod.
func (im *Importer) Has(slug string) bool {
	if !mods.NameRE.MatchString(slug) {
		return false
	}
	_, err := im.readManifest(slug)
	return err == nil
}

// SetEnabled switches a downloaded mod on or off. The next build deploys or
// drops it; nothing in the game folder changes before then.
func (im *Importer) SetEnabled(slug string, on bool) error {
	if !mods.NameRE.MatchString(slug) {
		return fmt.Errorf("no downloaded mod named '%s'", slug)
	}
	m, err := im.readManifest(slug)
	if err != nil {
		return fmt.Errorf("no downloaded mod named '%s'", slug)
	}
	m.Enabled = on
	if err := writeManifest(im.dir(slug), m); err != nil {
		return err
	}
	verb := "disable"
	if on {
		verb = "enable"
	}
	return actionlog.Record(im.P.ToolLog, "mods "+verb+" "+slug, "ok", []string{filepath.Join(im.dir(slug), ManifestFile)})
}

// Remove deletes a downloaded mod's folder from the store. The copy in the
// game goes at the next build.
func (im *Importer) Remove(slug string) error {
	if !mods.NameRE.MatchString(slug) {
		return fmt.Errorf("no downloaded mod named '%s'", slug)
	}
	dir := im.dir(slug)
	if _, err := im.readManifest(slug); err != nil {
		// A folder with a broken manifest can still be removed.
		if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
			return fmt.Errorf("no downloaded mod named '%s'", slug)
		}
	}
	if filepath.Dir(dir) != filepath.Clean(im.P.DownloadedDir) {
		return fmt.Errorf("refusing to delete %s: not inside %s", dir, im.P.DownloadedDir)
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return actionlog.Record(im.P.ToolLog, "mods remove "+slug, "ok", []string{dir})
}

// conflict looks for a file the new mod would share with another mod. It
// returns the other mod's name and the sentence to show.
func (im *Importer) conflict(rep Report, replaces *Manifest, existing []Manifest) (string, string) {
	newDest := map[string]bool{}
	newSrc := map[string]bool{}
	for _, f := range rep.Files {
		newDest[lower(f.Dest)] = true
		newSrc[lower(f.Path)] = true
	}
	// Archive files already in the game that PatchWire did not place. The
	// folder is case-insensitive, so names are compared lower-cased.
	for _, name := range modarchive.Unmanaged(im.P) {
		if newDest[lower(path.Join(archiveTargetDir(), name))] {
			return name, fmt.Sprintf("Conflicts with %s, which is already in %s and isn't managed by PatchWire.", name, archiveTargetDir())
		}
	}
	// Framework files already in the game that PatchWire did not place.
	owned := map[string]bool{}
	for _, f := range gamefiles.Owned(im.P) {
		owned[f] = true
	}
	for _, f := range rep.Files {
		if !gamefiles.Allowed(f.Dest) {
			continue
		}
		abs := filepath.Join(im.P.GameDir, filepath.FromSlash(f.Dest))
		if _, err := os.Lstat(abs); err == nil && !owned[abs] {
			return f.Dest, fmt.Sprintf("Conflicts with %s, which is already in the game and isn't managed by PatchWire.", f.Dest)
		}
	}
	// Bundled mods: every file they deploy.
	if cat, err := mods.Discover(im.P.ModsDir, im.P.SettingsFile); err == nil {
		base := im.deployBase()
		for _, b := range cat.Mods {
			for _, rel := range b.RedsFiles {
				if newDest[lower(path.Join(base, b.Name, rel))] {
					return b.Name, fmt.Sprintf("Conflicts with the bundled mod '%s', which already provides %s.", b.Name, path.Join(base, b.Name, rel))
				}
			}
			if len(b.Settings) > 0 && newDest[lower(path.Join(base, b.Name, mods.GeneratedFile))] {
				return b.Name, fmt.Sprintf("Conflicts with the bundled mod '%s'.", b.Name)
			}
		}
	}
	for _, m := range existing {
		if replaces != nil && m.Slug == replaces.Slug {
			continue
		}
		for _, f := range m.Files {
			if newDest[lower(f.Dest)] || newSrc[lower(f.Path)] {
				return m.Name, fmt.Sprintf("Conflicts with the downloaded mod '%s' (%s), which already provides %s.", m.Name, m.Slug, f.Path)
			}
		}
	}
	return "", ""
}
