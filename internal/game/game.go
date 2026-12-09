// Package game holds the read-only status report, launch through Steam, and
// reset to stock.
package game

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/gamefiles"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// Opener opens a URL, which starts the game through Steam. The real
// implementation calls the macOS open command; tests use a fake.
type Opener interface {
	Open(url string) error
}

// OpenCommand runs "open <url>".
type OpenCommand struct{}

// Open opens the URL: the open command on macOS, steam or xdg-open on Linux.
func (OpenCommand) Open(url string) error {
	return hostos.OpenURL(url)
}

// EffectiveStock reads the stock record without writing. A backup that state
// does not know yet is reported with the hash the next build would record.
func EffectiveStock(p config.Paths, st *state.State) (string, string, string, error) {
	if rec := st.StockSHA256(); rec != "" {
		return rec, st.StockGameVersion(), "recorded in state", nil
	}
	if !isFile(p.StockBackup) {
		return "", "", "none", nil
	}
	digest, err := build.Sha256File(p.StockBackup)
	if err != nil {
		return "", "", "", err
	}
	version := build.GameVersion(p)
	recorded := readShaFile(p.StockSHAFile)
	if recorded != "" && recorded != digest {
		return digest, version, "backup does not match " + filepath.Base(p.StockSHAFile), nil
	}
	return digest, version, "from backup, not yet in state (next build records it)", nil
}

func readShaFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

// LaunchResult reports a launch attempt.
type LaunchResult struct {
	Built  bool
	Failed bool
	Time   string
	Build  build.Result
}

// Launch builds (skipping when unchanged), stops if the build failed, records
// last_launch and opens the game through Steam.
func Launch(p config.Paths, opts build.Options, opener Opener) (LaunchResult, error) {
	res, err := build.Run(p, opts)
	if err != nil {
		return LaunchResult{}, err
	}
	if res.Status == "failed" {
		return LaunchResult{Failed: true, Build: res}, nil
	}
	st, err := state.Load(p.StateFile)
	if err != nil {
		return LaunchResult{}, err
	}
	now := actionlog.Now()
	var sha *string
	if last, err := st.LastBuild(); err != nil {
		return LaunchResult{}, err
	} else if last != nil {
		sha = last.CacheSHA256
	}
	st.SetLastLaunch(&state.Launch{Time: now, BuildSHA256: sha})
	if err := st.Save(p.StateFile); err != nil {
		return LaunchResult{}, err
	}
	if err := opener.Open(p.SteamLaunchURL); err != nil {
		return LaunchResult{}, fmt.Errorf("open %s: %w", p.SteamLaunchURL, err)
	}
	if err := actionlog.Record(p.ToolLog, "launch", "ok", nil); err != nil {
		return LaunchResult{}, err
	}
	return LaunchResult{Built: true, Time: now, Build: res}, nil
}

// ResetOptions controls a reset.
type ResetOptions struct {
	Confirm func(prompt string) bool
	Notify  func(string)
}

// Reset restores the stock cache and removes the files this tool owns.
// Repo mods are left alone. Each step asks first.
func Reset(p config.Paths, opts ResetOptions) error {
	notify := opts.Notify
	if notify == nil {
		notify = func(string) {}
	}
	prompt := "Restore the stock cache, delete the patchwire folder in r6/scripts, and delete final.redscripts.bk? [y/N] "
	if n := len(modarchive.Owned(p)) + len(gamefiles.Owned(p)); n > 0 {
		prompt = fmt.Sprintf("Restore the stock cache, delete the patchwire folder in r6/scripts, delete final.redscripts.bk, and delete the %d archive and framework mod file(s) PatchWire placed in the game? [y/N] ", n)
	}
	if !opts.Confirm(prompt) {
		notify("Reset cancelled.")
		return nil
	}
	st, err := state.Load(p.StateFile)
	if err != nil {
		return err
	}
	if err := build.RestoreStock(p, st); err != nil {
		return err
	}
	notify("Stock cache restored to " + p.ScriptCache + ".")
	touched := []string{p.ScriptCache}

	if exists(p.OwnedScripts) {
		if filepath.Dir(p.OwnedScripts) != p.ScriptsRoot {
			return fmt.Errorf("refusing to delete %s: not inside %s", p.OwnedScripts, p.ScriptsRoot)
		}
		if err := os.RemoveAll(p.OwnedScripts); err != nil {
			return err
		}
		notify("Deleted " + p.OwnedScripts + ".")
		touched = append(touched, p.OwnedScripts)
	}
	gone, err := modarchive.RemoveOwned(p, notify)
	touched = append(touched, gone...)
	if err != nil {
		return err
	}
	gone, err = gamefiles.RemoveOwned(p, notify)
	touched = append(touched, gone...)
	if err != nil {
		return err
	}
	if exists(p.LegacyOwnedScripts) {
		if filepath.Dir(p.LegacyOwnedScripts) != p.ScriptsRoot {
			return fmt.Errorf("refusing to delete %s: not inside %s", p.LegacyOwnedScripts, p.ScriptsRoot)
		}
		if err := os.RemoveAll(p.LegacyOwnedScripts); err != nil {
			return err
		}
		notify("Deleted " + p.LegacyOwnedScripts + ".")
		touched = append(touched, p.LegacyOwnedScripts)
	}
	if isFile(p.LegacyOverrideArchive) {
		if err := os.Remove(p.LegacyOverrideArchive); err != nil {
			return err
		}
		notify("Deleted " + p.LegacyOverrideArchive + ".")
		touched = append(touched, p.LegacyOverrideArchive)
	}

	if isFile(p.ScriptCacheBK) {
		if err := os.Remove(p.ScriptCacheBK); err != nil {
			return err
		}
		notify("Deleted " + p.ScriptCacheBK + ".")
		touched = append(touched, p.ScriptCacheBK)
	}

	if isFile(p.SCC) || isFile(p.Dylib) {
		if opts.Confirm(fmt.Sprintf("Also delete scc and %s from %s? [y/N] ", filepath.Base(p.Dylib), filepath.Dir(p.SCC))) {
			for _, path := range []string{p.SCC, p.Dylib} {
				if isFile(path) {
					if err := os.Remove(path); err != nil {
						return err
					}
					notify("Deleted " + path + ".")
					touched = append(touched, path)
				}
			}
		} else {
			notify("Kept scc and " + filepath.Base(p.Dylib) + ".")
		}
	}

	if err := actionlog.Record(p.ToolLog, "reset", "ok", touched); err != nil {
		return err
	}
	notify("Reset done. Repo mods were not changed.")
	return nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func presentOrMissing(ok bool) string {
	if ok {
		return "present"
	}
	return "missing"
}

func presentOrAbsent(ok bool) string {
	if ok {
		return "present"
	}
	return "absent"
}

func orUnknown(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}

func orNone2(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

func orNone(v string) string {
	if v == "" {
		return "None"
	}
	return v
}

func intText(v *int) string {
	if v == nil {
		return "None"
	}
	return fmt.Sprint(*v)
}

// LaunchWithoutMods puts the game back to stock and starts it through Steam,
// with no build. When a game update is waiting it settles the stock backup
// first, so an old backup never goes over the new game. Reset asks its usual
// question; the bool is false when that was answered no, and nothing ran.
func LaunchWithoutMods(p config.Paths, opts ResetOptions, opener Opener) (bool, error) {
	notify := opts.Notify
	if notify == nil {
		notify = func(string) {}
	}
	st, err := state.Load(p.StateFile)
	if err != nil {
		return false, err
	}
	if pend := build.PendingGameUpdate(p, st); pend != nil && pend.Stock == "" {
		if err := build.RecordGameUpdate(p, st, notify); err != nil {
			notify("Carrying on without a save backup: " + err.Error())
		}
		if _, err := build.RefreshStock(p, st, notify); err != nil {
			return false, err
		}
	}
	answered, yes := false, false
	asked := opts
	asked.Confirm = func(prompt string) bool {
		ok := opts.Confirm(prompt)
		if !answered {
			answered, yes = true, ok
		}
		return ok
	}
	if err := Reset(p, asked); err != nil {
		return false, err
	}
	if !yes {
		return false, nil
	}
	if err := opener.Open(p.SteamLaunchURL); err != nil {
		return false, fmt.Errorf("open %s: %w", p.SteamLaunchURL, err)
	}
	return true, actionlog.Record(p.ToolLog, "launch without mods", "ok", nil)
}
