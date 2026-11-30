package cli

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

func (a *App) profileManager() *profiles.Manager {
	return (&tui.Real{P: a.Paths}).Profiles()
}

// printPlan lists what a plan changes, what it skips and what is missing.
func (a *App) printPlan(p profiles.Plan) {
	for _, c := range p.Changes {
		a.say("  " + c.Text)
	}
	for _, s := range p.Adjusted {
		a.say("  Adjusted: " + s)
	}
	for _, s := range p.Ignored {
		a.say("  Skipped: " + s)
	}
	for _, m := range p.Missing {
		line := fmt.Sprintf("  Not installed: %s", m.Name)
		if m.Version != "" {
			line += " " + m.Version
		}
		if m.URL != "" {
			line += ". Get it at " + m.URL
		}
		a.say(line)
	}
}

func (a *App) profileCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "profile",
		Short: "named sets of mods and settings: list, show, save, apply, export, import, undo",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return a.profileList() },
	}
	var yesSave, yesApply, yesExport, yesImport, yesUndo, yesDelete bool

	save := &cobra.Command{
		Use:   "save [name]",
		Short: "save the current setup as a profile, or into the active one with no name",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			m := a.profileManager()
			st, err := m.Status()
			if err != nil {
				return err
			}
			name := st.Active
			if len(args) == 1 {
				name = strings.TrimSpace(args[0])
			}
			if name == "" {
				return errors.New("no profile is active. Give a name: patchwire profile save <name>")
			}
			exists := false
			for _, p := range st.Profiles {
				if strings.EqualFold(p.Name, name) {
					exists, name = true, p.Name
				}
			}
			if !exists {
				p, err := m.SaveAs(name, "")
				if err != nil {
					return err
				}
				a.say("Saved the current setup as '" + p.Name + "'.")
				return nil
			}
			if !yesSave && !a.confirm(fmt.Sprintf("Replace the contents of '%s' with the current setup? [y/N] ", name)) {
				a.say("Cancelled. The profile was not changed.")
				return nil
			}
			if _, err := m.SaveInto(name); err != nil {
				return err
			}
			a.say("Saved the current setup into '" + name + "'.")
			return nil
		},
	}
	save.Flags().BoolVar(&yesSave, "yes", false, "answer yes to the question")

	apply := &cobra.Command{
		Use:   "apply <name>",
		Short: "set mods and settings to match a profile (it does not build)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			m := a.profileManager()
			plan, err := m.Preview(args[0])
			if err != nil {
				return err
			}
			a.say(plan.Summary())
			a.printPlan(plan)
			if len(plan.Changes) > 0 && !yesApply && !a.confirm("Apply '"+strings.TrimSpace(args[0])+"'? [y/N] ") {
				a.say("Cancelled. Nothing was changed.")
				return nil
			}
			plan, err = m.Apply(args[0])
			if err != nil {
				return err
			}
			a.say("Applied '" + strings.TrimSpace(args[0]) + "'. " + plan.Summary())
			return nil
		},
	}
	apply.Flags().BoolVar(&yesApply, "yes", false, "answer yes to the question")

	export := &cobra.Command{
		Use:   "export <name> <file>",
		Short: "write a profile to a " + profiles.Extension + " file you can share",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			file := args[1]
			if !strings.HasSuffix(strings.ToLower(file), profiles.Extension) {
				file += profiles.Extension
			}
			if _, err := os.Stat(file); err == nil && !yesExport && !a.confirm(file+" exists. Replace it? [y/N] ") {
				a.say("Cancelled. The file was not changed.")
				return nil
			}
			if err := a.profileManager().Export(args[0], file); err != nil {
				return err
			}
			a.say("Wrote " + saves.Tilde(file) + ". It lists mod names, versions, Nexus ids and settings, and holds no mod files.")
			return nil
		},
	}
	export.Flags().BoolVar(&yesExport, "yes", false, "answer yes to the question")

	imp := &cobra.Command{
		Use:   "import <file>",
		Short: "save a " + profiles.Extension + " file as a profile (it is not applied)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			m := a.profileManager()
			pv, err := m.PreviewImport(args[0])
			if err != nil {
				return err
			}
			a.say("Profile: " + pv.Name)
			if pv.Renamed {
				a.say("The name in the file is taken or not allowed, so it is saved under this one.")
			}
			if pv.Note != "" {
				a.say("Note: " + pv.Note)
			}
			a.say(pv.Plan.Summary())
			a.printPlan(pv.Plan)
			if !yesImport && !a.confirm("Save it as a profile? It is not applied. [y/N] ") {
				a.say("Cancelled. Nothing was saved.")
				return nil
			}
			p, err := m.Import(args[0])
			if err != nil {
				return err
			}
			a.say("Saved '" + p.Name + "'. Apply it with: patchwire profile apply \"" + p.Name + "\"")
			return nil
		},
	}
	imp.Flags().BoolVar(&yesImport, "yes", false, "answer yes to the question")

	undo := &cobra.Command{
		Use:   "undo",
		Short: "go back to the setup of the last successful build (it does not build)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			m := a.profileManager()
			last, err := profiles.LastWorking(a.Paths)
			if err != nil {
				return err
			}
			if last == nil {
				return errors.New("there is no last working build yet. One is kept after a build succeeds")
			}
			cat, err := (&tui.Real{P: a.Paths}).Catalog()
			if err != nil {
				return err
			}
			plan, _ := profiles.Make(cat, *last)
			a.say(plan.Summary())
			a.printPlan(plan)
			if len(plan.Changes) > 0 && !yesUndo && !a.confirm("Go back to the last working build? [y/N] ") {
				a.say("Cancelled. Nothing was changed.")
				return nil
			}
			plan, err = m.Undo()
			if err != nil {
				return err
			}
			a.say("Went back to the last working build. " + plan.Summary())
			return nil
		},
	}
	undo.Flags().BoolVar(&yesUndo, "yes", false, "answer yes to the question")

	del := &cobra.Command{
		Use:   "delete <name>",
		Short: "delete a profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if !yesDelete && !a.confirm("Delete profile '"+strings.TrimSpace(args[0])+"'? This cannot be undone. [y/N] ") {
				a.say("Cancelled. The profile was kept.")
				return nil
			}
			if err := a.profileManager().Delete(args[0]); err != nil {
				return err
			}
			a.say("Deleted '" + strings.TrimSpace(args[0]) + "'.")
			return nil
		},
	}
	del.Flags().BoolVar(&yesDelete, "yes", false, "answer yes to the question")

	c.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "list profiles",
			Args:  cobra.NoArgs,
			RunE:  func(*cobra.Command, []string) error { return a.profileList() },
		},
		&cobra.Command{
			Use:   "show <name>",
			Short: "show what a profile holds and what applying it would change",
			Args:  cobra.ExactArgs(1),
			RunE:  func(_ *cobra.Command, args []string) error { return a.profileShow(args[0]) },
		},
		save, apply, export, imp, undo, del,
	)
	return c
}

func sortedIDs(m map[string]profiles.ModEntry) []string {
	out := make([]string, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (a *App) profileList() error {
	st, err := a.profileManager().Status()
	if err != nil {
		return err
	}
	if len(st.Profiles) == 0 {
		a.say("No profiles yet. Run: patchwire profile save <name>")
	}
	for _, p := range st.Profiles {
		on := 0
		for _, e := range p.Mods {
			if e.Enabled {
				on++
			}
		}
		mark := " "
		suffix := ""
		if strings.EqualFold(p.Name, st.Active) {
			mark = "*"
			if st.Edited {
				suffix = "  (edited)"
			}
		}
		a.say(fmt.Sprintf("%s %-40s  %d of %d mods on%s", mark, p.Name, on, len(p.Mods), suffix))
	}
	if st.CanUndo {
		a.say("A last working build is kept. Go back to it with: patchwire profile undo")
	}
	return nil
}

func (a *App) profileShow(name string) error {
	m := a.profileManager()
	p, err := profiles.ForPaths(a.Paths).Get(name)
	if err != nil {
		return err
	}
	a.say("Profile: " + p.Name)
	if p.Note != "" {
		a.say("Note: " + p.Note)
	}
	a.say("Saved: " + p.Updated)
	for _, id := range sortedIDs(p.Mods) {
		e := p.Mods[id]
		state := "off"
		if e.Enabled {
			state = "on"
		}
		line := fmt.Sprintf("  %-24s %s", id, state)
		if e.Downloaded {
			line += "  (downloaded"
			if e.Version != "" {
				line += " " + e.Version
			}
			line += ")"
		}
		a.say(line)
	}
	plan, err := m.Preview(name)
	if err != nil {
		return err
	}
	a.say("")
	a.say("Applying it now: " + plan.Summary())
	a.printPlan(plan)
	return nil
}
