// Package ui holds the presentation shared by the plain cobra output and the
// Bubble Tea app: palette, banner, status bar, panels, badges and tables.
// Plain mode (not a terminal, NO_COLOR, or --no-color) drops colour and uses
// ASCII borders and glyphs, so the output can be read by tests and pipes.
package ui

import (
	"io"
	"os"

	"charm.land/lipgloss/v2"
	"golang.org/x/term"
)

// Tone picks the colour of a panel border, a badge or a value.
type Tone int

// Tones. Accent is the info colour; Primary is the game's yellow.
const (
	Primary Tone = iota
	Accent
	OK
	Warn
	Fail
	Dim
)

// Level is the state of one item. It maps onto a badge and a Tone.
type Level int

// Levels, from quietest to loudest.
const (
	LInfo Level = iota
	LOK
	LWarn
	LFail
)

// Palette from docs/ui-spec.md, as hex equivalents of the 256-colour codes.
const (
	hexPrimary = "#ffff00" // 226
	hexAccent  = "#00ffff" // 51
	hexFail    = "#ff005f" // 197
	hexOK      = "#00ff87" // 48
	hexWarn    = "#ffaf00" // 214
	hexDim     = "#808080" // 244
)

const (
	defaultWidth = 80
	minWidth     = 40
	maxWidth     = 100
)

// Theme decides between styled and plain output and how wide layouts may be.
type Theme struct {
	Plain bool
	Width int
}

// Detect returns the theme for writing to out. Plain mode is used when
// noColor is set (--no-color), when NO_COLOR is set to any value, or when out
// is not a terminal. Width is the terminal's columns, 80 when unknown, and
// never more than 100.
func Detect(out io.Writer, noColor bool) Theme {
	_, envNoColor := os.LookupEnv("NO_COLOR")
	t := Theme{Width: defaultWidth}
	if f, ok := out.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 0 {
			t.Width = w
		}
	} else {
		noColor = true
	}
	t.Plain = noColor || envNoColor
	return t.clamped()
}

// Styled returns a theme with colour on and the given width, for the TUI and
// for tests that check colour output.
func Styled(width int) Theme {
	return Theme{Width: width}.clamped()
}

// Plain returns a theme with colour off and the given width.
func Plain(width int) Theme {
	return Theme{Plain: true, Width: width}.clamped()
}

func (t Theme) clamped() Theme {
	if t.Width < minWidth {
		t.Width = minWidth
	}
	if t.Width > maxWidth {
		t.Width = maxWidth
	}
	return t
}

// ToneOf maps a level onto the tone used for its badge and panel.
func ToneOf(l Level) Tone {
	switch l {
	case LOK:
		return OK
	case LWarn:
		return Warn
	case LFail:
		return Fail
	}
	return Accent
}

// LevelOf reads the doctor check statuses (PASS, WARN, FAIL, INFO) and OK.
func LevelOf(status string) Level {
	switch status {
	case "PASS", "OK", "ok", "pass":
		return LOK
	case "WARN", "warn":
		return LWarn
	case "FAIL", "fail":
		return LFail
	}
	return LInfo
}

func hexOf(t Tone) string {
	switch t {
	case Accent:
		return hexAccent
	case OK:
		return hexOK
	case Warn:
		return hexWarn
	case Fail:
		return hexFail
	case Dim:
		return hexDim
	}
	return hexPrimary
}

// Paint colours s with a tone. Plain themes return s unchanged.
func (t Theme) Paint(tone Tone, s string) string {
	if t.Plain {
		return s
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hexOf(tone))).Render(s)
}

// Bold renders s bold in the given tone. Plain themes return s unchanged.
func (t Theme) Bold(tone Tone, s string) string {
	if t.Plain {
		return s
	}
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(hexOf(tone))).Render(s)
}

// GlyphSet holds the characters used for borders, separators and marks.
type GlyphSet struct {
	tl, tr, bl, br, h, v string
	sep, more, cursor    string
	on, off              string
}

var unicodeGlyphs = GlyphSet{
	tl: "╭", tr: "╮", bl: "╰", br: "╯", h: "─", v: "│",
	sep: " │ ", more: "…", cursor: "▶", on: "■", off: " ",
}

var asciiGlyphs = GlyphSet{
	tl: "+", tr: "+", bl: "+", br: "+", h: "-", v: "|",
	sep: " | ", more: "...", cursor: ">", on: "x", off: " ",
}

// Glyphs returns the glyph set for this theme. Plain uses ASCII only.
func (t Theme) Glyphs() GlyphSet {
	if t.Plain {
		return asciiGlyphs
	}
	return unicodeGlyphs
}

// Cursor returns the mark for the highlighted row: ▶, or > in plain mode.
func (t Theme) Cursor() string { return t.Glyphs().cursor }

// Toggle returns the enabled or disabled mark for a mod: [■] in green, or a
// dim [ ]. Plain uses [x] and [ ].
func (t Theme) Toggle(on bool) string {
	if on {
		return t.Paint(OK, "["+t.Glyphs().on+"]")
	}
	return t.Paint(Dim, "[ ]")
}

// WithWidth returns the theme with a new layout width, clamped like Detect.
// The TUI calls it on every window resize.
func (t Theme) WithWidth(w int) Theme {
	t.Width = w
	return t.clamped()
}

// Select renders a menu row or list row as selected: reverse video in colour,
// and the cursor mark in plain mode.
func (t Theme) Select(s string) string {
	if t.Plain {
		return t.Glyphs().cursor + " " + s
	}
	return lipgloss.NewStyle().Reverse(true).Bold(true).Render(" " + s + " ")
}

// Style returns a lipgloss style in the tone's colour, or an empty style in
// plain mode. Use it where a component takes a style, such as the spinner.
func (t Theme) Style(tone Tone) lipgloss.Style {
	if t.Plain {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hexOf(tone)))
}

// Ellipsis is the ellipsis mark: "…" in colour, "..." in plain mode.
func (t Theme) Ellipsis() string { return t.Glyphs().more }
