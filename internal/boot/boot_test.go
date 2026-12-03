package boot

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

func noEnv(string) (string, bool) { return "", false }

// installedPaths starts in installed mode on a temp HOME with no repo anywhere.
func installedPaths(t *testing.T) (config.Paths, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	exe := filepath.Join(home, "Applications", "PatchWire.app", "Contents", "MacOS", "PatchWire")
	p, err := Paths(noEnv, exe, home)
	if err != nil {
		t.Fatal(err)
	}
	return p, home
}

func TestInstalledModeListsAllBundledMods(t *testing.T) {
	p, home := installedPaths(t)
	if p.Mode != config.Installed {
		t.Fatalf("mode = %v", p.Mode)
	}
	want := filepath.Join(home, "Library", "Application Support", "PatchWire")
	if p.Repo != want {
		t.Fatalf("data root = %q, want %q", p.Repo, want)
	}
	cat, err := mods.Discover(p.ModsDir, p.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	repoMods, err := os.ReadDir(filepath.Join("..", "..", "mods"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range repoMods {
		if e.IsDir() {
			n++
		}
	}
	if n != 22 || len(cat.Mods) != n || len(cat.Invalid) != 0 {
		t.Errorf("repo has %d mod folders, installed mode lists %d (invalid %v); want 22", n, len(cat.Mods), cat.Invalid)
	}
}

func TestInstalledModeSetAndResetLandUnderTheDataRoot(t *testing.T) {
	p, _ := installedPaths(t)
	cat, err := mods.Discover(p.ModsDir, p.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	var m mods.Mod
	for _, c := range cat.Mods {
		if len(c.Settings) > 0 && c.Settings[0].Max != nil {
			m = c
			break
		}
	}
	if m.Name == "" {
		t.Fatal("no bundled mod has settings")
	}
	s := m.Settings[0]
	v, err := s.Parse(otherText(s))
	if err != nil {
		t.Fatal(err)
	}
	if err := mods.SetValue(p.SettingsFile, m.Name, s.Key, v); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(p.Repo, "settings.json"); p.SettingsFile != want {
		t.Fatalf("settings file = %q, want %q", p.SettingsFile, want)
	}
	if _, err := os.Stat(p.SettingsFile); err != nil {
		t.Fatalf("settings.json not written: %v", err)
	}
	if err := mods.ResetValue(p.SettingsFile, m.Name, s.Key); err != nil {
		t.Fatal(err)
	}
	vals, err := mods.LoadValues(p.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := vals[m.Name][s.Key]; kept {
		t.Errorf("reset left %s.%s in settings.json", m.Name, s.Key)
	}
}

// otherText is text for a value that is not the default: the setting's
// maximum, or its minimum when the default already is the maximum.
func otherText(s mods.Setting) string {
	v := *s.Max
	if d, ok := s.Default.(float64); ok && d == v {
		v = *s.Min
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func TestInstalledModeStatusWithNoPriorState(t *testing.T) {
	p, home := installedPaths(t)
	snap, err := game.Status(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Fields) == 0 {
		t.Errorf("status has no fields: %+v", snap)
	}
	// Reading status wrote nothing outside the data root.
	err = filepath.WalkDir(home, func(path string, _ os.DirEntry, err error) error {
		if err == nil && !strings.HasPrefix(path, p.Repo) && path != home &&
			!strings.HasPrefix(p.Repo, path) && !strings.HasPrefix(path, filepath.Join(home, "Applications")) {
			t.Errorf("wrote outside the data root: %s", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
