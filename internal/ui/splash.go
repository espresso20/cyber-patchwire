package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// splashArt is PATCHWIRE in figlet slant, one line per art row, trailing
// blanks trimmed.
const splashArt = `
    ____  ___  ______________  ___       __________  ______
   / __ \/   |/_  __/ ____/ / / / |     / /  _/ __ \/ ____/
  / /_/ / /| | / / / /   / /_/ /| | /| / // // /_/ / __/
 / ____/ ___ |/ / / /___/ __  / | |/ |/ // // _, _/ /___
/_/   /_/  |_/_/  \____/_/ /_/  |__/|__/___/_/ |_/_____/
`

// splashRows are the art rows of splashArt.
var splashRows = strings.Split(strings.Trim(splashArt, "\n"), "\n")

// SplashFinalFrame is the frame the splash settles on. Frames below it are
// the glitch frames on start.
const SplashFinalFrame = 4

// splashGlitchOffsets moves art rows 3 and 4 this many columns on each glitch
// frame. Frame 3 and the final frame do not move.
var splashGlitchOffsets = [SplashFinalFrame]int{2, -1, 1, 0}

// splashGlitchTones paints art rows 3 and 4 on each glitch frame. Frame 3 is
// back to Primary, so the final frame has no red in it.
var splashGlitchTones = [SplashFinalFrame]Tone{Fail, Accent, Fail, Primary}

const (
	splashMinWidth  = 63
	splashMinHeight = 20
	splashPlain     = "PATCHWIRE - MOD SYSTEM FOR CYBERPUNK 2077"
)

// splashSub is the line under the logo. It names the platform.
func splashSub() string { return " MOD SYSTEM FOR CYBERPUNK 2077 // " + platformTag() + " " }

// platformTag is the platform's name in the splash: macOS or Linux.
func platformTag() string {
	if config.Host == config.Linux {
		return "Linux"
	}
	return "macOS"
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

// splashSides returns the rule lengths either side of the subtitle, so the
// rule is as wide as the widest art row.
func splashSides() (int, int) {
	widest := 0
	for _, r := range splashRows {
		widest = max(widest, utf8.RuneCountInString(r))
	}
	dashes := widest - utf8.RuneCountInString(splashSub())
	left := dashes / 2
	return left, dashes - left
}

// Splash returns the final splash frame for a terminal of width by height.
func (t Theme) Splash(width, height int) string {
	return t.SplashFrame(width, height, SplashFinalFrame)
}

// SplashFrame returns one frame of the splash. Plain mode returns one line.
// Terminals narrower than 63 columns or shorter than 20 rows get the one-line
// tier. Frames 0 to 3 glitch art rows 3 and 4 on start; any other frame is
// the final one.
func (t Theme) SplashFrame(width, height, frame int) string {
	if t.Plain {
		return splashPlain
	}
	if width < splashMinWidth || height < splashMinHeight {
		return t.oneLine()
	}
	return t.splashArt(frame)
}

// SplashFrameMode returns one frame for a tier from SplashMode. Image is
// drawn before the program starts, so in the menu it is the one-line banner;
// off is empty.
func (t Theme) SplashFrameMode(mode Mode, width, height, frame int) string {
	switch mode {
	case ModeOff:
		return ""
	case ModePlain:
		return splashPlain
	case ModeImage:
		return t.oneLine()
	case ModePixels, ModePixels256:
		if t.Plain {
			return splashPlain
		}
		return t.pixelSplash(width, height, frame, mode == ModePixels256)
	case ModeASCII:
	}
	return t.SplashFrame(width, height, frame)
}

// oneLine is the splash for small terminals.
func (t Theme) oneLine() string {
	return t.Bold(Primary, "PATCHWIRE") + t.Paint(Dim, " // MOD SYSTEM FOR CYBERPUNK 2077")
}

// splashArt draws the ASCII tier for frame: the art rows indented 2 columns,
// then the subtitle rule.
func (t Theme) splashArt(frame int) string {
	off, tone := 0, Primary
	if frame >= 0 && frame < SplashFinalFrame {
		off, tone = splashGlitchOffsets[frame], splashGlitchTones[frame]
	}
	lines := make([]string, 0, len(splashRows)+1)
	for i, row := range splashRows {
		if i == 2 || i == 3 {
			lines = append(lines, "  "+t.Bold(tone, shiftRow(row, off)))
			continue
		}
		lines = append(lines, "  "+t.Bold(Primary, row))
	}
	left, right := splashSides()
	lines = append(lines, "  "+t.Paint(Dim, strings.Repeat("─", left))+t.Paint(Accent, splashSub())+t.Paint(Dim, strings.Repeat("─", right)))
	return strings.Join(lines, "\n")
}
