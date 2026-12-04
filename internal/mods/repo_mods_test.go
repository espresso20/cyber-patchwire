package mods

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The five converted mods in the repo declare these settings. hello declares
// none.
func TestRepoModsDeclareTheConvertedSettings(t *testing.T) {
	cat, err := Discover(filepath.Join("..", "..", "mods"), filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]Kind{
		"carry_capacity":      {"multiplier": KindFloat},
		"cheap_crafting":      {"cost_multiplier": KindFloat},
		"gig_money":           {"multiplier": KindFloat},
		"gig_xp":              {"multiplier": KindInt},
		"weightless_junk":     {"junk_weight": KindFloat},
		"hello":               {},
		"summon_anywhere":     {},
		"loot_bonus":          {"money_multiplier": KindFloat, "ammo_multiplier": KindFloat, "item_multiplier": KindFloat, "component_multiplier": KindFloat},
		"health_regen":        {"percent_per_second": KindFloat},
		"ncpd_search":         {"search_time": KindFloat},
		"ncpd_heat":           {"gain_multiplier": KindFloat, "max_stars": KindInt},
		"hack_cooldown":       {"multiplier": KindFloat},
		"level_points":        {"extra_perk_points": KindInt, "extra_attribute_points": KindInt},
		"dismantle_yield":     {"multiplier": KindFloat},
		"soft_landing":        {"height_multiplier": KindFloat, "no_fall_damage": KindBool},
		"stamina_cost":        {"multiplier": KindFloat},
		"vendor_sell_bonus":   {"bonus": KindFloat},
		"auto_dismantle_junk": {},
		"cyberware_capacity":  {"bonus": KindInt},
		"ram_regen":           {"bonus_percent": KindInt},
		"stealth_visibility":  {"visibility": KindFloat},
		"xp_level":            {"multiplier": KindFloat},
		"xp_skill":            {"multiplier": KindFloat},
		"xp_street_cred":      {"multiplier": KindFloat},
	}
	got := map[string]map[string]Kind{}
	for _, m := range cat.Mods {
		kinds := map[string]Kind{}
		for _, s := range m.Settings {
			kinds[s.Key] = s.Kind
			if s.Kind != KindBool && (s.Min == nil || s.Max == nil) {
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
		"xp_level":        2.0,
		"xp_skill":        2.0,
		"xp_street_cred":  1.0,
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

// Every bundled mod.json must already be in the writer's canonical form, so a
// load and a write back gives the same bytes.
func TestRepoModJSONIsCanonical(t *testing.T) {
	modsDir := filepath.Join("..", "..", "mods")
	cat, err := Discover(modsDir, filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Invalid) != 0 {
		t.Fatalf("invalid bundled mods: %+v", cat.Invalid)
	}
	if len(cat.Mods) != 24 {
		t.Fatalf("found %d bundled mods, want 24", len(cat.Mods))
	}
	for _, m := range cat.Mods {
		want, err := os.ReadFile(filepath.Join(m.Path, "mod.json"))
		if err != nil {
			t.Fatal(err)
		}
		j, err := ReadModJSON(m.Path)
		if err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
		out := t.TempDir()
		if err := j.Write(out); err != nil {
			t.Fatalf("%s: write: %v", m.Name, err)
		}
		got, err := os.ReadFile(filepath.Join(out, "mod.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: mod.json is not canonical.\nfile:\n%s\nwriter:\n%s", m.Name, want, got)
		}
	}
}

// The player-facing text and steps for the bundled mods (brief, Phase B table).
func TestRepoModsTitlesSummariesStepsAndUnits(t *testing.T) {
	cat, err := Discover(filepath.Join("..", "..", "mods"), filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		title, summary string
		key            string
		step           float64
		unit           string
	}
	wants := map[string]want{
		"gig_money":           {"Gig payouts", "2.0× eddies from every gig", "multiplier", 0.25, "×"},
		"gig_xp":              {"Gig XP & Street Cred", "2× XP and Street Cred from gigs", "multiplier", 1, "×"},
		"carry_capacity":      {"Deep pockets", "2.0× carrying capacity. Haul it all.", "multiplier", 0.25, "×"},
		"cheap_crafting":      {"Cheap chrome and crafting", "0.5× crafting and upgrade costs. Components go further.", "cost_multiplier", 0.05, "×"},
		"weightless_junk":     {"Weightless junk", "junk weighs 0.0. Scrap sells itself.", "junk_weight", 0.1, ""},
		"stealth_visibility":  {"Low profile", "0.5 visibility. Enemies spot you more slowly.", "visibility", 0.05, ""},
		"ram_regen":           {"Fast RAM", "+100% RAM regeneration. Quickhacks come back sooner.", "bonus_percent", 25, "%"},
		"cyberware_capacity":  {"More chrome room", "+50 cyberware capacity. Room for more chrome.", "bonus", 10, ""},
		"stamina_cost":        {"Second wind", "0.5× stamina costs. Sprint, slide and swing for longer.", "multiplier", 0.05, "×"},
		"soft_landing":        {"Soft landing", "Falls can be 3.0× higher before they hurt. Land from rooftops.", "height_multiplier", 0.5, "×"},
		"dismantle_yield":     {"Salvage expert", "2.0× components from dismantling. Scrap goes further.", "multiplier", 0.25, "×"},
		"level_points":        {"Fast learner", "Extra perk points on every level-up. Build out faster.", "extra_perk_points", 1, ""},
		"hack_cooldown":       {"Quick hands", "0.5× quickhack cooldowns. Hack the same target again sooner.", "multiplier", 0.05, "×"},
		"ncpd_heat":           {"Cool heads", "0.5× NCPD heat gain. Crimes draw attention more slowly.", "gain_multiplier", 0.05, "×"},
		"ncpd_search":         {"Lose the tail", "0.5× NCPD search time. Shake the cops sooner.", "search_time", 0.05, "×"},
		"health_regen":        {"Patch up", "2.0% of max health per second out of combat. Walk it off.", "percent_per_second", 0.5, "%"},
		"loot_bonus":          {"Deep loot", "2.0× money from loot. Containers and bodies pay more.", "money_multiplier", 0.25, "×"},
		"summon_anywhere":     {"Valet", "Summon your vehicle away from roads.", "", 0, ""},
		"auto_dismantle_junk": {"Auto-dismantle junk", "Junk is dismantled as you pick it up.", "", 0, ""},
		"vendor_sell_bonus":   {"Better resale", "+0.5 vendor sell price modifier. Vendors pay more.", "bonus", 0.25, ""},
		"hello":               {"Test message", "flashes a message 5 seconds after a save loads", "", 0, ""},
		"xp_level":            {"Level XP from everything", "2.0× Level XP from kills, hacks, crafting and quests", "multiplier", 0.25, "×"},
		"xp_skill":            {"Skill XP from everything", "2.0× Skill XP from everything", "multiplier", 0.25, "×"},
		"xp_street_cred":      {"Street Cred from everything", "1.0× Street Cred from everything", "multiplier", 0.25, "×"},
	}
	if len(cat.Mods) != len(wants) {
		t.Fatalf("found %d mods, want %d", len(cat.Mods), len(wants))
	}
	for _, m := range cat.Mods {
		w, ok := wants[m.Name]
		if !ok {
			t.Errorf("unexpected mod %s", m.Name)
			continue
		}
		if m.Title != w.title || m.Summary != w.summary {
			t.Errorf("%s: title %q summary %q, want %q %q", m.Name, m.Title, m.Summary, w.title, w.summary)
		}
		if w.key == "" {
			if len(m.Settings) != 0 {
				t.Errorf("%s: has settings, want none", m.Name)
			}
			continue
		}
		var found bool
		for _, s := range m.Settings {
			if s.Key != w.key {
				continue
			}
			found = true
			if s.Step != w.step || s.Unit != w.unit {
				t.Errorf("%s.%s: step %v unit %q, want %v %q", m.Name, s.Key, s.Step, s.Unit, w.step, w.unit)
			}
		}
		if !found {
			t.Errorf("%s: setting %s not found", m.Name, w.key)
		}
	}
}
