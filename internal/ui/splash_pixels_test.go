package ui

import (
	"encoding/base64"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func testLogo(t *testing.T) image.Image {
	t.Helper()
	img, err := logoImage()
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestPixelArtDimensions(t *testing.T) {
	img := testLogo(t)
	for _, cols := range []int{80, 120, 200} {
		for _, maxRows := range []int{4, 8, 12, 30} {
			for _, c256 := range []bool{false, true} {
				lines := pixelArt(img, cols, maxRows, c256)
				if len(lines) == 0 || len(lines) > maxRows {
					t.Fatalf("cols %d maxRows %d: %d lines", cols, maxRows, len(lines))
				}
				w := ansi.StringWidth(lines[0])
				if w > cols || w == 0 {
					t.Fatalf("cols %d maxRows %d: width %d", cols, maxRows, w)
				}
				for i, l := range lines {
					if got := ansi.StringWidth(l); got != w {
						t.Fatalf("cols %d maxRows %d line %d: width %d, want %d", cols, maxRows, i, got, w)
					}
					if !strings.HasSuffix(l, "\x1b[0m") {
						t.Fatalf("line %d does not reset attributes", i)
					}
				}
			}
		}
	}
	// Uncapped, the art fills the width.
	if w := ansi.StringWidth(pixelArt(img, 120, 40, false)[0]); w != 120 {
		t.Fatalf("uncapped width = %d, want 120", w)
	}
}

func TestPixelArtTransparentRowIsSpaces(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 8))
	for y := 4; y < 8; y++ {
		for x := range 40 {
			img.Set(x, y, color.NRGBA{R: 255, G: 200, B: 0, A: 255})
		}
	}
	lines := pixelArt(img, 20, 10, false)
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(lines))
	}
	if got := ansi.Strip(lines[0]); strings.Trim(got, " ") != "" {
		t.Fatalf("transparent row = %q", got)
	}
	if !strings.Contains(lines[1], "38;2;255;200;0") {
		t.Fatalf("opaque row lost its colour: %q", lines[1])
	}
}

func TestPixelArtHalfTransparent(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	img.Set(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	img.Set(1, 1, color.NRGBA{R: 40, G: 50, B: 60, A: 255})
	got := pixelArt(img, 4, 1, false)[0]
	if !strings.Contains(got, "▀") || !strings.Contains(got, "▄") {
		t.Fatalf("expected both half blocks: %q", got)
	}
	if strings.Contains(got, "48;") {
		t.Fatalf("half-transparent cells must not set a background: %q", got)
	}
}

func TestPixelArt256UsesPalette(t *testing.T) {
	got := strings.Join(pixelArt(testLogo(t), 100, 10, true), "")
	if strings.Contains(got, ";2;") || !strings.Contains(got, "38;5;") {
		t.Fatal("256 output must use 38;5 sequences only")
	}
	if n := nearest256(px{r: 255, g: 255, b: 255, on: true}); n != 231 {
		t.Fatalf("nearest256(white) = %d, want 231", n)
	}
}

func TestSplashGlitchDeterministicAndFinalClean(t *testing.T) {
	th := Styled(80)
	for _, c256 := range []bool{false, true} {
		final := th.pixelSplash(120, 40, SplashFinalFrame, c256)
		if final != th.pixelSplash(120, 40, SplashFinalFrame, c256) {
			t.Fatal("final frame not stable")
		}
		img := testLogo(t)
		art := strings.Join(pixelArt(img, 116, 12, c256), "\n")
		if !strings.Contains(final, strings.Split(art, "\n")[0]) {
			t.Fatal("final frame is not the clean render")
		}
		for f := range SplashFinalFrame - 1 {
			a, b := th.pixelSplash(120, 40, f, c256), th.pixelSplash(120, 40, f, c256)
			if a != b {
				t.Fatalf("frame %d not deterministic", f)
			}
			if a == final {
				t.Fatalf("frame %d equals the clean frame", f)
			}
			if len(strings.Split(a, "\n")) != len(strings.Split(final, "\n")) {
				t.Fatalf("frame %d changes the row count", f)
			}
		}
		if th.pixelSplash(120, 40, SplashFinalFrame-1, c256) != final {
			t.Fatal("frame 3 should be clean")
		}
	}
}

func TestIterm2Image(t *testing.T) {
	data := []byte("not really a png \x00\x01\xff")
	got := iterm2Image(data, 90)
	prefix := "\x1b]1337;File=inline=1;size=20;width=90;preserveAspectRatio=1:"
	if !strings.HasPrefix(got, prefix) || !strings.HasSuffix(got, "\a") {
		t.Fatalf("bad escape: %q", got)
	}
	dec, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(got, prefix), "\a"))
	if err != nil || string(dec) != string(data) {
		t.Fatalf("payload does not round-trip: %v", err)
	}
}

func TestImageSplashScreen(t *testing.T) {
	s := ImageSplashScreen(120, 40)
	if !strings.Contains(s, "\x1b]1337;File=inline=1;size=") || !strings.Contains(s, splashTagline()) || !strings.Contains(s, "width=112;") {
		t.Fatalf("unexpected screen sequence start: %.120q", s)
	}
}

func TestSplashMode(t *testing.T) {
	cases := []struct {
		name       string
		env        map[string]string
		cols, rows int
		plain      bool
		want       Mode
	}{
		{"iterm2 LC_TERMINAL", map[string]string{"LC_TERMINAL": "iTerm2"}, 120, 40, false, ModeImage},
		{"iterm2 TERM_PROGRAM", map[string]string{"TERM_PROGRAM": "iTerm.app"}, 70, 20, false, ModeImage},
		{"wezterm", map[string]string{"TERM_PROGRAM": "WezTerm"}, 120, 40, false, ModeImage},
		{"iterm2 in tmux", map[string]string{"TERM_PROGRAM": "iTerm.app", "TMUX": "/tmp/x"}, 120, 40, false, ModePixels},
		{"iterm2 in screen", map[string]string{"TERM_PROGRAM": "iTerm.app", "STY": "1.x"}, 120, 40, false, ModePixels},
		{"iterm2 too narrow for image", map[string]string{"TERM_PROGRAM": "iTerm.app"}, 69, 40, false, ModeASCII},
		{"apple terminal", map[string]string{"TERM_PROGRAM": "Apple_Terminal", "TERM": "xterm-256color"}, 120, 40, false, ModePixels256},
		{"apple terminal no TERM", map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, 120, 40, false, ModePixels256},
		{"ghostty truecolor", map[string]string{"TERM_PROGRAM": "ghostty", "COLORTERM": "truecolor"}, 120, 40, false, ModePixels},
		{"24bit", map[string]string{"COLORTERM": "24bit"}, 80, 24, false, ModePixels},
		{"dumb", map[string]string{"TERM": "dumb"}, 120, 40, false, ModeASCII},
		{"small truecolor", map[string]string{"COLORTERM": "truecolor"}, 79, 40, false, ModeASCII},
		{"short truecolor", map[string]string{"COLORTERM": "truecolor"}, 120, 23, false, ModeASCII},
		{"small 256", nil, 79, 30, false, ModeASCII},
		{"plain", map[string]string{"COLORTERM": "truecolor"}, 120, 40, true, ModePlain},
		{"NO_COLOR", map[string]string{"NO_COLOR": "1", "TERM_PROGRAM": "iTerm.app"}, 120, 40, false, ModePlain},
		{"override image", map[string]string{"PATCHWIRE_SPLASH": "image"}, 100, 30, false, ModeImage},
		{"override image in tmux", map[string]string{"PATCHWIRE_SPLASH": "image", "TMUX": "x"}, 100, 30, false, ModeImage},
		{"override image too small", map[string]string{"PATCHWIRE_SPLASH": "image"}, 60, 30, false, ModeASCII},
		{"override pixels", map[string]string{"PATCHWIRE_SPLASH": "pixels", "TERM_PROGRAM": "iTerm.app"}, 100, 30, false, ModePixels},
		{"override pixels too small", map[string]string{"PATCHWIRE_SPLASH": "pixels"}, 79, 30, false, ModeASCII},
		{"override pixels256", map[string]string{"PATCHWIRE_SPLASH": "pixels256", "COLORTERM": "truecolor"}, 100, 30, false, ModePixels256},
		{"override ascii", map[string]string{"PATCHWIRE_SPLASH": "ascii", "TERM_PROGRAM": "iTerm.app"}, 120, 40, false, ModeASCII},
		{"override off", map[string]string{"PATCHWIRE_SPLASH": "off"}, 120, 40, false, ModeOff},
		{"override off plain", map[string]string{"PATCHWIRE_SPLASH": "off"}, 120, 40, true, ModeOff},
		{"override loses to plain", map[string]string{"PATCHWIRE_SPLASH": "pixels"}, 120, 40, true, ModePlain},
		{"unknown override", map[string]string{"PATCHWIRE_SPLASH": "bogus", "COLORTERM": "truecolor"}, 120, 40, false, ModePixels},
	}
	for _, c := range cases {
		env := func(k string) string { return c.env[k] }
		if got := SplashMode(env, c.cols, c.rows, c.plain); got != c.want {
			t.Errorf("%s: SplashMode = %d, want %d", c.name, got, c.want)
		}
	}
}
