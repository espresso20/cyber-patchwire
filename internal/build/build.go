// Package build runs the build pipeline: preflight, stock tracking, deploy,
// the scc compile, error attribution, restore on failure and skip-if-unchanged.
package build

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/gamefiles"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/scriptscan"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// MaxShownLines caps the attributed error lines printed after a failure.
const MaxShownLines = 20

var summaryRE = regexp.MustCompile(`Completed with (\d+) warnings? and (\d+) errors?`)

// PreflightError lists what is missing before a build can start.
type PreflightError struct {
	Problems []string
}

func (e *PreflightError) Error() string { return strings.Join(e.Problems, "; ") }

// Options controls one build.
type Options struct {
	Force      bool
	AdoptStock bool
	ZeroMods   bool // build as if no mod were enabled (doctor safe)
	Confirm    func(prompt string) bool
	Notify     func(string)
	Compiler   Compiler
	// BackupSaves runs first, before anything is changed. An error stops the
	// build. Nil skips it. The tui, the app and the CLI set it from
	// saves.BuildHook, so tests never touch a real save folder.
	BackupSaves func(notify func(string)) error
}

// Result is the outcome of one build.
type Result struct {
	Status     string // ok, failed, skipped, cancelled
	LogPath    string
	SCCExit    *int
	Warnings   *int
	Errors     *int
	Attributed map[string][]string
	// Problems are the compiler errors that name a mod, as sentences.
	Problems []Problem
	// FrameworkFaults are frameworks whose own scripts failed to compile.
	FrameworkFaults []FrameworkFault
	// Conflicts are the script conflicts found before the compile.
	Conflicts []scriptscan.Conflict
	Enabled   []string
	CacheSHA  string
	Notes     []string
	Compiled  bool
	Duration  time.Duration
	// Changes is what changed since the last successful build. Nil unless the
	// build succeeded.
	Changes *state.BuildSummary
}

// Preflight checks that the game folder and scc exist and scc is executable.
func Preflight(p config.Paths) error {
	var problems []string
	if !isDir(p.GameDir) {
		problems = append(problems, fmt.Sprintf(
			"game folder not found: %s. Install the game through Steam, or set game_dir in config.local.json or PATCHWIRE_GAME_DIR.", p.GameDir))
	}
	info, err := os.Stat(p.SCC)
	switch {
	case err != nil || !info.Mode().IsRegular():
		problems = append(problems, fmt.Sprintf(
			"scc not found: %s. Install redscript for macOS, or set scc in config.local.json or PATCHWIRE_SCC.", p.SCC))
	case info.Mode().Perm()&0o111 == 0:
		problems = append(problems, fmt.Sprintf("scc is not executable: %s. Run: chmod +x \"%s\"", p.SCC, p.SCC))
	}
	if len(problems) > 0 {
		return &PreflightError{Problems: problems}
	}
	return nil
}

// Run runs the full build.
// Run builds, timing the whole run into Result.Duration.
func Run(p config.Paths, opts Options) (Result, error) {
	start := time.Now()
	resolving, err := checkGameUpdate(p, opts)
	if err != nil {
		return Result{}, err
	}
	if resolving {
		opts.Force = true // compile again against the new game, even when nothing else changed
	}
	res, err := run(p, opts)
	res.Duration = time.Since(start)
	if err == nil && (res.Status == "ok" || res.Status == "skipped") && !searchingForBrokenMod(p) {
		// A skipped build means the setup equals the last successful build.
		// A profile file that cannot be written must not fail a build that worked.
		// A search for a broken mod builds half the mods on purpose; that setup is
		// a test, not a working one, so it is not kept.
		if werr := profiles.WriteLastWorking(p); werr != nil && opts.Notify != nil {
			opts.Notify("Could not record the last working build: " + werr.Error())
		}
	}
	if err == nil && resolving && res.Status == "ok" {
		err = clearGameUpdate(p)
	}
	return res, err
}

// checkGameUpdate is the first thing every build does. The bool is true when
// the build finishes off a game update whose stock backup is settled.
func checkGameUpdate(p config.Paths, opts Options) (bool, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return false, err
	}
	notify := opts.Notify
	if notify == nil {
		notify = func(string) {}
	}
	return guardGameUpdate(p, st, notify)
}

func run(p config.Paths, opts Options) (Result, error) {
	notify := opts.Notify
	if notify == nil {
		notify = func(string) {}
	}
	if err := Preflight(p); err != nil {
		return Result{}, err
	}
	if opts.BackupSaves != nil {
		if err := opts.BackupSaves(notify); err != nil {
			return Result{}, err
		}
	}
	start := time.Now()
	st, err := state.Load(p.StateFile)
	if err != nil {
		return Result{}, err
	}
	touched := []string{p.ScriptCache, p.StockBackup, p.StockSHAFile}
	logf := func(action, result string, paths []string) error {
		return actionlog.Record(p.ToolLog, action, result, paths)
	}

	if opts.AdoptStock {
		if !confirm(opts, "Back up the current live cache as the new stock? [y/N] ") {
			notify("Cancelled. The stock backup was not changed.")
			if err := logf("build --adopt-stock", "cancelled", nil); err != nil {
				return Result{}, err
			}
			return Result{Status: "cancelled"}, nil
		}
		if err := AdoptLiveAsStock(p, st, notify); err != nil {
			return Result{}, err
		}
	} else if err := EnsureStock(p, st, notify); err != nil {
		return Result{}, err
	}
	if err := st.Save(p.StateFile); err != nil {
		return Result{}, err
	}

	set, err := discoverMods(p, opts.ZeroMods)
	if err != nil {
		return Result{}, err
	}
	for _, w := range set.warnings {
		notify(w)
	}
	for _, w := range frameworkWarnings(p, set.enabled) {
		notify(w)
	}
	enabled, scripted, names, signature := set.enabled, set.scripted, set.names, set.signature

	currentCache, err := sha256OrEmpty(p.ScriptCache)
	if err != nil {
		return Result{}, err
	}
	last, err := st.LastBuild()
	if err != nil {
		return Result{}, err
	}
	if !opts.Force && unchanged(last, signature, currentCache) && !exists(p.LegacyOwnedScripts) {
		if err := logf("build", "skipped (unchanged)", touched); err != nil {
			return Result{}, err
		}
		notify("Nothing changed since the last successful build. Skipped. Use --force to rebuild.")
		// A disabled player-made mod can change without a deploy. Its new hash
		// still counts as built, or it would show CHANGED after a skipped build.
		if set.player != nil {
			st.SetPlayerHashes(set.player)
			if err := st.Save(p.StateFile); err != nil {
				return Result{}, err
			}
		}
		return Result{Status: "skipped", CacheSHA: currentCache, Enabled: names}, nil
	}

	report := scriptscan.Scan(scripted)
	for _, c := range report.Conflicts {
		notify(c.Line())
	}

	if err := RestoreStock(p, st); err != nil {
		return Result{}, err
	}
	legacyRemoved, err := removeLegacyScripts(p, notify)
	if err != nil {
		return Result{}, err
	}
	if legacyRemoved {
		touched = append(touched, p.LegacyOwnedScripts)
	}
	dep, err := mods.Deploy(p.OwnedScripts, scripted)
	if err != nil {
		return Result{}, err
	}
	touched = append(touched, p.OwnedScripts)
	notify(fmt.Sprintf("Deployed %d mod(s) to %s.", len(scripted), p.OwnedScripts))
	for _, entry := range dep.Removed {
		notify("Removed stale entry: " + entry)
	}
	archivesChanged, err := modarchive.Deploy(p, enabled, notify)
	if err != nil {
		return Result{}, err
	}
	if archivesChanged {
		touched = append(touched, p.ArchiveDir, p.ArchiveLedger)
	}
	filesChanged, err := gamefiles.Deploy(p, enabled, notify)
	if err != nil {
		return Result{}, err
	}
	if filesChanged {
		touched = append(touched, p.GameDir)
	}

	result := Result{Status: "ok", Enabled: names, Conflicts: report.Conflicts}

	if len(scripted) == 0 {
		note := "No enabled mods: stock cache restored, scc not run."
		if len(enabled) > 0 {
			note = "No enabled redscript mods: stock cache restored, scc not run."
		}
		result.Notes = append(result.Notes, note)
		notify(note)
		sha, err := Sha256File(p.ScriptCache)
		if err != nil {
			return Result{}, err
		}
		result.CacheSHA = sha
		noteSuccess(st, set, last, "", &result)
		if err := record(p, st, &result, signature, set.player, ""); err != nil {
			return Result{}, err
		}
		if err := logf("build", "ok (no enabled mods)", touched); err != nil {
			return Result{}, err
		}
		return result, nil
	}

	logPath, err := newLogPath(p, start)
	if err != nil {
		return Result{}, err
	}
	result.LogPath = logPath
	notify("Running scc. Output log: " + logPath)
	compiler := opts.Compiler
	if compiler == nil {
		compiler = ExecCompiler{}
	}
	out, err := compiler.Compile(p.SCC, p.ScriptsRoot, config.BuildTimeoutSeconds*time.Second)
	if err != nil {
		return Result{}, err
	}
	if err := os.WriteFile(logPath, []byte(out.Output), 0o644); err != nil {
		return Result{}, err
	}
	exit := out.ExitCode
	result.SCCExit = &exit
	result.Warnings, result.Errors = lastSummary(out.Output)
	result.Compiled = strings.Contains(out.Output, "Compilation successful")
	copied, err := copyGameLogs(p, logPath, start)
	if err != nil {
		return Result{}, err
	}
	touched = append(touched, copied...)

	if out.ExitCode != 0 {
		result.Status = "failed"
		found := attribute(out.Output, p.OwnedScripts, names)
		result.Attributed = found
		result.Problems = Explain(out.Output, p.OwnedScripts, scripted)
		result.FrameworkFaults = FrameworkFaults(out.Output)
		if out.TimedOut {
			notify(fmt.Sprintf("scc timed out after %d s.", config.BuildTimeoutSeconds))
		} else {
			notify(fmt.Sprintf("scc exited with code %d.", out.ExitCode))
		}
		for _, f := range result.FrameworkFaults {
			notify(f.Sentence)
		}
		printProblems(result.Problems, notify)
		if len(found) > 0 || len(result.FrameworkFaults) == 0 {
			printAttribution(found, notify)
		}
		if err := RestoreStock(p, st); err != nil {
			result.Notes = append(result.Notes, "Stock cache could not be restored: "+err.Error())
			notify(result.Notes[len(result.Notes)-1])
		} else {
			notify("Stock cache restored after the failed build.")
		}
		if err := record(p, st, &result, signature, set.player, logPath); err != nil {
			return Result{}, err
		}
		if err := logf("build", fmt.Sprintf("failed (scc exit %d)", out.ExitCode), touched); err != nil {
			return Result{}, err
		}
		return result, nil
	}

	if err := alignForProton(p); err != nil {
		return Result{}, err
	}
	touched = append(touched, p.ScriptCache+".ts")
	sha, err := Sha256File(p.ScriptCache)
	if err != nil {
		return Result{}, err
	}
	result.CacheSHA = sha
	noteSuccess(st, set, last, logPath, &result)
	if err := record(p, st, &result, signature, set.player, logPath); err != nil {
		return Result{}, err
	}
	if err := logf("build", "ok", touched); err != nil {
		return Result{}, err
	}
	notify(SlottedLine(len(enabled), result.Warnings))
	return result, nil
}

// modSet is what a build would deploy: the enabled mods, their names, the
// catalog warnings and the signature that skip-if-unchanged compares.
type modSet struct {
	enabled   []mods.Mod
	scripted  []mods.Mod // the enabled mods that have redscript
	names     []string
	warnings  []string
	signature map[string]string
	// player is the content hash of each player-made mod. Nil with ZeroMods.
	player map[string]string
}

// discoverMods reads the mods folder, the downloaded mods and the settings,
// and builds the signature.
// It only reads, so WouldRebuild can call it too.
func discoverMods(p config.Paths, zeroMods bool) (modSet, error) {
	var set modSet
	if !zeroMods {
		cat, err := importer.Discover(p)
		if err != nil {
			return modSet{}, err
		}
		set.enabled = cat.Enabled()
		set.scripted = cat.Scripted()
		set.warnings = cat.Warnings()
		set.player = map[string]string{}
		for _, m := range cat.Mods {
			if m.PlayerMade() {
				set.player[m.Name] = m.SHA256
			}
		}
	}
	set.signature = map[string]string{}
	set.names = make([]string, 0, len(set.enabled))
	for _, m := range set.enabled {
		set.signature[m.Name] = m.SHA256
		set.names = append(set.names, m.Name)
		// Archive files are part of the build too: placing or dropping one
		// must make the build pending. The "archive:" prefix cannot clash with
		// a mod name.
		for _, a := range m.Archives {
			set.signature["archive:"+strings.ToLower(a.Name)] = a.SHA256
		}
		// Framework files likewise, under their own prefix.
		for _, f := range m.GameFiles {
			set.signature["file:"+strings.ToLower(f.Rel)] = f.SHA256
		}
	}
	// The frameworks' own scripts compile with the mods, so adding, updating
	// or removing a framework such as Codeware makes the build pending too.
	for rel, sum := range pluginScripts(p.GameDir) {
		set.signature["plugin:"+strings.ToLower(rel)] = sum
	}
	return set, nil
}

// pluginScripts hashes every redscript file in the RED4ext plugin folders
// that PluginScriptDirs finds, by path relative to gameDir.
func pluginScripts(gameDir string) map[string]string {
	out := map[string]string{}
	for _, dir := range PluginScriptDirs(gameDir) {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".reds") {
				return nil
			}
			data, err := os.ReadFile(path) //nolint:gosec // a script in the game's plugin folder
			if err != nil {
				return nil
			}
			rel, err := filepath.Rel(gameDir, path)
			if err != nil {
				return nil
			}
			sum := sha256.Sum256(data)
			out[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
			return nil
		})
	}
	return out
}

// frameworkWarnings says which enabled mods need a framework that is not in
// the game. The build goes on: the mod's files are placed, and it starts
// working once the framework is installed.
func frameworkWarnings(p config.Paths, enabled []mods.Mod) []string {
	var out []string
	for _, m := range enabled {
		if len(m.Requires) == 0 {
			continue
		}
		if missing := frameworks.Missing(p, m.Requires); len(missing) > 0 {
			out = append(out, fmt.Sprintf("'%s' needs %s, which the game does not have yet. Run: patchwire frameworks install %s",
				m.Name, strings.Join(missing, ", "), strings.Join(missing, " ")))
		}
	}
	return out
}

// WouldRebuild reports whether the next build would not be skipped, using the
// same discovery and comparison as run() with default options. It writes
// nothing: no state, no deploy, no scc. A nil st or no successful build
// recorded in st means a rebuild is needed.
func WouldRebuild(p config.Paths, st *state.State) (bool, error) {
	set, err := discoverMods(p, false)
	if err != nil {
		return false, err
	}
	currentCache, err := sha256OrEmpty(p.ScriptCache)
	if err != nil {
		return false, err
	}
	var last *state.Build
	if st != nil {
		last, err = st.LastBuild()
		if err != nil {
			return false, err
		}
	}
	return !unchanged(last, set.signature, currentCache) || exists(p.LegacyOwnedScripts), nil
}

// removeLegacyScripts deletes the cp2077/ folder that older builds wrote into
// r6/scripts. Left in place, its mods would compile next to the new ones.
func removeLegacyScripts(p config.Paths, notify func(string)) (bool, error) {
	if !exists(p.LegacyOwnedScripts) || filepath.Dir(p.LegacyOwnedScripts) != p.ScriptsRoot {
		return false, nil
	}
	if err := os.RemoveAll(p.LegacyOwnedScripts); err != nil {
		return false, err
	}
	notify(fmt.Sprintf("Removed the old cp2077 scripts folder: %s.", p.LegacyOwnedScripts))
	return true, nil
}

func confirm(opts Options, prompt string) bool {
	return opts.Confirm != nil && opts.Confirm(prompt)
}

func unchanged(last *state.Build, signature map[string]string, currentCache string) bool {
	if last == nil || last.Result != "ok" || last.CacheSHA256 == nil || *last.CacheSHA256 == "" {
		return false
	}
	if *last.CacheSHA256 != currentCache {
		return false
	}
	if len(last.Mods) != len(signature) {
		return false
	}
	for k, v := range signature {
		if last.Mods[k] != v {
			return false
		}
	}
	return true
}

// lastSummary returns the warning and error counts from the last
// "Completed with N warnings and M errors" line, or nils when there is none.
func lastSummary(output string) (*int, *int) {
	var w, e *int
	for _, line := range strings.Split(output, "\n") {
		if m := summaryRE.FindStringSubmatch(line); m != nil {
			wv, _ := strconv.Atoi(m[1])
			ev, _ := strconv.Atoi(m[2])
			w, e = &wv, &ev
		}
	}
	return w, e
}

// SlottedLine is the one-line outcome of a successful build, used by the CLI,
// the terminal app and the desktop app. "Build preem." is only for an scc run
// that reported zero warnings. When scc gave no count there is no warnings
// clause, rather than a "? warnings".
func SlottedLine(mods int, warnings *int) string {
	word := "mods"
	if mods == 1 {
		word = "mod"
	}
	if warnings == nil {
		return fmt.Sprintf("Build done. %d %s slotted.", mods, word)
	}
	lead := "Build done."
	if *warnings == 0 {
		lead = "Build preem."
	}
	w := "warnings"
	if *warnings == 1 {
		w = "warning"
	}
	return fmt.Sprintf("%s %d %s slotted, %d %s.", lead, mods, word, *warnings, w)
}

func newLogPath(p config.Paths, now time.Time) (string, error) {
	if err := os.MkdirAll(p.LogsDir, 0o755); err != nil {
		return "", err
	}
	base := "build-" + now.Format("20060102-150405")
	candidate := filepath.Join(p.LogsDir, base+".log")
	for n := 2; exists(candidate); n++ {
		candidate = filepath.Join(p.LogsDir, fmt.Sprintf("%s-%d.log", base, n))
	}
	return candidate, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// copyGameLogs copies files in r6/logs modified since start into a folder
// named after the build log.
func copyGameLogs(p config.Paths, logPath string, start time.Time) ([]string, error) {
	src := filepath.Join(p.GameDir, "r6", "logs")
	if !isDir(src) {
		return nil, nil
	}
	var copied []string
	dest := strings.TrimSuffix(logPath, ".log")
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.ModTime().Before(start) {
			return nil
		}
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return err
		}
		target := filepath.Join(dest, d.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		copied = append(copied, target)
		return nil
	})
	return copied, err
}

// attribute maps output lines to the enabled mods whose folder they name,
// as "<ownedName>/<mod>/" with either slash style.
func attribute(output, ownedPath string, enabled []string) map[string][]string {
	owned := filepath.Base(ownedPath)
	pattern := regexp.MustCompile(regexp.QuoteMeta(owned) + `[/\\]([a-z0-9][a-z0-9_-]*)[/\\]`)
	want := map[string]bool{}
	for _, n := range enabled {
		want[n] = true
	}
	found := map[string][]string{}
	// scc lists every file it compiles under "Compiling N files:", which
	// names every mod: those lines are not errors.
	inList := false
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "Compiling ") && strings.HasSuffix(strings.TrimSpace(line), "files:") {
			inList = true
			continue
		}
		if inList {
			if !strings.HasPrefix(strings.TrimSpace(line), "[") {
				continue
			}
			inList = false
		}
		seen := map[string]bool{}
		var names []string
		for _, m := range pattern.FindAllStringSubmatch(line, -1) {
			if want[m[1]] && !seen[m[1]] {
				seen[m[1]] = true
				names = append(names, m[1])
			}
		}
		for _, n := range sortedStrings(names) {
			found[n] = append(found[n], line)
		}
	}
	return found
}

// printProblems prints the compiler errors as sentences, then the label for
// the raw lines that follow.
func printProblems(problems []Problem, notify func(string)) {
	if len(problems) == 0 {
		return
	}
	for i, pr := range problems {
		if i >= MaxShownLines {
			notify(fmt.Sprintf("... %d more problem(s) in the build log.", len(problems)-i))
			break
		}
		notify(pr.Sentence)
	}
	notify("Details:")
}

func printAttribution(found map[string][]string, notify func(string)) {
	if len(found) == 0 {
		notify("No output lines point to a mod. See the build log.")
		return
	}
	shown, total := 0, 0
	names := make([]string, 0, len(found))
	for n := range found {
		names = append(names, n)
	}
	for _, name := range sortedStrings(names) {
		lines := found[name]
		total += len(lines)
		notify(fmt.Sprintf("Errors in mod '%s' (%d line(s)):", name, len(lines)))
		for _, line := range lines {
			if shown >= MaxShownLines {
				break
			}
			notify("  " + line)
			shown++
		}
	}
	if total > MaxShownLines {
		notify("  ... more lines in the build log.")
	}
}

func record(p config.Paths, st *state.State, result *Result, signature, player map[string]string, logPath string) error {
	status := result.Status
	if status == "skipped" {
		status = "ok"
	}
	b := &state.Build{
		Time:                  actionlog.Now(),
		Result:                status,
		Mods:                  signature,
		CompilationSuccessful: result.Compiled,
		Notes:                 result.Notes,
		Warnings:              result.Warnings,
		Errors:                result.Errors,
		SCCExitCode:           result.SCCExit,
	}
	if result.CacheSHA != "" {
		sha := result.CacheSHA
		b.CacheSHA256 = &sha
	}
	if logPath != "" {
		lp := logPath
		b.LogPath = &lp
	}
	st.SetLastBuild(b)
	// The player-made hashes move only on a build that worked. A failed build
	// leaves them, so the mods still show CHANGED.
	if status == "ok" && player != nil {
		st.SetPlayerHashes(player)
	}
	return st.Save(p.StateFile)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func sortedStrings(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// LastBuildLog returns the last build's log: the path in state when it
// exists, else the newest logs/build-*.log. It returns "" when there is none.
func LastBuildLog(p config.Paths, st *state.State) (string, error) {
	last, err := st.LastBuild()
	if err != nil {
		return "", err
	}
	if last != nil && last.LogPath != nil && *last.LogPath != "" && isFile(*last.LogPath) {
		return *last.LogPath, nil
	}
	if isDir(p.LogsDir) {
		logs, err := filepath.Glob(filepath.Join(p.LogsDir, "build-*.log"))
		if err != nil {
			return "", err
		}
		if len(logs) > 0 {
			sort.Strings(logs)
			return logs[len(logs)-1], nil
		}
	}
	return "", nil
}

// searchingForBrokenMod is true while a bisect session is in the state file.
func searchingForBrokenMod(p config.Paths) bool {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return false
	}
	sess, ok := st.Data["bisect"].(map[string]any)
	return ok && len(sess) > 0
}
