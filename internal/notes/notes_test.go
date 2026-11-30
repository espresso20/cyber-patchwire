package notes

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCleanTag(t *testing.T) {
	good := map[string]string{
		"  Cars  ":                  "cars",
		"Hard-core 2":               "hard-core 2",
		"ÜBER":                      "über",
		strings.Repeat("a", MaxTag): strings.Repeat("a", MaxTag),
	}
	for in, want := range good {
		got, err := CleanTag(in)
		if err != nil || got != want {
			t.Fatalf("CleanTag(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "   ", "a_b", "a.b", "a/b", "x!", strings.Repeat("a", MaxTag+1)} {
		if _, err := CleanTag(in); err == nil {
			t.Fatalf("CleanTag(%q) accepted", in)
		}
	}
}

func TestCleanNote(t *testing.T) {
	if got, err := CleanNote("  one\ntwo  "); err != nil || got != "one\ntwo" {
		t.Fatalf("multi-line note: %q, %v", got, err)
	}
	if _, err := CleanNote(strings.Repeat("n", MaxNote+1)); err == nil {
		t.Fatal("a 501 character note was accepted")
	}
	if _, err := CleanNote(strings.Repeat("n", MaxNote)); err != nil {
		t.Fatalf("a 500 character note: %v", err)
	}
	if _, err := CleanNote("bell\a"); err == nil {
		t.Fatal("a control character was accepted")
	}
}

func TestTagsAddRemoveAndLimit(t *testing.T) {
	s := Store{}
	for i := 0; i < MaxTags; i++ {
		if _, err := s.AddTag("m", string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AddTag("m", "a"); err != nil {
		t.Fatalf("adding a tag the mod has: %v", err)
	}
	if _, err := s.AddTag("m", "one more"); err == nil {
		t.Fatal("a ninth tag was accepted")
	}
	tags, err := s.RemoveTag("m", "C")
	if err != nil || len(tags) != MaxTags-1 || contains(tags, "c") {
		t.Fatalf("remove: %v, %v", tags, err)
	}
	if _, err := s.RemoveTag("m", "never added"); err != nil {
		t.Fatalf("removing a tag the mod lacks: %v", err)
	}
}

func TestEmptyEntryIsDropped(t *testing.T) {
	s := Store{}
	if _, err := s.SetNote("m", "hello"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTag("m", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetNote("m", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveTag("m", "x"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s["m"]; ok {
		t.Fatalf("an entry with nothing in it is kept: %+v", s)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "mod-notes.json")
	got, err := Load(path)
	if err != nil || len(got) != 0 {
		t.Fatalf("missing file: %v, %v", got, err)
	}
	s := Store{}
	if _, err := s.SetNote("gig", "keep this one"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTag("gig", "money"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Entry{Note: "keep this one", Tags: []string{"money"}}
	if !reflect.DeepEqual(back.Get("gig"), want) {
		t.Fatalf("round trip: %+v", back)
	}
}
