package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/logview"
	"github.com/espresso20/cyber-patchwire/internal/steam"
)

func (a *App) launchOptionsCmd() *cobra.Command {
	var skip, launcher string
	var closeSteam, restart bool
	var errLog string
	c := &cobra.Command{
		Use:   "launch-options",
		Short: "show or change Cyberpunk 2077's Steam launch options (skip the start screen and the launcher)",
		Long: "With no flags, shows the game's launch options in each Steam account.\n\n" +
			"--skip-start-screen on|off adds or removes -skipStartScreen, which skips the 'press any key' screen. " +
			"--skip-launcher on|off adds or removes --launcher-skip, which starts the game without CD Projekt's launcher window. " +
			"Give both to change both with one Steam restart. " +
			"The rest of the options stay as they are. Steam keeps its own copy and writes it back when it closes, " +
			"so Steam must not be running: --close-steam closes it first, and --restart-steam starts it again " +
			"if it does not come back on its own (Game Mode restarts it by itself).",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			err := a.launchOptions(map[string]string{steam.SkipStartScreen: skip, steam.LauncherSkip: launcher}, closeSteam, restart)
			if err != nil && errLog != "" {
				_ = logview.AppendError(errLog, "Skip start screen", err.Error())
			}
			return err
		},
	}
	c.Flags().StringVar(&skip, "skip-start-screen", "", "on or off")
	c.Flags().StringVar(&launcher, "skip-launcher", "", "on or off")
	c.Flags().BoolVar(&closeSteam, "close-steam", false, "close Steam first if it is running")
	c.Flags().BoolVar(&restart, "restart-steam", false, "start Steam again afterwards if it does not restart itself")
	c.Flags().StringVar(&errLog, "error-log", "", "append a failure to this errors.log")
	_ = c.Flags().MarkHidden("error-log")
	return c
}

func (a *App) steamUserdata() (string, error) {
	if a.SteamUserdata != "" {
		return a.SteamUserdata, nil
	}
	home := a.Home
	if home == "" {
		var err error
		if home, err = os.UserHomeDir(); err != nil {
			return "", err
		}
	}
	return config.SteamUserdata(config.Host, home), nil
}

// launchOptions sets each launch flag given "on" or "off"; "" leaves it.
// With none given it shows the options.
func (a *App) launchOptions(want map[string]string, closeSteam, restart bool) error {
	userdata, err := a.steamUserdata()
	if err != nil {
		return err
	}
	files := steam.LocalConfigs(userdata)
	if len(files) == 0 {
		return fmt.Errorf("no Steam account found in %s. Start Steam and sign in once", userdata)
	}
	set := map[string]bool{}
	for flag, v := range want {
		switch v {
		case "":
		case "on", "off":
			set[flag] = v == "on"
		default:
			return fmt.Errorf("%s takes on or off", flagName[flag])
		}
	}
	if len(set) == 0 {
		for _, f := range files {
			opts, err := steam.ReadLaunchOptions(f)
			if err != nil {
				return err
			}
			if opts == "" {
				opts = "(none)"
			}
			a.say(fmt.Sprintf("Account %s: %s", filepath.Base(filepath.Dir(filepath.Dir(f))), opts))
		}
		return nil
	}
	type change struct{ path, opts string }
	var changes []change
	for _, f := range files {
		cur, err := steam.ReadLaunchOptions(f)
		if err != nil {
			return err
		}
		next := cur
		for _, flag := range sortedKeys(set) {
			next = steam.WithFlag(next, flag, set[flag])
		}
		if next != cur {
			changes = append(changes, change{f, next})
		}
	}
	if len(changes) == 0 {
		a.say("Already set. Nothing to change.")
		return nil
	}
	pids := a.SteamPIDs
	if pids == nil {
		pids = hostos.SteamPIDs
	}
	running := a.GameRunning
	if running == nil {
		running = hostos.GameRunning
	}
	before := pids()
	if len(before) > 0 {
		if !closeSteam {
			return errors.New("close Steam first: it is running, and it would overwrite the change when it closes. Or run this with --close-steam")
		}
		if running() {
			return errors.New("close Cyberpunk 2077 first: closing Steam would close the game")
		}
		a.say("Closing Steam...")
		_ = exec.Command("steam", "-shutdown").Start()
		if !waitGone(before, pids, 90*time.Second) {
			return errors.New("steam did not close within 90 seconds. Close it yourself, then try again")
		}
	}
	for _, c := range changes {
		if err := steam.WriteLaunchOptions(c.path, c.opts); err != nil {
			return err
		}
		shown := c.opts
		if shown == "" {
			shown = "(none)"
		}
		a.say(fmt.Sprintf("Account %s: %s", filepath.Base(filepath.Dir(filepath.Dir(c.path))), shown))
	}
	if len(before) > 0 && restart {
		deadline := time.Now().Add(15 * time.Second)
		for len(pids()) == 0 && time.Now().Before(deadline) {
			time.Sleep(time.Second)
		}
		if len(pids()) == 0 {
			a.say("Starting Steam...")
			cmd := exec.Command("steam")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			if err := cmd.Start(); err != nil {
				return fmt.Errorf("the change is saved, but Steam did not start: %w", err)
			}
			_ = cmd.Process.Release()
		}
	}
	for _, flag := range sortedKeys(set) {
		a.say(fmt.Sprintf("%s is %s from the next launch.", flagWord[flag], map[bool]string{true: "on", false: "off"}[set[flag]]))
	}
	return nil
}

var (
	flagName = map[string]string{steam.SkipStartScreen: "--skip-start-screen", steam.LauncherSkip: "--skip-launcher"}
	flagWord = map[string]string{steam.SkipStartScreen: "Skip start screen", steam.LauncherSkip: "Skip launcher"}
)

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
