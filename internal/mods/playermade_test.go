package mods

import "testing"

func TestPlayerMadeDetection(t *testing.T) {
	cases := []struct {
		name string
		mod  Mod
		want bool
	}{
		{"bundled", Mod{Name: "hello"}, false},
		{"downloaded", Mod{Name: "some_download", Downloaded: true}, false},
		{"made by you", Mod{Name: "my_mod"}, true},
		{"downloaded bundled name", Mod{Name: "hello", Downloaded: true}, false},
	}
	for _, c := range cases {
		if got := c.mod.PlayerMade(); got != c.want {
			t.Errorf("%s: PlayerMade() = %v, want %v", c.name, got, c.want)
		}
	}
	if !IsBundled("hello") || IsBundled("my_mod") {
		t.Fatal("IsBundled does not match the embedded set")
	}
}
