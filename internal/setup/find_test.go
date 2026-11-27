package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPlist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleShortVersionString</key><string>2.5.0</string>
</dict></plist>
`

// makeGame builds a folder that passes ValidGameDir.
func makeGame(t *testing.T, dir, version string) {
	t.Helper()
	plist := strings.Replace(testPlist, "2.5.0", version, 1)
	mustWrite(t, infoPlist(dir), plist)
	if err := os.MkdirAll(filepath.Join(dir, "r6"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindGamesOrderDedupeAndSources(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	apps := filepath.Join(root, "Applications")
	libA := filepath.Join(root, "libA")
	libB := filepath.Join(root, "libB")
	steamDir := DefaultSteamDir(home)

	// Steam library B holds the game. Library A is empty.
	makeGame(t, filepath.Join(libB, "steamapps", "common", gameFolderName), "2.5.0")
	// The same library listed twice must not produce a second candidate.
	mustWrite(t, filepath.Join(steamDir, "steamapps", "libraryfolders.vdf"), `"libraryfolders" {
  "1" { "path" "`+libB+`" }
  "2" { "path" "`+libA+`" }
}`)
	makeGame(t, filepath.Join(apps, gameFolderName), "2.5.1")
	makeGame(t, filepath.Join(home, "GOG Games", gameFolderName), "2.4.0")
	// An incomplete folder is skipped.
	if err := os.MkdirAll(filepath.Join(home, "Applications", gameFolderName), 0o755); err != nil {
		t.Fatal(err)
	}

	libs, err := SteamLibraries(home)
	if err != nil {
		t.Fatal(err)
	}
	got := FindGamesIn(home, apps, append(libs, libB))

	want := []Candidate{
		{Path: filepath.Join(libB, "steamapps", "common", gameFolderName), Source: "Steam", Version: "2.5.0"},
		{Path: filepath.Join(apps, gameFolderName), Source: "Other", Version: "2.5.1"},
		{Path: filepath.Join(home, "GOG Games", gameFolderName), Source: "GOG", Version: "2.4.0"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d candidates, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("candidate %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestFindGamesNoneWhenEmpty(t *testing.T) {
	root := t.TempDir()
	if got := FindGamesIn(root, filepath.Join(root, "apps"), nil); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestFindGamesIgnoresSystemApplicationsInTests(t *testing.T) {
	// FindGames uses /Applications; with the override pointing at an empty
	// folder, nothing outside the fake home is found.
	saved := applicationsDir
	applicationsDir = t.TempDir()
	defer func() { applicationsDir = saved }()
	if got := FindGames(t.TempDir(), nil); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestValidGameDirMessages(t *testing.T) {
	root := t.TempDir()
	if err := ValidGameDir(filepath.Join(root, "nope")); err == nil || !strings.Contains(err.Error(), "is not a folder") {
		t.Errorf("missing folder: %v", err)
	}
	if err := ValidGameDir(root); err == nil || !strings.Contains(err.Error(), "Cyberpunk2077.app") ||
		!strings.Contains(err.Error(), "the r6 folder") {
		t.Errorf("empty folder: %v", err)
	}
	mustWrite(t, infoPlist(root), testPlist)
	err := ValidGameDir(root)
	if err == nil || strings.Contains(err.Error(), "Cyberpunk2077.app") || !strings.Contains(err.Error(), "the r6 folder") {
		t.Errorf("app present, r6 missing: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "r6"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidGameDir(root); err != nil {
		t.Errorf("valid folder: %v", err)
	}
}

func TestSaveGameDirKeepsOtherKeysAndCreatesFile(t *testing.T) {
	repo := t.TempDir()
	if err := SaveGameDir(repo, "/games/cp"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repo, "config.local.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{\n  \"game_dir\": \"/games/cp\"\n}\n" {
		t.Fatalf("new file = %q", data)
	}

	mustWrite(t, filepath.Join(repo, "config.local.json"), `{"scc": "/x/scc", "game_dir": "/old"}`)
	if err := SaveGameDir(repo, "/new"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(repo, "config.local.json"))
	var cfg map[string]string
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["scc"] != "/x/scc" || cfg["game_dir"] != "/new" || len(cfg) != 2 {
		t.Fatalf("config = %v", cfg)
	}
	if !strings.HasSuffix(string(data), "}\n") || !strings.Contains(string(data), "\n  \"") {
		t.Fatalf("format = %q", data)
	}
}

func TestSaveGameDirRejectsBadJSONWithoutWriting(t *testing.T) {
	repo := t.TempDir()
	mustWrite(t, filepath.Join(repo, "config.local.json"), "{not json")
	if err := SaveGameDir(repo, "/new"); err == nil {
		t.Fatal("expected error")
	}
	data, _ := os.ReadFile(filepath.Join(repo, "config.local.json"))
	if string(data) != "{not json" {
		t.Fatalf("file changed: %q", data)
	}
}
