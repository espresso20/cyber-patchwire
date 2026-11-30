// Package modarchive places the loose .archive files of downloaded mods in the
// game's archive/Mac/mod folder, and keeps a ledger of what it placed. Only
// files in the ledger are ever removed; everything else in that folder is the
// player's and is never touched.
package modarchive

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// Schema is the archives.json schema this code reads and writes.
const Schema = 1

// Entry is one file PatchWire placed.
type Entry struct {
	Name   string `json:"name"`   // file name inside the archive folder
	SHA256 string `json:"sha256"` // of the file as placed
	Mod    string `json:"mod"`    // slug of the mod it came from
}

// Ledger is state/archives.json.
type Ledger struct {
	Schema int `json:"schema"`
	// CreatedDir is true when PatchWire created the archive folder itself, so
	// Reset and Uninstall may remove it again once it is empty.
	CreatedDir bool    `json:"created_dir"`
	Files      []Entry `json:"files"`
}

// safeName reports whether name is a plain .archive file name.
func safeName(name string) bool {
	return name != "" && name == filepath.Base(name) && !strings.ContainsAny(name, `/\`) &&
		!strings.HasPrefix(name, ".") && strings.EqualFold(filepath.Ext(name), ".archive")
}

// Load reads the ledger. A missing file is an empty ledger.
func Load(p config.Paths) (Ledger, error) {
	data, err := os.ReadFile(p.ArchiveLedger)
	if errors.Is(err, fs.ErrNotExist) {
		return Ledger{Schema: Schema}, nil
	}
	if err != nil {
		return Ledger{}, err
	}
	var l Ledger
	if err := json.Unmarshal(data, &l); err != nil {
		return Ledger{}, fmt.Errorf("%s is not valid JSON", p.ArchiveLedger)
	}
	if l.Schema != Schema {
		return Ledger{}, fmt.Errorf("%s has schema %d, expected %d", p.ArchiveLedger, l.Schema, Schema)
	}
	for _, e := range l.Files {
		if !safeName(e.Name) {
			return Ledger{}, fmt.Errorf("%s lists an unsafe file name %q", p.ArchiveLedger, e.Name)
		}
	}
	return l, nil
}

// save writes the ledger, or removes the file when there is nothing to record.
func save(p config.Paths, l Ledger) error {
	if len(l.Files) == 0 && !l.CreatedDir {
		if err := os.Remove(p.ArchiveLedger); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	sort.Slice(l.Files, func(i, j int) bool { return strings.ToLower(l.Files[i].Name) < strings.ToLower(l.Files[j].Name) })
	l.Schema = Schema
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.ArchiveLedger), 0o755); err != nil {
		return err
	}
	tmp := p.ArchiveLedger + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.ArchiveLedger)
}

func (l Ledger) find(name string) int {
	for i, e := range l.Files {
		if strings.EqualFold(e.Name, name) {
			return i
		}
	}
	return -1
}

// owned returns the ledger's file names, lower-cased, for lookups.
func (l Ledger) owned() map[string]bool {
	out := map[string]bool{}
	for _, e := range l.Files {
		out[strings.ToLower(e.Name)] = true
	}
	return out
}

// Unmanaged lists the .archive files in the archive folder that the ledger
// does not own, sorted. A missing folder or an unreadable ledger gives none.
func Unmanaged(p config.Paths) []string {
	l, err := Load(p)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(p.ArchiveDir)
	if err != nil {
		return nil
	}
	owned := l.owned()
	var out []string
	for _, e := range entries {
		if e.IsDir() || !safeName(e.Name()) || owned[strings.ToLower(e.Name())] {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

// Unplaced lists the files in the archive folder that the ledger does not
// own, sorted. Unlike Unmanaged it lists any file, not only .archive files,
// and skips hidden files such as .DS_Store. A missing folder or an unreadable
// ledger gives none.
func Unplaced(p config.Paths) []string {
	l, err := Load(p)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(p.ArchiveDir)
	if err != nil {
		return nil
	}
	owned := l.owned()
	var out []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || owned[strings.ToLower(name)] {
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Sha256File is the hex sha256 of the file at path.
func Sha256File(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // a path the tool built
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Deploy makes the archive folder match the enabled mods. It places archives
// that are missing or out of date, and removes ledger files whose mod is gone
// or disabled. A ledger file changed by hand is kept, with a warning, and so is
// a file PatchWire never placed. notify gets one line per file placed or
// removed, and one per warning. It returns whether anything changed.
func Deploy(p config.Paths, enabled []mods.Mod, notify func(string)) (bool, error) {
	l, err := Load(p)
	if err != nil {
		return false, err
	}
	type want struct {
		mod string
		mods.Archive
	}
	wanted := map[string]want{}
	var order []string
	for _, m := range enabled {
		for _, a := range m.Archives {
			key := strings.ToLower(a.Name)
			if !safeName(a.Name) {
				notify(fmt.Sprintf("Skipped archive %q from '%s': not a plain .archive file name.", a.Name, m.Name))
				continue
			}
			if prev, dup := wanted[key]; dup {
				notify(fmt.Sprintf("Skipped archive %s from '%s': '%s' already provides a file with that name.", a.Name, m.Name, prev.mod))
				continue
			}
			wanted[key] = want{m.Name, a}
			order = append(order, key)
		}
	}
	sort.Strings(order)

	changed := false
	var kept []Entry
	// Ledger files first: drop the ones nobody wants any more.
	for _, e := range l.Files {
		if _, ok := wanted[strings.ToLower(e.Name)]; ok {
			kept = append(kept, e)
			continue
		}
		path := filepath.Join(p.ArchiveDir, e.Name)
		if !fileExists(path) {
			changed = true
			continue
		}
		sum, err := Sha256File(path)
		if err != nil {
			l.Files = kept
			_ = save(p, l)
			return changed, err
		}
		if sum != e.SHA256 {
			notify(fmt.Sprintf("Kept archive %s: it was changed after PatchWire placed it, so PatchWire won't delete it.", e.Name))
			kept = append(kept, e)
			continue
		}
		if err := os.Remove(path); err != nil {
			l.Files = kept
			_ = save(p, l)
			return changed, err
		}
		notify(fmt.Sprintf("Removed archive %s (%s).", e.Name, e.Mod))
		changed = true
	}
	l.Files = kept

	// Placing. The folder is made only when there is something to put in it.
	for _, key := range order {
		w := wanted[key]
		dest := filepath.Join(p.ArchiveDir, w.Name)
		idx := l.find(w.Name)
		if fileExists(dest) {
			sum, err := Sha256File(dest)
			if err != nil {
				_ = save(p, l)
				return changed, err
			}
			switch {
			case idx < 0 && sum == w.SHA256:
				// Someone put the same file there. It stays theirs.
				continue
			case idx < 0:
				notify(fmt.Sprintf("Skipped archive %s from '%s': a file with that name is already in the archive folder and PatchWire didn't place it.", w.Name, w.mod))
				continue
			case sum == w.SHA256:
				l.Files[idx].SHA256, l.Files[idx].Mod = sum, w.mod
				continue
			case sum != l.Files[idx].SHA256:
				notify(fmt.Sprintf("Kept archive %s: it was changed after PatchWire placed it, so PatchWire won't overwrite it.", l.Files[idx].Name))
				continue
			}
		}
		if _, err := os.Stat(p.ArchiveDir); err != nil {
			if err := os.MkdirAll(p.ArchiveDir, 0o755); err != nil {
				_ = save(p, l)
				return changed, err
			}
			l.CreatedDir = true
			changed = true
		}
		if err := place(w.Path, dest, w.SHA256); err != nil {
			_ = save(p, l)
			return changed, fmt.Errorf("place archive %s: %w", w.Name, err)
		}
		entry := Entry{Name: w.Name, SHA256: w.SHA256, Mod: w.mod}
		if idx >= 0 {
			l.Files[idx] = entry
		} else {
			l.Files = append(l.Files, entry)
		}
		notify(fmt.Sprintf("Placed archive %s (%s).", w.Name, w.mod))
		changed = true
	}
	return changed, save(p, l)
}

// place copies src to dest through a hidden temporary file, checking that the
// bytes copied have the hash the mod's manifest recorded.
func place(src, dest, wantSum string) error {
	in, err := os.Open(src) //nolint:gosec // the stored copy of a mod file
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".patchwire-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	h := sha256.New()
	_, cerr := io.Copy(io.MultiWriter(tmp, h), in)
	if err := tmp.Close(); cerr == nil {
		cerr = err
	}
	if cerr == nil && hex.EncodeToString(h.Sum(nil)) != wantSum {
		cerr = errors.New("the stored file does not match its recorded hash")
	}
	if cerr == nil {
		cerr = os.Chmod(name, 0o644)
	}
	if cerr == nil {
		cerr = os.Rename(name, dest)
	}
	if cerr != nil {
		_ = os.Remove(name)
	}
	return cerr
}

// RemoveOwned deletes the ledger files and clears the ledger. A file changed by
// hand is kept. The archive folder goes too when PatchWire created it and it is
// now empty. It returns the paths deleted.
func RemoveOwned(p config.Paths, notify func(string)) ([]string, error) {
	l, err := Load(p)
	if err != nil {
		return nil, err
	}
	var gone []string
	for _, e := range l.Files {
		path := filepath.Join(p.ArchiveDir, e.Name)
		if !fileExists(path) {
			continue
		}
		sum, err := Sha256File(path)
		if err != nil {
			return gone, err
		}
		if sum != e.SHA256 {
			notify(fmt.Sprintf("Kept archive %s: it was changed after PatchWire placed it.", e.Name))
			continue
		}
		if err := os.Remove(path); err != nil {
			return gone, err
		}
		notify("Deleted " + path + ".")
		gone = append(gone, path)
	}
	if l.CreatedDir {
		if entries, err := os.ReadDir(p.ArchiveDir); err == nil && len(entries) == 0 {
			if err := os.Remove(p.ArchiveDir); err != nil {
				return gone, err
			}
			notify("Deleted " + p.ArchiveDir + ".")
			gone = append(gone, p.ArchiveDir)
		}
	}
	return gone, save(p, Ledger{Schema: Schema})
}

// Owned lists the paths RemoveOwned would delete, for the uninstall preview.
func Owned(p config.Paths) []string {
	l, err := Load(p)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range l.Files {
		if path := filepath.Join(p.ArchiveDir, e.Name); fileExists(path) {
			out = append(out, path)
		}
	}
	return out
}
