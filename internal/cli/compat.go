package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/compat"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

// compatList is the works-on-Mac list in force. The command line only reads
// it: the built-in list and the copy the app last downloaded. It makes no request.
func (a *App) compatList() compat.List {
	svc := compat.NewService(a.Paths)
	svc.Offline = true
	return svc.List()
}

func (a *App) compatCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "compat [nexus id]",
		Short: "show the works-on-Mac list, or report a result",
		Long: "Shows what players reported when they ran Nexus mods on the Mac game through PatchWire. " +
			"With a Nexus id it shows that mod's entry. A listed result is what players reported, not a guarantee. " +
			"This command reads the list built into PatchWire and the copy the app last downloaded, and makes no request.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 0 {
				return a.compatShowAll()
			}
			id, err := strconv.Atoi(strings.TrimSpace(args[0]))
			if err != nil || id <= 0 {
				return fmt.Errorf("'%s' is not a Nexus id. Use the number in the mod's Nexus address, or patchwire compat report <slug> works|partly|broken", args[0])
			}
			return a.compatShowOne(id)
		},
	}
	c.AddCommand(a.compatReportCmd())
	return c
}

func (a *App) compatShowAll() error {
	l := a.compatList()
	a.say(fmt.Sprintf("Works-on-Mac list, updated %s: %d %s. These are results players reported, not a guarantee.",
		l.Updated, len(l.Mods), plural(len(l.Mods), "entry", "entries")))
	for _, e := range l.Mods {
		a.say(fmt.Sprintf("  %-8d %-24s %s", e.NexusID, e.Label(), e.Name))
		if e.Notes != "" {
			a.say("           " + e.Notes)
		}
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (a *App) compatShowOne(id int) error {
	e := a.compatList().Find(id)
	if e == nil {
		a.say(fmt.Sprintf("No result is listed for Nexus mod %d.", id))
		return nil
	}
	a.say(fmt.Sprintf("%s (Nexus mod %d)", e.Name, e.NexusID))
	a.say("  result:        " + e.Label())
	a.say("  game version:  " + e.GameVersion)
	if e.PatchwireVersion != "" {
		a.say("  PatchWire:     " + e.PatchwireVersion)
	}
	a.say("  tested:        " + e.Tested)
	if e.Notes != "" {
		a.say("  notes:         " + e.Notes)
	}
	a.say("This is what players reported, not a guarantee.")
	return nil
}

func (a *App) compatReportCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "report <slug> works|partly|broken",
		Short: "open a prefilled GitHub issue with your result for a downloaded mod",
		Long: "Builds a new GitHub issue for a downloaded mod, with its name, Nexus id, version, kind, the game version " +
			"and the PatchWire version filled in, and prints its address. After you confirm it opens the address in your browser. " +
			"It sends nothing: the report goes to GitHub only when you submit the issue there.",
		Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error { return a.compatReport(args[0], args[1], yes) },
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "open the browser without asking")
	return c
}

func (a *App) compatReport(slug, status string, yes bool) error {
	if !compat.ValidStatus(status) {
		return fmt.Errorf("'%s' is not a result. Say works, partly or broken", status)
	}
	cat, err := importer.Discover(a.Paths)
	if err != nil {
		return err
	}
	for _, m := range cat.Mods {
		if m.Name != slug {
			continue
		}
		rep, err := compat.ForMod(m, status, build.GameVersion(a.Paths), version.Version)
		if err != nil {
			return fmt.Errorf("can't report '%s': %w", slug, err)
		}
		u, err := compat.ReportURL(rep)
		if err != nil {
			return err
		}
		a.say(u)
		if !yes && !a.confirm("Open this in your browser? Nothing is sent until you submit the issue on GitHub. [y/N] ") {
			a.say("Not opened. Nothing was sent.")
			return nil
		}
		if a.Opener == nil {
			return errors.New("this build cannot open a browser. Copy the address above")
		}
		if err := a.Opener.Open(u); err != nil {
			return fmt.Errorf("could not open the browser: %w. Copy the address above", err)
		}
		a.say(compat.OpenedNote)
		return nil
	}
	return fmt.Errorf("no downloaded mod named '%s'. Only downloaded mods can be reported; see patchwire mods list", slug)
}
