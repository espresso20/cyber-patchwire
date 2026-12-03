package mods_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	bundled "github.com/espresso20/cyber-patchwire/mods"
)

// diskFiles lists every file under the mod folders in dir (slash paths).
func diskFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if !strings.Contains(rel, "/") { // embed.go and other loose files
			return nil
		}
		data, err := os.ReadFile(p)
		out[rel] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The embedded mods and mods/ on disk must be the same files with the same
// bytes, so the binary cannot ship a stale copy.
func TestBundledMatchesDisk(t *testing.T) {
	disk := diskFiles(t, filepath.Join("..", "..", "mods"))
	embedded := map[string][]byte{}
	err := fs.WalkDir(bundled.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(p, "/") {
			return err
		}
		data, err := fs.ReadFile(bundled.FS, p)
		embedded[p] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for n := range disk {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("no mod files on disk")
	}
	for _, n := range names {
		got, ok := embedded[n]
		if !ok {
			t.Errorf("%s is on disk but not embedded", n)
		} else if !bytes.Equal(got, disk[n]) {
			t.Errorf("%s differs between disk and the embedded copy", n)
		}
	}
	for n := range embedded {
		if _, ok := disk[n]; !ok {
			t.Errorf("%s is embedded but not on disk", n)
		}
	}
}

func TestSyncBundledKeepsEnabledAndRemovesStale(t *testing.T) {
	dir := t.TempDir()
	if err := mods.SyncBundled(bundled.FS, dir); err != nil {
		t.Fatal(err)
	}
	cat, err := mods.Discover(dir, filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Mods) != 19 || len(cat.Invalid) != 0 {
		t.Fatalf("mods = %d, invalid = %v", len(cat.Mods), cat.Invalid)
	}
	var flip mods.Mod
	for _, m := range cat.Mods {
		if m.Name == "hello" {
			flip = m
		}
	}
	// The player turns a mod the other way and leaves a stale file and a
	// mod of their own behind. An update keeps the first, drops the second.
	if _, err := mods.SetEnabled(dir, "hello", !flip.Enabled); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "hello", "old.reds")
	own := filepath.Join(dir, "mine", "mine.reds")
	for _, p := range []string{stale, own} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("//"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := mods.SyncBundled(bundled.FS, dir); err != nil {
		t.Fatal(err)
	}
	cat, _ = mods.Discover(dir, filepath.Join(dir, "settings.json"))
	for _, m := range cat.Mods {
		if m.Name == "hello" && m.Enabled == flip.Enabled {
			t.Errorf("enabled switch was reset by the sync")
		}
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale file survived: %v", err)
	}
	if _, err := os.Stat(own); err != nil {
		t.Errorf("player's own mod was touched: %v", err)
	}
}
