package cli

import (
	"fmt"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/notes"
	"github.com/spf13/cobra"
)

// noteCmd reads or sets the note on a mod. With no text it prints the note.
// With text, the words are joined into the note; an empty text clears it.
func (a *App) noteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "note <mod> [text]",
		Short: "show or set the note on a mod; an empty text clears it",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if _, err := a.findMod(args[0]); err != nil {
				return err
			}
			s, err := notes.Load(a.Paths.ModNotesFile)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				if note := s.Get(args[0]).Note; note != "" {
					a.say(note)
				} else {
					a.say(fmt.Sprintf("No note on '%s'.", args[0]))
				}
				return nil
			}
			note, err := s.SetNote(args[0], strings.Join(args[1:], " "))
			if err != nil {
				return err
			}
			if err := s.Save(a.Paths.ModNotesFile); err != nil {
				return err
			}
			if note == "" {
				a.say(fmt.Sprintf("Note cleared on '%s'.", args[0]))
			} else {
				a.say(fmt.Sprintf("Note saved on '%s'.", args[0]))
			}
			return actionlog.Record(a.Paths.ToolLog, "mods note "+args[0], "ok", []string{a.Paths.ModNotesFile})
		},
	}
}

// tagCmd lists the tags on a mod, or adds or removes one.
func (a *App) tagCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "tag <mod> [add|remove <tag>]",
		Short: "list the tags on a mod, or add or remove one",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if _, err := a.findMod(args[0]); err != nil {
				return err
			}
			s, err := notes.Load(a.Paths.ModNotesFile)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				if tags := s.Get(args[0]).Tags; len(tags) > 0 {
					a.say(strings.Join(tags, ", "))
				} else {
					a.say(fmt.Sprintf("No tags on '%s'.", args[0]))
				}
				return nil
			}
			if len(args) < 3 || (args[1] != "add" && args[1] != "remove") {
				return fmt.Errorf("use patchwire tag %s add <tag> or patchwire tag %s remove <tag>", args[0], args[0])
			}
			tag := strings.Join(args[2:], " ")
			var tags []string
			if args[1] == "add" {
				tags, err = s.AddTag(args[0], tag)
			} else {
				tags, err = s.RemoveTag(args[0], tag)
			}
			if err != nil {
				return err
			}
			if err := s.Save(a.Paths.ModNotesFile); err != nil {
				return err
			}
			a.say(fmt.Sprintf("Tags on '%s': %s.", args[0], listOrNone(tags)))
			return actionlog.Record(a.Paths.ToolLog, "mods tag "+args[1]+" "+args[0], "ok", []string{a.Paths.ModNotesFile})
		},
	}
}

func listOrNone(tags []string) string {
	if len(tags) == 0 {
		return "none"
	}
	return strings.Join(tags, ", ")
}
