package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/importer"
)

func (a *App) frameworksCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "frameworks",
		Short: "install and check Cyber Engine Tweaks, RED4ext and the other modding frameworks (Linux)",
		Long: "Frameworks run on the Windows game, which Linux plays through Proton: " + strings.Join(frameworks.Names(), ", ") + ".\n" +
			"Each comes from its project's latest GitHub release, checked against the sha256 GitHub publishes. " +
			"PatchWire records every file it installs, so remove deletes exactly those.\n" +
			"With no subcommand it lists them.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return a.frameworksStatus() },
	}
	var yes bool
	install := &cobra.Command{
		Use:   "install [name...]",
		Short: "install frameworks, and the ones they need (no names: the ones your mods need)",
		RunE: func(_ *cobra.Command, args []string) error {
			return a.frameworksInstall(args, yes, false)
		},
	}
	install.Flags().BoolVar(&yes, "yes", false, "install without asking")
	update := &cobra.Command{
		Use:   "update",
		Short: "move every framework PatchWire installed to its latest release",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return a.frameworksInstall(nil, yes, true)
		},
	}
	update.Flags().BoolVar(&yes, "yes", false, "update without asking")
	remove := &cobra.Command{
		Use:   "remove <name>",
		Short: "delete the files PatchWire installed for a framework",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			f, ok := frameworks.Find(args[0])
			if !ok {
				return fmt.Errorf("'%s' is not a framework. Known: %s", args[0], strings.Join(frameworks.Names(), ", "))
			}
			if err := a.frameworksGuard(); err != nil {
				return err
			}
			if !yes && !a.confirm(fmt.Sprintf("Remove %s from the game? [y/N] ", f.Title)) {
				a.say("Nothing changed.")
				return nil
			}
			return frameworks.Remove(a.Paths, f, a.say)
		},
	}
	remove.Flags().BoolVar(&yes, "yes", false, "remove without asking")
	check := &cobra.Command{
		Use:   "check",
		Short: "check that the installed frameworks can start under Proton, and that your mods have theirs",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return a.frameworksCheck() },
	}
	fix := &cobra.Command{
		Use:   "fix",
		Short: "tell Proton to load the game's own DLLs, so Cyber Engine Tweaks and RED4ext start",
		Long: "Sets native DLL overrides for version.dll (Cyber Engine Tweaks) and winmm.dll (RED4ext) in the game's " +
			"Proton prefix (user.reg, backed up first), so no launch option is needed. The game must be closed. " +
			"install does this by itself.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := a.frameworksGuard(); err != nil {
				return err
			}
			a.fixLoaders()
			return a.frameworksCheck()
		},
	}
	c.AddCommand(install, update, remove, check, fix)
	return c
}

// frameworksGuard refuses on macOS and while the game runs.
func (a *App) frameworksGuard() error {
	if !frameworks.Supported(a.Paths) {
		return errors.New("frameworks run on the Windows game only (Linux, through Proton). The macOS game cannot load them")
	}
	running := a.GameRunning
	if running == nil {
		running = hostos.GameRunning
	}
	if running() {
		return errors.New("the game is running. Quit it first")
	}
	return nil
}

func (a *App) frameworkSource() frameworks.Source {
	if a.Frameworks != nil {
		return a.Frameworks
	}
	return frameworks.GitHub{}
}

func (a *App) frameworksStatus() error {
	if !frameworks.Supported(a.Paths) {
		a.say("Frameworks run on the Windows game only (Linux, through Proton). Nothing to show on " + config.Host.Label() + ".")
		return nil
	}
	list, err := frameworks.Statuses(a.Paths)
	if err != nil {
		return err
	}
	for _, s := range list {
		state := "not installed"
		switch {
		case s.Present && s.Version != "":
			state = s.Version + " (installed by PatchWire)"
		case s.Present:
			state = "installed (not by PatchWire)"
		}
		a.say(fmt.Sprintf("%-13s %-22s %s", s.Name, s.Title, state))
	}
	return nil
}

// frameworksInstall installs the named frameworks with their dependencies.
// With no names it installs what the downloaded mods need; with update it
// moves every PatchWire-installed framework forward.
func (a *App) frameworksInstall(names []string, yes, update bool) error {
	if err := a.frameworksGuard(); err != nil {
		return err
	}
	var want []string
	switch {
	case update:
		recs, err := frameworks.Records(a.Paths)
		if err != nil {
			return err
		}
		for _, n := range frameworks.Names() {
			if _, ok := recs[n]; ok {
				want = append(want, n)
			}
		}
		if len(want) == 0 {
			a.say("PatchWire has installed no frameworks yet. Run: patchwire frameworks install <name>")
			return nil
		}
	case len(names) > 0:
		for _, n := range names {
			if _, ok := frameworks.Find(n); !ok {
				return fmt.Errorf("'%s' is not a framework. Known: %s", n, strings.Join(frameworks.Names(), ", "))
			}
		}
		want = withNeeds(names)
	default:
		cat, err := importer.Discover(a.Paths)
		if err != nil {
			return err
		}
		var needed []string
		for _, m := range cat.Mods {
			needed = append(needed, m.Requires...)
		}
		want = frameworks.Missing(a.Paths, needed)
		if len(want) == 0 {
			a.say("Your mods have every framework they need.")
			return nil
		}
	}
	titles := make([]string, len(want))
	for i, n := range want {
		f, _ := frameworks.Find(n)
		titles[i] = f.Title
	}
	verb := "Install"
	if update {
		verb = "Update"
	}
	if !yes && !a.confirm(fmt.Sprintf("%s %s from GitHub into %s? [y/N] ", verb, strings.Join(titles, ", "), a.Paths.GameDir)) {
		a.say("Nothing changed.")
		return nil
	}
	src := a.frameworkSource()
	for _, n := range want {
		f, _ := frameworks.Find(n)
		if _, err := frameworks.Install(a.Paths, f, src, a.say); err != nil {
			return fmt.Errorf("%s: %w", f.Title, err)
		}
	}
	a.fixLoaders()
	return a.frameworksCheck()
}

// fixLoaders sets the prefix DLL overrides the installed frameworks need.
func (a *App) fixLoaders() {
	fixed, err := frameworks.FixLoaders(a.Paths)
	if err != nil {
		a.say("WARN could not set Proton's DLL overrides: " + err.Error())
		return
	}
	for _, d := range fixed {
		a.say("Proton now loads the game's own " + d + ".dll.")
	}
}

// withNeeds adds the frameworks names need, in install order.
func withNeeds(names []string) []string {
	want := map[string]bool{}
	var add func(string)
	add = func(n string) {
		if want[n] {
			return
		}
		want[n] = true
		if f, ok := frameworks.Find(n); ok {
			for _, d := range f.Needs {
				add(d)
			}
		}
	}
	for _, n := range names {
		add(n)
	}
	var out []string
	for _, n := range frameworks.Names() {
		if want[n] {
			out = append(out, n)
		}
	}
	return out
}

func (a *App) frameworksCheck() error {
	if !frameworks.Supported(a.Paths) {
		a.say("Frameworks run on the Windows game only (Linux, through Proton).")
		return nil
	}
	home, _ := os.UserHomeDir()
	userdata := a.SteamUserdata
	if userdata == "" {
		userdata = config.SteamUserdata(config.Host, home)
	}
	problems := frameworks.LoaderProblems(a.Paths, doctor.LaunchOptions(userdata))
	if cat, err := importer.Discover(a.Paths); err == nil {
		for _, m := range cat.Mods {
			if missing := frameworks.Missing(a.Paths, m.Requires); len(missing) > 0 {
				problems = append(problems, fmt.Sprintf("'%s' needs %s. Run: patchwire frameworks install %s",
					m.Name, strings.Join(missing, ", "), strings.Join(missing, " ")))
			}
		}
	}
	if len(problems) == 0 {
		a.say("Frameworks: OK.")
		return nil
	}
	for _, p := range problems {
		a.say("WARN " + p)
	}
	return nil
}
