package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/steam"
)

func (a *App) addToSteamCmd() *cobra.Command {
	var app string
	var closeSteam bool
	c := &cobra.Command{
		Use:   "add-to-steam",
		Short: "add the PatchWire app to your Steam library, for Game Mode (Linux)",
		Long: "Adds the PatchWire desktop app to Steam as a non-Steam game, with its library art, so it opens " +
			"from Game Mode on a handheld and works with the controller. Run it again after moving the app; it " +
			"updates the entry rather than adding a second one.\n\n" +
			"Steam keeps its own copy of the list and writes it back when it closes, so Steam must not be running. " +
			"--close-steam closes it first (Steam then starts again on its own in Game Mode).",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return a.addToSteam(app, closeSteam) },
	}
	c.Flags().StringVar(&app, "app", "", "the patchwire-app program (default: beside patchwire, or on PATH)")
	c.Flags().BoolVar(&closeSteam, "close-steam", false, "close Steam first if it is running")
	return c
}

func (a *App) findDesktopApp(flag string) (string, error) {
	if flag != "" {
		abs, err := filepath.Abs(flag)
		if err != nil {
			return "", err
		}
		if st, err := os.Stat(abs); err != nil || st.IsDir() {
			return "", fmt.Errorf("no program at %s", abs)
		}
		return abs, nil
	}
	if exe, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(exe), "patchwire-app")
		if st, err := os.Stat(beside); err == nil && !st.IsDir() {
			return beside, nil
		}
	}
	if p, err := exec.LookPath("patchwire-app"); err == nil {
		return filepath.Abs(p)
	}
	return "", errors.New("patchwire-app was not found beside patchwire or on PATH. Install it, or give its path with --app")
}

func (a *App) addToSteam(appFlag string, closeSteam bool) error {
	if config.Host != config.Linux {
		return errors.New("add-to-steam is for Linux. On macOS, open PatchWire from Applications")
	}
	app, err := a.findDesktopApp(appFlag)
	if err != nil {
		return err
	}
	home := a.Home
	if home == "" {
		if home, err = os.UserHomeDir(); err != nil {
			return err
		}
	}
	userdata := a.SteamUserdata
	if userdata == "" {
		userdata = config.SteamUserdata(config.Host, home)
	}
	users := steam.UserConfigDirs(userdata)
	if len(users) == 0 {
		return fmt.Errorf("no Steam account found in %s. Start Steam and sign in once, then run this again", userdata)
	}
	pids := a.SteamPIDs
	if pids == nil {
		pids = hostos.SteamPIDs
	}
	if before := pids(); len(before) > 0 {
		if !closeSteam {
			return errors.New("close Steam first: it is running, and it would overwrite the change when it closes. " +
				"Exit Steam (Steam menu > Exit in Desktop Mode) and run this again, or run: patchwire add-to-steam --close-steam")
		}
		a.say("Closing Steam...")
		_ = exec.Command("steam", "-shutdown").Start()
		// Game Mode starts Steam again within seconds, so wait for these
		// processes to end, not for Steam to be gone, and write at once: the
		// new Steam reads the list as it starts.
		if !waitGone(before, pids, 90*time.Second) {
			return errors.New("steam did not close within 90 seconds. Close it yourself, then run this again")
		}
	}
	icon := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "patchwire.png")
	s := steam.Shortcut{Name: "PatchWire", Exe: app, StartDir: filepath.Dir(app), Icon: icon}
	for _, cfg := range users {
		id, added, err := steam.AddShortcut(filepath.Join(cfg, "shortcuts.vdf"), s)
		if err != nil {
			return err
		}
		if err := steam.WriteArt(cfg, id, icon); err != nil {
			return err
		}
		verb := "Updated"
		if added {
			verb = "Added"
		}
		a.say(fmt.Sprintf("%s PatchWire in Steam account %s (shortcut %s).", verb, filepath.Base(filepath.Dir(cfg)), strconv.FormatUint(uint64(id), 10)))
	}
	if err := writeDesktopEntry(home, app, icon); err != nil {
		a.say(fmt.Sprintf("WARN could not add the desktop menu entry: %v", err))
	}
	a.say("Start Steam (or switch to Game Mode). PatchWire is in your library under Non-Steam.")
	return nil
}

// writeDesktopEntry puts PatchWire in the Desktop Mode application menu.
func writeDesktopEntry(home, app, icon string) error {
	dir := filepath.Join(home, ".local", "share", "applications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body := "[Desktop Entry]\nType=Application\nName=PatchWire\nComment=Mod manager for Cyberpunk 2077\n" +
		"Exec=" + strconv.Quote(app) + "\nIcon=" + icon + "\nTerminal=false\nCategories=Game;Utility;\nStartupWMClass=patchwire\n"
	return os.WriteFile(filepath.Join(dir, "patchwire.desktop"), []byte(body), 0o644)
}

// waitGone waits until none of the processes in before is listed.
func waitGone(before []string, pids func() []string, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for {
		now := map[string]bool{}
		for _, p := range pids() {
			now[p] = true
		}
		alive := false
		for _, p := range before {
			alive = alive || now[p]
		}
		if !alive {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(150 * time.Millisecond)
	}
}
