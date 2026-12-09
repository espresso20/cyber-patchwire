package game

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/gamefiles"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// Runner runs a command and returns its exit code and output. It has the same
// method set as doctor.Runner; game cannot import doctor (doctor imports game).
type Runner interface {
	Run(argv []string, timeout time.Duration) (code int, stdout, stderr string)
}

// UninstallOptions controls Uninstall. A nil Confirm cancels, a nil Notify
// prints nothing, and a nil Runner runs the real commands.
type UninstallOptions struct {
	Confirm func(prompt string) bool
	Notify  func(string)
	Runner  Runner
}

const uninstallPrompt = "Uninstall everything listed above? This deletes the stock backup after restoring it. [y/N] "

// Uninstall puts the game back to stock and removes the tool's machine
// specific files. Mods and settings in the repo are kept. It stops at the
// first error; the error says what was already done.
func Uninstall(p config.Paths, opts UninstallOptions) error {
	notify := opts.Notify
	if notify == nil {
		notify = func(string) {}
	}
	if gameRunning(opts.Runner) {
		return userError("Quit the game first.")
	}
	if opts.Confirm == nil || !opts.Confirm(uninstallPrompt) {
		notify("Uninstall cancelled.")
		return nil
	}

	st, err := state.Load(p.StateFile)
	if err != nil {
		return err
	}
	if err := build.RestoreStock(p, st); err != nil {
		return userError(fmt.Sprintf("Could not restore the stock cache: %v. Nothing else was deleted.", err))
	}
	notify("Stock cache restored to " + p.ScriptCache + ".")
	if err := checkRestored(p, st); err != nil {
		return err
	}

	var touched []string
	done := func(path string) {
		notify("Deleted " + path + ".")
		touched = append(touched, path)
	}
	fail := func(err error) error {
		return userError(fmt.Sprintf("%v. Already done: the stock cache was restored%s.", err, doneList(touched)))
	}

	touched = append(touched, p.ScriptCache)
	if exists(p.OwnedScripts) {
		if filepath.Dir(p.OwnedScripts) != p.ScriptsRoot {
			return fail(fmt.Errorf("refusing to delete %s: not inside %s", p.OwnedScripts, p.ScriptsRoot))
		}
		if err := os.RemoveAll(p.OwnedScripts); err != nil {
			return fail(err)
		}
		done(p.OwnedScripts)
	}
	gone, err := modarchive.RemoveOwned(p, notify)
	touched = append(touched, gone...)
	if err != nil {
		return fail(err)
	}
	gone, err = gamefiles.RemoveOwned(p, notify)
	touched = append(touched, gone...)
	if err != nil {
		return fail(err)
	}
	if exists(p.LegacyOwnedScripts) {
		if filepath.Dir(p.LegacyOwnedScripts) != p.ScriptsRoot {
			return fail(fmt.Errorf("refusing to delete %s: not inside %s", p.LegacyOwnedScripts, p.ScriptsRoot))
		}
		if err := os.RemoveAll(p.LegacyOwnedScripts); err != nil {
			return fail(err)
		}
		done(p.LegacyOwnedScripts)
	}
	for _, path := range []string{p.ScriptCacheBK, p.SCC, p.Dylib} {
		if isFile(path) {
			if err := os.Remove(path); err != nil {
				return fail(err)
			}
			done(path)
		}
	}

	if isFile(p.OverrideArchive) {
		if err := os.Remove(p.OverrideArchive); err != nil {
			return fail(err)
		}
		done(p.OverrideArchive)
	}
	if isFile(p.LegacyOverrideArchive) {
		if err := os.Remove(p.LegacyOverrideArchive); err != nil {
			return fail(err)
		}
		done(p.LegacyOverrideArchive)
	}
	patchDir := filepath.Dir(p.OverrideArchive)
	if isDir(patchDir) && isEmptyDir(patchDir) {
		if err := os.Remove(patchDir); err != nil {
			return fail(err)
		}
		done(patchDir)
	}

	for _, path := range []string{p.StockBackup, p.StockSHAFile, p.StateFile, filepath.Join(p.Repo, "config.local.json")} {
		if isFile(path) {
			if err := os.Remove(path); err != nil {
				return fail(err)
			}
			done(path)
		}
	}
	staging := filepath.Join(p.Repo, "staging")
	if exists(staging) {
		if err := os.RemoveAll(staging); err != nil {
			return fail(err)
		}
		done(staging)
	}
	for _, dir := range []string{p.BackupsDir, p.StateDir} {
		if isDir(dir) && isEmptyDir(dir) {
			if err := os.Remove(dir); err != nil {
				return fail(err)
			}
			done(dir)
		}
	}

	if err := actionlog.Record(p.ToolLog, "uninstall", "ok", touched); err != nil {
		return err
	}
	notify("Uninstalled. The game is back to stock. Your mods and their settings in config/settings.json are kept. If you added -skipStartScreen to Steam's Launch Options, you can remove it there; the tool never changes Steam settings.")
	return nil
}

// gameRunning asks pgrep whether the game process exists. A nil runner runs
// pgrep for real; pgrep exits 0 only when it finds a match.
func gameRunning(runner Runner) bool {
	if runner != nil {
		rc, _, _ := runner.Run(hostos.GameRunningArgv(), 0)
		return rc == 0
	}
	return hostos.GameRunning()
}

// userError is an error whose text is a sentence for the user. Its text is
// not a Go error string, so it keeps its capitals and full stop.
func userError(msg string) error { return errors.New(msg) }

// checkRestored compares the live cache with the recorded stock hash. The
// backup's own hash is used when no hash is recorded.
func checkRestored(p config.Paths, st *state.State) error {
	want := st.StockSHA256()
	if want == "" {
		digest, err := build.Sha256File(p.StockBackup)
		if err != nil {
			return err
		}
		want = digest
	}
	got, err := build.Sha256File(p.ScriptCache)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("The restored cache does not match the stock backup. Nothing else was deleted. The backup is kept at " + p.StockBackup + ".")
	}
	return nil
}

// UninstallPreview lists what Uninstall will do, before it asks. Only the
// items that exist are listed.
func UninstallPreview(p config.Paths) []string {
	lines := []string{"Restore the stock cache at " + p.ScriptCache + " and check it against the backup."}
	if exists(p.OwnedScripts) {
		lines = append(lines, "Delete "+p.OwnedScripts+" (the tool's mod scripts in the game).")
	}
	if exists(p.LegacyOwnedScripts) {
		lines = append(lines, "Delete "+p.LegacyOwnedScripts+" (the old scripts folder from before the rename).")
	}
	if owned := modarchive.Owned(p); len(owned) > 0 {
		lines = append(lines, "Delete the archive files PatchWire placed in "+p.ArchiveDir+": "+strings.Join(owned, ", ")+".")
	}
	if owned := gamefiles.Owned(p); len(owned) > 0 {
		lines = append(lines, "Delete the framework mod files PatchWire placed in the game: "+strings.Join(owned, ", ")+".")
	}
	if isFile(p.ScriptCacheBK) {
		lines = append(lines, "Delete "+p.ScriptCacheBK+".")
	}
	if isFile(p.SCC) || isFile(p.Dylib) {
		lines = append(lines, "Delete scc and "+filepath.Base(p.Dylib)+" in "+filepath.Dir(p.SCC)+".")
	}
	if isFile(p.OverrideArchive) {
		lines = append(lines, "Delete "+p.OverrideArchive+".")
	}
	if isFile(p.LegacyOverrideArchive) {
		lines = append(lines, "Delete "+p.LegacyOverrideArchive+" (the old override archive from before the rename).")
	}
	if isFile(p.StockBackup) || isFile(p.StockSHAFile) || isFile(p.StateFile) || isFile(filepath.Join(p.Repo, "config.local.json")) {
		lines = append(lines, "Delete the stock backup, build state and config.local.json in the repo.")
	}
	if exists(filepath.Join(p.Repo, "staging")) {
		lines = append(lines, "Delete the staging folder in the repo.")
	}
	return append(lines, "Kept: mods/, downloaded/, config/settings.json, logs/, reports/.")
}

func doneList(touched []string) string {
	if len(touched) <= 1 {
		return ""
	}
	return ", and deleted " + strings.Join(touched[1:], ", ")
}

func isEmptyDir(path string) bool {
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) == 0
}
