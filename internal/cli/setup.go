package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/espresso20/cp2077/internal/doctor"
	"github.com/espresso20/cp2077/internal/setup"
	"github.com/espresso20/cp2077/internal/ui"
)

// setupCmd prints the setup checklist. --check exits 0 when every step is
// Done and 1 otherwise. Without --check the output is the same, with a note
// that the wizard is not built yet, and the exit code is 0.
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
	return c
}

// setupReport prints the steps as a table of badge, item and detail, then the
// numbered todo list of every step that is not Done.
func (a *App) setupReport(check bool) error {
	env := a.doctorEnv()
	runner := env.Runner
	if runner == nil {
		runner = doctor.ExecRunner{}
	}
	steps := setup.Steps(a.Paths, runner, env.SteamUserdata)
	th := a.theme()
	if !check {
		a.say("The interactive setup wizard is not built yet.")
	}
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

	if check && setup.Open(steps) > 0 {
		return &exitError{code: 1}
	}
	return nil
}
