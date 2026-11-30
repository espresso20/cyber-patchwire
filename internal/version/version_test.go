package version

import "testing"

func TestParse(t *testing.T) {
	good := map[string]Semver{"0.1.0": {0, 1, 0}, "1.2.3": {1, 2, 3}, "10.20.30": {10, 20, 30}}
	for in, want := range good {
		got, ok := Parse(in)
		if !ok || got != want || got.String() != in {
			t.Errorf("Parse(%q) = %v %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "dev", "1.2", "1.2.3.4", "v1.2.3", "1.2.3-rc1", "1.2.3-dirty", "01.2.3", "1.02.3", "a.b.c", "1..3", "1.2.-3", "1.2.3 ", "0.1.0-3-gabc1234", "1.2.1000000"} {
		if v, ok := Parse(in); ok {
			t.Errorf("Parse(%q) accepted: %v", in, v)
		}
	}
}

func TestParseTag(t *testing.T) {
	if v, ok := ParseTag("v1.2.3"); !ok || v.String() != "1.2.3" {
		t.Fatalf("v1.2.3: %v %v", v, ok)
	}
	for _, in := range []string{"1.2.3", "V1.2.3", "v1.2.3-rc1", "v1.2", "vv1.2.3", "latest", ""} {
		if _, ok := ParseTag(in); ok {
			t.Errorf("ParseTag(%q) accepted", in)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"1.2.4", "1.2.3", 1},
		{"1.2.3", "1.2.4", -1},
		{"1.10.0", "1.9.9", 1},
		{"2.0.0", "1.99.99", 1},
		{"0.9.0", "0.10.0", -1},
	}
	for _, c := range cases {
		a, _ := Parse(c.a)
		b, _ := Parse(c.b)
		if got := a.Compare(b); got != c.want {
			t.Errorf("%s vs %s = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestIsDev(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	for v, dev := range map[string]bool{"dev": true, "": true, "v0.1.0-3-gabc-dirty": true, "abc1234": true, "0.1.0": false, "1.0.0": false} {
		Version = v
		if IsDev() != dev {
			t.Errorf("IsDev with %q = %v", v, !dev)
		}
	}
}
