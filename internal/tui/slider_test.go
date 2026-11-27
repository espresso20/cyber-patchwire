package tui

import (
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

func TestKnobIndexAtMinMiddleMax(t *testing.T) {
	for _, c := range []struct {
		v    float64
		want int
	}{{1, 0}, {5.5, 10}, {10, 20}, {0, 0}, {99, 20}} {
		if got := knobIndex(c.v, 1, 10); got != c.want {
			t.Errorf("knobIndex(%v) = %d, want %d", c.v, got, c.want)
		}
	}
}

func TestSliderTextIsTwentyOneCells(t *testing.T) {
	for _, knob := range []int{0, 10, 20} {
		for _, plain := range []bool{false, true} {
			text := sliderText(knob, plain)
			cells := []rune(text)
			if len(cells) != 21 {
				t.Fatalf("knob %d: %d cells", knob, len(cells))
			}
			dot := "●"
			if plain {
				dot = "o"
			}
			if string(cells[knob]) != dot || strings.Count(text, dot) != 1 {
				t.Fatalf("knob %d: %q", knob, text)
			}
		}
	}
	if got := sliderText(2, false); got != "━━●"+strings.Repeat("─", 18) {
		t.Fatalf("got %q", got)
	}
}

func TestStepValueClampsAndRounds(t *testing.T) {
	s := mods.Setting{Kind: mods.KindFloat, Min: ptr(1), Max: ptr(10), Step: 0.25}
	if got := stepValue(s, 2.0, 1); got != 2.25 {
		t.Fatalf("2.0 + step = %v", got)
	}
	if got := stepValue(s, 10, 1); got != 10.0 {
		t.Fatalf("right at max = %v", got)
	}
	if got := stepValue(s, 1, -1); got != 1.0 {
		t.Fatalf("left at min = %v", got)
	}
	if got := stepValue(s, 9.5, 10); got != 10.0 {
		t.Fatalf("ten steps past max = %v", got)
	}
	tenth := mods.Setting{Kind: mods.KindFloat, Min: ptr(0), Max: ptr(10), Step: 0.1}
	v := 0.0
	for range 23 {
		v = stepValue(tenth, v, 1).(float64)
	}
	if v != 2.3 {
		t.Fatalf("23 tenths = %v, want exactly 2.3", v)
	}
	whole := mods.Setting{Kind: mods.KindInt, Min: ptr(1), Max: ptr(5), Step: 1}
	if got := stepValue(whole, 5, 1); got != int64(5) {
		t.Fatalf("int at max = %#v", got)
	}
	if got := stepValue(whole, 2, 1); got != int64(3) {
		t.Fatalf("int step = %#v", got)
	}
}

func TestSliderBoundsAmberWhenChanged(t *testing.T) {
	s := mods.Setting{Kind: mods.KindFloat, Min: ptr(1), Max: ptr(10), Step: 0.25, Unit: "×", Default: 2.0}
	th := ui.Styled(80)
	same := sliderBounds(th, s, 2.0, 27)
	diff := sliderBounds(th, s, 3.0, 27)
	if !strings.Contains(same, th.Paint(ui.Dim, "default 2.0×")) {
		t.Fatalf("unchanged default not dim: %q", same)
	}
	if !strings.Contains(diff, th.Paint(ui.Warn, "default 2.0×")) {
		t.Fatalf("changed default not amber: %q", diff)
	}
	if got := stripANSI(diff); !strings.Contains(got, "1.0×") || !strings.Contains(got, "10.0×") {
		t.Fatalf("bounds missing: %q", got)
	}
}
