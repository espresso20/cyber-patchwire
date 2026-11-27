package ui

import (
	"regexp"
	"strings"
	"testing"
)

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// stripANSI drops colour codes. The splash theme cannot run without colour,
// so the golden test compares the stripped text.
func stripANSI(s string) string { return ansiPattern.ReplaceAllString(s, "") }

func TestSplashGolden(t *testing.T) {
	golden(t, "splash_80x40", stripANSI(Styled(80).Splash(80, 40)))
}

func TestSplashFallsBackToBanner(t *testing.T) {
	th := Styled(80)
	for _, sz := range [][2]int{{80, 24}, {60, 40}} {
		if got, want := th.Splash(sz[0], sz[1]), th.Banner(); got != want {
			t.Errorf("Splash(%d, %d) != Banner()", sz[0], sz[1])
		}
	}
}

func TestSplashPlainLine(t *testing.T) {
	if got := Plain(80).Splash(80, 40); got != "CYBERPUNK 2077 MOD SYSTEM" {
		t.Fatalf("plain splash = %q", got)
	}
}

func TestSplashGlitchFramesDifferOnlyOnRedRow(t *testing.T) {
	th := Styled(80)
	final := strings.Split(th.SplashFrame(80, 40, SplashFinalFrame), "\n")
	for frame := range SplashFinalFrame {
		got := strings.Split(th.SplashFrame(80, 40, frame), "\n")
		if len(got) != len(final) {
			t.Fatalf("frame %d has %d lines, final has %d", frame, len(got), len(final))
		}
		for i := range got {
			if i == 2 {
				continue
			}
			if got[i] != final[i] {
				t.Errorf("frame %d: line %d differs from the final frame", frame, i+1)
			}
		}
	}
}

func TestSplashGlitchRowKeepsGlyphs(t *testing.T) {
	want := strings.TrimLeft(slantedWord("CYBERPUNK")[2], " ")
	for frame := range SplashFinalFrame {
		row := strings.Split(stripANSI(Styled(80).SplashFrame(80, 40, frame)), "\n")[2]
		if got := strings.TrimLeft(row, " "); got != want {
			t.Errorf("frame %d: glyphs changed: %q", frame, got)
		}
	}
}

func TestShiftRowNeverDropsGlyphs(t *testing.T) {
	if got := shiftRow("  x", -5); got != "x" {
		t.Errorf("shiftRow left %q", got)
	}
	if got := shiftRow("  x", 2); got != "    x" {
		t.Errorf("shiftRow right %q", got)
	}
}
