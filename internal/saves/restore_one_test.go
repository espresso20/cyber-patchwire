package saves

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// zipTree reads every file in the zip at path into a map of entry name to body.
func zipTree(t *testing.T, path string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	out := map[string]string{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(body)
	}
	return out
}

// backupOf makes a manual backup of the fixture saves and returns its id.
func backupOf(t *testing.T, r *rig) string {
	t.Helper()
	b, err := r.s.Create(ReasonManual, "")
	if err != nil {
		t.Fatal(err)
	}
	return b.ID
}

func TestRestoreOneWritesOnlyTheNamedSave(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	id := backupOf(t, r)
	original := readTree(t, r.s.SavesDir)

	r.write("AutoSave-0/sav.dat", "changed auto")
	r.write("ManualSave-1/sav.dat", "changed manual")
	r.tick(time.Hour)

	if _, err := r.s.RestoreOne(id, "AutoSave-0"); err != nil {
		t.Fatal(err)
	}
	got := readTree(t, r.s.SavesDir)
	for k, v := range original {
		if strings.HasPrefix(k, "AutoSave-0/") {
			if got[k] != v {
				t.Errorf("%s = %q after restore, want the backup copy %q", k, got[k], v)
			}
		}
	}
	if got["ManualSave-1/sav.dat"] != "changed manual" {
		t.Errorf("ManualSave-1/sav.dat = %q, want it left as changed", got["ManualSave-1/sav.dat"])
	}
}

func TestRestoreOneBacksUpTheCurrentCopyFirst(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	id := backupOf(t, r)

	r.write("AutoSave-0/sav.dat", "changed auto")
	r.tick(time.Hour)

	pre, err := r.s.RestoreOne(id, "AutoSave-0")
	if err != nil {
		t.Fatal(err)
	}
	if pre.Reason != ReasonPreRestore || pre.ID == "" {
		t.Fatalf("pre-restore backup = %+v, want a pre-restore backup", pre)
	}
	tree := zipTree(t, filepath.Join(r.s.BackupsDir, pre.ID+".zip"))
	if tree["AutoSave-0/sav.dat"] != "changed auto" {
		t.Errorf("pre-restore backup holds %q for AutoSave-0/sav.dat, want the old contents", tree["AutoSave-0/sav.dat"])
	}
}

func TestRestoreOneSaveAbsentFromLiveFolder(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	id := backupOf(t, r)
	want := readTree(t, r.s.SavesDir)

	if err := os.RemoveAll(filepath.Join(r.s.SavesDir, "AutoSave-0")); err != nil {
		t.Fatal(err)
	}
	r.tick(time.Hour)

	pre, err := r.s.RestoreOne(id, "AutoSave-0")
	if err != nil {
		t.Fatal(err)
	}
	if pre.ID != "" || pre.Reason != "" || pre.Saves != nil {
		t.Errorf("pre-restore backup = %+v, want a zero Backup when there was no current copy", pre)
	}
	got := readTree(t, r.s.SavesDir)
	if got["AutoSave-0/sav.dat"] != want["AutoSave-0/sav.dat"] {
		t.Errorf("AutoSave-0/sav.dat = %q, want %q", got["AutoSave-0/sav.dat"], want["AutoSave-0/sav.dat"])
	}
}

func TestRestoreOneRejectsBadNames(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	id := backupOf(t, r)
	r.write("AutoSave-0/sav.dat", "changed auto")

	before := readTree(t, r.s.SavesDir)
	backups, err := r.s.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../x", "a/b", `a\b`, "", ".."} {
		if _, err := r.s.RestoreOne(id, name); err == nil {
			t.Errorf("RestoreOne(%q) returned no error", name)
		}
	}
	after := readTree(t, r.s.SavesDir)
	if len(after) != len(before) {
		t.Errorf("live folder changed: %d files before, %d after", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed after rejected names", k)
		}
	}
	list, err := r.s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != len(backups) {
		t.Errorf("%d backups after rejected names, want %d", len(list), len(backups))
	}
}

func TestRestoreOneSaveNotInBackup(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	id := backupOf(t, r)
	r.write("AutoSave-0/sav.dat", "changed auto")
	before := readTree(t, r.s.SavesDir)

	_, err := r.s.RestoreOne(id, "EndGameSave-0")
	if err == nil || err.Error() != "That backup has no save called EndGameSave-0." {
		t.Fatalf("RestoreOne error = %v, want the no-save error", err)
	}
	after := readTree(t, r.s.SavesDir)
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed when the save was not in the backup", k)
		}
	}
	if len(after) != len(before) {
		t.Errorf("file count changed: %d before, %d after", len(before), len(after))
	}
}

func TestRestoreOneRefusesWhileGameRuns(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	id := backupOf(t, r)
	r.write("AutoSave-0/sav.dat", "changed auto")
	before := readTree(t, r.s.SavesDir)

	r.s.Running = func() (bool, error) { return true, nil }
	_, err := r.s.RestoreOne(id, "AutoSave-0")
	if !errors.Is(err, ErrGameRunning) {
		t.Fatalf("RestoreOne error = %v, want ErrGameRunning", err)
	}
	after := readTree(t, r.s.SavesDir)
	if after["AutoSave-0/sav.dat"] != "changed auto" || len(after) != len(before) {
		t.Errorf("live folder changed while the game ran")
	}
}

func TestListBackupSaves(t *testing.T) {
	r := newRig(t)
	r.write("AutoSave-0/sav.dat", "auto")
	r.write("AutoSave-0/screenshot.png", strings.Repeat("png", 500))
	r.write("AutoSave-0/metadata.0.json", `{"Data":{"metadata":{"timestampString":"10:00:00, 01.11.2026","level":12,"lifePath":"Corpo","playTime":3600,"trackedQuestEntry":"quests/main_quest/prologue/q004_braindance/evelyn/go_to_nightclub"}}}`)
	r.write("QuickSave-1/sav.dat", "quick")
	r.write("QuickSave-1/metadata.0.json", `{"Data":{"metadata":{"timestampString":"12:30:00, 02.11.2026","level":20}}}`)
	r.write("NotASave/screenshot.png", "png")
	id := backupOf(t, r)

	list, err := r.s.ListBackupSaves(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %d saves, want 2: %+v", len(list), list)
	}
	if list[0].Name != "QuickSave-1" || list[1].Name != "AutoSave-0" {
		t.Errorf("order = %s, %s; want QuickSave-1 then AutoSave-0", list[0].Name, list[1].Name)
	}
	q := list[0]
	if q.Kind != "Quick" || q.Level != 20 || q.Partial {
		t.Errorf("QuickSave-1 = %+v", q)
	}
	a := list[1]
	if a.Kind != "Auto" || a.Level != 12 || a.LifePath != "Corpo" || a.PlayTime.Hours() != 1 {
		t.Errorf("AutoSave-0 = %+v", a)
	}
	if a.QuestLabel != "Braindance" || a.Partial {
		t.Errorf("AutoSave-0 quest label %q, partial %v", a.QuestLabel, a.Partial)
	}
	if a.Modified.IsZero() {
		t.Error("AutoSave-0 Modified is zero, want the zip entry time")
	}
}
