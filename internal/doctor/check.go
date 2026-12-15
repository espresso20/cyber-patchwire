package doctor

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/scriptscan"
	"github.com/espresso20/cyber-patchwire/internal/state"
	"github.com/espresso20/cyber-patchwire/internal/steam"
)

const (
	quarantineAttr     = "com.apple.quarantine"
	launchFlag         = "-skipStartScreen"
	launchOptionsHowTo = "Add -skipStartScreen in Steam: right-click Cyberpunk 2077, Properties, " +
		"General, Launch Options. Keep any other text already there."
	xOK = 1 // X_OK for syscall.Access
)

// UnplacedLabel is the label of the check for files PatchWire did not place.
const UnplacedLabel = "Files PatchWire did not place"

// Check is one line of doctor check output, with optional indented items.
type Check struct {
	Status string // PASS, WARN, FAIL or INFO
	Label  string
	Detail string
	Extra  []string
	// Paths holds, for a check whose items are files or folders, the full path
	// of each item in Extra, in the same order.
	Paths []string
}

// Lines formats the check as doctor check prints it.
func (c Check) Lines() []string {
	lines := []string{fmt.Sprintf("%-4s  %s: %s", c.Status, c.Label, c.Detail)}
	for _, item := range c.Extra {
		lines = append(lines, "        "+item)
	}
	return lines
}

// Checks runs every doctor check. steamUserdata is Steam's userdata folder.
func Checks(p config.Paths, r Runner, steamUserdata string) ([]Check, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil, err
	}
	var out []Check
	add := func(status, label, detail string, extra ...string) {
		out = append(out, Check{Status: status, Label: label, Detail: detail, Extra: extra})
	}

	if isDir(p.GameDir) {
		add("PASS", "game folder", p.GameDir)
	} else {
		add("FAIL", "game folder", "not found: "+p.GameDir)
	}

	version := build.GameVersion(p)
	_, stockVersion, _, err := game.EffectiveStock(p, st)
	if err != nil {
		return nil, err
	}
	pend := build.PendingGameUpdate(p, st)
	switch {
	case pend != nil:
		add("FAIL", "game version", fmt.Sprintf(
			"Cyberpunk updated to %s (was %s). Builds are paused. Open Setup, Game update.", pend.New, pend.Old))
	case version == "":
		if p.Platform == config.Linux {
			add("WARN", "game version", "could not read the version from Cyberpunk2077.exe")
		} else {
			add("WARN", "game version", "could not read CFBundleShortVersionString from Info.plist")
		}
	case stockVersion == "":
		add("WARN", "game version", version+", no stock version recorded")
	case version != stockVersion:
		add("WARN", "game version", fmt.Sprintf("%s differs from stock recorded %s", version, stockVersion))
	default:
		add("PASS", "game version", fmt.Sprintf("%s (matches stock)", version))
	}

	switch {
	case !isFile(p.SCC):
		add("FAIL", "scc", "missing: "+p.SCC)
	case syscall.Access(p.SCC, xOK) != nil:
		add("FAIL", "scc", "not executable: "+p.SCC)
	default:
		add("PASS", "scc", "present and executable: "+p.SCC)
	}

	if isFile(p.Dylib) {
		add("PASS", "dylib", p.Dylib)
	} else {
		add("FAIL", "dylib", "missing: "+p.Dylib)
	}

	switch {
	case p.Platform == config.Linux:
		// Linux has no quarantine attribute.
	case isFile(p.SCC):
		rc, _, _ := r.Run([]string{"xattr", "-p", quarantineAttr, p.SCC}, 0)
		if rc == 0 {
			add("FAIL", "quarantine", fmt.Sprintf(
				"%s is set on scc. To clear it, run (patchwire does not run it): xattr -d %s \"%s\"",
				quarantineAttr, quarantineAttr, p.SCC))
		} else {
			add("PASS", "quarantine", "not set on scc")
		}
	default:
		add("WARN", "quarantine", "not checked, scc is missing")
	}

	if !isFile(p.StockBackup) {
		add("FAIL", "stock backup", "missing: "+p.StockBackup)
	} else {
		digest, err := build.Sha256File(p.StockBackup)
		if err != nil {
			return nil, err
		}
		recorded := st.StockSHA256()
		shaFile := readShaFile(p.StockSHAFile)
		switch {
		case recorded != "" && digest != recorded:
			add("FAIL", "stock backup", fmt.Sprintf("sha256 %s does not match stock_sha256 in state", digest[:12]))
		case shaFile != "" && digest != shaFile:
			add("FAIL", "stock backup", fmt.Sprintf("sha256 %s does not match %s", digest[:12], filepath.Base(p.StockSHAFile)))
		case recorded == "":
			add("WARN", "stock backup", "present, not yet recorded in state (the next build records it)")
		default:
			add("PASS", "stock backup", fmt.Sprintf("present, sha256 matches stock_sha256 (%s)", digest[:12]))
		}
	}

	kind, _, err := build.CacheKind(p, st)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "missing":
		add("FAIL", "script cache", "missing: "+p.ScriptCache)
	case "stock", "last build":
		add("PASS", "script cache", "matches "+kind)
	default:
		add("WARN", "script cache",
			"unknown: matches neither the stock backup nor the last build (foreign or manual build)")
	}

	unplaced, err := unplacedFiles(p)
	if err != nil {
		return nil, err
	}
	if len(unplaced) > 0 {
		var labels, paths []string
		for _, u := range unplaced {
			labels = append(labels, u.label)
			paths = append(paths, u.path)
		}
		add("WARN", UnplacedLabel, unplacedDetail(len(unplaced)), labels...)
		out[len(out)-1].Paths = paths
	} else {
		add("PASS", UnplacedLabel, "none in r6/scripts or the archive folder")
	}

	cat, err := importer.Discover(p)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(p.LegacyOwnedScripts); err == nil {
		add("WARN", "old scripts folder", "old cp2077 scripts folder present; the next build removes it", p.LegacyOwnedScripts)
	}
	enabled := cat.Scripted()
	problems, err := syncProblems(p.OwnedScripts, enabled)
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		add("WARN", "owned scripts", fmt.Sprintf("%d difference(s) from enabled mods (run build)", len(problems)), problems...)
	} else {
		add("PASS", "owned scripts", fmt.Sprintf("in sync with %d enabled mod(s)", len(enabled)))
	}

	conflicts := scriptConflictCheck(enabled)
	add(conflicts.Status, conflicts.Label, conflicts.Detail, conflicts.Extra...)

	if c, ok := archiveOverlapCheck(p, cat.Enabled()); ok {
		add(c.Status, c.Label, c.Detail, c.Extra...)
	}

	if len(cat.Invalid) > 0 {
		var items []string
		for _, inv := range cat.Invalid {
			items = append(items, inv.Name+": "+inv.Reason)
		}
		add("WARN", "mod folders", fmt.Sprintf("%d invalid, skipped", len(cat.Invalid)), items...)
	} else {
		add("PASS", "mod folders", fmt.Sprintf("%d valid, none invalid", len(cat.Mods)))
	}

	probe := p.GameDir
	if !isDir(probe) {
		home, _ := os.UserHomeDir()
		probe = home
	}
	free, err := freeBytes(probe)
	if err != nil {
		return nil, err
	}
	freeGB := float64(free) / (1024 * 1024 * 1024)
	if free < config.MinFreeBytes {
		add("WARN", "free disk space", fmt.Sprintf("%.1f GB free on the game volume (under 2 GB)", freeGB))
	} else {
		add("PASS", "free disk space", fmt.Sprintf("%.1f GB free", freeGB))
	}

	if label, status, detail, ok := saveBackupCheck(p); ok {
		add(status, label, detail)
	}

	steamArgv := hostos.SteamRunningArgv()
	if rc, _, _ := r.Run(steamArgv, 0); rc == 0 {
		add("PASS", "Steam", "running")
	} else {
		add("WARN", "Steam", "not running ("+steamArgv[len(steamArgv)-1]+"). Start Steam before launching the game")
	}

	status, detail := LaunchOptionsCheck(steamUserdata)
	if p.Platform == config.Linux {
		// Optional, and a switch on the Mods screen: a note, not a warning.
		switch status {
		case "PASS":
			detail = "Skip start screen is on"
		case "WARN":
			status, detail = "INFO", "Skip start screen is off. Turn it on in Mods, or run: patchwire launch-options --skip-start-screen on --close-steam"
		}
	}
	add(status, "steam launch options", detail)
	if frameworks.Supported(p) {
		out = append(out, frameworksCheck(p, cat.Enabled(), LaunchOptions(steamUserdata)))
	}
	return out, nil
}

// scriptConflictCheck compares the scripts of the enabled mods. INFO notes
// pass: they never stop or change a build on their own.
func scriptConflictCheck(enabled []mods.Mod) Check {
	rep := scriptscan.Scan(enabled)
	var items []string
	for _, c := range rep.Conflicts {
		items = append(items, c.Message)
	}
	n := len(rep.Conflicts)
	switch rep.Worst() {
	case scriptscan.Fail:
		return Check{Status: "WARN", Label: "script conflicts", Detail: fmt.Sprintf("%d found; the build will probably fail", n), Extra: items}
	case scriptscan.Warn:
		return Check{Status: "WARN", Label: "script conflicts", Detail: fmt.Sprintf("%d found; the build still runs, but some changes are lost", n), Extra: items}
	case scriptscan.Info:
		return Check{Status: "PASS", Label: "script conflicts", Detail: fmt.Sprintf("%d note(s), nothing that stops a build", n), Extra: items}
	}
	return Check{Status: "PASS", Label: "script conflicts", Detail: fmt.Sprintf("none among %d enabled script mod(s)", len(enabled))}
}

// archiveOverlapCheck lists archives that change the same game files. It is
// INFO at worst: overlaps are often meant, for example a patch built on another
// mod. ok is false when there is nothing to say.
func archiveOverlapCheck(p config.Paths, enabled []mods.Mod) (Check, bool) {
	rep, err := modarchive.Overlaps(p, enabled)
	if err != nil {
		return Check{Status: "WARN", Label: "archive overlaps", Detail: "could not check: " + err.Error()}, true
	}
	var items []string
	for _, o := range rep.Overlaps {
		items = append(items, o.Message)
	}
	items = append(items, rep.Notes...)
	switch {
	case len(rep.Overlaps) > 0:
		return Check{Status: "INFO", Label: "archive overlaps", Detail: fmt.Sprintf("%d pair(s) change the same game files", len(rep.Overlaps)), Extra: items}, true
	case len(rep.Notes) > 0:
		return Check{Status: "INFO", Label: "archive overlaps", Detail: fmt.Sprintf("%d file(s) could not be read", len(rep.Notes)), Extra: items}, true
	case rep.Checked > 0:
		return Check{Status: "PASS", Label: "archive overlaps", Detail: fmt.Sprintf("none among %d archive file(s)", rep.Checked)}, true
	}
	return Check{}, false
}

// saveBackupCheck says how many save backups there are. A WARN when saves
// exist and no backup does; nothing when there are neither.
func saveBackupCheck(p config.Paths) (label, status, detail string, ok bool) {
	in, err := saves.ForPaths(p).Info()
	if err != nil {
		return "Save backups", "WARN", "could not read: " + err.Error(), true
	}
	switch {
	case in.Newest != nil:
		return "Save backups", "INFO", fmt.Sprintf("%d, newest %s", in.BackupCount, saves.Ago(time.Now(), *in.Newest)), true
	case in.Count > 0:
		return "Save backups", "WARN", "No save backups yet. Run: patchwire saves backup", true
	}
	return "", "", "", false
}

// LaunchOptionsCheck reads -skipStartScreen from the app's launch options in
// every Steam localconfig.vdf under userdataDir. It never writes the file.
func LaunchOptionsCheck(userdataDir string) (status, detail string) {
	var files []string
	if isDir(userdataDir) {
		files, _ = filepath.Glob(filepath.Join(userdataDir, "*", "config", "localconfig.vdf"))
		sort.Strings(files)
	}
	if len(files) == 0 {
		return "INFO", fmt.Sprintf("localconfig.vdf not found under %s. Set the option by hand: %s",
			userdataDir, launchOptionsHowTo)
	}
	seenBlock := false
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			return "INFO", fmt.Sprintf("could not read %s: %v", path, err)
		}
		found, options := steam.AppLaunchOptions(string(data), steam.AppID)
		seenBlock = seenBlock || found
		for _, opt := range strings.Fields(options) {
			if opt == launchFlag {
				return "PASS", launchFlag + " is in the launch options"
			}
		}
	}
	if seenBlock {
		return "WARN", fmt.Sprintf("%s is not in the launch options. %s", launchFlag, launchOptionsHowTo)
	}
	return "WARN", fmt.Sprintf("no launch options for app %s in localconfig.vdf. %s", steam.AppID, launchOptionsHowTo)
}

// unplaced is one file or folder PatchWire did not place: its label as the
// check shows it, and its full path.
type unplaced struct {
	label string
	path  string
}

// unplacedFiles lists what PatchWire did not place. In r6/scripts those are
// the .reds files and the folders holding .reds files, directly under the
// folder, other than patchwire/ and the old cp2077/ folder. Stock state records
// no list of the game's own entries, so only .reds files count. In the
// archive folder those are the files the ledger does not own.
func unplacedFiles(p config.Paths) ([]unplaced, error) {
	var out []unplaced
	if isDir(p.ScriptsRoot) {
		entries, err := os.ReadDir(p.ScriptsRoot)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name := e.Name()
			path := filepath.Join(p.ScriptsRoot, name)
			if strings.HasPrefix(name, ".") || path == p.OwnedScripts || path == p.LegacyOwnedScripts {
				continue
			}
			label := "r6/scripts/" + name
			if e.IsDir() {
				found, err := holdsReds(path)
				if err != nil {
					return nil, err
				}
				if found {
					out = append(out, unplaced{label: label + "/", path: path})
				}
				continue
			}
			if strings.EqualFold(filepath.Ext(name), ".reds") {
				out = append(out, unplaced{label: label, path: path})
			}
		}
	}
	for _, name := range modarchive.Unplaced(p) {
		out = append(out, unplaced{label: archiveLabel(p) + name, path: filepath.Join(p.ArchiveDir, name)})
	}
	return out, nil
}

// holdsReds reports whether a .reds file is anywhere under dir. Hidden entries
// are skipped.
func holdsReds(dir string) (bool, error) {
	found := false
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if found {
			return fs.SkipAll
		}
		if strings.HasPrefix(d.Name(), ".") && path != dir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".reds") {
			found = true
		}
		return nil
	})
	return found, err
}

// unplacedDetail is the detail line of the unplaced check.
func unplacedDetail(n int) string {
	what := fmt.Sprintf("%d files or folders", n)
	if n == 1 {
		what = "1 file or folder"
	}
	return what + " PatchWire did not place. They may be mods you installed by hand. PatchWire leaves them alone."
}

// syncProblems compares patchwire/ with the enabled mods: extra entries, and for
// each mod a missing, extra or changed file by sha256.
func syncProblems(owned string, enabled []mods.Mod) ([]string, error) {
	var problems []string
	wanted := map[string]bool{}
	for _, m := range enabled {
		wanted[m.Name] = true
	}
	if isDir(owned) {
		entries, err := os.ReadDir(owned)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !wanted[e.Name()] {
				problems = append(problems, "extra entry: patchwire/"+e.Name())
			}
		}
	}
	for _, m := range enabled {
		dst := filepath.Join(owned, m.Name)
		if !isDir(dst) {
			problems = append(problems, "missing folder: patchwire/"+m.Name+"/")
			continue
		}
		expected := map[string]string{}
		for _, rel := range m.RedsFiles {
			sum, err := build.Sha256File(filepath.Join(m.Path, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			expected[rel] = sum
		}
		actual := map[string]string{}
		err := filepath.WalkDir(dst, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !isFile(path) {
				return nil
			}
			rel, err := filepath.Rel(dst, path)
			if err != nil {
				return err
			}
			sum, err := build.Sha256File(path)
			if err != nil {
				return err
			}
			actual[filepath.ToSlash(rel)] = sum
			return nil
		})
		if err != nil {
			return nil, err
		}
		keys := map[string]bool{}
		for k := range expected {
			keys[k] = true
		}
		for k := range actual {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, rel := range sorted {
			switch {
			case actual[rel] == "" && expected[rel] != "":
				problems = append(problems, "missing: patchwire/"+m.Name+"/"+rel)
			case expected[rel] == "" && actual[rel] != "":
				// the build writes the settings file on purpose for a mod with settings
				if rel == mods.GeneratedFile && len(m.Settings) > 0 {
					continue
				}
				problems = append(problems, "extra: patchwire/"+m.Name+"/"+rel)
			case actual[rel] != expected[rel]:
				problems = append(problems, "changed: patchwire/"+m.Name+"/"+rel)
			}
		}
	}
	return problems, nil
}

// CheckReport runs every check, records the action and returns the checks
// with the exit code: 1 when any check failed, else 0.
func CheckReport(p config.Paths, r Runner, steamUserdata string) ([]Check, int, error) {
	checks, err := Checks(p, r, steamUserdata)
	if err != nil {
		return nil, 0, err
	}
	checks = append([]Check{modeCheck(p)}, checks...)
	code := 0
	for _, c := range checks {
		if c.Status == "FAIL" {
			code = 1
		}
	}
	if err := actionlog.Record(p.ToolLog, "doctor check", "ok", nil); err != nil {
		return nil, 0, err
	}
	return checks, code, nil
}

// modeCheck is the first doctor line: the mode and where the data lives.
func modeCheck(p config.Paths) Check {
	root := p.Repo
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(root, home+string(filepath.Separator)) {
		root = "~" + strings.TrimPrefix(root, home)
	}
	return Check{Status: "INFO", Label: "Mode", Detail: p.Mode.String() + " \u00b7 Data: " + root}
}

// RunCheck prints every check line through notify, records the action and
// returns 1 when any check failed, else 0.
func RunCheck(p config.Paths, r Runner, steamUserdata string, notify func(string)) (int, error) {
	checks, code, err := CheckReport(p, r, steamUserdata)
	if err != nil {
		return 0, err
	}
	for _, c := range checks {
		for _, line := range c.Lines() {
			notify(line)
		}
	}
	return code, nil
}

// readShaFile returns the first hash in a shasum-format file, or "".
func readShaFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if fields := strings.Fields(sc.Text()); len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// freeBytes is the space available to unprivileged users, as Python's
// shutil.disk_usage(...).free reports it.
func freeBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// LaunchOptions returns the game's launch options from every Steam
// localconfig.vdf under userdataDir, joined by spaces. It never writes the
// files. "" when there are none.
func LaunchOptions(userdataDir string) string {
	files, _ := filepath.Glob(filepath.Join(userdataDir, "*", "config", "localconfig.vdf"))
	sort.Strings(files)
	var all []string
	for _, path := range files {
		data, err := os.ReadFile(path) //nolint:gosec // Steam's own settings file
		if err != nil {
			continue
		}
		if found, options := steam.AppLaunchOptions(string(data), steam.AppID); found && options != "" {
			all = append(all, options)
		}
	}
	return strings.Join(all, " ")
}

// frameworksCheck is the Linux line for the frameworks: whether each one in
// the game can start under Proton, and whether the enabled mods have theirs.
func frameworksCheck(p config.Paths, enabled []mods.Mod, launchOptions string) Check {
	problems := frameworks.LoaderProblems(p, launchOptions)
	for _, m := range enabled {
		if missing := frameworks.Missing(p, m.Requires); len(missing) > 0 {
			problems = append(problems, fmt.Sprintf("'%s' needs %s. Run: patchwire frameworks install %s",
				m.Name, strings.Join(missing, ", "), strings.Join(missing, " ")))
		}
	}
	if len(problems) == 0 {
		var have []string
		for _, f := range frameworks.All {
			if frameworks.Present(p, f) {
				have = append(have, f.Name)
			}
		}
		if len(have) == 0 {
			return Check{Status: "INFO", Label: "frameworks", Detail: "none installed; none needed by the enabled mods"}
		}
		return Check{Status: "PASS", Label: "frameworks", Detail: strings.Join(have, ", ")}
	}
	return Check{Status: "WARN", Label: "frameworks", Detail: problems[0], Extra: problems[1:]}
}

// archiveLabel is the archive mod folder as the game names it, with a
// trailing slash: archive/Mac/mod/ on macOS, archive/pc/mod/ on Linux.
func archiveLabel(p config.Paths) string {
	if r, err := filepath.Rel(p.GameDir, p.ArchiveDir); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r) + "/"
	}
	return "archive/Mac/mod/"
}
