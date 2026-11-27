package tui

import (
	"errors"
	"strings"
	"testing"
)

func TestResetChoiceShowsBothRows(t *testing.T) {
	m := newModel(t, sample())
	press(t, m, "6")
	if m.screen != screenResetChoice {
		t.Fatalf("6 opened %v", m.screen)
	}
	out := m.render()
	for _, want := range []string{"// RESET", "Reset to stock: restore the game's scripts and remove the mod scripts. The tool stays set up.", "Uninstall everything: put the game back exactly as it was and remove the tool's setup. Mods and settings are kept."} {
		if !strings.Contains(out, want) {
			t.Errorf("choice screen lacks %q", want)
		}
	}
}

func TestResetChoiceRowOneOpensTheResetPanel(t *testing.T) {
	m := newModel(t, sample())
	press(t, m, "6", "down", "up", "enter")
	if m.screen != screenReset {
		t.Fatalf("row 1 opened %v", m.screen)
	}
}

func TestUninstallWrongWordShowsErrorAndDoesNotRun(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "6", "2", "n", "o", "p", "e", "enter")
	if m.screen != screenUninstall {
		t.Fatalf("screen = %v", m.screen)
	}
	if !strings.Contains(m.render(), "Type uninstall to confirm.") {
		t.Fatal("no error shown for a wrong word")
	}
	if be.uninstalls != 0 {
		t.Fatalf("uninstall ran %d times", be.uninstalls)
	}
}

func TestUninstallTypedWordRunsTheBackend(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "6", "2", "u", "n", "i", "n", "s", "t", "a", "l", "l", "enter")
	drain(t, m)
	if be.uninstalls != 1 {
		t.Fatalf("uninstall ran %d times", be.uninstalls)
	}
	if !strings.Contains(strings.Join(m.run.lines, "\n"), "Uninstalled. The game is back to stock.") {
		t.Fatalf("lines: %v", m.run.lines)
	}
	if !strings.Contains(m.run.result, "back to stock") {
		t.Fatalf("result panel: %q", m.run.result)
	}
}

func TestUninstallErrorShowsErrorPanel(t *testing.T) {
	be := sample()
	be.uninstallErr = errors.New("boom")
	m := newModel(t, be)
	press(t, m, "6", "2", "u", "n", "i", "n", "s", "t", "a", "l", "l", "enter")
	drain(t, m)
	if !strings.Contains(m.run.result, "boom") {
		t.Fatalf("result panel: %q", m.run.result)
	}
}

func TestUninstallEscCancels(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "6", "2", "u", "esc")
	if m.screen != screenMenu {
		t.Fatalf("esc went to %v", m.screen)
	}
	if be.uninstalls != 0 {
		t.Fatal("uninstall ran after esc")
	}
}
