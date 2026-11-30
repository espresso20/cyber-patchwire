package profiles

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

const payoutsJSON = `{
  "description": "Doubles money",
  "title": "Gig payouts",
  "enabled": true,
  "settings": {
    "multiplier": {"type": "float", "default": 2.0, "min": 1.0, "max": 10.0, "step": 0.25, "label": "Money multiplier", "help": "x"},
    "tier": {"type": "int", "default": 3, "min": 1, "max": 5, "label": "Tier", "help": "x"},
    "loud": {"type": "bool", "default": false, "label": "Loud", "help": "x"}
  }
}`

const plainJSON = `{"description": "Plain mod", "title": "Plain", "enabled": true}`

// fixture is a throwaway repo with two bundled mods, and a Target that goes
// through the same mods and importer code the Mods screen uses.
type fixture struct {
	t *testing.T
	p config.Paths
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	p := config.Build(filepath.Join(root, "repo"), filepath.Join(root, "game"), "", filepath.Join(root, "ud"), filepath.Join(root, "crash"))
	f := &fixture{t: t, p: p}
	f.write(filepath.Join(p.ModsDir, "payouts", "mod.json"), payoutsJSON)
	f.write(filepath.Join(p.ModsDir, "payouts", "main.reds"), "public class Payouts {}\n")
	f.write(filepath.Join(p.ModsDir, "plain", "mod.json"), plainJSON)
	f.write(filepath.Join(p.ModsDir, "plain", "main.reds"), "public class Plain {}\n")
	return f
}

func (f *fixture) write(path, body string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// download installs a downloaded mod called "Pretty Mod" (Nexus id 31).
func (f *fixture) download() {
	f.t.Helper()
	zp := filepath.Join(f.t.TempDir(), "Pretty Mod-31-1-0-1700000000.zip")
	out, err := os.Create(zp)
	if err != nil {
		f.t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	w, _ := zw.Create("Pretty/r6/scripts/Pretty/p.reds")
	_, _ = w.Write([]byte("public class Pretty {}\n"))
	_ = zw.Close()
	_ = out.Close()
	if _, err := importer.New(f.p).Install(zp); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) Catalog() (mods.Catalog, error) { return importer.Discover(f.p) }

func (f *fixture) SetEnabled(name string, on bool) error {
	if im := importer.New(f.p); im.Has(name) {
		return im.SetEnabled(name, on)
	}
	_, err := mods.SetEnabled(f.p.ModsDir, name, on)
	return err
}

func (f *fixture) SetSetting(mod, key string, v mods.Value) error {
	return mods.SetValue(f.p.SettingsFile, mod, key, v)
}

func (f *fixture) ResetSetting(mod, key string) error {
	return mods.ResetValue(f.p.SettingsFile, mod, key)
}

func (f *fixture) mgr() *Manager { return &Manager{P: f.p, T: f} }

func (f *fixture) mod(id string) mods.Mod {
	f.t.Helper()
	cat, err := f.Catalog()
	if err != nil {
		f.t.Fatal(err)
	}
	for _, m := range cat.Mods {
		if m.Name == id {
			return m
		}
	}
	f.t.Fatalf("no mod %s", id)
	return mods.Mod{}
}

func contains(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func (f *fixture) removeDownload(slug string) error { return importer.New(f.p).Remove(slug) }
