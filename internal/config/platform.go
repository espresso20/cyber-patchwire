package config

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/espresso20/cyber-patchwire/internal/steam"
)

// Platform is the kind of game install PatchWire manages. It decides the game
// layout (archive folder names, the scc library, where the version comes
// from) and where the game keeps its user data.
type Platform int

const (
	// Mac is the native macOS game: Cyberpunk2077.app, archive/Mac, user data
	// under ~/Library.
	Mac Platform = iota
	// Linux is the Windows game run by Steam's Proton on Linux (Steam Deck,
	// Bazzite, any desktop Linux): bin/x64/Cyberpunk2077.exe, archive/pc, user
	// data inside the Proton prefix.
	Linux
)

// String is the platform's short name.
func (p Platform) String() string {
	if p == Linux {
		return "linux"
	}
	return "macos"
}

// Label is the platform's name for people.
func (p Platform) Label() string {
	if p == Linux {
		return "Linux (Proton)"
	}
	return "macOS"
}

// Host is the platform of the running program. Tests set it to check the
// other platform's paths.
var Host = PlatformFor(runtime.GOOS)

// PlatformFor maps a GOOS value to a Platform. Anything but linux is Mac.
func PlatformFor(goos string) Platform {
	if goos == "linux" {
		return Linux
	}
	return Mac
}

// SteamAppID is Cyberpunk 2077's Steam app id.
const SteamAppID = "1091500"

// SteamDirs is where Steam keeps its data for home on platform, most likely
// first. On Linux that is the native install (~/.local/share/Steam, which
// ~/.steam/steam usually links to) and then the Flathub Steam.
func SteamDirs(platform Platform, home string) []string {
	if platform == Linux {
		return []string{
			filepath.Join(home, ".local", "share", "Steam"),
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
		}
	}
	return []string{filepath.Join(home, "Library", "Application Support", "Steam")}
}

// SteamUserdata is Steam's userdata folder (per-account settings, launch
// options) for home on platform: the first of SteamDirs that has one.
func SteamUserdata(platform Platform, home string) string {
	dirs := SteamDirs(platform, home)
	for _, d := range dirs {
		if isDir(filepath.Join(d, "userdata")) {
			return filepath.Join(d, "userdata")
		}
	}
	return filepath.Join(dirs[0], "userdata")
}

// defaultGameDir is where the game is when nothing says otherwise. On Linux it
// is the first Steam library that holds the game, so a game on an SD card or
// second drive is found too.
func defaultGameDir(platform Platform, home string) string {
	dirs := SteamDirs(platform, home)
	if platform == Linux {
		for _, d := range dirs {
			libs, _ := steam.ReadLibraryFolders(d)
			for _, lib := range libs {
				g := filepath.Join(lib, "steamapps", "common", "Cyberpunk 2077")
				if isDir(g) {
					return g
				}
			}
		}
	}
	return filepath.Join(dirs[0], "steamapps", "common", "Cyberpunk 2077")
}

// ProtonUser is the Windows user folder inside the game's Proton prefix for a
// game installed at gameDir (<library>/steamapps/common/Cyberpunk 2077). Steam
// keeps the prefix in the same library: steamapps/compatdata/1091500/pfx.
func ProtonUser(gameDir string) string {
	steamapps := filepath.Dir(filepath.Dir(gameDir))
	return filepath.Join(steamapps, "compatdata", SteamAppID, "pfx", "drive_c", "users", "steamuser")
}

// defaultDataRoot is the installed-mode data root for home on platform. On
// Linux it follows XDG: $XDG_DATA_HOME/patchwire, else ~/.local/share/patchwire.
func defaultDataRoot(platform Platform, env Env, home string) string {
	if platform == Linux {
		if v, ok := env("XDG_DATA_HOME"); ok && filepath.IsAbs(v) {
			return filepath.Join(v, "patchwire")
		}
		return filepath.Join(home, ".local", "share", "patchwire")
	}
	return filepath.Join(home, "Library", "Application Support", "PatchWire")
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}
