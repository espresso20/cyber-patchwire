package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oneSetting parses a float setting with the given extra fields and returns it.
func oneSetting(t *testing.T, extra string) (Setting, error) {
	t.Helper()
	j, err := parseJSONObject(`{"settings":{"m":{"type":"float","default":1.0,"min":0.0,"max":10.0` + extra + `}}}`)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := ParseSchema(j)
	if err != nil {
		return Setting{}, err
	}
	return settings[0], nil
}

func TestPreviewPlaceholders(t *testing.T) {
	cases := []struct {
		template string
		value    any
		want     string
	}{
		{"{value}", 2.0, "2.0"},
		{"{pct}", 2.0, "200%"},
		{"{pct}", 0.5, "50%"},
		{"{pct}", 0.125, "13%"},
		{"{x:5000}", 2.5, "12,500"},
		{"{x:20000}", 1.0, "20,000"},
		{"{x:200}", 1.0, "200"},
		{"{x:0.5}", 3.0, "2"},
		{"{x:3}", 0.5, "2"},
		{"{x:100}", int64(3), "300"},
		{"{x:1000000}", 1.5, "1,500,000"},
		{"{ceil:20}", 1.0, "20"},
		{"{ceil:20}", 0.1, "2"},
		{"{ceil:20}", 0.0, "1"},
		{"{ceil:0}", 0.0, "0"},
		{"{ceil:150}", 0.3, "45"},
		{"{ceil:1}", 0.25, "1"},
		{"{ceil:3}", 0.5, "2"},
		{"Each junk item weighs {value}. 50 junk items weigh {x:50}.", 0.25, "Each junk item weighs 0.25. 50 junk items weigh 13."},
	}
	for _, c := range cases {
		s := Setting{Key: "m", Kind: KindFloat, Unit: "", Preview: []string{c.template}}
		got := s.RenderPreview(c.value)
		if len(got) != 1 {
			t.Fatalf("%s at %v: got %d lines", c.template, c.value, len(got))
		}
		if got[0] != c.want {
			t.Errorf("%s at %v = %q, want %q", c.template, c.value, got[0], c.want)
		}
	}
}

func TestPreviewValueUsesUnit(t *testing.T) {
	s := Setting{Key: "m", Kind: KindFloat, Unit: "×", Preview: []string{"Now {value}."}}
	if got := s.RenderPreview(2.0); got[0] != "Now 2.0×." {
		t.Fatalf("got %q", got[0])
	}
}

func TestPreviewWithoutTemplatesIsNil(t *testing.T) {
	s := Setting{Key: "m", Kind: KindFloat}
	if got := s.RenderPreview(1.0); got != nil {
		t.Fatalf("got %q, want nil", got)
	}
}

func TestThousandsSeparators(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -4200: "-4,200"} {
		if got := thousands(n); got != want {
			t.Errorf("thousands(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestPreviewPlaceholderValidation(t *testing.T) {
	for _, bad := range []string{
		`"preview": ["{foo}"]`,
		`"preview": ["{x:}"]`,
		`"preview": ["{x:-1}"]`,
		`"preview": ["{ceil:1e3}"]`,
		`"preview": ["{pct:2}"]`,
		`"preview": ["{X:2}"]`,
	} {
		_, err := oneSetting(t, ", "+bad)
		if err == nil {
			t.Errorf("%s: want an error", bad)
			continue
		}
		if !strings.Contains(err.Error(), "setting 'm'") || !strings.Contains(err.Error(), "placeholder {") {
			t.Errorf("%s: error %q does not name the setting and placeholder", bad, err)
		}
	}
	if _, err := oneSetting(t, `, "preview": ["{value} {pct} {x:0.5} {ceil:20}"]`); err != nil {
		t.Errorf("valid placeholders rejected: %v", err)
	}
}

func TestRangeMatchingAtBoundaries(t *testing.T) {
	s := Setting{Key: "m", Kind: KindFloat, Ranges: []Range{
		{UpTo: ptr(1.0), Tone: "normal", Text: "same"},
		{UpTo: ptr(2.0), Tone: "mild", Text: "mild"},
		{Tone: "extreme", Text: "open"},
	}}
	cases := []struct {
		v    any
		want string
	}{
		{0.5, "same"},
		{1.0, "same"},
		{1.0 + 1e-10, "same"},
		{1.0 + 1e-8, "mild"},
		{2.0, "mild"},
		{2.5, "open"},
		{int64(2), "mild"},
	}
	for _, c := range cases {
		r, ok := s.RangeFor(c.v)
		if !ok || r.Text != c.want {
			t.Errorf("RangeFor(%v) = %+v, %v; want %q", c.v, r, ok, c.want)
		}
	}
}

func TestRangeNoMatchShowsNothing(t *testing.T) {
	s := Setting{Key: "m", Kind: KindFloat, Ranges: []Range{{UpTo: ptr(1.0), Tone: "normal", Text: "same"}}}
	if r, ok := s.RangeFor(1.5); ok {
		t.Fatalf("RangeFor(1.5) = %+v, want no match", r)
	}
	if _, ok := (Setting{Key: "m", Kind: KindFloat}).RangeFor(1.0); ok {
		t.Fatal("no ranges should match nothing")
	}
}

func TestRangesValidation(t *testing.T) {
	cases := map[string]string{
		`"ranges": [{"up_to": 2.0, "tone": "mild", "text": "a"}, {"up_to": 1.0, "tone": "normal", "text": "b"}]`: "strictly ascend",
		`"ranges": [{"up_to": 1.0, "tone": "normal", "text": "a"}, {"up_to": 1.0, "tone": "mild", "text": "b"}]`: "strictly ascend",
		`"ranges": [{"tone": "normal", "text": "a"}, {"up_to": 2.0, "tone": "mild", "text": "b"}]`:               "only the last range may omit up_to",
		`"ranges": [{"up_to": 1.0, "tone": "soft", "text": "a"}]`:                                                "range tone must be",
		`"ranges": [{"up_to": 1.0, "tone": "normal", "text": ""}]`:                                               "range text must not be empty",
		`"ranges": [{"up_to": "1", "tone": "normal", "text": "a"}]`:                                              "range up_to must be a number",
		`"ranges": "none"`:     `"ranges" must be a list of objects`,
		`"ranges": ["normal"]`: `"ranges" must be a list of objects`,
	}
	for extra, want := range cases {
		_, err := oneSetting(t, ", "+extra)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want it to contain %q", extra, err, want)
		}
	}
	if _, err := oneSetting(t, `, "ranges": [{"up_to": 1.0, "tone": "normal", "text": "a"}, {"tone": "extreme", "text": "b"}]`); err != nil {
		t.Errorf("open last range rejected: %v", err)
	}
}

func TestBoolAllowsOnlyDetails(t *testing.T) {
	ok, err := parseJSONObject(`{"settings":{"on":{"type":"bool","default":true,"details":["a"]}}}`)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := ParseSchema(ok)
	if err != nil || len(settings[0].Details) != 1 {
		t.Fatalf("bool with details: %v, %+v", err, settings)
	}
	for _, body := range []string{
		`{"settings":{"on":{"type":"bool","default":true,"preview":["x"]}}}`,
		`{"settings":{"on":{"type":"bool","default":true,"ranges":[{"tone":"normal","text":"a"}]}}}`,
	} {
		j, err := parseJSONObject(body)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseSchema(j); err == nil {
			t.Errorf("%s: want an error", body)
		}
	}
}

func TestDetailsMustBeListOfStrings(t *testing.T) {
	if _, err := oneSetting(t, `, "details": "one"`); err == nil || err.Error() != `setting 'm': "details" must be a list of strings` {
		t.Fatalf("got %v", err)
	}
}

func TestNotesRoundTripCanonically(t *testing.T) {
	const fixture = `{
  "enabled": true,
  "settings": {
    "m": {
      "type": "float",
      "default": 1.0,
      "min": 0.0,
      "max": 10.0,
      "help": "h",
      "details": [
        "one",
        "two"
      ],
      "preview": [
        "x {x:5}"
      ],
      "ranges": [
        {
          "up_to": 1.0,
          "tone": "normal",
          "text": "t"
        },
        {
          "tone": "extreme",
          "text": "u"
        }
      ]
    },
    "n": {
      "type": "int",
      "default": 1,
      "min": 0,
      "max": 9,
      "ranges": [
        {
          "up_to": 2,
          "tone": "mild",
          "text": "v"
        }
      ]
    }
  }
}
`
	modsDir, _ := setup(t)
	writeMod(t, modsDir, "notes", map[string]string{"notes.reds": "x", "mod.json": fixture})
	j, err := ReadModJSON(filepath.Join(modsDir, "notes"))
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := j.Write(out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(out, "mod.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != fixture {
		t.Fatalf("writer output:\n%s\nwant:\n%s", got, fixture)
	}
}
