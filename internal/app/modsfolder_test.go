package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/importer"
)

func TestScanDownloadsWithoutAModsFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a, _, _ := newApp(t)
	_, err := a.ScanDownloads("")
	if !errors.Is(err, ErrNoModsFolder) || err.Error() != "No mods folder chosen yet." {
		t.Fatalf("scan with no folder: %v", err)
	}
	if got, _ := a.ModsFolder(); got != "" {
		t.Fatalf("ModsFolder = %q, want empty", got)
	}
}

func TestCreateModsFolderMakesAndSavesIt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	a, r, _ := newApp(t)
	want := filepath.Join(home, "Downloads", "Cyberpunk Mods")
	got, err := a.CreateModsFolder()
	if err != nil || got != want {
		t.Fatalf("create = %q, %v", got, err)
	}
	if fi, err := os.Stat(want); err != nil || !fi.IsDir() {
		t.Fatalf("folder not made: %v", err)
	}
	saved, err := os.ReadFile(filepath.Join(r.p.Repo, "config.local.json"))
	if err != nil || !strings.Contains(string(saved), "mods_folder") {
		t.Fatalf("config.local.json = %q, %v", saved, err)
	}
	if now, _ := a.ModsFolder(); now != want {
		t.Fatalf("ModsFolder = %q", now)
	}
	if _, err := a.ScanDownloads(""); err != nil {
		t.Fatalf("scan after create: %v", err)
	}
}

func TestPickModsFolderCancelAndChosen(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a, _, _ := newApp(t)
	if _, err := a.PickModsFolder(); err == nil {
		t.Error("no chooser must be an error")
	}
	var starts []string
	a.PickModsDir = func(start string) (string, error) {
		starts = append(starts, start)
		return "", nil
	}
	got, err := a.PickModsFolder()
	if err != nil || got != "" {
		t.Fatalf("cancel: %q, %v", got, err)
	}
	if now, _ := a.ModsFolder(); now != "" {
		t.Fatalf("cancel saved %q", now)
	}

	chosen := t.TempDir()
	a.PickModsDir = func(start string) (string, error) {
		starts = append(starts, start)
		return chosen, nil
	}
	got, err = a.PickModsFolder()
	if err != nil || got != chosen {
		t.Fatalf("chosen: %q, %v", got, err)
	}
	if now, _ := a.ModsFolder(); now != chosen {
		t.Fatalf("ModsFolder = %q, want %q", now, chosen)
	}
	if len(starts) != 2 || starts[0] != importer.DefaultDownloads() || starts[1] != importer.DefaultDownloads() {
		t.Fatalf("dialog started at %v", starts)
	}
	a.PickModsDir = func(string) (string, error) { return "", errors.New("no window") }
	if _, err := a.PickModsFolder(); err == nil {
		t.Error("a chooser error must come through")
	}
}
