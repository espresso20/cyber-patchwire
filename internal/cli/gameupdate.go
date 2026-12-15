package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

func (a *App) setupGameUpdateCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "game-update",
		Short: "update PatchWire for a new game version: check redscript, refresh the stock backup, rebuild",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return a.gameUpdate(yes)
		},
	}
	c.Flags().BoolVar(&yes, "yes", false, "answer yes to every question")
	return c
}

// ask is confirm, or yes when --yes was given.
func (a *App) ask(yes bool, question string) bool {
	return yes || a.confirm(question)
}

// gameUpdate walks the three steps after a game update, asking before each.
func (a *App) gameUpdate(yes bool) error {
	st, err := state.Load(a.Paths.StateFile)
	if err != nil {
		return err
	}
	pend := build.PendingGameUpdate(a.Paths, st)
	if pend == nil {
		a.say("The game version matches the last build. Nothing to do.")
		return nil
	}
	a.say(fmt.Sprintf("Cyberpunk updated to %s (was %s). Builds are paused until these steps are done.", pend.New, pend.Old))
	if err := build.RecordGameUpdate(a.Paths, st, a.say); err != nil {
		a.say("Carrying on without a save backup: " + err.Error())
	}
	if _, ok := setup.KnownRedscript[pend.New]; !ok {
		a.say(fmt.Sprintf("Only %s is tested. The mods may still work. If the game crashes, run patchwire doctor crash.", setup.TestedVersions[0]))
	}

	a.say("")
	a.say("1. Check redscript")
	latest := a.Latest
	if latest == nil {
		latest = setup.GitHubLatest(setup.LatestReleaseURL)
	}
	chk := setup.CheckRedscript(pend.New, game.InstalledRedscript(a.Paths), latest)
	a.say(chk.Message)
	switch {
	case chk.CanInstall:
		rel := a.Release
		if rel.URL == "" {
			rel = setup.PinnedRelease()
		}
		tools := filepath.Join(a.Paths.GameDir, "engine", "tools")
		if a.ask(yes, fmt.Sprintf("Download redscript %s from GitHub and install it into %s? [y/N] ", rel.Version, tools)) {
			dl := a.Downloader
			if dl == nil {
				dl = setup.HTTPDownloader{}
			}
			if err := setup.InstallRedscript(a.Paths, rel, dl, a.setupRunner(), a.say); err != nil {
				return err
			}
		}
	case chk.Release != "":
		a.say("Release page: " + chk.Release)
	}

	a.say("")
	a.say("2. Refresh the stock backup")
	if pend.Stock != "" {
		a.say("Already done for this game version.")
	} else {
		a.say("The stock backup holds the game's original scripts. If the update replaced them, PatchWire keeps the old backup and takes the new files. If the update left them alone, the old backup stays.")
		if !a.ask(yes, "Refresh the stock backup now? [y/N] ") {
			a.say("Nothing changed. Builds stay paused.")
			return nil
		}
		st, err = state.Load(a.Paths.StateFile)
		if err != nil {
			return err
		}
		if _, err := build.RefreshStock(a.Paths, st, a.say); err != nil {
			return err
		}
	}

	a.say("")
	a.say("3. Rebuild")
	if !a.ask(yes, "Build your mods against the new game now? [y/N] ") {
		a.say("Nothing built. Run patchwire build when you are ready.")
		return nil
	}
	res, err := build.Run(a.Paths, a.buildOptions(true, false))
	if err != nil {
		return err
	}
	a.buildPanel(res)
	if res.Status == "failed" {
		return &exitError{code: 1}
	}
	return nil
}
