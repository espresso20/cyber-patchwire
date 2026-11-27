package tui

import (
	"math"
	"strconv"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// sliderCells is the width of the settings slider, knob positions 0 to 20.
const sliderCells = 21

// knobIndex is the knob cell for v within [lo, hi], rounded and clamped.
func knobIndex(v, lo, hi float64) int {
	if hi <= lo {
		return 0
	}
	i := int(math.Round((v - lo) / (hi - lo) * (sliderCells - 1)))
	return min(max(i, 0), sliderCells-1)
}

// sliderText draws the slider without colour: filled cells up to the knob,
// the knob, then the empty track. Plain mode uses ASCII.
func sliderText(knob int, plain bool) string {
	fill, dot, track := "━", "●", "─"
	if plain {
		fill, dot, track = "=", "o", "-"
	}
	knob = min(max(knob, 0), sliderCells-1)
	return strings.Repeat(fill, knob) + dot + strings.Repeat(track, sliderCells-1-knob)
}

// decimalsOf is how many digits follow the point when v is written in full.
func decimalsOf(v float64) int {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if i := strings.IndexByte(text, '.'); i >= 0 {
		return len(text) - i - 1
	}
	return 0
}

// numberOf reads a setting value as a float64.
func numberOf(v mods.Value) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	}
	return 0
}

// stepValue moves cur by n steps (n may be negative), rounds to the step's
// decimal places and clamps to the range. Ints come back as int64.
func stepValue(s mods.Setting, cur float64, n int) mods.Value {
	v := cur + float64(n)*s.Step
	round := func(x float64) float64 {
		r, err := strconv.ParseFloat(strconv.FormatFloat(x, 'f', decimalsOf(s.Step), 64), 64)
		if err != nil {
			return x
		}
		return r
	}
	v = round(v)
	if s.Min != nil {
		v = max(v, *s.Min)
	}
	if s.Max != nil {
		v = min(v, *s.Max)
	}
	if s.Kind == mods.KindInt {
		return int64(math.Round(v))
	}
	return v
}

// sliderTail draws the part of a label row after the label: "◀ ━━●── ▶   3.0×".
func sliderTail(th ui.Theme, s mods.Setting, v mods.Value) string {
	knob := knobIndex(numberOf(v), *s.Min, *s.Max)
	left, right := "◀", "▶"
	if th.Plain {
		left, right = "<", ">"
	}
	bar := th.Paint(ui.Accent, sliderText(knob, th.Plain))
	return th.Paint(ui.Dim, left) + " " + bar + " " + th.Paint(ui.Dim, right) + "   " +
		th.Bold(ui.Primary, mods.FormatValue(s, v))
}

// sliderBounds is the line under the slider: min under the left end, max under
// the right end, then the default. The default is amber when v differs from it.
func sliderBounds(th ui.Theme, s mods.Setting, v mods.Value, lead int) string {
	lo := s.BoundText(*s.Min) + s.Unit
	hi := s.BoundText(*s.Max) + s.Unit
	// The slider sits two columns after the left arrow; the right arrow ends
	// two columns after the last cell.
	end := lead + sliderCells + 2
	gap := max(end-lead-len([]rune(lo))-len([]rune(hi)), 1)
	line := strings.Repeat(" ", lead) + lo + strings.Repeat(" ", gap) + hi
	tone := ui.Dim
	if s.Changed(v) {
		tone = ui.Warn
	}
	return line + "     " + th.Paint(tone, "default "+mods.FormatValue(s, s.Default))
}
