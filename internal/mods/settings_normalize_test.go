package mods

import "testing"

func TestNormalize(t *testing.T) {
	lo, hi := 1.0, 10.0
	f := Setting{Key: "m", Kind: KindFloat, Min: &lo, Max: &hi, Step: 0.25}
	cases := []struct {
		in   float64
		want Value
	}{{2.25, 2.25}, {0.2, 1.0}, {99, 10.0}, {3.3333333, 3.33}}
	for _, c := range cases {
		if got := f.Normalize(c.in); got != c.want {
			t.Errorf("Normalize(%v) = %v, want %v", c.in, got, c.want)
		}
	}
	i := Setting{Key: "n", Kind: KindInt, Min: &lo, Max: &hi, Step: 1}
	if got := i.Normalize(4.6); got != int64(5) {
		t.Errorf("int Normalize(4.6) = %v (%T), want int64 5", got, got)
	}
	if got := i.Normalize(-3); got != int64(1) {
		t.Errorf("int Normalize(-3) = %v, want 1", got)
	}
}
