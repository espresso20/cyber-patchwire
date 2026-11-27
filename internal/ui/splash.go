package ui

import (
	"strings"
	"unicode/utf8"
)

// splashGlyphs is the slanted block font for the splash: five rows of five
// columns per glyph.
var splashGlyphs = map[rune][]string{
	'C': {"▄████", "██   ", "██   ", "██   ", "▀████"},
	'Y': {"██ ██", "██ ██", "▀███▀", " ██  ", " ██  "},
	'B': {"████▄", "██ ██", "████ ", "██ ██", "████▀"},
	'E': {"█████", "██   ", "████ ", "██   ", "█████"},
	'R': {"████▄", "██ ██", "████▀", "██ ██", "██ ██"},
	'P': {"████▄", "██ ██", "████▀", "██   ", "██   "},
	'U': {"██ ██", "██ ██", "██ ██", "██ ██", "▀███▀"},
	'N': {"██▄ █", "███▄█", "██▀██", "██ ▀█", "██  █"},
	'K': {"██ ▄█", "████▀", "███  ", "████▄", "██ ▀█"},
	'2': {"▄███▄", "   ██", "▄███▀", "██   ", "█████"},
	'0': {"▄███▄", "██ ██", "██ ██", "██ ██", "▀███▀"},
	'7': {"█████", "   ██", "  ██ ", " ██  ", "██   "},
}

// SplashFinalFrame is the frame the splash settles on. Frames below it are
// the glitch frames of the red row on start.
const SplashFinalFrame = 4

// splashGlitchOffsets moves the red row (line 3) this many columns on each
// glitch frame. Frames 0 and 2 paint the row in Accent instead of Error.
var splashGlitchOffsets = [SplashFinalFrame]int{2, -1, 1, 0}

const (
	splashMinWidth  = 64
	splashMinHeight = 32
	splashPlain     = "CYBERPUNK 2077 MOD SYSTEM"
)

// slantedWord draws w in the splash font: the letters' row i joined with one
// space between letters, prefixed with 4-i spaces for the italic slant.
func slantedWord(w string) []string {
	rows := make([]string, 5)
	for i := range rows {
		parts := make([]string, 0, utf8.RuneCountInString(w))
		for _, c := range w {
			parts = append(parts, splashGlyphs[c][i])
		}
		rows[i] = strings.Repeat(" ", 4-i) + strings.Join(parts, " ")
	}
	return rows
}

// shiftRow adds (off > 0) or removes (off < 0) leading spaces. It never
// removes a glyph character.
func shiftRow(s string, off int) string {
	if off > 0 {
		return strings.Repeat(" ", off) + s
	}
	lead := len(s) - len(strings.TrimLeft(s, " "))
	return s[min(-off, lead):]
}

// Splash returns the final splash frame for a terminal of width by height.
func (t Theme) Splash(width, height int) string {
	return t.SplashFrame(width, height, SplashFinalFrame)
}

// SplashFrame returns one frame of the splash. Plain mode returns one line.
// Terminals narrower than 64 columns or shorter than 32 rows get Banner.
// Frames 0 to 3 shift the red row on start; any other frame is the final one.
func (t Theme) SplashFrame(width, height, frame int) string {
	if t.Plain {
		return splashPlain
	}
	if width < splashMinWidth || height < splashMinHeight {
		return t.Banner()
	}
	off, accent := 0, false
	if frame >= 0 && frame < SplashFinalFrame {
		off = splashGlitchOffsets[frame]
		accent = frame%2 == 0
	}
	big := slantedWord("CYBERPUNK")
	small := slantedWord("2077")
	pad := strings.Repeat(" ", utf8.RuneCountInString(big[0])-utf8.RuneCountInString(small[0])+2)

	lines := make([]string, 0, 11)
	for i, r := range big {
		if i == 2 {
			tone := Fail
			if accent {
				tone = Accent
			}
			lines = append(lines, "  "+t.Paint(tone, shiftRow(r, off)))
			continue
		}
		lines = append(lines, "  "+t.Bold(Primary, r))
	}
	for _, r := range small {
		lines = append(lines, pad+t.Paint(Accent, r))
	}
	lines = append(lines, "  "+t.Paint(Dim, strings.Repeat("▀", 20)+" MOD SYSTEM // macOS "+strings.Repeat("▀", 17)))
	return strings.Join(lines, "\n")
}
