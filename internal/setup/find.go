package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/steam"
)

// Candidate is a folder that looks like the game. Source says where it was
// found: Steam, Other or GOG.
type Candidate struct {
	Path    string
	Source  string
	Version string
}

// applicationsDir is /Applications. It is a variable so tests can point the
// search somewhere else.
var applicationsDir = "/Applications"

// gameFolderName is the game's folder name under a store or Applications.
const gameFolderName = "Cyberpunk 2077"

// DefaultSteamDir is Steam's support folder for a home directory:
// ~/Library/Application Support/Steam on macOS, ~/.local/share/Steam on Linux.
func DefaultSteamDir(home string) string {
	return config.SteamDirs(config.Host, home)[0]
}

// SteamLibraries returns the Steam library folders for home: the Steam folder
// itself plus every library listed in its libraryfolders.vdf. On Linux every
// place Steam may live is read (native, ~/.steam/steam, Flathub), and each
// library is listed once.
func SteamLibraries(home string) ([]string, error) {
	dirs := config.SteamDirs(config.Host, home)
	seen := map[string]bool{}
	var out []string
	for i, steamDir := range dirs {
		if i > 0 && !isDir(steamDir) {
			continue
		}
		libs, err := steam.ReadLibraryFolders(steamDir)
		if err != nil {
			return nil, err
		}
		if len(libs) == 0 && i == 0 {
			libs = []string{steamDir}
		}
		for _, lib := range libs {
			key := lib
			if r, err := filepath.EvalSymlinks(lib); err == nil {
				key = r
			}
			if !seen[key] {
				seen[key] = true
				out = append(out, lib)
			}
		}
	}
	return out, nil
}

// FindGames looks for the game in the Steam libraries given, then (macOS
// only) in /Applications, ~/Applications and ~/GOG Games. Each folder is listed once.
func FindGames(home string, steamLibraries []string) []Candidate {
	return FindGamesIn(home, applicationsDir, steamLibraries)
}

// FindGamesIn is FindGames with the /Applications folder given.
func FindGamesIn(home, applications string, steamLibraries []string) []Candidate {
	type root struct{ dir, source string }
	var roots []root
	for _, lib := range steamLibraries {
		roots = append(roots, root{filepath.Join(lib, "steamapps", "common", gameFolderName), "Steam"})
	}
	if config.Host != config.Linux {
		roots = append(roots,
			root{filepath.Join(applications, gameFolderName), "Other"},
			root{filepath.Join(home, "Applications", gameFolderName), "Other"},
			root{filepath.Join(home, "GOG Games", gameFolderName), "GOG"},
		)
	}

	seen := map[string]bool{}
	var out []Candidate
	for _, r := range roots {
		dir := filepath.Clean(r.dir)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if ValidGameDir(dir) != nil {
			continue
		}
		out = append(out, Candidate{
			Path:    dir,
			Source:  r.source,
			Version: build.GameVersion(config.Paths{Platform: config.Host, InfoPlist: infoPlist(dir), GameExe: gameExe(dir)}),
		})
	}
	return out
}

// ValidGameDir returns nil when dir holds the game. Otherwise the error says
// what is missing.
func ValidGameDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	var missing []string
	switch {
	case config.Host == config.Linux && !isFile(gameExe(dir)):
		missing = append(missing, "bin/x64/Cyberpunk2077.exe (the game program)")
	case config.Host != config.Linux && !isFile(infoPlist(dir)):
		missing = append(missing, "Cyberpunk2077.app (the game app, with Contents/Info.plist inside)")
	}
	if !isDir(filepath.Join(dir, "r6")) {
		missing = append(missing, "the r6 folder (the game data)")
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("%s is not the game folder. Missing: %s", dir, strings.Join(missing, "; "))
}

// SaveGameDir writes game_dir into <repo>/config.local.json. Other keys are
// kept. The file is created when missing and written atomically.
func SaveGameDir(repo, dir string) error {
	path := filepath.Join(repo, "config.local.json")
	cfg := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("config.local.json is not valid JSON: %w", err)
		}
		if cfg == nil {
			cfg = map[string]json.RawMessage{}
		}
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("read config.local.json: %w", err)
	}
	value, err := json.Marshal(dir)
	if err != nil {
		return err
	}
	cfg["game_dir"] = value
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(out, '\n'), 0o644)
}

func infoPlist(dir string) string {
	return filepath.Join(dir, "Cyberpunk2077.app", "Contents", "Info.plist")
}

func gameExe(dir string) string {
	return filepath.Join(dir, "bin", "x64", "Cyberpunk2077.exe")
}

// writeAtomic writes data to a temp file beside path, sets mode, and renames
// it over path.
func writeAtomic(path string, data []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
