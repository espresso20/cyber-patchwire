package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupCheckExitsOneWhileStepsOpen(t *testing.T) {
	h := newHarness(t, "")
	h.app.SteamUserdata = filepath.Join(t.TempDir(), "userdata")
	code, out, _ := h.run("setup", "--check")
	if code != 1 {
		t.Fatalf("exit %d, output %q", code, out)
	}
	for _, want := range []string{
		"STATUS  ITEM",
		"[ OK ]  Game found",
		"[TODO]  Stock script backup",
		"[TODO]  Mods built",
		"[ ?? ]  Skip the 'press any key' screen",
		"Skip the 'press any key' screen\n  1. Open Steam and go to your Library.\n",
		"  6. If this still shows as not set, quit Steam completely",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "wizard") {
		t.Error("--check printed the wizard line")
	}
}

func TestSetupCheckExitsZeroWhenAllDone(t *testing.T) {
	h := newHarness(t, "")
	write(t, h.p.Dylib, "dylib")
	if code, _, errOut := h.run("build"); code != 0 {
		t.Fatalf("build exit %d: %s", code, errOut)
	}
	userdata := filepath.Join(t.TempDir(), "userdata")
	h.app.SteamUserdata = userdata
	write(t, filepath.Join(userdata, "111", "config", "localconfig.vdf"),
		`"x" { "apps" { "1091500" { "LaunchOptions" "-skipStartScreen" } } }`)
	code, out, _ := h.run("setup", "--check")
	if code != 0 {
		t.Fatalf("exit %d, output %q", code, out)
	}
	if strings.Contains(out, "Changes waiting") || strings.Contains(out, "never built") {
		t.Errorf("build step not Done:\n%s", out)
	}
	if strings.Contains(out, "  1. ") {
		t.Errorf("todo list printed when every step is Done:\n%s", out)
	}
}

func TestSetupWithoutCheckPrintsWizardLineAndExitsZero(t *testing.T) {
	h := newHarness(t, "")
	h.app.SteamUserdata = filepath.Join(t.TempDir(), "userdata")
	code, out, _ := h.run("setup")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.HasPrefix(out, "The interactive setup wizard is not built yet.\n") {
		t.Errorf("output does not start with the wizard line:\n%s", out)
	}
	if !strings.Contains(out, "[TODO]  Stock script backup") {
		t.Errorf("checklist missing from output:\n%s", out)
	}
}

func TestSetupRejectsArguments(t *testing.T) {
	h := newHarness(t, "")
	if code, _, _ := h.run("setup", "extra"); code == 0 {
		t.Error("setup accepted an argument")
	}
}
