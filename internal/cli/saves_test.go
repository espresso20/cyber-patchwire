package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	backupIDRE     = regexp.MustCompile(`saves-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-manual`)
	preRestoreIDRE = regexp.MustCompile(`saves-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-pre-restore`)
)

func savesHarness(t *testing.T, input string) *harness {
	t.Helper()
	h := newHarness(t, input)
	h.fakeSaves()
	h.app.SavesRunning = func() (bool, error) { return false, nil }
	return h
}

func TestSavesInfoAndEmptyList(t *testing.T) {
	h := savesHarness(t, "")
	code, out, _ := h.run("saves")
	if code != 0 || !strings.Contains(out, "Saves: 2 · 6 B") || !strings.Contains(out, "Last backup: none yet") || !strings.Contains(out, "before every build: on") {
		t.Fatalf("exit %d, output %s", code, out)
	}
	code, out, _ = h.run("saves", "list")
	if code != 0 || !strings.Contains(out, "No backups yet.") {
		t.Fatalf("exit %d, output %s", code, out)
	}
}

func TestSavesBackupListRestoreDelete(t *testing.T) {
	h := savesHarness(t, "")
	code, out, _ := h.run("saves", "backup", "--label", "before the heist")
	id := backupIDRE.FindString(out)
	if code != 0 || id == "" || !strings.Contains(out, "Backed up 2 saves (") {
		t.Fatalf("exit %d, output %s", code, out)
	}
	_, out, _ = h.run("saves", "list")
	if !strings.Contains(out, id) || !strings.Contains(out, "manual") || !strings.Contains(out, "before the heist") {
		t.Fatalf("list: %s", out)
	}
	_, out, _ = h.run("saves")
	if !strings.Contains(out, "Last backup: just now (1 backups)") {
		t.Fatalf("info: %s", out)
	}

	save := filepath.Join(h.p.SavesDir, "AutoSave-0", "sav.dat")
	if err := os.WriteFile(save, []byte("ruined"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.In = newReader("n\n")
	code, out, _ = h.run("saves", "restore", id)
	if code != 0 || !strings.Contains(out, "Restore cancelled.") || !strings.Contains(out, "Steam Cloud is on") {
		t.Fatalf("declined restore: exit %d, output %s", code, out)
	}
	if got, _ := os.ReadFile(save); string(got) != "ruined" {
		t.Fatal("a declined restore changed the saves")
	}
	h.app.In = newReader("y\n")
	code, out, _ = h.run("saves", "restore", id)
	if code != 0 || !strings.Contains(out, "Saves restored from "+id) {
		t.Fatalf("restore: exit %d, output %s", code, out)
	}
	if got, _ := os.ReadFile(save); string(got) != "two" {
		t.Fatalf("restored content = %q", got)
	}

	h.app.In = newReader("n\n")
	code, out, _ = h.run("saves", "delete", id)
	if code != 0 || !strings.Contains(out, "Delete cancelled.") {
		t.Fatalf("declined delete: exit %d, output %s", code, out)
	}
	code, out, _ = h.run("saves", "delete", id, "--yes")
	if code != 0 || !strings.Contains(out, "Deleted "+id) {
		t.Fatalf("delete: exit %d, output %s", code, out)
	}
	_, out, _ = h.run("saves", "list")
	if strings.Contains(out, id) || !strings.Contains(out, "pre-restore") {
		t.Fatalf("list after delete: %s", out)
	}
}

func TestSavesRestoreRefusedWhileGameRuns(t *testing.T) {
	h := savesHarness(t, "")
	_, out, _ := h.run("saves", "backup")
	id := backupIDRE.FindString(out)
	h.app.SavesRunning = func() (bool, error) { return true, nil }
	code, _, errOut := h.run("saves", "restore", id, "--yes")
	if code != 1 || !strings.Contains(errOut, "Quit Cyberpunk 2077 before restoring saves.") {
		t.Fatalf("exit %d, err %s", code, errOut)
	}
}

func TestSavesRestoreOneSave(t *testing.T) {
	h := savesHarness(t, "")
	_, out, _ := h.run("saves", "backup")
	id := backupIDRE.FindString(out)
	auto := filepath.Join(h.p.SavesDir, "AutoSave-0", "sav.dat")
	manual := filepath.Join(h.p.SavesDir, "ManualSave-1", "sav.dat")
	if err := os.WriteFile(auto, []byte("ruined"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manual, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := h.run("saves", "restore", id, "--save", "AutoSave-0", "--yes")
	pre := preRestoreIDRE.FindString(out)
	if code != 0 || pre == "" || !strings.Contains(out, "Restored AutoSave-0 from "+id+". The old copy is in backup "+pre+".") {
		t.Fatalf("exit %d, output %s", code, out)
	}
	if got, _ := os.ReadFile(auto); string(got) != "two" {
		t.Fatalf("restored content = %q", got)
	}
	if got, _ := os.ReadFile(manual); string(got) != "changed" {
		t.Fatalf("ManualSave-1 = %q, want it left as changed", got)
	}
}

func TestSavesRestoreOneSaveUnknownName(t *testing.T) {
	h := savesHarness(t, "")
	_, out, _ := h.run("saves", "backup")
	id := backupIDRE.FindString(out)
	code, _, errOut := h.run("saves", "restore", id, "--save", "NoSuchSave", "--yes")
	if code != 1 || !strings.Contains(errOut, "That backup has no save called NoSuchSave.") {
		t.Fatalf("exit %d, err %s", code, errOut)
	}
}

func TestSavesBackupWithNothingToBackUp(t *testing.T) {
	h := newHarness(t, "")
	code, _, errOut := h.run("saves", "backup")
	if code != 1 || !strings.Contains(errOut, "There are no saves to back up.") {
		t.Fatalf("exit %d, err %s", code, errOut)
	}
}

func newReader(s string) *bufio.Reader { return bufio.NewReader(strings.NewReader(s)) }
