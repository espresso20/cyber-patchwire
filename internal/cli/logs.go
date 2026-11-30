package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/logview"
	"github.com/espresso20/cyber-patchwire/internal/saves"
)

func (a *App) logsCmd() *cobra.Command {
	var lines int
	var file string
	c := &cobra.Command{
		Use:   "logs [activity|builds|redscript|crashes]",
		Short: "read PatchWire's logs, the build logs, the redscript log and the game's crash reports",
		Long: "With no source, lists each log folder and its files.\n" +
			"With a source, prints the last --lines lines of its newest file (the first lines for a crash report).\n" +
			"--lines 0 prints the whole file. --file picks another file from the list.",
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: logview.IDs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				if file != "" || cmd.Flags().Changed("lines") {
					return fmt.Errorf("--file and --lines need a source: %s", strings.Join(logview.IDs, ", "))
				}
				a.logsList()
				return nil
			}
			source := args[0]
			known := false
			for _, id := range logview.IDs {
				known = known || id == source
			}
			if !known {
				return fmt.Errorf("unknown log %q. Choose one of: %s", source, strings.Join(logview.IDs, ", "))
			}
			n := lines
			if !cmd.Flags().Changed("lines") {
				n = logview.DefaultLines
				if source == logview.Crashes {
					n = logview.CrashLines
				}
			}
			return a.logsShow(source, file, n)
		},
	}
	c.Flags().IntVar(&lines, "lines", logview.DefaultLines, "how many lines to print, 0 for all (default 200 for crashes)")
	c.Flags().StringVar(&file, "file", "", "a file from the list, newest by default")
	return c
}

func (a *App) logsList() {
	for _, s := range logview.Sources(a.Paths) {
		a.say(fmt.Sprintf("%s  %s", s.ID, saves.Tilde(s.Dir)))
		switch {
		case !s.Exists:
			a.say("  " + noFolderText(s.ID))
		case len(s.Files) == 0:
			a.say("  " + noFilesText(s.ID))
		}
		for _, f := range s.Files {
			a.say(fmt.Sprintf("  %s  %s  %s", f.Name, saves.FormatBytes(f.Size), f.Modified.Format("2006-01-02 15:04")))
		}
	}
}

func noFolderText(id string) string {
	if id == logview.Redscript {
		return "No game log folder yet. The game creates r6/logs the first time it runs with redscript."
	}
	return "This folder does not exist yet."
}

func noFilesText(id string) string {
	switch id {
	case logview.Activity:
		return "Nothing recorded yet."
	case logview.Builds:
		return "No build logs yet. They appear after the first build."
	case logview.Redscript:
		return "No redscript log yet. It appears after a build or a launch."
	}
	return "No crash reports for Cyberpunk 2077."
}

func (a *App) logsShow(source, file string, lines int) error {
	r, err := logview.Read(a.Paths, source, file, lines)
	if err != nil {
		return err
	}
	if r.Path == "" {
		for _, s := range logview.Sources(a.Paths) {
			if s.ID == source && !s.Exists {
				a.say(noFolderText(source))
				return nil
			}
		}
		a.say(noFilesText(source))
		return nil
	}
	head := saves.Tilde(r.Path)
	if r.Cut {
		which := "last"
		if source == logview.Crashes {
			which = "first"
		}
		head += fmt.Sprintf(" (%s %d of %d lines; use --lines 0 for all)", which, len(r.Lines), r.Total)
	}
	a.say(head)
	for _, f := range r.Facts {
		a.say(f.Label + ": " + f.Value)
	}
	for _, l := range r.Lines {
		a.say(l.Text)
	}
	return nil
}
