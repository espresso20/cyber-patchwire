package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStepAndUnitSchema(t *testing.T) {
	good := []struct {
		name string
		json string
		step float64
		unit string
	}{
		{"float step and unit", `{"settings":{"m":{"type":"float","default":2.0,"min":1,"max":10,"step":0.25,"unit":"×"}}}`, 0.25, "×"},
		{"float default step", `{"settings":{"m":{"type":"float","default":2.0,"min":1,"max":10}}}`, 0.1, ""},
		{"int step", `{"settings":{"n":{"type":"int","default":2,"min":1,"max":10,"step":2}}}`, 2, ""},
		{"int default step", `{"settings":{"n":{"type":"int","default":2,"min":1,"max":10}}}`, 1, ""},
		{"bool unit", `{"settings":{"on":{"type":"bool","default":true,"unit":"x"}}}`, 0, "x"},
	}
	for _, c := range good {
		t.Run(c.name, func(t *testing.T) {
			j, err := parseJSONObject(c.json)
			if err != nil {
				t.Fatal(err)
			}
			settings, err := ParseSchema(j)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if settings[0].Step != c.step || settings[0].Unit != c.unit {
				t.Fatalf("step=%v unit=%q, want step=%v unit=%q", settings[0].Step, settings[0].Unit, c.step, c.unit)
			}
		})
	}
	bad := []struct {
		name string
		json string
	}{
		{"step zero", `{"settings":{"m":{"type":"float","default":2.0,"min":1,"max":10,"step":0}}}`},
		{"step negative", `{"settings":{"m":{"type":"float","default":2.0,"min":1,"max":10,"step":-1}}}`},
		{"step text", `{"settings":{"m":{"type":"float","default":2.0,"min":1,"max":10,"step":"x"}}}`},
		{"unit number", `{"settings":{"m":{"type":"float","default":2.0,"min":1,"max":10,"unit":5}}}`},
		{"step on bool", `{"settings":{"on":{"type":"bool","default":true,"step":1}}}`},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			j, err := parseJSONObject(c.json)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseSchema(j); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestTitleAndSummaryMustBeStrings(t *testing.T) {
	for _, body := range []string{
		`{"title": 5}`,
		`{"summary": 5}`,
	} {
		modsDir, settings := setup(t)
		writeMod(t, modsDir, "bad", map[string]string{"bad.reds": "x", "mod.json": body})
		cat, err := Discover(modsDir, settings)
		if err != nil {
			t.Fatal(err)
		}
		if len(cat.Mods) != 0 || len(cat.Invalid) != 1 || !strings.Contains(cat.Invalid[0].Reason, "must be a string") {
			t.Errorf("%s: catalog = %+v", body, cat)
		}
	}
}

func TestAboutMustBeListOfStrings(t *testing.T) {
	for _, body := range []string{
		`{"about": "one paragraph"}`,
		`{"about": [1, "two"]}`,
		`{"about": {"a": "b"}}`,
	} {
		modsDir, settings := setup(t)
		writeMod(t, modsDir, "bad", map[string]string{"bad.reds": "x", "mod.json": body})
		cat, err := Discover(modsDir, settings)
		if err != nil {
			t.Fatal(err)
		}
		if len(cat.Mods) != 0 || len(cat.Invalid) != 1 || cat.Invalid[0].Reason != `"about" must be a list of strings` {
			t.Errorf("%s: catalog = %+v", body, cat)
		}
	}
}

func TestAboutParagraphsAreRead(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "withabout", map[string]string{"withabout.reds": "x", "mod.json": `{"about": ["one", "two"]}`})
	writeMod(t, modsDir, "noabout", map[string]string{"noabout.reds": "x", "mod.json": `{"about": []}`})
	writeMod(t, modsDir, "plain", map[string]string{"plain.reds": "x", "mod.json": `{}`})
	cat, err := Discover(modsDir, settings)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, m := range cat.Mods {
		got[m.Name] = m.About
	}
	if strings.Join(got["withabout"], "|") != "one|two" {
		t.Errorf("withabout About = %q", got["withabout"])
	}
	if len(got["noabout"]) != 0 || len(got["plain"]) != 0 {
		t.Errorf("empty about = %q, absent about = %q", got["noabout"], got["plain"])
	}
}

func TestTitleAndSummaryTemplate(t *testing.T) {
	cases := []struct {
		name     string
		json     string
		title    string
		summary  string
		template string
	}{
		{
			"value from first setting",
			`{"description": "Doubles money", "title": "Gig payouts", "summary": "{value} money from gigs",
			  "settings": {"multiplier": {"type": "float", "default": 2.0, "min": 1.0, "max": 10.0, "unit": "×"}}}`,
			"Gig payouts", "2.0× money from gigs", "{value} money from gigs",
		},
		{
			"no settings shows the summary as-is",
			`{"description": "d", "summary": "Shown {value} as-is"}`,
			"t", "Shown {value} as-is", "Shown {value} as-is",
		},
		{
			"no summary falls back to description",
			`{"description": "Only description"}`,
			"t", "Only description", "Only description",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			modsDir, settings := setup(t)
			writeMod(t, modsDir, "t", map[string]string{"t.reds": "x", "mod.json": c.json})
			cat, err := Discover(modsDir, settings)
			if err != nil {
				t.Fatal(err)
			}
			if len(cat.Invalid) != 0 {
				t.Fatalf("invalid: %+v", cat.Invalid)
			}
			m := cat.Mods[0]
			if m.Title != c.title || m.Summary != c.summary {
				t.Fatalf("title=%q summary=%q, want %q %q", m.Title, m.Summary, c.title, c.summary)
			}
			if m.SummaryTemplate != c.template {
				t.Fatalf("template=%q, want %q", m.SummaryTemplate, c.template)
			}
		})
	}
}

func TestFormatValue(t *testing.T) {
	float := Setting{Kind: KindFloat}
	floatUnit := Setting{Kind: KindFloat, Unit: "×"}
	integer := Setting{Kind: KindInt}
	integerUnit := Setting{Kind: KindInt, Unit: "×"}
	boolean := Setting{Kind: KindBool}
	booleanUnit := Setting{Kind: KindBool, Unit: "x"}
	cases := []struct {
		s    Setting
		v    Value
		want string
	}{
		{float, 2.0, "2.0"},
		{float, 2.25, "2.25"},
		{float, 0.05, "0.05"},
		{float, 0.5, "0.5"},
		{floatUnit, 2.0, "2.0×"},
		{integer, int64(2), "2"},
		{integerUnit, int64(2), "2×"},
		{boolean, true, "on"},
		{boolean, false, "off"},
		{booleanUnit, true, "onx"},
	}
	for _, c := range cases {
		if got := FormatValue(c.s, c.v); got != c.want {
			t.Errorf("FormatValue(%v, %v) = %q, want %q", c.s.Kind, c.v, got, c.want)
		}
	}
}

func TestOrderedSettingsKeepDeclarationOrder(t *testing.T) {
	const body = `{"settings": {
	  "zeta": {"type": "bool", "default": true},
	  "alpha": {"type": "bool", "default": false},
	  "mid": {"type": "bool", "default": true}
	}}`
	j, err := parseJSONObject(body)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := ParseSchema(j)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, s := range settings {
		keys = append(keys, s.Key)
	}
	if strings.Join(keys, ",") != "zeta,alpha,mid" {
		t.Fatalf("ParseSchema order = %v", keys)
	}
	modsDir, settingsFile := setup(t)
	writeMod(t, modsDir, "ordered", map[string]string{"ordered.reds": "x", "mod.json": body})
	cat, err := Discover(modsDir, settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	keys = nil
	for _, s := range cat.Mods[0].Settings {
		keys = append(keys, s.Key)
	}
	if strings.Join(keys, ",") != "zeta,alpha,mid" {
		t.Fatalf("Discover order = %v", keys)
	}
}

func TestDuplicateKeyIsAnError(t *testing.T) {
	if _, err := parseJSONObject(`{"settings": {"m": {"type": "bool", "default": true}, "m": {"type": "bool", "default": false}}}`); err == nil {
		t.Fatal("expected an error for a duplicate setting key")
	}
}

// canonicalFixtures are mod.json files already in the writer's form. Writing
// each back after SetEnabled must give the same bytes, apart from enabled.
var canonicalFixtures = map[string]string{
	"full": `{
  "description": "Round trip",
  "title": "Gigs & Street Cred",
  "summary": "{value} money from gigs",
  "enabled": true,
  "settings": {
    "zeta": {
      "type": "float",
      "default": 1.0,
      "min": 0.0,
      "max": 10.0,
      "step": 0.25,
      "unit": "×",
      "label": "Zeta & more",
      "help": "Help text."
    },
    "alpha": {
      "type": "int",
      "default": 2,
      "min": 1,
      "max": 10,
      "label": "Alpha",
      "help": "Help."
    },
    "mid": {
      "type": "bool",
      "default": false,
      "label": "Mid",
      "help": "Help."
    }
  }
}
`,
	"no settings": `{
  "description": "Smoke test",
  "enabled": true
}
`,
	"unknown keys": `{
  "description": "Unknown keys",
  "enabled": true,
  "settings": {
    "m": {
      "type": "int",
      "default": 2,
      "min": 1,
      "max": 5,
      "label": "M",
      "help": "H",
      "note": "kept"
    }
  },
  "extra": {
    "b": 1,
    "a": "x"
  }
}
`,
}

func TestStableWriterRoundTrip(t *testing.T) {
	for name, fixture := range canonicalFixtures {
		t.Run(name, func(t *testing.T) {
			modsDir, settingsFile := setup(t)
			writeMod(t, modsDir, "canon", map[string]string{"canon.reds": "x", "mod.json": fixture})
			path := filepath.Join(modsDir, "canon", "mod.json")

			if _, err := SetEnabled(modsDir, "canon", false); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Replace(fixture, `"enabled": true`, `"enabled": false`, 1)
			if string(got) != want {
				t.Fatalf("after disable:\n%s\nwant:\n%s", got, want)
			}

			cat, err := Discover(modsDir, settingsFile)
			if err != nil || len(cat.Invalid) != 0 || cat.Mods[0].Enabled {
				t.Fatalf("reload: %+v, %v", cat, err)
			}

			if _, err := SetEnabled(modsDir, "canon", true); err != nil {
				t.Fatal(err)
			}
			got, err = os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != fixture {
				t.Fatalf("after enable:\n%s\nwant:\n%s", got, fixture)
			}
		})
	}
}

func TestWriterKeepsFloatDecimalAndTitleAmpersand(t *testing.T) {
	modsDir, _ := setup(t)
	writeMod(t, modsDir, "canon", map[string]string{"canon.reds": "x", "mod.json": canonicalFixtures["full"]})
	if _, err := SetEnabled(modsDir, "canon", true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(modsDir, "canon", "mod.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"default": 1.0,`, `"title": "Gigs & Street Cred",`, `"min": 0.0,`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
}
