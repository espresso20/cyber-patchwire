package gamefiles

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

func TestAllowed(t *testing.T) {
	ok := []string{
		"bin/x64/plugins/cyber_engine_tweaks/mods/Foo/init.lua",
		"bin/x64/plugins/cyber_engine_tweaks/mods/Foo/data/x.json",
		"red4ext/plugins/Bar/Bar.dll",
		"r6/tweaks/thing.yaml",
		"r6/tweaks/sub/thing.yaml",
		"archive/pc/mod/thing.archive.xl",
	}
	bad := []string{
		"", "/abs/x", "bin/x64/plugins/cyber_engine_tweaks/mods/init.lua", "red4ext/plugins/Bar.dll",
		"red4ext/RED4ext.dll", "bin/x64/version.dll", "archive/pc/mod/sub/x.xl", "archive/pc/mod/x.archive",
		"r6/tweaks/../scripts/x.reds", `red4ext\plugins\x\y.dll`, "r6/tweaks/",
	}
	for _, r := range ok {
		if !Allowed(r) {
			t.Errorf("refused %q", r)
		}
	}
	for _, r := range bad {
		if Allowed(r) {
			t.Errorf("allowed %q", r)
		}
	}
}

func stored(t *testing.T, dir, name, body string) mods.GameFile {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(body))
	return mods.GameFile{Path: p, SHA256: hex.EncodeToString(sum[:])}
}

func TestDeployPlacesKeepsAndRemoves(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	p := config.BuildFor(config.Linux, filepath.Join(root, "repo"), game, "", "", "")
	store := filepath.Join(root, "store")

	lua := stored(t, store, "a/init.lua", "print(1)")
	lua.Rel = "bin/x64/plugins/cyber_engine_tweaks/mods/Foo/init.lua"
	cfg := stored(t, store, "a/config.json", "{}")
	cfg.Rel = "bin/x64/plugins/cyber_engine_tweaks/mods/Foo/config.json"
	dll := stored(t, store, "b/Bar.dll", "MZ")
	dll.Rel = "red4ext/plugins/Bar/Bar.dll"

	// A file PatchWire did not place sits where Bar.dll would go.
	theirs := filepath.Join(game, "red4ext", "plugins", "Bar", "Bar.dll")
	_ = os.MkdirAll(filepath.Dir(theirs), 0o755)
	_ = os.WriteFile(theirs, []byte("theirs"), 0o644)

	var lines []string
	note := func(s string) { lines = append(lines, s) }
	a := mods.Mod{Name: "foo", GameFiles: []mods.GameFile{lua, cfg}}
	b := mods.Mod{Name: "bar", GameFiles: []mods.GameFile{dll}}
	changed, err := Deploy(p, []mods.Mod{a, b}, note)
	if err != nil || !changed {
		t.Fatalf("deploy: %v %v", changed, err)
	}
	if got, _ := os.ReadFile(theirs); string(got) != "theirs" {
		t.Fatal("a file PatchWire did not place was overwritten")
	}
	if !strings.Contains(strings.Join(lines, "\n"), "PatchWire didn't place it") {
		t.Fatalf("no skip warning: %q", lines)
	}
	if n := len(Owned(p)); n != 2 {
		t.Fatalf("owned = %d", n)
	}

	// The mod writes its own config at runtime; disabling it keeps that file.
	cfgPath := filepath.Join(game, filepath.FromSlash(cfg.Rel))
	_ = os.WriteFile(cfgPath, []byte(`{"changed":true}`), 0o644)
	if _, err := Deploy(p, nil, note); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(game, filepath.FromSlash(lua.Rel))); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("init.lua survived disabling the mod")
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatal("the changed config.json was deleted")
	}

	// Removing everything: the changed file stays, the ledger is cleared.
	if _, err := RemoveOwned(p, note); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatal("RemoveOwned deleted a changed file")
	}
	if n := len(Owned(p)); n != 0 {
		t.Fatalf("owned after RemoveOwned = %d", n)
	}
}

func TestEmptyModFolderIsPruned(t *testing.T) {
	root := t.TempDir()
	game := filepath.Join(root, "game")
	p := config.BuildFor(config.Linux, filepath.Join(root, "repo"), game, "", "", "")
	f := stored(t, filepath.Join(root, "store"), "x.lua", "x")
	f.Rel = "bin/x64/plugins/cyber_engine_tweaks/mods/Foo/sub/x.lua"
	if _, err := Deploy(p, []mods.Mod{{Name: "foo", GameFiles: []mods.GameFile{f}}}, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if _, err := Deploy(p, nil, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(game, "bin/x64/plugins/cyber_engine_tweaks/mods/Foo")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the empty mod folder is still there")
	}
	if _, err := os.Stat(filepath.Join(game, "bin/x64/plugins/cyber_engine_tweaks/mods")); err != nil {
		t.Fatal("the CET mods folder itself was removed")
	}
}
