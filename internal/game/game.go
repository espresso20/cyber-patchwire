// Package game holds the read-only status report, launch through Steam, and
// reset to stock.
package game

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/espresso20/cp2077/internal/actionlog"
	"github.com/espresso20/cp2077/internal/build"
	"github.com/espresso20/cp2077/internal/config"
	"github.com/espresso20/cp2077/internal/mods"
	"github.com/espresso20/cp2077/internal/state"
)

// Opener opens a URL, which starts the game through Steam. The real
// implementation calls the macOS open command; tests use a fake.
type Opener interface {
	Open(url string) error
}

// OpenCommand runs "open <url>".
type OpenCommand struct{}

// Open runs the macOS open command.
func (OpenCommand) Open(url string) error {
	return exec.Command("open", url).Run()
}

// StatusLines is the read-only summary printed by "status". It writes nothing
// except the action log line.
func StatusLines(p config.Paths) ([]string, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil, err
	}
	version := build.GameVersion(p)
	stockSHA, stockVersion, stockNote, err := effectiveStock(p, st)
	if err != nil {
		return nil, err
	}
	cacheKind, _, err := build.CacheKind(p, st)
	if err != nil {
		return nil, err
	}
	cat, err := mods.Discover(p.ModsDir, p.SettingsFile)
	if err != nil {
		return nil, err
	}
	var enabled []string
	for _, m := range cat.Enabled() {
		enabled = append(enabled, m.Name)
	}
	last, err := st.LastBuild()
	if err != nil {
		return nil, err
	}
	launch, err := st.LastLaunch()
	if err != nil {
		return nil, err
	}

	buildText := "none recorded"
	if last != nil {
		buildText = fmt.Sprintf("%s at %s", orNone(last.Result), orNone(last.Time))
		if last.Errors != nil {
			buildText += fmt.Sprintf(" (warnings %s, errors %s)", intText(last.Warnings), intText(last.Errors))
		}
	}

	sccText := "missing"
	if isFile(p.SCC) {
		sccText = "present"
		if info, err := os.Stat(p.SCC); err == nil && info.Mode().Perm()&0o111 == 0 {
			sccText += " (not executable)"
		}
	}

	stockRecord := stockNote
	if stockSHA != "" {
		stockRecord += " (sha256 " + stockSHA[:12] + ")"
	}

	enabledText := fmt.Sprint(len(enabled))
	if len(enabled) > 0 {
		enabledText += " (" + strings.Join(enabled, ", ") + ")"
	}

	launchText := "none recorded"
	if launch != nil && launch.Time != "" {
		launchText = launch.Time
	}

	lines := []string{
		fmt.Sprintf("Game version:     %s (stock recorded: %s)", orUnknown(version), orNone2(stockVersion)),
		fmt.Sprintf("Game folder:      %s (%s)", p.GameDir, presentOrMissing(isDir(p.GameDir))),
		"scc:              " + sccText,
		fmt.Sprintf("Stock backup:     %s (%s)", presentOrMissing(isFile(p.StockBackup)), p.StockBackup),
		"Stock record:     " + stockRecord,
		fmt.Sprintf("Cache state:      %s (%s)", cacheKind, filepath.Base(p.ScriptCache)),
		fmt.Sprintf("Cache .bk file:   %s (%s)", presentOrAbsent(isFile(p.ScriptCacheBK)), filepath.Base(p.ScriptCacheBK)),
		"Enabled mods:     " + enabledText,
	}
	if len(cat.Invalid) > 0 {
		names := make([]string, 0, len(cat.Invalid))
		for _, i := range cat.Invalid {
			names = append(names, i.Name)
		}
		lines = append(lines, fmt.Sprintf("Invalid mod folders: %d (%s)", len(cat.Invalid), strings.Join(names, ", ")))
	}
	lines = append(lines,
		"Last build:       "+buildText,
		"Last launch:      "+launchText,
	)
	if cacheKind == "unknown" {
		lines = append(lines, "Note: the live cache matches neither the stock backup nor the last build.")
	}
	if err := actionlog.Record(p.ToolLog, "status", "ok", []string{p.StateFile}); err != nil {
		return nil, err
	}
	return lines, nil
}

// effectiveStock reads the stock record without writing. A backup that state
// does not know yet is reported with the hash the next build would record.
func effectiveStock(p config.Paths, st *state.State) (string, string, string, error) {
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
}

// Launch builds (skipping when unchanged), stops if the build failed, records
// last_launch and opens the game through Steam.
func Launch(p config.Paths, opts build.Options, opener Opener) (LaunchResult, error) {
	res, err := build.Run(p, opts)
	if err != nil {
		return LaunchResult{}, err
	}
	if res.Status == "failed" {
		return LaunchResult{Failed: true}, nil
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
	return LaunchResult{Built: true, Time: now}, nil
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
	if !opts.Confirm("Restore the stock cache, delete the cp2077 folder in r6/scripts, and delete final.redscripts.bk? [y/N] ") {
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

	if isFile(p.ScriptCacheBK) {
		if err := os.Remove(p.ScriptCacheBK); err != nil {
			return err
		}
		notify("Deleted " + p.ScriptCacheBK + ".")
		touched = append(touched, p.ScriptCacheBK)
	}

	if isFile(p.SCC) || isFile(p.Dylib) {
		if opts.Confirm(fmt.Sprintf("Also delete scc and libscc_lib.dylib from %s? [y/N] ", filepath.Dir(p.SCC))) {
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
			notify("Kept scc and libscc_lib.dylib.")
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
