package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/saves"
)

func TestCheckShowsSaveBackups(t *testing.T) {
	g := newTestGame(t)
	_, _, runner, _ := g.env()

	checks, _, err := CheckReport(g.p, runner, filepath.Join(g.root, "userdata"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := findCheck(checks, "Save backups"); ok {
		t.Fatal("no saves and no backups should say nothing")
	}

	save := filepath.Join(g.p.SavesDir, "ManualSave-1", "sav.dat")
	if err := os.MkdirAll(filepath.Dir(save), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(save, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	checks, _, _ = CheckReport(g.p, runner, filepath.Join(g.root, "userdata"))
	c, ok := findCheck(checks, "Save backups")
	if !ok || c.Status != "WARN" || !strings.Contains(c.Detail, "No save backups yet") {
		t.Fatalf("saves but no backups: %+v %v", c, ok)
	}

	if _, err := saves.ForPaths(g.p).Create(saves.ReasonManual, ""); err != nil {
		t.Fatal(err)
	}
	checks, _, _ = CheckReport(g.p, runner, filepath.Join(g.root, "userdata"))
	c, ok = findCheck(checks, "Save backups")
	if !ok || c.Status != "INFO" || c.Detail != "1, newest just now" {
		t.Fatalf("with a backup: %+v %v", c, ok)
	}
	if line := c.Lines()[0]; line != "INFO  Save backups: 1, newest just now" {
		t.Fatalf("line = %q", line)
	}
}
