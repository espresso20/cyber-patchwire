package tui

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/espresso20/cyber-patchwire/internal/setup"
)

// wizardSteps is a fresh install: the game is blocked, so find_game leads,
// then the redscript install, the launch option, mods and build.
func wizardSteps() []setup.Step {
	return []setup.Step{
		{Key: "game", Title: "Game found", State: setup.Blocked, Detail: "not found", Action: "find_game"},
		{Key: "version", Title: "Game version", State: setup.Done, Detail: "2.5.0"},
		{Key: "redscript", Title: "redscript compiler", State: setup.Needed, Detail: "missing", Action: "install_redscript"},
		{Key: "stock", Title: "Stock script backup", State: setup.Done, Detail: "present"},
		{Key: setup.LaunchKey, Title: "Skip the 'press any key' screen", State: setup.Needed, Detail: "not set", Action: "copy_launch_option"},
		{Key: "mods", Title: "Choose your mods", State: setup.Done, Detail: "1 of 2 on: gig_money", Action: "open_mods"},
		{Key: "build", Title: "Mods built", State: setup.Needed, Detail: "never built", Action: "build"},
	}
}

// allDone marks every step Done except the launch option, which stays
// Needed so Enter has a copy action to show.
func allDone(steps []setup.Step) []setup.Step {
	for i := range steps {
		if steps[i].Action != "open_mods" {
			steps[i].State = setup.Done
			steps[i].Action = ""
		}
	}
	return steps
}

// wizardModel opens the app on the Setup screen with steps and the given
// candidates.
func wizardModel(t *testing.T, steps []setup.Step) (*Model, *fakeBackend) {
	t.Helper()
	f := sample()
	f.steps = steps
	m := newModel(t, f)
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	press(t, m, "0")
	return m, f
}

// setRow sets the state of the step with key k in the fake backend.
func setRow(f *fakeBackend, k string, state setup.State) {
	for i := range f.steps {
		if f.steps[i].Key == k {
			f.steps[i].State = state
			if state == setup.Done {
				f.steps[i].Action = ""
			}
		}
	}
}

func TestSetupStartsOnFirstOpenStep(t *testing.T) {
	f := sample()
	f.steps = wizardSteps()
	m := newModel(t, f)
	m.openSetup()
	if m.screen != screenSetup {
		t.Fatalf("screen = %v, want setup", m.screen)
	}
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0 (the game step)", m.cursor)
	}
	press(t, m, "esc")
	if m.screen != screenMenu {
		t.Errorf("esc from Setup went to %v, want the menu", m.screen)
	}
}

func TestEnterOnFindGameListsCandidatesThenSetsGameAndMovesOn(t *testing.T) {
	m, f := wizardModel(t, wizardSteps())
	f.candidates = []setup.Candidate{
		{Path: "/games/a/Cyberpunk 2077", Source: "Steam", Version: "2.5.0"},
		{Path: "/games/b/Cyberpunk 2077", Source: "GOG", Version: "2.5.0"},
	}
	f.onGameDir = func() { setRow(f, "game", setup.Done) }
	press(t, m, "enter")
	if m.screen != screenFindGame {
		t.Fatalf("enter on find_game opened %v, want the list", m.screen)
	}
	press(t, m, "down", "enter")
	if len(f.gameDirs) != 1 || f.gameDirs[0] != "/games/b/Cyberpunk 2077" {
		t.Fatalf("SetGameDir calls = %q", f.gameDirs)
	}
	if m.screen != screenSetup {
		t.Fatalf("after choosing, screen = %v, want setup", m.screen)
	}
	if m.cursor != setup.FirstOpen(m.steps) || m.steps[m.cursor].Key != "redscript" {
		t.Errorf("cursor on %q, want the first open step (redscript)", m.steps[m.cursor].Key)
	}
}

func TestFindGameWithNoCandidatesGoesStraightToPathInput(t *testing.T) {
	m, _ := wizardModel(t, wizardSteps())
	press(t, m, "enter")
	if m.screen != screenGamePath {
		t.Fatalf("screen = %v, want the path input", m.screen)
	}
}

func TestFindGameListHasPathRowThatOpensInput(t *testing.T) {
	m, f := wizardModel(t, wizardSteps())
	f.candidates = []setup.Candidate{{Path: "/games/a", Source: "Steam", Version: "2.5.0"}}
	press(t, m, "enter", "down", "enter")
	if m.screen != screenGamePath {
		t.Fatalf("path row opened %v, want the path input", m.screen)
	}
	if len(f.gameDirs) != 0 {
		t.Errorf("path row called SetGameDir with %q", f.gameDirs)
	}
}

func TestManualPathInvalidShowsErrorAndKeepsInput(t *testing.T) {
	m, f := wizardModel(t, wizardSteps())
	f.gameDirErr = errTest("/nope is not the game folder. Missing: the r6 folder (the game data)")
	press(t, m, "enter")
	m.input.SetValue("/nope")
	press(t, m, "enter")
	if m.screen != screenGamePath {
		t.Fatalf("invalid path left the input: screen %v", m.screen)
	}
	if !strings.Contains(m.fieldErr, "is not the game folder") {
		t.Errorf("fieldErr = %q", m.fieldErr)
	}
	view := stripANSI(m.render())
	if !strings.Contains(view, "is not the game folder") {
		t.Errorf("error not shown:\n%s", view)
	}
}

func TestEmptyManualPathIsRefused(t *testing.T) {
	m, f := wizardModel(t, wizardSteps())
	press(t, m, "enter")
	press(t, m, "enter")
	if len(f.gameDirs) != 0 || m.fieldErr == "" {
		t.Fatalf("empty path: calls %q, fieldErr %q", f.gameDirs, m.fieldErr)
	}
}

func TestInstallRedscriptNoDoesNothing(t *testing.T) {
	m, f := wizardModel(t, wizardSteps())
	press(t, m, "down", "down", "enter")
	if m.screen != screenInstallConfirm {
		t.Fatalf("enter on redscript opened %v, want the confirm", m.screen)
	}
	press(t, m, "n")
	if f.installs != 0 {
		t.Errorf("installs = %d after no", f.installs)
	}
	if m.screen != screenSetup {
		t.Errorf("no went to %v, want setup", m.screen)
	}
}

func TestInstallRedscriptYesRunsAndReturnsToSetup(t *testing.T) {
	m, f := wizardModel(t, wizardSteps())
	f.onInstall = func() { setRow(f, "redscript", setup.Done) }
	press(t, m, "down", "down", "enter", "y")
	drain(t, m)
	if f.installs != 1 {
		t.Fatalf("installs = %d, want 1", f.installs)
	}
	if m.run == nil || m.run.result == "" || !strings.Contains(stripANSI(m.run.result), "Redscript 1.0.2 is installed.") {
		t.Errorf("result panel missing: %q", m.run.result)
	}
	if !strings.Contains(strings.Join(m.run.lines, "\n"), "Checksum OK") {
		t.Errorf("say lines missing: %q", m.run.lines)
	}
	press(t, m, "esc")
	if m.screen != screenSetup {
		t.Fatalf("esc from the result went to %v, want setup", m.screen)
	}
	if m.cursor != setup.FirstOpen(m.steps) {
		t.Errorf("cursor = %d, want the first open step %d", m.cursor, setup.FirstOpen(m.steps))
	}
	if m.steps[m.cursor].Key != "game" {
		t.Errorf("cursor on %q, want game (still Blocked)", m.steps[m.cursor].Key)
	}
}

func TestInstallRedscriptErrorShowsRedPanel(t *testing.T) {
	m, f := wizardModel(t, wizardSteps())
	f.installErr = errTest("checksum mismatch")
	press(t, m, "down", "down", "enter", "y")
	drain(t, m)
	if !strings.Contains(stripANSI(m.run.result), "checksum mismatch") {
		t.Errorf("error panel missing: %q", m.run.result)
	}
}

func TestEnterOnBuildRunsBuildAndReturnsToSetup(t *testing.T) {
	steps := allDone(wizardSteps())
	for i := range steps {
		if steps[i].Key == "build" {
			steps[i].State = setup.Needed
			steps[i].Action = "build"
		}
	}
	m, _ := wizardModel(t, steps)
	press(t, m, "down", "down", "down", "down", "down", "down", "enter")
	if m.screen != screenRun {
		t.Fatalf("enter on build opened %v, want the run screen", m.screen)
	}
	drain(t, m)
	press(t, m, "esc")
	if m.screen != screenSetup {
		t.Fatalf("esc from the build went to %v, want setup", m.screen)
	}
}

func TestEnterOnModsOpensModsAndEscReturnsToSetup(t *testing.T) {
	m, _ := wizardModel(t, wizardSteps())
	press(t, m, "down", "down", "down", "down", "down", "enter")
	if m.screen != screenMods {
		t.Fatalf("enter on mods opened %v", m.screen)
	}
	press(t, m, "esc")
	if m.screen != screenSetup {
		t.Fatalf("esc from mods went to %v, want setup", m.screen)
	}
	if m.cursor != 5 {
		t.Errorf("cursor = %d, want 5 (the mods row)", m.cursor)
	}
	press(t, m, "esc")
	if m.screen != screenMenu {
		t.Errorf("esc from setup went to %v, want the menu", m.screen)
	}
}

func TestEnterOnCopyLaunchOptionCopies(t *testing.T) {
	m, f := wizardModel(t, wizardSteps())
	press(t, m, "down", "down", "down", "down", "enter")
	if len(f.copied) != 1 || f.copied[0] != setup.LaunchOption {
		t.Fatalf("clipboard got %q", f.copied)
	}
}

func TestEnterAfterAllDoneLaunches(t *testing.T) {
	steps := allDone(wizardSteps())
	m, f := wizardModel(t, steps)
	press(t, m, "enter")
	drain(t, m)
	if f.launched != 1 {
		t.Fatalf("launched = %d, want 1", f.launched)
	}
}

func TestAllDoneHelpShowsLaunch(t *testing.T) {
	m, _ := wizardModel(t, allDone(wizardSteps()))
	if !hasHelp(m.setupKeys(), "enter", "launch") {
		t.Error("all done: help does not show enter launch")
	}
	press(t, m, "down", "down", "down", "down", "down")
	if !hasHelp(m.setupKeys(), "enter", "choose mods") {
		t.Error("mods row: help does not show enter choose mods")
	}
}

func TestHelpShowsFixOnStepWithAction(t *testing.T) {
	m, _ := wizardModel(t, wizardSteps())
	if !hasHelp(m.setupKeys(), "enter", "fix") {
		t.Error("open step: help does not show enter fix")
	}
	press(t, m, "down", "down", "down", "down", "down")
	if !hasHelp(m.setupKeys(), "enter", "choose mods") {
		t.Error("mods row: help does not show enter choose mods")
	}
}

// hasHelp reports whether a help binding has the given key and description.
func hasHelp(bs []key.Binding, k, desc string) bool {
	for _, b := range bs {
		if b.Help().Key == k && b.Help().Desc == desc {
			return true
		}
	}
	return false
}
