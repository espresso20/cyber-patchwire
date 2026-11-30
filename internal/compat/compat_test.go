package compat

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func good() Entry {
	return Entry{NexusID: 12507, Name: "Test of Loyalty Main Menu Music", Status: Works, GameVersion: "2.5.0", Notes: "Menu music changes.", Tested: "2026-11-29"}
}

func list(updated string, es ...Entry) List { return List{Schema: Schema, Updated: updated, Mods: es} }

func TestEmbeddedListIsValidAndHasTheSeedEntry(t *testing.T) {
	l := Embedded()
	if err := Validate(l); err != nil {
		t.Fatal(err)
	}
	if len(l.Mods) != 1 {
		t.Fatalf("%d entries, want the one seed entry", len(l.Mods))
	}
	e := l.Find(12507)
	if e == nil || e.Name != "Test of Loyalty Main Menu Music" || e.Status != Works || e.GameVersion != "2.5.0" || e.Tested != "2026-11-29" {
		t.Fatalf("seed entry: %+v", e)
	}
}

func TestValidateRejectsBadEntries(t *testing.T) {
	mut := func(f func(*Entry)) List {
		e := good()
		f(&e)
		return list("2026-11-29", e)
	}
	cases := map[string]List{
		"schema":         {Schema: 2, Updated: "2026-11-29"},
		"updated":        list("29/11/2026"),
		"zero id":        mut(func(e *Entry) { e.NexusID = 0 }),
		"negative id":    mut(func(e *Entry) { e.NexusID = -4 }),
		"empty name":     mut(func(e *Entry) { e.Name = "  " }),
		"long name":      mut(func(e *Entry) { e.Name = strings.Repeat("a", 121) }),
		"newline name":   mut(func(e *Entry) { e.Name = "a\nb" }),
		"status":         mut(func(e *Entry) { e.Status = "great" }),
		"empty status":   mut(func(e *Entry) { e.Status = "" }),
		"game version":   mut(func(e *Entry) { e.GameVersion = "latest" }),
		"empty game":     mut(func(e *Entry) { e.GameVersion = "" }),
		"tool version":   mut(func(e *Entry) { e.PatchwireVersion = "../x y" }),
		"long notes":     mut(func(e *Entry) { e.Notes = strings.Repeat("n", 501) }),
		"notes break":    mut(func(e *Entry) { e.Notes = "a\r\nb" }),
		"tested":         mut(func(e *Entry) { e.Tested = "yesterday" }),
		"tested later":   mut(func(e *Entry) { e.Tested = "2026-12-01" }),
		"duplicate":      list("2026-11-29", good(), good()),
		"too many":       list("2026-11-29", make([]Entry, MaxEntries+1)...),
		"empty updated":  list("", good()),
		"time in tested": mut(func(e *Entry) { e.Tested = "2026-11-29T10:00:00Z" }),
	}
	for name, l := range cases {
		if err := Validate(l); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := Validate(list("2026-11-29", good())); err != nil {
		t.Errorf("good list: %v", err)
	}
	e := good()
	e.PatchwireVersion = "1.2.3"
	e.Notes = ""
	if err := Validate(list("2026-11-29", e)); err != nil {
		t.Errorf("empty notes and a version: %v", err)
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	a, b := good(), good()
	a.Status = "x"
	b.NexusID = 9
	b.Tested = "nope"
	err := Validate(list("2026-11-29", a, b))
	if err == nil || !strings.Contains(err.Error(), "status") || !strings.Contains(err.Error(), "tested") {
		t.Fatalf("%v", err)
	}
}

func TestParseStrictAndLenient(t *testing.T) {
	ok := `{"schema":1,"updated":"2026-11-29","mods":[]}`
	extra := `{"schema":1,"updated":"2026-11-29","mods":[],"future":true}`
	if _, err := Parse([]byte(ok), true); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse([]byte(extra), true); err == nil {
		t.Error("strict accepted an unknown field")
	}
	if _, err := Parse([]byte(extra), false); err != nil {
		t.Errorf("lenient: %v", err)
	}
	for _, bad := range []string{``, `{`, `[]`, ok + ` {}`, `{"schema":"1"}`, `null`} {
		if _, err := Parse([]byte(bad), false); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestNewestPicksTheLaterUpdated(t *testing.T) {
	emb := list("2026-11-29", good())
	older := list("2026-11-01")
	newer := list("2026-12-02", good(), Entry{NexusID: 2, Name: "B", Status: Broken, GameVersion: "2.5.0", Tested: "2026-12-01"})
	same := list("2026-11-29")
	if got := Newest(emb, nil); got.Updated != "2026-11-29" || len(got.Mods) != 1 {
		t.Errorf("nil: %+v", got)
	}
	if got := Newest(emb, &older); got.Updated != "2026-11-29" {
		t.Errorf("older cache won: %+v", got)
	}
	if got := Newest(emb, &newer); got.Updated != "2026-12-02" || len(got.Mods) != 2 {
		t.Errorf("newer cache lost: %+v", got)
	}
	if got := Newest(emb, &same); len(got.Mods) != 1 {
		t.Errorf("a tie must keep the built-in list: %+v", got)
	}
}

func TestFindAndBadges(t *testing.T) {
	l := list("2026-11-29", good(),
		Entry{NexusID: 2, Name: "B", Status: Partly, GameVersion: "2.5.0", Tested: "2026-11-29"},
		Entry{NexusID: 3, Name: "C", Status: Broken, GameVersion: "2.5.0", Tested: "2026-11-29"})
	for _, c := range []struct {
		id          int
		label, tone string
	}{
		{12507, "WORKS ON MAC · 2.5.0", ToneOK},
		{2, "PARTLY WORKS", ToneWarn},
		{3, "BROKEN ON MAC", ToneBad},
	} {
		e := l.Find(c.id)
		if e == nil || e.Label() != c.label || e.Tone() != c.tone {
			t.Errorf("%d: %+v", c.id, e)
		}
		if !strings.Contains(e.Hint(), "not a guarantee") {
			t.Errorf("%d hint: %q", c.id, e.Hint())
		}
	}
	for _, id := range []int{0, -1, 4, 125070} {
		if l.Find(id) != nil {
			t.Errorf("found %d", id)
		}
	}
	if (Entry{Status: Works}).Label() != "WORKS ON MAC" {
		t.Error("works without a game version")
	}
}

func queryOf(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func fullReport() Report {
	return Report{Name: "Test of Loyalty Main Menu Music", NexusID: 12507, ModVersion: "1.2", Status: Works, GameVersion: "2.5.0", PatchwireVersion: "1.0.0", Kind: "archive"}
}

func TestReportURLCarriesEveryFieldAndNothingElse(t *testing.T) {
	raw, err := ReportURL(fullReport())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, "https://github.com/espresso20/cyber-patchwire/issues/new?") {
		t.Fatalf("%s", raw)
	}
	q := queryOf(t, raw)
	want := map[string]string{
		"template": "compat-report.yml", "title": "Compat report: Test of Loyalty Main Menu Music (It works)",
		FieldModName: "Test of Loyalty Main Menu Music", FieldNexusID: "12507", FieldModVersion: "1.2",
		FieldStatus: "It works", FieldGameVersion: "2.5.0", FieldPatchwireVersion: "1.0.0", FieldModKind: "archive",
	}
	if len(q) != len(want) {
		t.Errorf("%d parameters, want %d: %v", len(q), len(want), q)
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if home, err := os.UserHomeDir(); err == nil && strings.Contains(raw, home) {
		t.Error("the URL has the home folder")
	}
}

func TestReportURLEncodesAndCleansValues(t *testing.T) {
	r := fullReport()
	r.Name = "Rock & Roll #1 – \"Edge\"\n=100%?"
	r.ModVersion = "1.0\x00\t b"
	raw, err := ReportURL(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(raw, " \n\"") || strings.Count(raw, "#") != 0 {
		t.Errorf("unencoded characters: %s", raw)
	}
	q := queryOf(t, raw)
	if q.Get(FieldModName) != "Rock & Roll #1 – \"Edge\" =100%?" {
		t.Errorf("name %q", q.Get(FieldModName))
	}
	if q.Get(FieldModVersion) != "1.0 b" {
		t.Errorf("version %q", q.Get(FieldModVersion))
	}
	r.Name = strings.Repeat("é", 500)
	raw, _ = ReportURL(r)
	if n := len([]rune(queryOf(t, raw).Get(FieldModName))); n != 120 {
		t.Errorf("name cut to %d", n)
	}
}

func TestReportURLStatusesAndRefusals(t *testing.T) {
	for status, label := range map[string]string{Works: "It works", Partly: "Partly works", Broken: "Doesn't work"} {
		r := fullReport()
		r.Status = status
		raw, err := ReportURL(r)
		if err != nil || queryOf(t, raw).Get(FieldStatus) != label {
			t.Errorf("%s: %v %s", status, err, raw)
		}
	}
	for name, mut := range map[string]func(*Report){
		"status": func(r *Report) { r.Status = "great" },
		"id":     func(r *Report) { r.NexusID = 0 },
		"name":   func(r *Report) { r.Name = " \n" },
	} {
		r := fullReport()
		mut(&r)
		if _, err := ReportURL(r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	r := fullReport()
	r.GameVersion = ""
	raw, _ := ReportURL(r)
	if queryOf(t, raw).Get(FieldGameVersion) != "unknown" {
		t.Error("an empty game version must read unknown")
	}
}

// The form's field ids are the URL's parameter names. If one drifts, GitHub
// opens the form with that field empty.
func TestIssueTemplateFieldIDsMatchTheURL(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "ISSUE_TEMPLATE", IssueTemplate))
	if err != nil {
		t.Fatal(err)
	}
	var tpl struct {
		Title string `yaml:"title"`
		Body  []struct {
			Type       string `yaml:"type"`
			ID         string `yaml:"id"`
			Attributes struct {
				Options []string `yaml:"options"`
			} `yaml:"attributes"`
		} `yaml:"body"`
	}
	if err := yaml.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	var options []string
	for _, f := range tpl.Body {
		if f.ID != "" {
			ids[f.ID] = f.Type
		}
		if f.ID == FieldStatus {
			options = f.Attributes.Options
		}
	}
	raw, _ := ReportURL(fullReport())
	for k := range queryOf(t, raw) {
		if k == "template" || k == "title" {
			continue
		}
		if _, ok := ids[k]; !ok {
			t.Errorf("the URL fills %q and the form has no field with that id", k)
		}
	}
	for _, f := range []string{FieldModName, FieldNexusID, FieldModVersion, FieldStatus, FieldGameVersion, FieldPatchwireVersion, FieldModKind} {
		if _, ok := ids[f]; !ok {
			t.Errorf("the form has no field %q", f)
		}
	}
	if ids[FieldStatus] != "dropdown" {
		t.Errorf("status is a %q", ids[FieldStatus])
	}
	for _, s := range []string{Works, Partly, Broken} {
		found := false
		for _, o := range options {
			found = found || o == StatusLabel(s)
		}
		if !found {
			t.Errorf("the status dropdown has no option %q", StatusLabel(s))
		}
	}
	if !strings.HasPrefix(tpl.Title, "Compat report:") {
		t.Errorf("template title %q", tpl.Title)
	}
}
