package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// fakeGame makes the two paths ValidGameDir looks for.
func fakeGame(t *testing.T, dir string) {
	t.Helper()
	plist := filepath.Join(dir, "Cyberpunk2077.app", "Contents", "Info.plist")
	if err := os.MkdirAll(filepath.Dir(plist), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plist, []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "r6"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// realIn returns a Real for a temp repo with a temp home, so no real game
// or Steam folder is read.
func realIn(t *testing.T) (*Real, string) {
	t.Helper()
	repo := t.TempDir()
	home := t.TempDir()
	old := userHome
	userHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHome = old })
	p := config.Build(repo, filepath.Join(home, "nowhere"), "", filepath.Join(home, "ud"), filepath.Join(home, "crash"))
	return &Real{P: p}, home
}

func TestRealSetGameDirRejectsNonGameFolder(t *testing.T) {
	r, _ := realIn(t)
	err := r.SetGameDir(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "is not the game folder") {
		t.Fatalf("err = %v, want a not-the-game-folder message", err)
	}
	if _, statErr := os.Stat(filepath.Join(r.P.Repo, "config.local.json")); statErr == nil {
		t.Error("config.local.json was written for an invalid folder")
	}
}

func TestRealSetGameDirSavesAndReloadsPaths(t *testing.T) {
	r, home := realIn(t)
	game := filepath.Join(home, "GOG Games", "Cyberpunk 2077")
	fakeGame(t, game)
	if err := r.SetGameDir(game); err != nil {
		t.Fatalf("SetGameDir: %v", err)
	}
	if r.P.GameDir != game {
		t.Errorf("GameDir = %q, want %q", r.P.GameDir, game)
	}
	data, err := os.ReadFile(filepath.Join(r.P.Repo, "config.local.json"))
	if err != nil || !strings.Contains(string(data), game) {
		t.Errorf("config.local.json = %q, %v", data, err)
	}
}

func TestRealFindGamesReadsHomeFolders(t *testing.T) {
	r, home := realIn(t)
	game := filepath.Join(home, "GOG Games", "Cyberpunk 2077")
	fakeGame(t, game)
	found := r.FindGames()
	if len(found) != 1 || found[0].Path != game || found[0].Source != "GOG" {
		t.Errorf("FindGames = %+v", found)
	}
}
