package doctor

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/state"
)

func TestCheckFailsOnAGameUpdate(t *testing.T) {
	g := newTestGame(t)
	_, _, runner, _ := g.env()
	st := state.Empty()
	st.SetStock("abc", "2.5.0")
	if err := st.Save(g.p.StateFile); err != nil {
		t.Fatal(err)
	}
	userdata := filepath.Join(g.root, "userdata")

	checks, _, err := CheckReport(g.p, runner, userdata)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := findCheck(checks, "game version"); c.Status != "PASS" {
		t.Fatalf("same version: %+v", c)
	}

	g.setVersion("2.5.1")
	checks, code, _ := CheckReport(g.p, runner, userdata)
	c, ok := findCheck(checks, "game version")
	if !ok || c.Status != "FAIL" || !strings.Contains(c.Detail, "Cyberpunk updated to 2.5.1 (was 2.5.0)") {
		t.Fatalf("after the update: %+v", c)
	}
	if code == 0 {
		t.Error("the report exit code stayed 0")
	}
}
