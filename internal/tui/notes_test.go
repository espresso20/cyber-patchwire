package tui

import (
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// noteSettings is a two-setting mod: the first has preview, range and details,
// the second only details and help.
func noteSettings() []mods.Setting {
	return []mods.Setting{
		{
			Key: "multiplier", Kind: mods.KindFloat, Label: "Money multiplier", Min: ptr(1), Max: ptr(10), Step: 0.25,
			Unit: "×", Help: "Scales money paid by fixer gig rewards.", Default: 2.0,
			Details: []string{"First detail.", "Second detail."},
			Preview: []string{"A gig that pays 5,000 eddies pays {x:5000} eddies."},
			Ranges: []mods.Range{
				{UpTo: ptr(2.0), Tone: "mild", Text: "Mild text."},
				{Tone: "strong", Text: "Strong text."},
			},
		},
		{
			Key: "bonus", Kind: mods.KindFloat, Label: "Second knob", Min: ptr(0), Max: ptr(5), Step: 0.5,
			Help: "Second help line.", Default: 1.0,
			Details: []string{"Second knob detail."},
		},
	}
}

// notesModel is a styled settings screen for the noteSettings mod, cursor on the first setting.
func notesModel(t *testing.T, about ...string) *Model {
	t.Helper()
	be := titled()
	be.mods[0].Settings = noteSettings()
	be.mods[0].Values = map[string]mods.Value{"multiplier": 2.0, "bonus": 1.0}
	be.mods[0].About = about
	return settingsModel(t, be)
}

func TestNotesShowOnlyForTheSelectedSetting(t *testing.T) {
	m := notesModel(t)
	frame := stripANSI(m.View().Content)
	for _, want := range []string{"First detail.", "Second detail.", "→ A gig that pays 5,000 eddies pays 10,000 eddies.", "MILD  Mild text."} {
		if !strings.Contains(frame, want) {
			t.Fatalf("selected setting lacks %q:\n%s", want, frame)
		}
	}
	if strings.Contains(frame, "Second knob detail.") {
		t.Fatalf("unselected setting shows its details:\n%s", frame)
	}
}

func TestNotesMoveWithTheCursor(t *testing.T) {
	m := notesModel(t)
	press(t, m, "down")
	frame := stripANSI(m.View().Content)
	if !strings.Contains(frame, "Second knob detail.") {
		t.Fatalf("panel did not move to the second setting:\n%s", frame)
	}
	for _, gone := range []string{"First detail.", "→ A gig", "Mild text."} {
		if strings.Contains(frame, gone) {
			t.Fatalf("first setting's %q still shown:\n%s", gone, frame)
		}
	}
}

func TestNotesUpdateOnValueChange(t *testing.T) {
	m := notesModel(t)
	press(t, m, "right")
	frame := stripANSI(m.View().Content)
	if !strings.Contains(frame, "→ A gig that pays 5,000 eddies pays 11,250 eddies.") {
		t.Fatalf("preview did not follow the right arrow:\n%s", frame)
	}
	if !strings.Contains(frame, "STRONG  Strong text.") {
		t.Fatalf("range did not move to strong above 2.0:\n%s", frame)
	}
}

func TestNotesEveryToneHasItsTag(t *testing.T) {
	cases := []struct {
		value float64
		tone  ui.Tone
		tag   string
	}{
		{0.25, ui.Primary, "HARDER"},
		{1.0, ui.OK, "NORMAL"},
		{2.0, ui.Accent, "MILD"},
		{3.0, ui.Warn, "STRONG"},
		{5.0, ui.Fail, "EXTREME"},
	}
	for _, c := range cases {
		be := titled()
		be.mods[0].Settings = []mods.Setting{{
			Key: "multiplier", Kind: mods.KindFloat, Label: "Money multiplier", Min: ptr(0), Max: ptr(10), Step: 0.25,
			Default: 2.0, Ranges: []mods.Range{
				{UpTo: ptr(0.5), Tone: "reduced", Text: "r"},
				{UpTo: ptr(1.0), Tone: "normal", Text: "n"},
				{UpTo: ptr(2.0), Tone: "mild", Text: "m"},
				{UpTo: ptr(3.0), Tone: "strong", Text: "s"},
				{Tone: "extreme", Text: "e"},
			},
		}}
		be.mods[0].Values = map[string]mods.Value{"multiplier": c.value}
		m := settingsModel(t, be)
		want := m.th.Bold(c.tone, c.tag) + "  "
		if !strings.Contains(m.View().Content, want) {
			t.Errorf("value %v: %s not painted in its tone:\n%s", c.value, c.tag, stripANSI(m.View().Content))
		}
	}
}

func TestNotesPlainMarkers(t *testing.T) {
	be := titled()
	be.mods[0].Settings = noteSettings()
	be.mods[0].Values = map[string]mods.Value{"multiplier": 2.0, "bonus": 1.0}
	m := newModel(t, be)
	press(t, m, "2", "enter")
	frame := m.View().Content
	for _, want := range []string{"-> A gig that pays 5,000 eddies pays 10,000 eddies.", "[MILD]  Mild text."} {
		if !strings.Contains(frame, want) {
			t.Fatalf("plain frame lacks %q:\n%s", want, frame)
		}
	}
	if strings.Contains(frame, "→") || strings.Contains(frame, "\x1b[") {
		t.Fatalf("plain frame has styling or arrow:\n%q", frame)
	}
}

func TestNotesDropDetailsThenAboutAndNeverPreviewOrRange(t *testing.T) {
	m := notesModel(t, "Para one.")
	full := m.settingsBody(0)
	n := strings.Count(full, "\n") + 1

	// Details are 4 lines, the about block 3. Room of n-1 drops only the details block.
	trimmed := stripANSI(m.settingsBody(n - 1))
	if strings.Contains(trimmed, "First detail.") || !strings.Contains(trimmed, "Para one.") {
		t.Fatalf("room %d: want details gone and about kept:\n%s", n-1, trimmed)
	}

	// Room of n-5 drops the details block and then the about block.
	tight := stripANSI(m.settingsBody(n - 5))
	if strings.Contains(tight, "Para one.") || strings.Contains(tight, "First detail.") {
		t.Fatalf("room %d: details or about still shown:\n%s", n-5, tight)
	}
	for _, keep := range []string{"→ A gig that pays", "MILD  Mild text."} {
		if !strings.Contains(tight, keep) {
			t.Fatalf("room %d dropped %q:\n%s", n-5, keep, tight)
		}
	}

	// Even at room 1 the preview and range stay.
	minimal := stripANSI(m.settingsBody(1))
	for _, keep := range []string{"→ A gig that pays", "MILD  Mild text."} {
		if !strings.Contains(minimal, keep) {
			t.Fatalf("minimal room dropped %q:\n%s", keep, minimal)
		}
	}
}
