package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
)

func (a *App) addCmd() *cobra.Command {
	var yes, scan bool
	var folder string
	c := &cobra.Command{
		Use:   "add <file>",
		Short: "install a mod you downloaded (zip, 7z or rar), or list the candidates in a folder",
		Long: "Inspect a mod download, say whether it can run on the unmodified Mac game, and install it after you confirm.\n" +
			"With --scan, list the mod downloads in a folder instead: the folder given, else your mods folder, else ~/Downloads.\n" +
			"With --folder, save the folder you keep mod downloads in as your mods folder.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("folder") {
				if len(args) != 0 || scan {
					return errors.New("--folder takes no file and can't be combined with --scan")
				}
				return a.setModsFolder(folder)
			}
			if scan {
				dir := a.Paths.ModsFolder
				if dir == "" {
					dir = importer.DefaultDownloads()
				}
				if len(args) == 1 {
					dir = config.ExpandHome(args[0])
				}
				return a.scanDownloads(dir)
			}
			if len(args) != 1 {
				return errors.New("say which file to add: patchwire add <file>, or patchwire add --scan [folder]")
			}
			return a.addFile(config.ExpandHome(args[0]), yes)
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "install without asking")
	c.Flags().BoolVar(&scan, "scan", false, "list the mod downloads in a folder (default: your mods folder, else ~/Downloads)")
	c.Flags().StringVar(&folder, "folder", "", "save the folder you keep mod downloads in as your mods folder")
	return c
}

// setModsFolder checks that dir is an existing folder and saves it as the
// mods folder.
func (a *App) setModsFolder(dir string) error {
	dir, err := filepath.Abs(config.ExpandHome(strings.TrimSpace(dir)))
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("%s does not exist", dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	if err := config.SaveModsFolder(a.Paths, dir); err != nil {
		return err
	}
	a.say("Mods folder set to " + dir + ".")
	return nil
}

func (a *App) addFile(file string, yes bool) error {
	im := importer.New(a.Paths)
	rep, err := im.Inspect(file)
	if err != nil {
		return err
	}
	a.printReport(rep)
	switch rep.Verdict {
	case importer.VerdictRefused:
		return &exitError{code: 1}
	case importer.VerdictInstalled:
		return nil
	case importer.VerdictOK, importer.VerdictUpdate:
	}
	if !yes && !a.confirm(fmt.Sprintf("Install %s? [y/N] ", rep.Name)) {
		a.say("Cancelled. Nothing was installed.")
		return nil
	}
	m, err := im.Install(file)
	if err != nil {
		return err
	}
	lead := "Slotted in."
	if rep.Verdict == importer.VerdictUpdate {
		lead = "Patched up."
	}
	if !m.Enabled {
		state := "off"
		if rep.Verdict == importer.VerdictUpdate {
			state = "still off"
		}
		a.say(fmt.Sprintf("%s '%s' is installed (%s). Turn it on with patchwire mods enable %s, then run patchwire build.", lead, m.Slug, state, m.Slug))
		return nil
	}
	a.say(fmt.Sprintf("%s '%s' is installed (on). It reaches the game on the next build: run patchwire build.", lead, m.Slug))
	return nil
}

// printReport writes what Inspect found, in plain sentences.
func (a *App) printReport(r importer.Report) {
	title := r.Name
	if r.Version != "" {
		title += " v" + r.Version
	}
	if r.NexusID != 0 {
		title += fmt.Sprintf(" (Nexus mod %d)", r.NexusID)
	}
	a.say(title)
	a.say(fmt.Sprintf("  file: %s", r.Filename))
	a.say(fmt.Sprintf("  kind: %s", r.Kind))
	switch r.Verdict {
	case importer.VerdictRefused:
		a.say("  Can't install this one:")
		for _, reason := range r.Reasons {
			a.say("  - " + reason)
		}
		return
	case importer.VerdictInstalled:
		a.say("  Already installed. Nothing to do.")
		return
	case importer.VerdictUpdate:
		a.say("  Update: " + strings.Join(r.Reasons, " "))
	case importer.VerdictOK:
		a.say("  Can be installed.")
	}
	if len(r.Requires) > 0 {
		a.say("  needs: " + strings.Join(r.Requires, ", "))
	}
	a.say(fmt.Sprintf("  %d file(s), %s once unpacked:", len(r.Files), humanSize(r.Size)))
	for _, f := range r.Files {
		a.say("    " + f.Dest)
	}
}

func humanSize(n int64) string {
	const k = 1024
	switch {
	case n < k:
		return fmt.Sprintf("%d B", n)
	case n < k*k:
		return fmt.Sprintf("%.1f KB", float64(n)/k)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(k*k))
}

func (a *App) scanDownloads(dir string) error {
	reps, err := importer.New(a.Paths).Scan(dir)
	if err != nil {
		return err
	}
	if len(reps) == 0 {
		a.say("Nothing that looks like a Nexus download in " + dir + ".")
		return nil
	}
	// note: plain lines, not a table, so a long file name is never cut and can be pasted into add.
	for _, r := range reps {
		name := r.Name
		if r.Version != "" {
			name += " v" + r.Version
		}
		a.say(filepath.Join(dir, r.Filename))
		a.say(fmt.Sprintf("    %s: %s", name, verdictWord(r.Verdict)))
		if r.Verdict == importer.VerdictRefused {
			for _, reason := range r.Reasons {
				a.say("    - " + reason)
			}
		}
	}
	a.say("Add one with: patchwire add <file>")
	return nil
}

func verdictWord(v importer.Verdict) string {
	switch v {
	case importer.VerdictOK:
		return "can install"
	case importer.VerdictUpdate:
		return "update available"
	case importer.VerdictInstalled:
		return "installed"
	}
	return "refused"
}

func (a *App) removeCmd() *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "remove <slug>",
		Short: "remove a downloaded mod",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			im := importer.New(a.Paths)
			slug := args[0]
			if !im.Has(slug) {
				return fmt.Errorf("no downloaded mod named '%s'. Only downloaded mods can be removed; see patchwire mods list", slug)
			}
			if !yes && !a.confirm(fmt.Sprintf("Remove '%s' and its files? [y/N] ", slug)) {
				a.say("Cancelled. Nothing was removed.")
				return nil
			}
			if err := im.Remove(slug); err != nil {
				return err
			}
			a.say(fmt.Sprintf("Jacked out. '%s' is removed. The game copy goes on the next build: run patchwire build.", slug))
			return nil
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "remove without asking")
	return c
}
