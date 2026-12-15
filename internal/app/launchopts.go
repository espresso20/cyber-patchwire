package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/steam"
)

// LaunchState is the Skip start screen switch: what Steam has now for the
// game.
type LaunchState struct {
	// Available is false when PatchWire cannot change the option here; Reason
	// then says why in a sentence.
	Available       bool   `json:"available"`
	Reason          string `json:"reason,omitempty"`
	SkipStartScreen bool   `json:"skipStartScreen"`
	// SkipLauncher is --launcher-skip: no CD Projekt launcher window.
	SkipLauncher bool `json:"skipLauncher"`
	// Options are the launch options as Steam shows them, "" for none.
	Options string `json:"options"`
	// SteamRunning means a change closes and restarts Steam.
	SteamRunning bool `json:"steamRunning"`
}

// LaunchChange says what SetSkipStartScreen did. Restarting means a helper
// is closing Steam to write the change; in Game Mode that closes PatchWire.
type LaunchChange struct {
	Done       bool   `json:"done"`
	Restarting bool   `json:"restarting"`
	Line       string `json:"line"`
}

// launchSeams are the outside world for the launch option, replaced in tests.
var launchSeams = struct {
	steamRunning func() bool
	gameRunning  func() bool
	spawn        func(argv []string) error
}{hostos.SteamRunning, hostos.GameRunning, spawnDetached}

func (a *App) launchConfigs() ([]string, error) {
	if config.Host != config.Linux {
		return nil, userError("On the Mac, set -skipStartScreen in Steam: right-click Cyberpunk 2077, Properties, Launch Options.")
	}
	env, err := a.be.FrameworkEnv()
	if err != nil {
		return nil, err
	}
	files := steam.LocalConfigs(env.SteamUserdata)
	if len(files) == 0 {
		return nil, userError("No Steam account was found. Start Steam and sign in once.")
	}
	return files, nil
}

// LaunchOptions reads the game's Steam launch options.
func (a *App) LaunchOptions() LaunchState {
	files, err := a.launchConfigs()
	if err != nil {
		return LaunchState{Reason: err.Error()}
	}
	st := LaunchState{Available: true, SteamRunning: launchSeams.steamRunning()}
	for _, f := range files {
		opts, err := steam.ReadLaunchOptions(f)
		if err != nil {
			return LaunchState{Reason: "Could not read Steam's settings: " + err.Error()}
		}
		if opts != "" || st.Options == "" {
			st.Options = opts
		}
		st.SkipStartScreen = st.SkipStartScreen || steam.HasFlag(opts, steam.SkipStartScreen)
		st.SkipLauncher = st.SkipLauncher || steam.HasFlag(opts, steam.LauncherSkip)
	}
	return st
}

// SetSkipStartScreen adds or removes -skipStartScreen in the game's Steam
// launch options. With Steam closed it writes at once. With Steam running it
// starts a helper (patchwire launch-options) outside Steam that closes Steam,
// writes, and starts Steam again when Game Mode does not.
func (a *App) SetSkipStartScreen(on bool) (LaunchChange, error) {
	return a.setLaunchFlag(steam.SkipStartScreen, "--skip-start-screen", "Skip start screen", on)
}

// SetSkipLauncher adds or removes --launcher-skip, as SetSkipStartScreen
// does for its option.
func (a *App) SetSkipLauncher(on bool) (LaunchChange, error) {
	return a.setLaunchFlag(steam.LauncherSkip, "--skip-launcher", "Skip launcher", on)
}

func (a *App) setLaunchFlag(flag, cliFlag, name string, on bool) (LaunchChange, error) {
	files, err := a.launchConfigs()
	if err != nil {
		return LaunchChange{}, err
	}
	if launchSeams.gameRunning() {
		return LaunchChange{}, userError("Close Cyberpunk 2077 first.")
	}
	word := map[bool]string{true: "on", false: "off"}[on]
	if !launchSeams.steamRunning() {
		for _, f := range files {
			cur, err := steam.ReadLaunchOptions(f)
			if err != nil {
				return LaunchChange{}, err
			}
			if err := steam.WriteLaunchOptions(f, steam.WithFlag(cur, flag, on)); err != nil {
				return LaunchChange{}, err
			}
		}
		return LaunchChange{Done: true, Line: name + " is " + word + "."}, nil
	}
	cli, err := patchwireCLI()
	if err != nil {
		return LaunchChange{}, err
	}
	argv := []string{cli, "launch-options", cliFlag + "=" + word, "--close-steam", "--restart-steam"}
	if a.ErrorLogPath != "" {
		argv = append(argv, "--error-log", a.ErrorLogPath)
	}
	if err := launchSeams.spawn(argv); err != nil {
		return LaunchChange{}, fmt.Errorf("could not start the helper that restarts Steam: %w", err)
	}
	return LaunchChange{Restarting: true, Line: "Steam is restarting to save the change."}, nil
}

// patchwireCLI finds the patchwire command beside this program or on PATH.
func patchwireCLI() (string, error) {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "patchwire")
		if st, err := os.Stat(p); err == nil && !st.IsDir() && p != exe {
			return p, nil
		}
	}
	if p, err := exec.LookPath("patchwire"); err == nil {
		return p, nil
	}
	return "", errors.New("the patchwire command was not found beside the app or on PATH")
}

// passEnv is what the helper needs to talk to Steam and start it again.
var passEnv = map[string]bool{
	"DISPLAY": true, "WAYLAND_DISPLAY": true, "XAUTHORITY": true, "XDG_CURRENT_DESKTOP": true,
	"DBUS_SESSION_BUS_ADDRESS": true, "XDG_RUNTIME_DIR": true, "GAMESCOPE_WAYLAND_DISPLAY": true,
}

// spawnDetached runs argv outside Steam's process tree, so it lives on when
// Steam closes and takes this app with it: through systemd-run when there is
// one, else in a new session.
func spawnDetached(argv []string) error {
	if sr, err := exec.LookPath("systemd-run"); err == nil {
		args := []string{"--user", "--collect", "--quiet", "-p", "KillMode=process"}
		for _, kv := range os.Environ() {
			k, _, _ := strings.Cut(kv, "=")
			if strings.HasPrefix(k, "PATCHWIRE_") || passEnv[k] {
				args = append(args, "-E", kv)
			}
		}
		args = append(args, "--")
		return exec.Command(sr, append(args, argv...)...).Run() //nolint:gosec // our own command
	}
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // our own command
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// FixFrameworkLoaders tells Proton to load the game's own version.dll and
// winmm.dll, so Cyber Engine Tweaks and RED4ext start without a launch
// option. The game must be closed.
func (a *App) FixFrameworkLoaders() (ActionResult, error) {
	_, env, refused, err := a.frameworkSession()
	if refused != nil {
		return *refused, nil
	}
	if err != nil {
		return ActionResult{}, err
	}
	defer a.end()
	fixed, err := frameworks.FixLoaders(env.Paths)
	if err != nil {
		return ActionResult{}, err
	}
	if len(fixed) == 0 {
		return ActionResult{OK: true, Line: "Nothing to fix: the frameworks in the game can start.", Output: []string{}}, nil
	}
	return ActionResult{OK: true, Line: "Fixed. The frameworks start the next time you launch the game.", Output: loaderLines(fixed)}, nil
}

func loaderLines(dlls []string) []string {
	out := make([]string, 0, len(dlls))
	for _, d := range dlls {
		out = append(out, "Proton now loads the game's own "+d+".dll.")
	}
	return out
}

// fixLoaderLines sets the loader overrides after an install and reports them.
func fixLoaderLines(p config.Paths) []string {
	fixed, err := frameworks.FixLoaders(p)
	if err != nil {
		return []string{"Could not set Proton's DLL overrides: " + err.Error()}
	}
	return loaderLines(fixed)
}
