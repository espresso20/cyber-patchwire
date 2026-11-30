package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogsListsSourcesAndEmptyStates(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("logs")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"activity  ", "builds  ", "redscript  ", "crashes  ",
		"No game log folder yet.", "This folder does not exist yet.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}
	code, out, _ = h.run("logs", "builds")
	if code != 0 || !strings.Contains(out, "No build logs yet") && !strings.Contains(out, "This folder does not exist yet.") {
		t.Fatalf("empty builds: %d %q", code, out)
	}
}

func TestLogsPrintsNewestTailAndHonoursFlags(t *testing.T) {
	h := newHarness(t, "")
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "[INFO - x] line %d\n", i)
	}
	write(t, filepath.Join(h.p.LogsDir, "build-20261128-020202.log"), b.String())
	write(t, filepath.Join(h.p.LogsDir, "build-20261127-010101.log"), "older\n")
	write(t, filepath.Join(h.p.GameDir, "r6", "logs", "redscript_rCURRENT.log"), "[WARN - x] watch it\n")

	code, out, _ := h.run("logs", "builds", "--lines", "3")
	if code != 0 || !strings.Contains(out, "build-20261128-020202.log (last 3 of 30 lines; use --lines 0 for all)") ||
		!strings.Contains(out, "line 30") || !strings.Contains(out, "line 28") || strings.Contains(out, "line 27") {
		t.Fatalf("tail: %d %q", code, out)
	}
	_, out, _ = h.run("logs", "builds", "--lines", "0")
	if !strings.Contains(out, "line 1\n") || strings.Contains(out, "use --lines 0") {
		t.Errorf("all: %q", out)
	}
	_, out, _ = h.run("logs", "builds", "--file", "build-20261127-010101.log")
	if !strings.Contains(out, "older") || strings.Contains(out, "line 30") {
		t.Errorf("file: %q", out)
	}
	_, out, _ = h.run("logs", "redscript")
	if !strings.Contains(out, "watch it") {
		t.Errorf("redscript: %q", out)
	}
	code, _, errText := h.run("logs", "builds", "--file", "../secret")
	if code == 0 || !strings.Contains(errText, "not one of PatchWire's logs") {
		t.Errorf("escape: %d %q", code, errText)
	}
	code, _, errText = h.run("logs", "saves")
	if code == 0 || !strings.Contains(errText, "unknown log") {
		t.Errorf("unknown source: %d %q", code, errText)
	}
}

func TestLogsCrashShowsHeaderFacts(t *testing.T) {
	h := newHarness(t, "")
	data, err := os.ReadFile("../doctor/testdata/Cyberpunk2077-sample.ips")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(h.p.CrashReports, "Cyberpunk2077-2026-11-27-010203.ips"), string(data))
	code, out, _ := h.run("logs", "crashes", "--lines", "5")
	if code != 0 || !strings.Contains(out, "App version: 2.5.0") || !strings.Contains(out, "Exception: EXC_BAD_ACCESS (SIGSEGV)") ||
		!strings.Contains(out, "first 5 of") {
		t.Fatalf("%d %q", code, out)
	}
}
