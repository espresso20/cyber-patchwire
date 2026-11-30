package cli

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/state"
)

func updateGame(t *testing.T, h *harness, version string) {
	t.Helper()
	write(t, h.p.InfoPlist, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>`+version+`</string></dict></plist>
`)
}

func TestBuildIsRefusedAfterAGameUpdateAndStatusSaysSo(t *testing.T) {
	h := newHarness(t, "")
	if code, _, e := h.run("build"); code != 0 {
		t.Fatalf("first build: %d %s", code, e)
	}
	updateGame(t, h, "2.5.1")
	code, _, errOut := h.run("build")
	if code != 1 || !strings.Contains(errOut, "Cyberpunk updated to 2.5.1 (was 2.5.0). Open Setup to update PatchWire for it.") ||
		!strings.Contains(errOut, "patchwire setup game-update") {
		t.Fatalf("build: exit %d, stderr %q", code, errOut)
	}
	code, out, _ := h.run("launch")
	if code != 1 || len(h.opener.urls) != 0 {
		t.Fatalf("launch: exit %d, opened %v, out %q", code, h.opener.urls, out)
	}
	_, out, _ = h.run("status")
	if !strings.Contains(out, "Game update") || !strings.Contains(out, "Cyberpunk updated to 2.5.1 (was 2.5.0)") {
		t.Fatalf("status: %s", out)
	}
}

func TestSetupGameUpdateWalksTheSteps(t *testing.T) {
	h := newHarness(t, "y\ny\n")
	h.app.Latest = func() (string, error) { return "", errors.New("offline") }
	if code, _, e := h.run("build"); code != 0 {
		t.Fatalf("first build: %d %s", code, e)
	}
	updateGame(t, h, "2.5.1")
	write(t, h.p.ScriptCache, "new stock scripts")

	code, out, errOut := h.run("setup", "game-update")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	for _, want := range []string{"Cyberpunk updated to 2.5.1 (was 2.5.0)", "1. Check redscript", "2. Refresh the stock backup", "3. Rebuild", "old backup is kept as final.redscripts.stock.2.5.0"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	st, err := state.Load(h.p.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	if st.GameUpdate() != nil || st.StockGameVersion() != "2.5.1" {
		t.Fatalf("state: %+v %q", st.GameUpdate(), st.StockGameVersion())
	}
	if got, _ := os.ReadFile(h.p.StockBackup); string(got) != "new stock scripts" {
		t.Fatalf("stock = %q", got)
	}
	if code, _, e := h.run("build"); code != 0 {
		t.Fatalf("build after: %d %s", code, e)
	}
}

func TestSetupGameUpdateDeclinedChangesNothing(t *testing.T) {
	h := newHarness(t, "n\n")
	h.app.Latest = func() (string, error) { return "", errors.New("offline") }
	h.run("build")
	updateGame(t, h, "2.5.1")
	stockBefore, _ := os.ReadFile(h.p.StockBackup)
	code, out, _ := h.run("setup", "game-update")
	if code != 0 || !strings.Contains(out, "Builds stay paused.") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got, _ := os.ReadFile(h.p.StockBackup); string(got) != string(stockBefore) {
		t.Fatal("the stock backup changed")
	}
	if code, _, _ := h.run("build"); code != 1 {
		t.Fatalf("the build ran: exit %d", code)
	}
}

func TestSetupGameUpdateWithNoUpdate(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("setup", "game-update")
	if code != 0 || !strings.Contains(out, "Nothing to do.") {
		t.Fatalf("exit %d: %s", code, out)
	}
}
