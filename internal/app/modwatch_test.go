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

func TestNewPlayerModsShowNewAndCountOnlyWhenEnabled(t *testing.T) {
	a, _, _ := newApp(t)
	// The fixture's plain mod is player-made and disabled, and no build has
	// recorded it yet.
	newFlag := func() bool {
		t.Helper()
		list, err := a.ListMods()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range list {
			if m.ID == "plain" {
				return m.New
			}
		}
		t.Fatal("plain is not listed")
		return false
	}
	modsChanged := func() int {
		t.Helper()
		st, err := a.Status()
		if err != nil {
			t.Fatal(err)
		}
		return st.ModsChanged
	}
	if !newFlag() || modsChanged() != 0 {
		t.Fatalf("disabled new mod: new %v, strip count %d", newFlag(), modsChanged())
	}
	if err := a.SetEnabled("plain", true); err != nil {
		t.Fatal(err)
	}
	if !newFlag() || modsChanged() != 1 {
		t.Fatalf("enabled new mod: new %v, strip count %d", newFlag(), modsChanged())
	}
}
