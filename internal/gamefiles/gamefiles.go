// Package gamefiles places the files of framework mods in the game folder on
// Linux: Cyber Engine Tweaks mods, RED4ext plugins, TweakXL tweaks and
// ArchiveXL .xl files. Each file keeps its game-relative path, which must sit
// under one of the allowed folders (Allowed). A ledger, state/gamefiles.json,
// records every file placed. Only ledger files are ever removed, a ledger file
// changed after it was placed (a CET mod's own settings, say) is kept, and a
// file PatchWire did not place is never touched.
package gamefiles

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// Schema is the gamefiles.json schema this code reads and writes.
const Schema = 1

// The folders a framework mod may place files in, game-relative and
// lower-cased. Every root but the archive one needs a mod folder under it
// (cyber_engine_tweaks/mods/<mod>/..., red4ext/plugins/<mod>/...); TweakXL
// tweaks may sit anywhere under r6/tweaks; .xl files sit flat in archive/pc/mod.
const (
	CETRoot     = "bin/x64/plugins/cyber_engine_tweaks/mods/"
	RED4extRoot = "red4ext/plugins/"
	TweaksRoot  = "r6/tweaks/"
	XLRoot      = "archive/pc/mod/"
)

// Allowed reports whether rel, a slash-separated game-relative path, is a place
// a framework mod may put a file.
func Allowed(rel string) bool {
	if rel == "" || strings.Contains(rel, `\`) || path.IsAbs(rel) || path.Clean(rel) != rel {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." || part == "." || part == "" {
			return false
		}
	}
	lr := strings.ToLower(rel)
	switch {
	case strings.HasPrefix(lr, CETRoot), strings.HasPrefix(lr, RED4extRoot):
		root := CETRoot
		if strings.HasPrefix(lr, RED4extRoot) {
			root = RED4extRoot
		}
		return strings.Contains(lr[len(root):], "/") // a mod folder, then the file
	case strings.HasPrefix(lr, TweaksRoot):
		return len(lr) > len(TweaksRoot)
	case strings.HasPrefix(lr, XLRoot):
		rest := lr[len(XLRoot):]
		return !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".xl")
	}
	return false
}

// Entry is one file PatchWire placed.
type Entry struct {
	Rel    string `json:"rel"`    // game-relative, slash-separated
	SHA256 string `json:"sha256"` // of the file as placed
	Mod    string `json:"mod"`    // slug of the mod it came from
}

// Ledger is state/gamefiles.json.
type Ledger struct {
	Schema int     `json:"schema"`
	Files  []Entry `json:"files"`
}

func ledgerPath(p config.Paths) string { return filepath.Join(p.StateDir, "gamefiles.json") }

// Load reads the ledger. A missing file is an empty ledger.
func Load(p config.Paths) (Ledger, error) {
	data, err := os.ReadFile(ledgerPath(p))
	if errors.Is(err, fs.ErrNotExist) {
		return Ledger{Schema: Schema}, nil
	}
	if err != nil {
		return Ledger{}, err
	}
	var l Ledger
	if err := json.Unmarshal(data, &l); err != nil {
		return Ledger{}, fmt.Errorf("%s is not valid JSON", ledgerPath(p))
	}
	if l.Schema != Schema {
		return Ledger{}, fmt.Errorf("%s has schema %d, expected %d", ledgerPath(p), l.Schema, Schema)
	}
	for _, e := range l.Files {
		if !Allowed(e.Rel) {
			return Ledger{}, fmt.Errorf("%s lists a path outside the mod folders: %q", ledgerPath(p), e.Rel)
		}
	}
	return l, nil
}

func save(p config.Paths, l Ledger) error {
	lp := ledgerPath(p)
	if len(l.Files) == 0 {
		if err := os.Remove(lp); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	sort.Slice(l.Files, func(i, j int) bool { return strings.ToLower(l.Files[i].Rel) < strings.ToLower(l.Files[j].Rel) })
	l.Schema = Schema
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(lp), 0o755); err != nil {
		return err
	}
	tmp := lp + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, lp)
}

func (l Ledger) find(rel string) int {
	for i, e := range l.Files {
		if strings.EqualFold(e.Rel, rel) {
			return i
		}
	}
	return -1
}

// Sha256File is the hex sha256 of the file at path.
func Sha256File(p string) (string, error) {
	f, err := os.Open(p) //nolint:gosec // a path the tool built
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

func fileExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// abs is the file's place in the game folder.
func abs(p config.Paths, rel string) string {
	return filepath.Join(p.GameDir, filepath.FromSlash(rel))
}

// Deploy makes the game folder match the framework files of the enabled mods.
// It places files that are missing or out of date, and removes ledger files
// whose mod is gone or disabled, along with mod folders that are left empty.
// notify gets one line per file placed or removed and per warning. It returns
// whether anything changed.
func Deploy(p config.Paths, enabled []mods.Mod, notify func(string)) (bool, error) {
	l, err := Load(p)
	if err != nil {
		return false, err
	}
	type want struct {
		mod string
		mods.GameFile
	}
	wanted := map[string]want{}
	var order []string
	for _, m := range enabled {
		for _, f := range m.GameFiles {
			key := strings.ToLower(f.Rel)
			if !Allowed(f.Rel) {
				notify(fmt.Sprintf("Skipped %s from '%s': not in a folder framework mods may use.", f.Rel, m.Name))
				continue
			}
			if prev, dup := wanted[key]; dup {
				notify(fmt.Sprintf("Skipped %s from '%s': '%s' already provides that file.", f.Rel, m.Name, prev.mod))
				continue
			}
			wanted[key] = want{m.Name, f}
			order = append(order, key)
		}
	}
	sort.Strings(order)

	changed := false
	var kept []Entry
	for _, e := range l.Files {
		if _, ok := wanted[strings.ToLower(e.Rel)]; ok {
			kept = append(kept, e)
			continue
		}
		gone, err := removeIfUnchanged(p, e, notify)
		if err != nil {
			// The ledger is left as it was: a file already removed shows up
			// as missing next time and is dropped then.
			return changed, err
		}
		if !gone && fileExists(abs(p, e.Rel)) {
			kept = append(kept, e)
			continue
		}
		changed = true
	}
	l.Files = kept

	for _, key := range order {
		w := wanted[key]
		dest := abs(p, w.Rel)
		idx := l.find(w.Rel)
		if fileExists(dest) {
			sum, err := Sha256File(dest)
			if err != nil {
				_ = save(p, l)
				return changed, err
			}
			switch {
			case idx < 0 && sum == w.SHA256:
				continue // the same file is already there; it stays whoever's it was
			case idx < 0:
				notify(fmt.Sprintf("Skipped %s from '%s': a file is already there and PatchWire didn't place it.", w.Rel, w.mod))
				continue
			case sum == w.SHA256:
				l.Files[idx].SHA256, l.Files[idx].Mod = sum, w.mod
				continue
			case sum != l.Files[idx].SHA256:
				notify(fmt.Sprintf("Kept %s: it was changed after PatchWire placed it, so PatchWire won't overwrite it.", w.Rel))
				continue
			}
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			_ = save(p, l)
			return changed, err
		}
		if err := place(w.Path, dest, w.SHA256); err != nil {
			_ = save(p, l)
			return changed, fmt.Errorf("place %s: %w", w.Rel, err)
		}
		entry := Entry{Rel: w.Rel, SHA256: w.SHA256, Mod: w.mod}
		if idx >= 0 {
			l.Files[idx] = entry
		} else {
			l.Files = append(l.Files, entry)
		}
		notify(fmt.Sprintf("Placed %s (%s).", w.Rel, w.mod))
		changed = true
	}
	return changed, save(p, l)
}

// removeIfUnchanged deletes the ledger file when it still has the hash it was
// placed with, then removes the mod folders it leaves empty. A changed file is
// kept with a warning. It reports whether the file was deleted.
func removeIfUnchanged(p config.Paths, e Entry, notify func(string)) (bool, error) {
	dest := abs(p, e.Rel)
	if !fileExists(dest) {
		return false, nil
	}
	sum, err := Sha256File(dest)
	if err != nil {
		return false, err
	}
	if sum != e.SHA256 {
		notify(fmt.Sprintf("Kept %s: it was changed after PatchWire placed it, so PatchWire won't delete it.", e.Rel))
		return false, nil
	}
	if err := os.Remove(dest); err != nil {
		return false, err
	}
	notify(fmt.Sprintf("Removed %s (%s).", e.Rel, e.Mod))
	pruneEmpty(p, e.Rel)
	return true, nil
}

// pruneEmpty removes the empty folders above rel, up to but not including the
// framework root it sits under.
func pruneEmpty(p config.Paths, rel string) {
	lr := strings.ToLower(rel)
	stop := 0
	for _, root := range []string{CETRoot, RED4extRoot, TweaksRoot, XLRoot} {
		if strings.HasPrefix(lr, root) {
			stop = strings.Count(root, "/")
		}
	}
	dir := path.Dir(rel)
	for strings.Count(dir, "/")+1 > stop && dir != "." {
		if err := os.Remove(abs(p, dir)); err != nil {
			return // not empty, or already gone
		}
		dir = path.Dir(dir)
	}
}

// place copies src to dest through a hidden temporary file, checking that the
// bytes copied have the recorded hash.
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

// RemoveOwned deletes the ledger files that are unchanged and clears the
// ledger. It returns the paths deleted.
func RemoveOwned(p config.Paths, notify func(string)) ([]string, error) {
	l, err := Load(p)
	if err != nil {
		return nil, err
	}
	var gone []string
	for _, e := range l.Files {
		ok, err := removeIfUnchanged(p, e, notify)
		if err != nil {
			return gone, err
		}
		if ok {
			gone = append(gone, abs(p, e.Rel))
		}
	}
	return gone, save(p, Ledger{Schema: Schema})
}

// Owned lists the placed files that still exist, for the uninstall preview.
func Owned(p config.Paths) []string {
	l, err := Load(p)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range l.Files {
		if f := abs(p, e.Rel); fileExists(f) {
			out = append(out, f)
		}
	}
	return out
}
