package build

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPluginScriptDirsListsOnlyPluginsWithScripts(t *testing.T) {
	game := t.TempDir()
	if got := PluginScriptDirs(game); got != nil {
		t.Fatalf("no red4ext folder: %v", got)
	}
	for rel, body := range map[string]string{
		"red4ext/plugins/Codeware/Scripts/Codeware.reds": "module Codeware",
		"red4ext/plugins/Codeware/Codeware.dll":          "MZ",
		"red4ext/plugins/TweakXL/TweakXL.dll":            "MZ",
		"red4ext/plugins/mod_settings/module.reds":       "module ModSettings",
	} {
		f := filepath.Join(game, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		filepath.Join(game, "red4ext", "plugins", "Codeware"),
		filepath.Join(game, "red4ext", "plugins", "mod_settings"),
	}
	if got := PluginScriptDirs(game); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
