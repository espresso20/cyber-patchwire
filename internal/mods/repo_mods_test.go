package mods

import (
	"path/filepath"
	"reflect"
	"testing"
)

// The five converted mods in the repo declare these settings (ui-spec,
// "Converting the current mods"). hello declares none.
func TestRepoModsDeclareTheConvertedSettings(t *testing.T) {
	cat, err := Discover(filepath.Join("..", "..", "mods"), filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]Kind{
		"carry_capacity":  {"multiplier": KindFloat},
		"cheap_crafting":  {"cost_multiplier": KindFloat},
		"gig_money":       {"multiplier": KindFloat},
		"gig_xp":          {"multiplier": KindInt},
		"weightless_junk": {"junk_weight": KindFloat},
		"hello":           {},
	}
	got := map[string]map[string]Kind{}
	for _, m := range cat.Mods {
		kinds := map[string]Kind{}
		for _, s := range m.Settings {
			kinds[s.Key] = s.Kind
			if s.Min == nil || s.Max == nil {
				t.Errorf("%s.%s has no range", m.Name, s.Key)
			}
		}
		got[m.Name] = kinds
		if len(cat.Warnings()) != 0 {
			t.Errorf("unexpected warnings: %v", cat.Warnings())
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("settings = %v, want %v", got, want)
	}
}

func TestRepoModsDefaultsMatchTheSpec(t *testing.T) {
	cat, err := Discover(filepath.Join("..", "..", "mods"), filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{
		"carry_capacity":  2.0,
		"cheap_crafting":  0.5,
		"gig_money":       2.0,
		"weightless_junk": 0.0,
	}
	for _, m := range cat.Mods {
		for _, s := range m.Settings {
			if v, ok := s.Default.(float64); ok {
				if w, ok := want[m.Name]; ok && w != v {
					t.Errorf("%s default = %v, want %v", m.Name, v, w)
				}
			}
		}
	}
	for _, m := range cat.Mods {
		if m.Name == "gig_xp" && m.Settings[0].Default != int64(2) {
			t.Errorf("gig_xp default = %v, want int 2", m.Settings[0].Default)
		}
	}
}
