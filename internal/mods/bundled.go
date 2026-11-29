package mods

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// SyncBundled makes modsDir hold the mods in src, a tree with one folder per
// mod id (the embedded mods/ folder). It is for installed mode, where the
// binary carries the mods and the rest of the tool reads them from disk.
//
// A file is written only when its bytes differ. The player's own enabled
// switch survives an update: when mod.json already exists, its "enabled" value
// is kept. Files in a bundled mod's folder that src no longer has are removed,
// so a renamed .reds file cannot compile twice. Folders that are not in src,
// such as a mod the player made with mods new, are left alone.
func SyncBundled(src fs.FS, modsDir string) error {
	entries, err := fs.ReadDir(src, ".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if err := syncOne(src, modsDir, e.Name()); err != nil {
			return fmt.Errorf("copy bundled mod %s: %w", e.Name(), err)
		}
	}
	return nil
}

func syncOne(src fs.FS, modsDir, name string) error {
	dst := filepath.Join(modsDir, name)
	// The enabled switch is read before mod.json is overwritten.
	keep, hadEnabled := false, false
	if old, err := ReadModJSON(dst); err == nil && old.has("enabled") {
		keep, hadEnabled = old.Enabled(), true
	}
	want := map[string]bool{}
	var wroteModJSON bool
	err := fs.WalkDir(src, name, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, name+"/")
		if d.IsDir() {
			if p == name {
				return os.MkdirAll(dst, 0o755)
			}
			return os.MkdirAll(filepath.Join(dst, filepath.FromSlash(rel)), 0o755)
		}
		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		want[filepath.ToSlash(rel)] = true
		if rel == "mod.json" {
			wroteModJSON = true
		}
		if cur, err := os.ReadFile(target); err == nil && bytes.Equal(cur, data) {
			return nil
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return err
	}
	if err := removeStale(dst, want); err != nil {
		return err
	}
	if wroteModJSON && hadEnabled {
		if cur, err := ReadModJSON(dst); err == nil && cur.Enabled() != keep {
			if _, err := SetEnabled(modsDir, name, keep); err != nil {
				return err
			}
		}
	}
	return nil
}

// removeStale deletes the files under dir that are not in want (slash paths).
func removeStale(dir string, want map[string]bool) error {
	var stale []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if !want[path.Clean(filepath.ToSlash(rel))] {
			stale = append(stale, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(stale)
	for _, p := range stale {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}
