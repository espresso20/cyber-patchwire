// Package hostos holds the commands that differ between macOS and Linux:
// showing a file in the file manager, opening a text file or a URL, and
// asking whether the game runs. Each *Argv function returns the command line,
// so tests can check it without running anything.
package hostos

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// LookPath finds a program on PATH. Tests replace it.
var LookPath = exec.LookPath

// Getenv reads the environment. Tests replace it.
var Getenv = os.Getenv

// RevealArgv shows path in the file manager: open -R on macOS (Finder selects
// it). On Linux xdg-open opens the folder that holds it, or the folder itself.
func RevealArgv(path string) []string {
	if config.Host != config.Linux {
		return []string{"open", "-R", path}
	}
	dir := path
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		dir = filepath.Dir(path)
	}
	return []string{"xdg-open", dir}
}

// TextArgv opens a text file for editing when no $VISUAL or $EDITOR is set:
// open -t on macOS. On Linux it is xdg-open when a desktop is there to show
// it, and over SSH (no display) the first of nano or vi on PATH.
func TextArgv(path string) []string {
	if config.Host != config.Linux {
		return []string{"open", "-t", path}
	}
	if HasDisplay() {
		return []string{"xdg-open", path}
	}
	for _, ed := range []string{"nano", "vi"} {
		if _, err := LookPath(ed); err == nil {
			return []string{ed, path}
		}
	}
	return []string{"xdg-open", path}
}

// URLArgv opens a URL: open on macOS. On Linux a steam:// URL goes to the
// steam command when it is on PATH (it hands the URL to the running Steam,
// with or without a desktop), and anything else to xdg-open.
func URLArgv(url string) []string {
	if config.Host != config.Linux {
		return []string{"open", url}
	}
	if strings.HasPrefix(url, "steam://") {
		if _, err := LookPath("steam"); err == nil {
			return []string{"steam", url}
		}
	}
	return []string{"xdg-open", url}
}

// GameRunningArgv asks pgrep for the game. It exits 0 when the game runs. On
// macOS the process is Cyberpunk2077. On Linux it is the Windows program under
// Proton, whose process name the kernel cuts to 15 characters, so the full
// command line is matched instead.
func GameRunningArgv() []string {
	if config.Host != config.Linux {
		return []string{"pgrep", "-x", "Cyberpunk2077"}
	}
	return []string{"pgrep", "-f", `Cyberpunk2077\.exe`}
}

// HasDisplay reports whether a graphical session is there (Linux: DISPLAY or
// WAYLAND_DISPLAY set). macOS always has one.
func HasDisplay() bool {
	if config.Host != config.Linux {
		return true
	}
	return Getenv("DISPLAY") != "" || Getenv("WAYLAND_DISPLAY") != ""
}

// Run runs argv and waits for it.
func Run(argv []string) error {
	return exec.Command(argv[0], argv[1:]...).Run() //nolint:gosec // argv comes from the functions above
}

// Reveal shows path in the file manager.
func Reveal(path string) error { return Run(RevealArgv(path)) }

// OpenURL opens url.
func OpenURL(url string) error { return Run(URLArgv(url)) }

// GameRunning reports whether the game process exists.
func GameRunning() bool { return Run(GameRunningArgv()) == nil }

// SteamRunningArgv asks pgrep for the Steam client: steam_osx on macOS, steam
// on Linux.
func SteamRunningArgv() []string {
	if config.Host != config.Linux {
		return []string{"pgrep", "-x", "steam_osx"}
	}
	return []string{"pgrep", "-x", "steam"}
}

// GameModeSession reports whether this runs in a gamescope session: Game Mode
// on Bazzite, SteamOS and the Steam Deck, where a controller and touch are the
// usual input.
func GameModeSession() bool {
	return config.Host == config.Linux &&
		(Getenv("XDG_CURRENT_DESKTOP") == "gamescope" || Getenv("GAMESCOPE_WAYLAND_DISPLAY") != "")
}

// SteamRunning reports whether the Steam client runs.
func SteamRunning() bool { return len(SteamPIDs()) > 0 }

// SteamPIDs lists the Steam client's process ids.
func SteamPIDs() []string {
	argv := SteamRunningArgv()
	out, err := exec.Command(argv[0], argv[1:]...).Output() //nolint:gosec // fixed pgrep arguments
	if err != nil {
		return nil
	}
	return strings.Fields(string(out))
}
