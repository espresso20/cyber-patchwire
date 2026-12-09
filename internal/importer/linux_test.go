package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// onLinux runs the rest of the test as the Linux platform (the package's tests
// default to the Mac layout).
func onLinux(t *testing.T) *env {
	t.Helper()
	old := config.Host
	config.Host = config.Linux
	t.Cleanup(func() { config.Host = old })
	e := newEnv(t)
	root := filepath.Dir(e.p.Repo)
	e.p = config.BuildFor(config.Linux, e.p.Repo, filepath.Join(root, "game"), "", "", "")
	e.im = New(e.p)
	return e
}

func TestLinuxInstallsFrameworkMods(t *testing.T) {
	e := onLinux(t)
	m := install(t, e, "Pack-1-1-0-1700000000.zip", files(
		"Pack/bin/x64/plugins/cyber_engine_tweaks/mods/Pack/init.lua", "print(1)",
		"Pack/red4ext/plugins/Pack/Pack.dll", "MZ",
		"Pack/r6/tweaks/Pack/items.yaml", "a: 1",
		"Pack/archive/pc/mod/Pack.archive", "RDAR",
		"Pack/archive/pc/mod/Pack.archive.xl", "x: 1",
		"Pack/r6/scripts/Pack/main.reds", "module Pack\nimport Codeware.*\npublic func F() -> Void {}\n",
	)...)
	if got := strings.Join(m.Requires, ","); got != "archivexl,cet,codeware,red4ext,tweakxl" {
		t.Fatalf("requires = %s", got)
	}
	dests := map[string]bool{}
	for _, f := range m.Files {
		dests[f.Dest] = true
	}
	for _, want := range []string{
		"bin/x64/plugins/cyber_engine_tweaks/mods/Pack/init.lua",
		"red4ext/plugins/Pack/Pack.dll",
		"r6/tweaks/Pack/items.yaml",
		"archive/pc/mod/Pack.archive",
		"archive/pc/mod/Pack.archive.xl",
	} {
		if !dests[want] {
			t.Errorf("no file goes to %s (have %v)", want, dests)
		}
	}
	cat, err := e.im.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Mods) != 1 || len(cat.Mods[0].GameFiles) != 4 || len(cat.Mods[0].Archives) != 1 {
		t.Fatalf("catalog mod = %+v", cat.Mods)
	}
}

func TestLinuxStillRefusesREDmodAndLooseExecutables(t *testing.T) {
	onLinux(t)
	for name, paths := range map[string][]string{
		"redmod":    {"mods/Thing/info.json", "mods/Thing/archives/a.archive"},
		"asi":       {"bin/x64/plugins/thing.asi"},
		"loose dll": {"bin/x64/version.dll"},
		"cet root":  {"bin/x64/plugins/cyber_engine_tweaks/mods/init.lua"},
	} {
		if v := ClassifyPaths(paths); v.OK {
			t.Errorf("%s: installable", name)
		}
	}
}

func TestLinuxRefusesAFrameworkFileItDidNotPlace(t *testing.T) {
	e := onLinux(t)
	theirs := filepath.Join(e.p.GameDir, "red4ext", "plugins", "Pack", "Pack.dll")
	if err := os.MkdirAll(filepath.Dir(theirs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(theirs, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := mkZip(t, e.dl, "Pack-1-1-0-1700000000.zip", files("red4ext/plugins/Pack/Pack.dll", "MZ")...)
	_, err := e.im.Install(p)
	if err == nil || !strings.Contains(err.Error(), "isn't managed by PatchWire") {
		t.Fatalf("err = %v", err)
	}
}

func TestMacStillRefusesFrameworkMods(t *testing.T) {
	if v := ClassifyPaths([]string{"red4ext/plugins/Pack/Pack.dll"}); v.OK {
		t.Fatal("the Mac game accepted a RED4ext plugin")
	}
}

func TestNewInstallsStartOff(t *testing.T) {
	old := InstallEnabled
	InstallEnabled = false
	t.Cleanup(func() { InstallEnabled = old })
	e := newEnv(t)
	m := install(t, e, "Fresh Mod-77-1-0-1700000000.zip", files("Fresh/r6/scripts/Fresh/f.reds", goodReds)...)
	if m.Enabled {
		t.Fatal("a new install started on")
	}
}
