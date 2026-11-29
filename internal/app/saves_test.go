package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppSavesFlow(t *testing.T) {
	a, r, f := newApp(t)
	f.SavesRunning = func() (bool, error) { return false, nil }
	f.Reveal = func(string) error { return nil }

	in, err := a.SavesInfo()
	if err != nil || in.Exists || in.LastBackup != "" || !in.BackupBeforeBuild || in.BackupCount != 0 {
		t.Fatalf("empty info: %+v, %v", in, err)
	}
	if list, err := a.ListBackups(); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("empty list must be [] not null: %#v, %v", list, err)
	}
	if _, err := a.BackupNow(""); err == nil || !strings.Contains(err.Error(), "no saves to back up") {
		t.Fatalf("backup with no saves: %v", err)
	}

	save := filepath.Join(r.p.SavesDir, "AutoSave-0", "sav.dat")
	if err := os.MkdirAll(filepath.Dir(save), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(save, []byte("good"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := a.BackupNow("keep")
	if err != nil || b.Reason != "manual" || b.Label != "keep" || b.SaveCount != 1 {
		t.Fatalf("backup: %+v, %v", b, err)
	}
	in, _ = a.SavesInfo()
	if !in.Exists || in.Count != 1 || in.BackupCount != 1 || in.LastBackup == "" || in.SizeBytes != 4 {
		t.Fatalf("info: %+v", in)
	}
	if err := a.RevealBackup(b.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(save, []byte("bad!"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.RestoreBackup(b.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(save); string(got) != "good" {
		t.Fatalf("restored %q", got)
	}
	list, _ := a.ListBackups()
	if len(list) != 2 || list[0].Reason != "pre-restore" {
		t.Fatalf("list: %+v", list)
	}
	if err := a.DeleteBackup(b.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := a.ListBackups(); len(list) != 1 {
		t.Fatalf("after delete: %+v", list)
	}

	if err := a.SetBackupBeforeBuild(false); err != nil {
		t.Fatal(err)
	}
	if in, _ := a.SavesInfo(); in.BackupBeforeBuild {
		t.Fatal("setting did not stick")
	}
}

func TestAppRestoreRefusedWhileGameRuns(t *testing.T) {
	a, r, f := newApp(t)
	f.SavesRunning = func() (bool, error) { return true, nil }
	if err := os.MkdirAll(filepath.Join(r.p.SavesDir, "AutoSave-0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.p.SavesDir, "AutoSave-0", "sav.dat"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := a.BackupNow("")
	if err != nil {
		t.Fatal(err)
	}
	err = a.RestoreBackup(b.ID)
	if err == nil || err.Error() != "Quit Cyberpunk 2077 before restoring saves." {
		t.Fatalf("err = %v", err)
	}
	if a.running {
		t.Fatal("the busy flag stayed set after a refused restore")
	}
}

func TestAppSavesBusyDuringBuild(t *testing.T) {
	a, _, _ := newApp(t)
	if _, err := a.begin(); err != nil {
		t.Fatal(err)
	}
	defer a.end()
	if err := a.RestoreBackup("saves-2026-01-01T00-00-00-manual"); err != ErrBusy {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
}

func TestUnavailableSaves(t *testing.T) {
	a := New(Unavailable(os.ErrNotExist))
	if _, err := a.SavesInfo(); err == nil {
		t.Fatal("want the reason")
	}
	if err := a.RestoreBackup("x"); err == nil {
		t.Fatal("want the reason")
	}
}
