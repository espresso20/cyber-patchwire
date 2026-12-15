// Package setup lists what a new player still has to do before the game runs
// with the mods. It reads only: no file is written, no command is run except
// through the doctor Runner, and no Steam file is touched. The interactive
// wizard will reuse these step functions.
package setup

import (
	"fmt"
	"os"
	"strings"
	"syscall"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/state"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// LaunchOption is the Steam launch option this package explains and copies.
const LaunchOption = "-skipStartScreen"

// LaunchKey is the Key of the launch option step.
const LaunchKey = "steam_launch_option"

// TestedVersions lists the game versions the mods have been tried on. Any
// other version makes the version step Needed.
var TestedVersions = []string{"2.5.0"}

// State is the state of one setup step.
type State int

// States. Done needs nothing. Needed has a todo list. Blocked stops the
// other steps from working. Unknown means the check could not be made.
const (
	Done State = iota
	Needed
	Blocked
	Unknown
)

// Step is one setup check. Detail is one line on what was found. What is one
// line that says why the step matters; the TUI shows it under the title when
// the step is not Done. Todo is the instruction list, shown when the step is
// not Done; the caller numbers it. Action names what Enter does on the step.
// It is set when the step is not Done, except for the mods step, which always
// has one. The values are "find_game", "install_redscript", "build",
// "open_mods", "copy_launch_option" or "" for none.
type Step struct {
	Key, Title string
	State      State
	Detail     string
	What       string
	Todo       []string
	Action     string
}

// Steps runs every setup check in order. steamUserdata is Steam's userdata
// folder, as doctor.LaunchOptionsCheck takes it. The runner is part of the
// signature for the wizard; no step runs a command yet.
func Steps(p config.Paths, _ doctor.Runner, steamUserdata string) []Step {
	steps := []Step{
		gameStep(p),
		versionStep(p),
		redscriptStep(p),
		stockStep(p),
	}
	// On Linux, Skip start screen is a switch on the Mods screen that sets the
	// option itself, so it is not a step.
	if p.Platform != config.Linux {
		steps = append(steps, launchOptionStep(steamUserdata))
	}
	steps = append(steps, modsStep(p), buildStep(p))
	if g := gameUpdateStep(p); g != nil {
		steps = append([]Step{*g}, steps...)
	}
	return steps
}

// GameUpdateKey is the Key of the game update step.
const GameUpdateKey = "game_update"

// gameUpdateStep is the step that opens when the game version changed. It
// is nil when no update is waiting.
func gameUpdateStep(p config.Paths) *Step {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil
	}
	pend := build.PendingGameUpdate(p, st)
	if pend == nil {
		return nil
	}
	s := &Step{
		Key: GameUpdateKey, Title: "Game update", State: Blocked,
		Detail: fmt.Sprintf("Cyberpunk updated to %s (was %s)", pend.New, pend.Old),
		What:   "Build and Launch are paused until PatchWire is updated for the new version.",
	}
	if pend.SavesBackup != "" {
		s.Detail += ". Your saves were backed up"
	}
	if pend.Stock == "" {
		s.Todo = []string{
			"Check that your redscript works with game " + pend.New + ".",
			"Refresh the stock backup of the game's scripts.",
		}
	}
	s.Todo = append(s.Todo,
		"Build.",
		"Run patchwire setup game-update in a terminal to do these steps with prompts.")
	return s
}

// Open counts the steps that are not Done.
func Open(steps []Step) int {
	n := 0
	for _, s := range steps {
		if s.State != Done {
			n++
		}
	}
	return n
}

// Waiting counts the steps that are Needed or Blocked, the ones the menu
// hint reports.
func Waiting(steps []Step) int {
	n := 0
	for _, s := range steps {
		if s.State == Needed || s.State == Blocked {
			n++
		}
	}
	return n
}

// FirstOpen returns the index of the first step that is not Done, or 0 when
// every step is Done.
func FirstOpen(steps []Step) int {
	for i, s := range steps {
		if s.State != Done {
			return i
		}
	}
	return 0
}

// Badge is the fixed-width state label: [ OK ] green, [TODO] amber, [FAIL]
// red, [ ?? ] dim. Plain themes get the text only.
func Badge(t ui.Theme, s State) string {
	switch s {
	case Done:
		return t.Bold(ui.OK, "[ OK ]")
	case Needed:
		return t.Bold(ui.Warn, "[TODO]")
	case Blocked:
		return t.Bold(ui.Fail, "[FAIL]")
	}
	return t.Paint(ui.Dim, "[ ?? ]")
}

func gameStep(p config.Paths) Step {
	s := Step{Key: "game", Title: "Game found"}
	if ValidGameDir(p.GameDir) == nil {
		s.State = Done
		s.Detail = p.GameDir
		return s
	}
	s.State = Blocked
	s.Detail = "not found: " + p.GameDir
	s.Todo = []string{"Set game_dir in config.local.json or PATCHWIRE_GAME_DIR."}
	s.Action = "find_game"
	return s
}

func versionStep(p config.Paths) Step {
	s := Step{Key: "version", Title: "Game version"}
	version := build.GameVersion(p)
	if version == "" {
		s.State = Unknown
		s.Detail = "could not read CFBundleShortVersionString from Info.plist"
		if p.Platform == config.Linux {
			s.Detail = "could not read ProductVersion from " + p.GameExe
		}
		return s
	}
	if !isTested(version) {
		s.State = Needed
		s.Detail = version + " has not been tested with these mods"
		s.Todo = []string{"The mods may still work. If the game crashes, use Doctor > Crash."}
		return s
	}
	s.State = Done
	s.Detail = version
	return s
}

func isTested(version string) bool {
	for _, v := range TestedVersions {
		if v == version {
			return true
		}
	}
	return false
}

func redscriptStep(p config.Paths) Step {
	s := Step{Key: "redscript", Title: "redscript compiler"}
	switch {
	case !isFile(p.SCC):
		s.State = Needed
		s.Detail = "missing: " + p.SCC
	case syscall.Access(p.SCC, 1) != nil:
		s.State = Needed
		s.Detail = "not executable: " + p.SCC
	case !isFile(p.Dylib):
		s.State = Needed
		s.Detail = "missing: " + p.Dylib
	default:
		s.State = Done
		s.Detail = "present"
		return s
	}
	s.Todo = []string{"Download redscript 1.0.2 for macOS from github.com/jac3km4/redscript/releases, " +
		"and unzip it into the game folder so engine/tools/scc exists."}
	if p.Platform == config.Linux {
		s.Todo = []string{"Install the Linux build of redscript " + LinuxRelease.Version + ": run patchwire setup install-redscript. " +
			"It goes beside the Windows scc.exe and does not replace it."}
	}
	s.Action = "install_redscript"
	return s
}

func stockStep(p config.Paths) Step {
	s := Step{Key: "stock", Title: "Stock script backup"}
	switch {
	case !isFile(p.StockBackup):
		s.State = Needed
		s.Detail = "missing: " + p.StockBackup
	case !isFile(p.StockSHAFile):
		s.State = Needed
		s.Detail = "missing: " + p.StockSHAFile
	default:
		s.State = Done
		s.Detail = "present"
		return s
	}
	s.Todo = []string{"Press Enter to run a build. It backs up the game's original scripts first."}
	s.Action = "build"
	return s
}

// launchTodo is the instruction list for the launch option. The text is
// shown as written; the caller adds the numbers.
var launchTodo = []string{
	"Open Steam and go to your Library.",
	"Right-click Cyberpunk 2077 and choose Properties.",
	"On the General tab, find Launch Options.",
	"Type -skipStartScreen into the box. If there is already text there, add a space and put it at the end.",
	"Close the Properties window. Steam saves it automatically.",
	"If this still shows as not set, quit Steam completely (Steam menu > Quit Steam) and come back. Steam writes the setting to disk when it quits.",
}

const launchWhat = "What it does: skips the 'press any key' breach screen, so the game goes straight to the main menu. " +
	"The intro videos before it still play."

func launchOptionStep(steamUserdata string) Step {
	s := Step{Key: LaunchKey, Title: "Skip the 'press any key' screen", What: launchWhat}
	status, detail := doctor.LaunchOptionsCheck(steamUserdata)
	switch status {
	case "PASS":
		s.State = Done
		s.Detail = LaunchOption + " is set"
		return s
	case "WARN":
		s.State = Needed
		s.Detail = LaunchOption + " is not set"
	default:
		s.State = Unknown
		s.Detail = detail
	}
	s.Todo = append([]string(nil), launchTodo...)
	s.Action = "copy_launch_option"
	return s
}

// modsStep is always Done. It lists the enabled mods by title, and its
// Action opens the Mods screen.
func modsStep(p config.Paths) Step {
	s := Step{Key: "mods", Title: "Choose your mods", State: Done, Action: "open_mods"}
	cat, err := importer.Discover(p)
	if err != nil {
		s.Detail = err.Error()
		return s
	}
	var titles []string
	for _, m := range cat.Enabled() {
		titles = append(titles, m.Title)
	}
	s.Detail = fmt.Sprintf("%d of %d on", len(titles), len(cat.Mods))
	if len(titles) > 0 {
		s.Detail += ": " + strings.Join(titles, ", ")
	}
	return s
}

func buildStep(p config.Paths) Step {
	s := Step{Key: "build", Title: "Mods built"}
	st, err := state.Load(p.StateFile)
	if err != nil {
		s.State = Unknown
		s.Detail = err.Error()
		return s
	}
	last, err := st.LastBuild()
	if err != nil {
		s.State = Unknown
		s.Detail = err.Error()
		return s
	}
	would, err := build.WouldRebuild(p, st)
	if err != nil {
		s.State = Unknown
		s.Detail = err.Error()
		return s
	}
	switch {
	case last == nil:
		s.State = Needed
		s.Detail = "never built"
	case last.Result != "ok":
		s.State = Needed
		s.Detail = "last build failed: see Doctor > Logs"
	case would:
		s.State = Needed
		s.Detail = "Changes waiting: launch or build to apply them"
	default:
		s.State = Done
		s.Detail = "up to date"
		return s
	}
	s.Todo = []string{"Run Build or Launch."}
	s.Action = "build"
	return s
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
