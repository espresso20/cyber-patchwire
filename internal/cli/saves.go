package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/saves"
)

func (a *App) savesStore() *saves.Store {
	s := saves.ForPaths(a.Paths)
	s.Running = a.SavesRunning
	return s
}

// oneSaveNote is the part of the --save prompt about the current copy. The
// backup line appears only when that save folder is there to back up.
func oneSaveNote(savesDir, name string) string {
	note := saves.SteamCloudNote + " "
	if _, err := os.Lstat(filepath.Join(savesDir, name)); err == nil {
		note = "Your current saves are backed up first. " + note
	}
	return note
}

func (a *App) savesCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "saves",
		Short: "back up and restore your Cyberpunk saves",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return a.savesInfo() },
	}
	var label string
	backup := &cobra.Command{
		Use:   "backup",
		Short: "back up the saves now",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			b, err := a.savesStore().Create(saves.ReasonManual, label)
			if err != nil {
				return err
			}
			if err := actionlog.Record(a.Paths.ToolLog, "saves backup "+b.ID, "ok", nil); err != nil {
				return err
			}
			a.say(fmt.Sprintf("Backed up %d saves (%s → %s).", b.SaveCount, saves.FormatBytes(b.SizeBytes), saves.FormatBytes(b.ZipBytes)))
			a.say("Backup id: " + b.ID)
			return nil
		},
	}
	backup.Flags().StringVar(&label, "label", "", "a note for this backup, up to 60 characters")

	var yesRestore, yesDelete bool
	var oneSave string
	restore := &cobra.Command{
		Use:   "restore <id>",
		Short: "replace the saves with a backup (a backup of the current saves is made first)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			id := args[0]
			question := fmt.Sprintf("Restore %s? A backup of your current saves is made first. %s [y/N] ", id, saves.SteamCloudNote)
			if oneSave != "" {
				question = fmt.Sprintf("Replace %s with the copy from %s? %s[y/N] ", oneSave, id, oneSaveNote(a.Paths.SavesDir, oneSave))
			}
			if !yesRestore && !a.confirm(question) {
				a.say("Restore cancelled. Your saves were not changed.")
				return nil
			}
			if oneSave != "" {
				pre, err := a.savesStore().RestoreOne(id, oneSave)
				if err != nil {
					return err
				}
				if err := actionlog.Record(a.Paths.ToolLog, "saves restore-one "+id+" "+oneSave, "ok", nil); err != nil {
					return err
				}
				if pre.ID == "" {
					a.say(fmt.Sprintf("Restored %s from %s. There was no current copy to keep.", oneSave, id))
				} else {
					a.say(fmt.Sprintf("Restored %s from %s. The old copy is in backup %s.", oneSave, id, pre.ID))
				}
				return nil
			}
			if _, err := a.savesStore().Restore(id); err != nil {
				return err
			}
			if err := actionlog.Record(a.Paths.ToolLog, "saves restore "+id, "ok", nil); err != nil {
				return err
			}
			a.say("Saves restored from " + id + ".")
			return nil
		},
	}
	restore.Flags().BoolVar(&yesRestore, "yes", false, "answer yes to the question")
	restore.Flags().StringVar(&oneSave, "save", "", "restore only this save folder, for example AutoSave-0")
	del := &cobra.Command{
		Use:   "delete <id>",
		Short: "delete a backup",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			id := args[0]
			if !yesDelete && !a.confirm("Delete backup "+id+"? This cannot be undone. [y/N] ") {
				a.say("Delete cancelled. The backup was kept.")
				return nil
			}
			if err := a.savesStore().Delete(id); err != nil {
				return err
			}
			if err := actionlog.Record(a.Paths.ToolLog, "saves delete "+id, "ok", nil); err != nil {
				return err
			}
			a.say("Deleted " + id + ".")
			return nil
		},
	}
	del.Flags().BoolVar(&yesDelete, "yes", false, "answer yes to the question")
	c.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "list the backups, newest first",
			Args:  cobra.NoArgs,
			RunE:  func(*cobra.Command, []string) error { return a.savesList() },
		},
		&cobra.Command{
			Use:   "current",
			Short: "show the saves in the save folder",
			Args:  cobra.NoArgs,
			RunE:  func(*cobra.Command, []string) error { return a.savesCurrent() },
		},
		backup, restore, del,
	)
	return c
}

func (a *App) savesInfo() error {
	in, err := a.savesStore().Info()
	if err != nil {
		return err
	}
	a.say("Save folder: " + saves.Tilde(in.Dir))
	switch {
	case !in.Exists:
		a.say("Saves: folder not found")
	default:
		a.say(fmt.Sprintf("Saves: %d · %s", in.Count, saves.FormatBytes(in.SizeBytes)))
	}
	if in.Newest == nil {
		a.say("Last backup: none yet")
	} else {
		a.say(fmt.Sprintf("Last backup: %s (%d backups)", saves.Ago(time.Now(), *in.Newest), in.BackupCount))
	}
	state := "on"
	if !a.Paths.BackupSavesBeforeBuild {
		state = "off"
	}
	a.say("Back up before every build: " + state + " (save_backup_before_build in config.local.json)")
	return nil
}

func (a *App) savesList() error {
	list, err := a.savesStore().List()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		a.say("No backups yet. Run: patchwire saves backup")
		return nil
	}
	for _, b := range list {
		line := fmt.Sprintf("%s  %-11s  %d saves  %s → %s", b.ID, b.Reason, b.SaveCount, saves.FormatBytes(b.SizeBytes), saves.FormatBytes(b.ZipBytes))
		if b.Label != "" {
			line += "  " + b.Label
		}
		a.say(strings.TrimRight(line, " "))
	}
	return nil
}

func (a *App) savesCurrent() error {
	list, err := saves.ListSaves(a.savesStore().SavesDir)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		a.say("There are no saves.")
		return nil
	}
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tKIND\tTIMESTAMP\tLEVEL\tSTREET CRED\tLIFE PATH\tDIFFICULTY\tPLAY TIME\tQUEST")
	for _, s := range list {
		// note: a save with no usable timestamp shows when its folder changed.
		when := s.Timestamp
		if when.IsZero() {
			when = s.Modified
		}
		stamp := when.Format("2006-01-02 15:04")
		if s.Partial {
			_, _ = fmt.Fprintf(w, "%s\t%s\t%s\tdetails not available\n", s.Name, s.Kind, stamp)
			continue
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%s\t%s\t%s\t%s\n", s.Name, s.Kind, stamp,
			int(s.Level), int(s.StreetCred), s.LifePath, s.Difficulty, saves.FormatPlayTime(s.PlayTime), s.QuestLabel)
	}
	_ = w.Flush()
	a.say(strings.TrimRight(b.String(), "\n"))
	return nil
}
