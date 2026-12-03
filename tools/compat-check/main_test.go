package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRepositoryList is the check make check runs: the list in the repository
// must pass the same rules a reviewer applies.
func TestRepositoryList(t *testing.T) {
	// note: an empty list is valid; entries arrive through reviewed reports.
	if _, err := check(filepath.Join("..", "..", "compat", "mods.json")); err != nil {
		t.Fatal(err)
	}
}

func TestCheckRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"extra":  `{"schema":1,"updated":"2026-11-29","mods":[],"surprise":1}`,
		"status": `{"schema":1,"updated":"2026-11-29","mods":[{"nexus_id":1,"name":"A","status":"great","game_version":"2.5.0","tested":"2026-11-29"}]}`,
		"json":   `{"schema":`,
	} {
		path := filepath.Join(dir, name+".json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := check(path); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := check(filepath.Join(dir, "missing.json")); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Errorf("missing file: %v", err)
	}
}
