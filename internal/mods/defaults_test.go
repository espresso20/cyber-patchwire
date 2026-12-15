package mods

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The player decides what goes into the game: every bundled mod ships off.
func TestBundledModsShipOff(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "mods", "*", "mod.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no bundled mods found: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var meta struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.Unmarshal(data, &meta); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if meta.Enabled != nil && *meta.Enabled {
			t.Errorf("%s ships enabled", f)
		}
	}
}
