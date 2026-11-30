package app

import (
	"reflect"
	"strings"
	"testing"
)

func TestModNoteAndTagsShowOnTheList(t *testing.T) {
	a, _, _ := newApp(t)
	if _, err := a.SetModNote("plain", "  my quiet one  "); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddModTag("plain", "Quiet"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddModTag("plain", "night time"); err != nil {
		t.Fatal(err)
	}
	list, err := a.ListMods()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.ID != "plain" {
			if m.Note != "" || len(m.Tags) != 0 {
				t.Fatalf("%s got notes it was never given: %+v", m.ID, m)
			}
			continue
		}
		if m.Note != "my quiet one" || !reflect.DeepEqual(m.Tags, []string{"quiet", "night time"}) {
			t.Fatalf("plain: note %q tags %v", m.Note, m.Tags)
		}
	}
	if _, err := a.RemoveModTag("plain", "quiet"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetModNote("plain", ""); err != nil {
		t.Fatal(err)
	}
	list, _ = a.ListMods()
	for _, m := range list {
		if m.ID == "plain" && (m.Note != "" || !reflect.DeepEqual(m.Tags, []string{"night time"})) {
			t.Fatalf("after remove and clear: note %q tags %v", m.Note, m.Tags)
		}
	}
}

func TestModNotesRefuseBadInput(t *testing.T) {
	a, _, _ := newApp(t)
	if _, err := a.SetModNote("nobody", "hi"); err == nil || !strings.Contains(err.Error(), "There is no mod called nobody") {
		t.Fatalf("unknown mod: %v", err)
	}
	if _, err := a.SetModNote("plain", strings.Repeat("x", 501)); err == nil {
		t.Fatal("a 501 character note was saved")
	}
	if _, err := a.AddModTag("plain", "no_underscores"); err == nil {
		t.Fatal("a tag with an underscore was saved")
	}
}
