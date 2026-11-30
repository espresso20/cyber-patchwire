package build

import (
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

func TestSearchingForBrokenModReadsTheState(t *testing.T) {
	dir := t.TempDir()
	p := config.Paths{StateFile: dir + "/state.json"}
	if searchingForBrokenMod(p) {
		t.Fatal("no state file, no search")
	}
	st := state.Empty()
	st.Data["bisect"] = map[string]any{"original": []string{"a", "b"}}
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	if !searchingForBrokenMod(p) {
		t.Fatal("a session is a search")
	}
	st.Data["bisect"] = nil
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	if searchingForBrokenMod(p) {
		t.Fatal("a cleared session is not a search")
	}
}
