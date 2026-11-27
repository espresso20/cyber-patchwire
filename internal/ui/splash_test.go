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

func TestSplashOneLineGolden(t *testing.T) {
	golden(t, "splash_40x40", stripANSI(Styled(40).Splash(40, 40)))
}

func TestSplashPlainLine(t *testing.T) {
	if got := Plain(80).Splash(80, 40); got != "PATCHWIRE - MOD SYSTEM FOR CYBERPUNK 2077" {
		t.Fatalf("plain splash = %q", got)
	}
}

func TestSplashTierBoundaries(t *testing.T) {
	th := Styled(80)
	cases := []struct {
		w, h  int
		ascii bool
	}{
		{120, 40, true},
		{63, 20, true},
		{63, 19, false},
		{62, 40, false},
		{80, 19, false},
	}
	for _, c := range cases {
		got := stripANSI(th.Splash(c.w, c.h))
		if ascii := strings.Contains(got, "\n"); ascii != c.ascii {
			t.Errorf("Splash(%d, %d) ascii = %v, want %v:\n%s", c.w, c.h, ascii, c.ascii, got)
		}
	}
}

func TestSplashOneLineText(t *testing.T) {
	got := stripANSI(Styled(40).Splash(40, 40))
	if want := "PATCHWIRE // MOD SYSTEM FOR CYBERPUNK 2077"; got != want {
		t.Fatalf("one-line splash = %q, want %q", got, want)
	}
}

func TestBannerIsASCIITier(t *testing.T) {
	th := Styled(80)
	if got, want := th.Banner(), th.Splash(120, 40); got != want {
		t.Fatalf("Banner() != the ASCII splash:\n%s", stripANSI(got))
	}
	if got := Plain(80).Banner(); got != "PATCHWIRE - MOD SYSTEM FOR CYBERPUNK 2077" {
		t.Fatalf("plain Banner() = %q", got)
	}
}

func TestSplashGlitchFramesDifferOnlyOnArtRows3And4(t *testing.T) {
	th := Styled(80)
	final := strings.Split(th.SplashFrame(80, 40, SplashFinalFrame), "\n")
	for frame := range SplashFinalFrame {
		got := strings.Split(th.SplashFrame(80, 40, frame), "\n")
		if len(got) != len(final) {
			t.Fatalf("frame %d has %d lines, final has %d", frame, len(got), len(final))
		}
		for i := range got {
			if i == 2 || i == 3 {
				continue
			}
			if got[i] != final[i] {
				t.Errorf("frame %d: line %d differs from the final frame", frame, i+1)
			}
		}
	}
}

func TestSplashGlitchRowsKeepGlyphs(t *testing.T) {
	for frame := range SplashFinalFrame {
		rows := strings.Split(stripANSI(Styled(80).SplashFrame(80, 40, frame)), "\n")
		for _, i := range []int{2, 3} {
			want := strings.TrimLeft(splashRows[i], " ")
			if got := strings.TrimLeft(rows[i], " "); got != want {
				t.Errorf("frame %d row %d: glyphs changed: %q", frame, i+1, got)
			}
		}
	}
}

func TestSplashFinalFrameHasNoRed(t *testing.T) {
	th := Styled(80)
	redPrefix := strings.SplitN(th.Paint(Fail, "x"), "x", 2)[0]
	if redPrefix == "" {
		t.Fatal("Fail paints with no colour code, the test cannot tell")
	}
	if final := th.Splash(80, 40); strings.Contains(final, redPrefix) {
		t.Errorf("final frame contains the Fail colour:\n%q", final)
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
