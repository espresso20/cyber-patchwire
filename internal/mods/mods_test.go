package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeMod creates modsDir/name with the given files. Keys are relative paths.
func writeMod(t *testing.T, modsDir, name string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(modsDir, name, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func setup(t *testing.T) (modsDir, settingsFile string) {
	t.Helper()
	root := t.TempDir()
	return filepath.Join(root, "mods"), filepath.Join(root, "config", "settings.json")
}

const gigMoneyJSON = `{
  "description": "Doubles money",
  "enabled": true,
  "settings": {
    "multiplier": {"type": "float", "default": 2.0, "min": 1.0, "max": 10.0, "label": "Money multiplier", "help": "x"}
  }
}`

func TestDiscoverFindsValidAndInvalidFolders(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "good", map[string]string{"good.reds": "x"})
	writeMod(t, modsDir, "Bad_Name", map[string]string{"a.reds": "x"})
	writeMod(t, modsDir, "empty", map[string]string{"readme.txt": "x"})
	writeMod(t, modsDir, "broken", map[string]string{"b.reds": "x", "mod.json": "{nope"})
	writeMod(t, modsDir, ".hidden", map[string]string{"h.reds": "x"})
	writeMod(t, modsDir, "nested", map[string]string{"sub/deep/n.reds": "x"})

	cat, err := Discover(modsDir, settings)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range cat.Mods {
		names = append(names, m.Name)
	}
	if strings.Join(names, ",") != "good,nested" {
		t.Fatalf("valid mods = %v", names)
	}
	reasons := map[string]string{}
	for _, i := range cat.Invalid {
		reasons[i.Name] = i.Reason
	}
	if !strings.Contains(reasons["Bad_Name"], "does not match") {
		t.Errorf("bad name reason: %q", reasons["Bad_Name"])
	}
	if reasons["empty"] != "no .reds files" {
		t.Errorf("empty reason: %q", reasons["empty"])
	}
	if !strings.Contains(reasons["broken"], "unreadable") {
		t.Errorf("broken reason: %q", reasons["broken"])
	}
	if got := cat.Mods[1].RedsFiles; len(got) != 1 || got[0] != "sub/deep/n.reds" {
		t.Errorf("nested reds files = %v", got)
	}
}

func TestMissingModsFolderIsEmpty(t *testing.T) {
	modsDir, settings := setup(t)
	cat, err := Discover(modsDir, settings)
	if err != nil || len(cat.Mods) != 0 || len(cat.Invalid) != 0 {
		t.Fatalf("got %+v, %v", cat, err)
	}
}

func TestEnabledDefaultsToTrueWithoutModJSON(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "plain", map[string]string{"plain.reds": "x"})
	cat, _ := Discover(modsDir, settings)
	if !cat.Mods[0].Enabled || cat.Mods[0].Description != "" {
		t.Fatalf("plain mod: %+v", cat.Mods[0])
	}
}

func TestSetEnabledKeepsSettingsAndDescription(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "gig_money", map[string]string{"gig_money.reds": "x", "mod.json": gigMoneyJSON})
	if _, err := SetEnabled(modsDir, "gig_money", false); err != nil {
		t.Fatal(err)
	}
	cat, _ := Discover(modsDir, settings)
	m := cat.Mods[0]
	if m.Enabled || m.Description != "Doubles money" || len(m.Settings) != 1 {
		t.Fatalf("after disable: %+v", m)
	}
	if _, err := SetEnabled(modsDir, "missing", true); err == nil {
		t.Fatal("expected an error for an unknown mod")
	}
}

func TestSettingsSchemaGoodAndBad(t *testing.T) {
	cases := []struct {
		name string
		json string
		ok   bool
	}{
		{"float ok", `{"settings":{"m":{"type":"float","default":2.0,"min":1.0,"max":10.0}}}`, true},
		{"int ok", `{"settings":{"n":{"type":"int","default":2,"min":1,"max":10}}}`, true},
		{"bool ok", `{"settings":{"on":{"type":"bool","default":false}}}`, true},
		{"bad key", `{"settings":{"Bad":{"type":"bool","default":true}}}`, false},
		{"bad type", `{"settings":{"m":{"type":"string","default":"x"}}}`, false},
		{"missing default", `{"settings":{"m":{"type":"float","min":0,"max":1}}}`, false},
		{"float no min", `{"settings":{"m":{"type":"float","default":1.0,"max":1}}}`, false},
		{"bool with min", `{"settings":{"on":{"type":"bool","default":true,"min":0}}}`, false},
		{"min above max", `{"settings":{"m":{"type":"float","default":1.0,"min":5,"max":1}}}`, false},
		{"default outside range", `{"settings":{"m":{"type":"float","default":20.0,"min":1,"max":10}}}`, false},
		{"int fractional default", `{"settings":{"n":{"type":"int","default":2.5,"min":1,"max":10}}}`, false},
		{"settings not object", `{"settings":[]}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			j, err := parseJSONObject(c.json)
			if err != nil {
				t.Fatal(err)
			}
			_, err = ParseSchema(j)
			if (err == nil) != c.ok {
				t.Fatalf("ok=%v, err=%v", c.ok, err)
			}
		})
	}
}

func TestInvalidSchemaMakesModInvalid(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "badset", map[string]string{
		"badset.reds": "x",
		"mod.json":    `{"settings": {"m": {"type": "float", "default": 1.0}}}`,
	})
	cat, err := Discover(modsDir, settings)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Mods) != 0 || len(cat.Invalid) != 1 || !strings.Contains(cat.Invalid[0].Reason, "settings are invalid") {
		t.Fatalf("catalog = %+v", cat)
	}
}

func TestValuesClampAndFallBackWithWarnings(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "gig_money", map[string]string{"gig_money.reds": "x", "mod.json": gigMoneyJSON})
	cases := []struct {
		body string
		want float64
		warn string
	}{
		{`{"gig_money": {"multiplier": 25}}`, 10, "clamped to 10"},
		{`{"gig_money": {"multiplier": 0.1}}`, 1, "clamped to 1"},
		{`{"gig_money": {"multiplier": "fast"}}`, 2, "must be a number"},
		{`{"gig_money": {"multiplier": 4}}`, 4, ""},
		{`{"gig_money": {"other": 1}}`, 2, "is not declared"},
		{`{}`, 2, ""},
	}
	for _, c := range cases {
		if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(settings, []byte(c.body), 0o644); err != nil {
			t.Fatal(err)
		}
		cat, err := Discover(modsDir, settings)
		if err != nil {
			t.Fatal(err)
		}
		m := cat.Mods[0]
		if got := m.Values["multiplier"]; got != c.want {
			t.Errorf("%s: value = %v, want %v", c.body, got, c.want)
		}
		joined := strings.Join(cat.Warnings(), "\n")
		if c.warn == "" && joined != "" {
			t.Errorf("%s: unexpected warnings %q", c.body, joined)
		}
		if c.warn != "" && !strings.Contains(joined, c.warn) {
			t.Errorf("%s: warnings %q do not contain %q", c.body, joined, c.warn)
		}
	}
}

func TestBadSettingsFileIsAnError(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "gig_money", map[string]string{"gig_money.reds": "x", "mod.json": gigMoneyJSON})
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Discover(modsDir, settings); err == nil {
		t.Fatal("expected an error for an unreadable settings file")
	}
}

func TestGeneratedTextForEachType(t *testing.T) {
	settings := []Setting{
		{Key: "junk_weight", Kind: KindFloat, Default: 0.0},
		{Key: "count", Kind: KindInt, Default: int64(2)},
		{Key: "on", Kind: KindBool, Default: true},
	}
	got := SettingsSource("weightless_junk", settings, map[string]Value{"junk_weight": 0.25})
	want := "module PatchWire.WeightlessJunk\n" +
		"\npublic func SettingJunkWeight() -> Float {\n  return 0.25;\n}\n" +
		"\npublic func SettingCount() -> Int32 {\n  return 2;\n}\n" +
		"\npublic func SettingOn() -> Bool {\n  return true;\n}\n"
	if got != want {
		t.Fatalf("generated text:\n%s\nwant:\n%s", got, want)
	}
}

func TestGeneratedFloatAlwaysHasDecimalPoint(t *testing.T) {
	s := Setting{Key: "m", Kind: KindFloat}
	for v, want := range map[float64]string{2: "2.0", 0.05: "0.05", 1: "1.0", 0: "0.0", 10.5: "10.5"} {
		if got := Literal(s, v); got != want {
			t.Errorf("Literal(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestChangingAValueChangesTheHash(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "gig_money", map[string]string{"gig_money.reds": "x", "mod.json": gigMoneyJSON})
	first, _ := Discover(modsDir, settings)
	if err := SetValue(settings, "gig_money", "multiplier", 4.0); err != nil {
		t.Fatal(err)
	}
	second, _ := Discover(modsDir, settings)
	if first.Mods[0].SHA256 == second.Mods[0].SHA256 {
		t.Fatal("hash did not change with the setting value")
	}
	if err := ResetValue(settings, "gig_money", "multiplier"); err != nil {
		t.Fatal(err)
	}
	third, _ := Discover(modsDir, settings)
	if third.Mods[0].SHA256 != first.Mods[0].SHA256 {
		t.Fatal("hash after reset should match the default hash")
	}
}

func TestModWithoutSettingsHashesOnlyItsRedsFiles(t *testing.T) {
	modsDir, settings := setup(t)
	writeMod(t, modsDir, "hello", map[string]string{"hello.reds": "print"})
	cat, _ := Discover(modsDir, settings)
	m := cat.Mods[0]
	h := m.SHA256
	writeMod(t, modsDir, "hello", map[string]string{"hello.reds": "print"})
	cat, _ = Discover(modsDir, settings)
	if cat.Mods[0].SHA256 != h || m.SettingsReds() != "module PatchWire.Hello\n" {
		t.Fatalf("unexpected hash change")
	}
}

func TestParseValuesAndRange(t *testing.T) {
	f := Setting{Key: "m", Kind: KindFloat, Default: 2.0, Min: ptr(1), Max: ptr(10)}
	if v, err := f.Parse("4"); err != nil || v != 4.0 {
		t.Errorf("float 4: %v %v", v, err)
	}
	if _, err := f.Parse("11"); err == nil {
		t.Error("float above max should be refused")
	}
	if _, err := f.Parse("NaN"); err == nil {
		t.Error("NaN should be refused")
	}
	i := Setting{Key: "n", Kind: KindInt, Default: int64(2), Min: ptr(1), Max: ptr(10)}
	if v, err := i.Parse("3"); err != nil || v != int64(3) {
		t.Errorf("int 3: %v %v", v, err)
	}
	if _, err := i.Parse("2.5"); err == nil {
		t.Error("int 2.5 should be refused")
	}
	b := Setting{Key: "on", Kind: KindBool, Default: true}
	if v, err := b.Parse("false"); err != nil || v != false {
		t.Errorf("bool false: %v %v", v, err)
	}
	if _, err := b.Parse("yes"); err == nil {
		t.Error("bool yes should be refused")
	}
}

func TestSettingsFileRoundTripOmitsEmptyMods(t *testing.T) {
	_, settings := setup(t)
	if err := SetValue(settings, "gig_xp", "multiplier", int64(3)); err != nil {
		t.Fatal(err)
	}
	if err := ResetValue(settings, "gig_xp", "multiplier"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(data)) != "{}" {
		t.Fatalf("settings after reset = %q", data)
	}
}

func TestDeployAddsRemovesAndGeneratesSettings(t *testing.T) {
	modsDir, settingsFile := setup(t)
	writeMod(t, modsDir, "gig_money", map[string]string{"gig_money.reds": "x", "mod.json": gigMoneyJSON})
	writeMod(t, modsDir, "hello", map[string]string{"hello.reds": "y", "sub/extra.reds": "z"})
	owned := filepath.Join(t.TempDir(), "patchwire")
	if err := os.MkdirAll(filepath.Join(owned, "stale_mod"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(owned, "stray.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(owned, "hello", "old"), 0o755); err != nil {
		t.Fatal(err)
	}

	cat, _ := Discover(modsDir, settingsFile)
	res, err := Deploy(owned, cat.Enabled())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Removed) != 2 {
		t.Errorf("removed = %v", res.Removed)
	}
	gen, err := os.ReadFile(filepath.Join(owned, "gig_money", GeneratedFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gen), "public func SettingMultiplier() -> Float {\n  return 2.0;\n}") {
		t.Errorf("generated file:\n%s", gen)
	}
	if _, err := os.Stat(filepath.Join(owned, "hello", GeneratedFile)); !os.IsNotExist(err) {
		t.Error("hello has no settings and must not get a generated file")
	}
	if _, err := os.Stat(filepath.Join(owned, "hello", "old")); !os.IsNotExist(err) {
		t.Error("stale file inside a mod folder was not removed")
	}
	if _, err := os.Stat(filepath.Join(owned, "hello", "sub", "extra.reds")); err != nil {
		t.Error("nested reds file was not deployed")
	}
	if _, err := os.Stat(filepath.Join(modsDir, "gig_money", GeneratedFile)); !os.IsNotExist(err) {
		t.Error("generated file must never be written into mods/")
	}
}

func TestNewModTemplate(t *testing.T) {
	modsDir, _ := setup(t)
	if _, err := New(modsDir, "2fast-cars", "Fast cars"); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(modsDir, "2fast-cars", "2fast-cars.reds"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "module PatchWire.M2fastCars\n") || !strings.HasPrefix(string(src), "// Fast cars\n// Mod: 2fast-cars\n") {
		t.Errorf("template:\n%s", src)
	}
	if _, err := New(modsDir, "2fast-cars", ""); err == nil {
		t.Error("existing mod should be refused")
	}
	if _, err := New(modsDir, "Bad Name", ""); err == nil {
		t.Error("invalid name should be refused")
	}
}

func TestPascalName(t *testing.T) {
	for in, want := range map[string]string{"gig_money": "GigMoney", "gig-xp": "GigXp", "2fast": "M2fast", "hello": "Hello"} {
		if got := PascalName(in); got != want {
			t.Errorf("PascalName(%q) = %q, want %q", in, got, want)
		}
	}
}

func ptr(v float64) *float64 { return &v }

func TestSettingsSourceModuleIsPatchWire(t *testing.T) {
	got := SettingsSource("gig_xp", nil, nil)
	if !strings.HasPrefix(got, "module PatchWire.GigXp\n") {
		t.Fatalf("zz_settings.reds starts %q, want the PatchWire module", got)
	}
}
