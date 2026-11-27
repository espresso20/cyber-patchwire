package tui

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/espresso20/cyber-patchwire/internal/setup"
)

// setupSteps is a checklist with the launch option open at index 4, the way
// the real steps look on a fresh install.
func setupSteps() []setup.Step {
	return []setup.Step{
		{Key: "game", Title: "Game found", State: setup.Done, Detail: "/games/cp2077"},
		{Key: "version", Title: "Game version", State: setup.Done, Detail: "2.5.0"},
		{
			Key: "redscript", Title: "redscript compiler", State: setup.Needed, Detail: "missing: /games/cp2077/engine/tools/scc",
			Todo: []string{"Download redscript 1.0.2 for macOS from github.com/jac3km4/redscript/releases, and unzip it into the game folder so engine/tools/scc exists."},
		},
		{Key: "stock", Title: "Stock script backup", State: setup.Done, Detail: "present"},
		{
			Key: setup.LaunchKey, Title: "Skip the 'press any key' screen", State: setup.Needed,
			Detail: "-skipStartScreen is not set", What: "What it does: skips the breach screen.",
			Todo: []string{"Open Steam and go to your Library.", "Right-click Cyberpunk 2077 and choose Properties."},
		},
		{Key: "build", Title: "Mods built", State: setup.Done, Detail: "up to date"},
	}
}

func setupModel(t *testing.T, steps []setup.Step) (*Model, *fakeBackend) {
	t.Helper()
	f := sample()
	f.steps = steps
	m := newModel(t, f)
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	return m, f
}

func TestMenuZeroOpensSetupOnFirstOpenStep(t *testing.T) {
	m, _ := setupModel(t, setupSteps())
	if m.cursor != 0 || mainMenu[0].key != "0" {
		t.Fatalf("Setup is not the first menu entry: %+v", mainMenu[0])
	}
	press(t, m, "0")
	if m.screen != screenSetup {
		t.Fatalf("0 opened screen %v", m.screen)
	}
	if m.cursor != 2 {
		t.Fatalf("cursor = %d, want 2 (redscript, the first step that is not Done)", m.cursor)
	}
	press(t, m, "esc")
	if m.screen != screenMenu {
		t.Fatalf("esc did not return to the menu: %v", m.screen)
	}
}

func TestSetupCursorStartsAtZeroWhenAllDone(t *testing.T) {
	steps := setupSteps()
	for i := range steps {
		steps[i].State = setup.Done
	}
	m, _ := setupModel(t, steps)
	press(t, m, "0")
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", m.cursor)
	}
}

func TestSetupCopyCallsClipboardOnLaunchStep(t *testing.T) {
	m, f := setupModel(t, setupSteps())
	press(t, m, "0", "down", "down", "c")
	if len(f.copied) != 1 || f.copied[0] != "-skipStartScreen" {
		t.Fatalf("clipboard got %q", f.copied)
	}
	if m.flash != "Copied -skipStartScreen. Paste it into Launch Options." {
		t.Errorf("flash = %q", m.flash)
	}
}

func TestSetupCopyDoesNothingOnOtherSteps(t *testing.T) {
	m, f := setupModel(t, setupSteps())
	press(t, m, "0", "c")
	if len(f.copied) != 0 || m.flash != "" {
		t.Fatalf("c on the redscript step copied %q, flash %q", f.copied, m.flash)
	}
}

func TestSetupCopyFailureShowsProblem(t *testing.T) {
	m, f := setupModel(t, setupSteps())
	f.copyErr = errTest("no pbcopy")
	press(t, m, "0", "down", "down", "c")
	if !strings.Contains(m.problem, "Copy failed: no pbcopy") {
		t.Errorf("problem = %q", m.problem)
	}
}

func TestSetupRecheckRunsStepsAgain(t *testing.T) {
	m, f := setupModel(t, setupSteps())
	press(t, m, "0")
	if !strings.Contains(stripANSI(m.render()), "2 things to do") {
		t.Fatalf("summary missing before re-check:\n%s", m.render())
	}
	for i := range f.steps {
		f.steps[i].State = setup.Done
	}
	press(t, m, "r")
	if !strings.Contains(stripANSI(m.render()), "All set. You're ready to play.") {
		t.Errorf("r did not re-run the steps:\n%s", stripANSI(m.render()))
	}
}

func TestSetupSummaryCountsOpenSteps(t *testing.T) {
	steps := setupSteps()
	steps[2].State = setup.Needed
	steps[3].State = setup.Unknown
	m, _ := setupModel(t, steps)
	press(t, m, "0")
	view := stripANSI(m.render())
	if !strings.Contains(view, "3 things to do") {
		t.Errorf("summary wrong:\n%s", view)
	}
}

func TestSetupSummaryAllDone(t *testing.T) {
	steps := setupSteps()
	for i := range steps {
		steps[i].State = setup.Done
	}
	m, _ := setupModel(t, steps)
	press(t, m, "0")
	if !strings.Contains(stripANSI(m.render()), "All set. You're ready to play.") {
		t.Errorf("all-done summary missing:\n%s", stripANSI(m.render()))
	}
}

func TestMenuHintShowsOnlyForNeededOrBlocked(t *testing.T) {
	steps := setupSteps()
	m, _ := setupModel(t, steps)
	if !strings.Contains(stripANSI(m.render()), "Setup: 2 to do") {
		t.Fatalf("menu hint missing:\n%s", stripANSI(m.render()))
	}
	steps[2].State = setup.Done
	steps[4].State = setup.Unknown
	m, _ = setupModel(t, steps)
	if strings.Contains(stripANSI(m.render()), "Setup:") {
		t.Errorf("menu hint shown with only Unknown steps:\n%s", stripANSI(m.render()))
	}
}

func TestSetupBoxShowsInstructionsOfHighlightedStep(t *testing.T) {
	m, _ := setupModel(t, setupSteps())
	press(t, m, "0", "down", "down")
	view := stripANSI(m.render())
	for _, want := range []string{
		"Skip the 'press any key' screen",
		"What it does: skips the breach screen.",
		"    1. Open Steam and go to your Library.",
		"    2. Right-click Cyberpunk 2077 and choose Properties.",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("setup view missing %q:\n%s", want, view)
		}
	}
}

func TestSetupHelpShowsCopyOnlyOnLaunchStep(t *testing.T) {
	m, _ := setupModel(t, setupSteps())
	press(t, m, "0")
	if hasKey(m.setupKeys(), "c") {
		t.Error("help offers c on the redscript step")
	}
	press(t, m, "down", "down")
	if !hasKey(m.setupKeys(), "c") {
		t.Error("help hides c on the launch option step")
	}
}

func hasKey(bs []key.Binding, k string) bool {
	for _, b := range bs {
		if b.Help().Key == k {
			return true
		}
	}
	return false
}

// errTest is a plain error for the fake backend.
type errTest string

func (e errTest) Error() string { return string(e) }
