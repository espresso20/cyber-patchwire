package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeSavesIn(t *testing.T, r *Real) {
	t.Helper()
	for rel, body := range map[string]string{"ManualSave-1/sav.dat": "one", "AutoSave-0/sav.dat": "two"} {
		p := filepath.Join(r.P.SavesDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRealSavesRoundTrip(t *testing.T) {
	r, _ := realIn(t)
	r.SavesRunning = func() (bool, error) { return false, nil }
	var revealed string
	r.Reveal = func(p string) error { revealed = p; return nil }
	if !strings.HasPrefix(r.P.SavesDir, filepath.Dir(r.P.UserData)) {
		t.Fatalf("saves dir %q is not under the temp user data %q", r.P.SavesDir, r.P.UserData)
	}

	in, err := r.SavesInfo()
	if err != nil || in.Exists || in.Newest != nil || !in.BackupBeforeBuild {
		t.Fatalf("empty: %+v, %v", in, err)
	}
	fakeSavesIn(t, r)
	b, err := r.BackupNow("first")
	if err != nil {
		t.Fatal(err)
	}
	in, _ = r.SavesInfo()
	if in.Count != 2 || in.BackupCount != 1 || in.Newest == nil {
		t.Fatalf("info: %+v", in)
	}
	list, err := r.ListBackups()
	if err != nil || len(list) != 1 || list[0].Label != "first" {
		t.Fatalf("list: %+v, %v", list, err)
	}
	if err := r.RevealBackup(b.ID); err != nil || !strings.HasSuffix(revealed, b.ID+".zip") {
		t.Fatalf("reveal %q, %v", revealed, err)
	}
	if err := os.WriteFile(filepath.Join(r.P.SavesDir, "AutoSave-0", "sav.dat"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.RestoreBackup(b.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(r.P.SavesDir, "AutoSave-0", "sav.dat")); string(got) != "two" {
		t.Fatalf("restored content = %q", got)
	}
	if err := r.DeleteBackup(b.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.ListBackups(); len(list) != 1 || list[0].Reason != "pre-restore" {
		t.Fatalf("after delete: %+v", list)
	}
}

func TestRealSetBackupBeforeBuild(t *testing.T) {
	r, _ := realIn(t)
	if err := r.SetBackupBeforeBuild(false); err != nil {
		t.Fatal(err)
	}
	in, _ := r.SavesInfo()
	if in.BackupBeforeBuild {
		t.Fatal("setting not applied")
	}
	data, _ := os.ReadFile(filepath.Join(r.P.Repo, "config.local.json"))
	if !strings.Contains(string(data), `"save_backup_before_build": false`) {
		t.Fatalf("file = %s", data)
	}
	if r.P.SavesDir == "" || !strings.Contains(r.P.SavesDir, "ud") {
		t.Fatalf("SavesDir changed: %q", r.P.SavesDir)
	}
}
