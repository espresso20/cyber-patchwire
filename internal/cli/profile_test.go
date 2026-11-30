package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/profiles"
)

func TestProfileSaveListShowApply(t *testing.T) {
	h := newHarness(t, "")
	if code, out, _ := h.run("profile", "list"); code != 0 || !strings.Contains(out, "No profiles yet") {
		t.Fatalf("empty list: %d %q", code, out)
	}
	if code, _, e := h.run("profile", "save"); code == 0 || !strings.Contains(e, "no profile is active") {
		t.Fatalf("save with nothing active: %d %q", code, e)
	}
	if code, out, e := h.run("profile", "save", "Vanilla+"); code != 0 || !strings.Contains(out, "Saved the current setup as 'Vanilla+'") {
		t.Fatalf("save: %d %q %q", code, out, e)
	}
	if code, _, e := h.run("profile", "save", ""); code == 0 {
		t.Fatalf("an empty name must be refused: %q", e)
	}
	if code, _, _ := h.run("mods", "enable", "hello"); code != 0 {
		t.Fatal("enable")
	}
	if code, _, _ := h.run("mods", "set", "gig_money", "multiplier", "5"); code != 0 {
		t.Fatal("set")
	}
	_, out, _ := h.run("profile", "list")
	if !strings.Contains(out, "* Vanilla+") || !strings.Contains(out, "(edited)") || !strings.Contains(out, "1 of 2 mods on") {
		t.Fatalf("list: %q", out)
	}
	_, out, _ = h.run("profile", "show", "vanilla+")
	if !strings.Contains(out, "Applying it now: 2 changes. Build to apply.") || !strings.Contains(out, "Turn off hello.") ||
		!strings.Contains(out, "Money multiplier changes from 5.0x to 2.0x") {
		t.Fatalf("show: %q", out)
	}

	// Declining leaves everything alone.
	h2 := newHarness(t, "n\n")
	_, _, _ = h2.run("profile", "save", "A")
	_, _, _ = h2.run("mods", "enable", "hello")
	h2.app.In = newReader("n\n")
	if code, out, _ := h2.run("profile", "apply", "A"); code != 0 || !strings.Contains(out, "Cancelled. Nothing was changed.") {
		t.Fatalf("decline: %d %q", code, out)
	}
	cat := h2.catalog()
	if !cat["hello"] {
		t.Fatal("declining must not apply")
	}

	// --yes applies.
	code, out, _ := h.run("profile", "apply", "Vanilla+", "--yes")
	if code != 0 || !strings.Contains(out, "Applied 'Vanilla+'. 2 changes. Build to apply.") {
		t.Fatalf("apply: %d %q", code, out)
	}
	if c := h.catalog(); c["hello"] || !c["gig_money"] {
		t.Fatalf("mods after apply: %v", c)
	}
	// Saving into the active profile asks first.
	h.app.In = newReader("n\n")
	if _, out, _ := h.run("profile", "save"); !strings.Contains(out, "Cancelled. The profile was not changed.") {
		t.Fatalf("overwrite should ask: %q", out)
	}
	if code, out, _ := h.run("profile", "save", "--yes"); code != 0 || !strings.Contains(out, "Saved the current setup into 'Vanilla+'") {
		t.Fatalf("save --yes: %d %q", code, out)
	}
	if code, _, e := h.run("profile", "apply", "nope", "--yes"); code == 0 || !strings.Contains(e, "no profile named 'nope'") {
		t.Fatalf("apply missing: %d %q", code, e)
	}
}

func TestProfileExportImportUndoDelete(t *testing.T) {
	h := newHarness(t, "")
	_, _, _ = h.run("profile", "save", "Share")
	file := filepath.Join(t.TempDir(), "share")
	if code, out, e := h.run("profile", "export", "Share", file); code != 0 || !strings.Contains(out, "holds no mod files") {
		t.Fatalf("export: %d %q %q", code, out, e)
	}
	data, err := os.ReadFile(file + profiles.Extension)
	if err != nil || !strings.Contains(string(data), `"exported_by"`) {
		t.Fatalf("export file: %v %s", err, data)
	}
	// An existing file is not replaced without asking.
	h.app.In = newReader("n\n")
	if _, out, _ := h.run("profile", "export", "Share", file+profiles.Extension); !strings.Contains(out, "Cancelled. The file was not changed.") {
		t.Fatalf("export overwrite: %q", out)
	}

	h.app.In = newReader("y\n")
	code, out, _ := h.run("profile", "import", file+profiles.Extension)
	if code != 0 || !strings.Contains(out, "Profile: Share (2)") || !strings.Contains(out, "taken") || !strings.Contains(out, "Saved 'Share (2)'") {
		t.Fatalf("import: %d %q", code, out)
	}
	bad := filepath.Join(t.TempDir(), "bad"+profiles.Extension)
	_ = os.WriteFile(bad, []byte(`{"schema": 9}`), 0o644)
	if code, _, e := h.run("profile", "import", bad, "--yes"); code == 0 || !strings.Contains(e, "schema 9") {
		t.Fatalf("bad import: %d %q", code, e)
	}

	// Undo: none yet, then after a build.
	if code, _, e := h.run("profile", "undo"); code == 0 || !strings.Contains(e, "no last working build") {
		t.Fatalf("undo with none: %d %q", code, e)
	}
	if code, _, e := h.run("build"); code != 0 {
		t.Fatalf("build: %d %s", code, e)
	}
	_, _, _ = h.run("mods", "disable", "gig_money")
	code, out, _ = h.run("profile", "undo", "--yes")
	if code != 0 || !strings.Contains(out, "Went back to the last working build. 1 change. Build to apply.") {
		t.Fatalf("undo: %d %q", code, out)
	}
	if !h.catalog()["gig_money"] {
		t.Fatal("undo did not restore the mod")
	}

	h.app.In = newReader("n\n")
	if _, out, _ := h.run("profile", "delete", "Share"); !strings.Contains(out, "The profile was kept.") {
		t.Fatalf("delete asks: %q", out)
	}
	if code, out, _ := h.run("profile", "delete", "Share", "--yes"); code != 0 || !strings.Contains(out, "Deleted 'Share'.") {
		t.Fatalf("delete: %d %q", code, out)
	}
}

// catalog maps mod name to its enabled flag, read from disk.
func (h *harness) catalog() map[string]bool {
	h.t.Helper()
	cat, err := mods.Discover(h.p.ModsDir, h.p.SettingsFile)
	if err != nil {
		h.t.Fatal(err)
	}
	out := map[string]bool{}
	for _, m := range cat.Mods {
		out[m.Name] = m.Enabled
	}
	return out
}
