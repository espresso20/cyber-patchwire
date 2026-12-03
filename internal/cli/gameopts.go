package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/usersettings"
)

func (a *App) gameCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "game",
		Short: "change options in the game's own settings",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	c.AddCommand(a.gameNudityCmd())
	return c
}

func (a *App) gameNudityCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "nudity [censor|uncensor]",
		Short: "show or set the game's censor nudity option",
		Long: "With no argument, prints censored or uncensored.\n" +
			"censor or uncensor changes the option in the game's UserSettings.json. It is the same\n" +
			"option as Settings > Gameplay in the game. Quit the game first: it overwrites the file\n" +
			"when it quits. The old file is copied to backups/usersettings first.",
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: []string{"censor", "uncensor"},
		RunE: func(_ *cobra.Command, args []string) error {
			current, err := usersettings.ReadCensorNudity(a.Paths.UserData)
			if err != nil {
				return err
			}
			if len(args) == 0 {
				a.say(nudityWord(current))
				return nil
			}
			var want bool
			switch args[0] {
			case "censor":
				want = true
			case "uncensor":
				want = false
			default:
				return fmt.Errorf("unknown choice %q. Use censor or uncensor", args[0])
			}
			o := usersettings.Options{Running: a.SavesRunning}
			if err := o.SetCensorNudity(a.Paths.UserData, a.Paths.Repo, want); err != nil {
				return err
			}
			if current == want {
				a.say("Already " + nudityWord(want) + ". Nothing changed.")
				return nil
			}
			if err := actionlog.Record(a.Paths.ToolLog, "game nudity "+args[0], "ok", nil); err != nil {
				return err
			}
			a.say("Nudity is now " + nudityWord(want) + ".")
			return nil
		},
	}
}

func nudityWord(censored bool) string {
	if censored {
		return "censored"
	}
	return "uncensored"
}
