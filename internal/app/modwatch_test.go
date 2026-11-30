package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

func TestListModsMarksEditedPlayerMod(t *testing.T) {
	a, r, _ := newApp(t)
	cat, err := importer.Discover(r.p)
	if err != nil {
		t.Fatal(err)
	}
	st := state.Empty()
	for _, m := range cat.Mods {
		if m.PlayerMade() {
			st.SetPlayerHashes(map[string]string{m.Name: m.SHA256})
		}
	}
	if err := st.Save(r.p.StateFile); err != nil {
		t.Fatal(err)
	}
	list, err := a.ListMods()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.Changed || m.PlayerMade != (m.ID == "plain") {
			t.Fatalf("before an edit: %s changed %v player_made %v", m.ID, m.Changed, m.PlayerMade)
		}
	}

	if err := os.WriteFile(filepath.Join(r.p.ModsDir, "plain", "plain.reds"), []byte("// edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	list, _ = a.ListMods()
	for _, m := range list {
		if m.Changed != (m.ID == "plain") {
			t.Fatalf("after an edit: %s changed %v", m.ID, m.Changed)
		}
	}
	status, err := a.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.ModsChanged != 1 {
		t.Fatalf("strip count = %d, want 1", status.ModsChanged)
	}
}
