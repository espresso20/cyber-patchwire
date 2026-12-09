package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// wizardHint is printed after the checklist when --check is not given. Bare
// setup in a terminal opens the wizard instead and never reaches this line
// (see cmd/patchwire).
const wizardHint = "Run patchwire setup in a terminal for the interactive wizard."

// setupCmd prints the setup checklist. --check exits 0 when every step is
// Done and 1 otherwise. Without --check the output is the same, with the
// wizard hint, and the exit code is 0. The subcommands do one setup job each.
func (a *App) setupCmd() *cobra.Command {
	var check bool
	c := &cobra.Command{
		Use:   "setup",
		Short: "checklist of what is ready and what is still to do",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return a.setupReport(check)
		},
	}
	c.Flags().BoolVar(&check, "check", false, "print the checklist; exit 0 when all done, 1 otherwise")
	c.AddCommand(a.setupFindGameCmd(), a.setupSetGameCmd(), a.setupInstallRedscriptCmd(), a.setupGameUpdateCmd())
	return c
}

func (a *App) setupFindGameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "find-game",
		Short: "look for the game in Steam, Applications and GOG folders",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			home := a.homeDir()
			libs, err := setup.SteamLibraries(home)
			if err != nil {
				return err
			}
			found := setup.FindGamesIn(home, a.applicationsDir(), libs)
			if len(found) == 0 {
				_, _ = fmt.Fprintln(a.Err, "No game folder found.")
				return &exitError{code: 1}
			}
			for _, c := range found {
				a.say(fmt.Sprintf("%s  %s  %s", c.Path, c.Source, c.Version))
			}
			return nil
		},
	}
}

func (a *App) setupSetGameCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set-game <dir>",
		Short: "save the game folder to config.local.json",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			dir, err := filepath.Abs(config.ExpandHome(args[0]))
			if err != nil {
				return err
			}
			if err := setup.ValidGameDir(dir); err != nil {
				return err
			}
			if err := setup.SaveGameDir(a.Paths.Repo, dir); err != nil {
				return err
			}
			a.say(dir)
			return nil
		},
	}
}

func (a *App) setupInstallRedscriptCmd() *cobra.Command {
	var yes bool
	var from string
	c := &cobra.Command{
		Use:   "install-redscript",
		Short: "download the pinned redscript from GitHub and install it into the game",
		Long: "Download the pinned redscript build from GitHub and install scc and its library into the game's engine/tools.\n" +
			"--from installs a build you made instead: a folder holding scc and the library (such as redscript's target/release), or a release-style zip.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			// The game folder must already be the game: the install would
			// otherwise create engine/tools inside an empty folder.
			if err := setup.ValidGameDir(a.Paths.GameDir); err != nil {
				return err
			}
			if from != "" {
				from = config.ExpandHome(from)
				question := fmt.Sprintf("Install scc and %s from %s into %s? [y/N] ", filepath.Base(a.Paths.Dylib), from, filepath.Dir(a.Paths.SCC))
				if !yes && !a.confirm(question) {
					a.say("Nothing changed.")
					return nil
				}
				return setup.InstallRedscriptFrom(a.Paths, from, a.setupRunner(), a.say)
			}
			rel := a.Release
			if rel.URL == "" {
				rel = setup.PinnedRelease()
			}
			tools := filepath.Join(a.Paths.GameDir, "engine", "tools")
			question := fmt.Sprintf("Download redscript %s from GitHub and install it into %s? [y/N] ", rel.Version, tools)
			if !yes && !a.confirm(question) {
				a.say("Nothing changed.")
				return nil
			}
			dl := a.Downloader
			if dl == nil {
				dl = setup.HTTPDownloader{}
			}
			return setup.InstallRedscript(a.Paths, rel, dl, a.setupRunner(), a.say)
		},
	}
	c.Flags().BoolVar(&yes, "yes", false, "install without asking")
	c.Flags().StringVar(&from, "from", "", "install from a local redscript build (folder or zip) instead of downloading")
	return c
}

// setupRunner is the doctor Runner, the real one unless a test replaced it.
func (a *App) setupRunner() doctor.Runner {
	if a.Runner != nil {
		return a.Runner
	}
	return doctor.ExecRunner{}
}

func (a *App) homeDir() string {
	if a.Home != "" {
		return a.Home
	}
	home, _ := os.UserHomeDir()
	return home
}

func (a *App) applicationsDir() string {
	if a.Applications != "" {
		return a.Applications
	}
	return "/Applications"
}

// setupReport prints the steps as a table of badge, item and detail, then the
// numbered todo list of every step that is not Done.
func (a *App) setupReport(check bool) error {
	env := a.doctorEnv()
	steps := setup.Steps(a.Paths, a.setupRunner(), env.SteamUserdata)
	th := a.theme()
	var rows [][]string
	for _, s := range steps {
		rows = append(rows, []string{setup.Badge(th, s.State), s.Title, s.Detail})
	}
	a.say(th.Table([]string{"STATUS", "ITEM", "DETAIL"}, rows))

	for _, s := range steps {
		if s.State == setup.Done || len(s.Todo) == 0 {
			continue
		}
		a.say("")
		a.say(th.Bold(ui.Primary, s.Title))
		for i, item := range s.Todo {
			a.say(fmt.Sprintf("  %d. %s", i+1, item))
		}
	}

	if !check {
		a.say("")
		a.say(wizardHint)
	}
	if check && setup.Open(steps) > 0 {
		return &exitError{code: 1}
	}
	return nil
}
