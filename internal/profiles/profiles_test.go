package profiles

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/notes"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

func TestNameRules(t *testing.T) {
	for _, bad := range []string{"", "   ", strings.Repeat("a", 41), "two\nlines"} {
		if _, err := CleanName(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	if n, err := CleanName("  Vanilla+  "); err != nil || n != "Vanilla+" {
		t.Errorf("trim: %q %v", n, err)
	}
	if _, err := CleanName(strings.Repeat("é", 40)); err != nil {
		t.Errorf("40 characters is allowed: %v", err)
	}
	if _, err := CleanNote(strings.Repeat("n", 201)); err == nil {
		t.Error("a 201-character note should be refused")
	}
	f := newFixture(t)
	m := f.mgr()
	if _, err := m.SaveAs("Chaos run", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SaveAs("CHAOS RUN", ""); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("names are unique without regard to case: %v", err)
	}
	// Two names with the same file stem still get two files.
	if _, err := m.SaveAs("chaos-run", ""); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(f.p.ProfilesDir)
	if len(entries) != 2 {
		t.Errorf("want 2 files, got %d", len(entries))
	}
	if _, err := m.SaveAs("★★", ""); err != nil {
		t.Errorf("a name with no letters still saves: %v", err)
	}
}

func TestRoundTripAndEdited(t *testing.T) {
	f := newFixture(t)
	m := f.mgr()
	if err := mods.SetValue(f.p.SettingsFile, "payouts", "multiplier", 4.5); err != nil {
		t.Fatal(err)
	}
	p, err := m.SaveAs("Vanilla+", "my note")
	if err != nil {
		t.Fatal(err)
	}
	if p.Schema != 1 || p.Note != "my note" || p.Created == "" || p.Updated == "" {
		t.Fatalf("profile: %+v", p)
	}
	got, err := ForPaths(f.p).Get("vanilla+")
	if err != nil {
		t.Fatal(err)
	}
	pay := got.Mods["payouts"]
	if !pay.Enabled || pay.Settings["multiplier"] != 4.5 || pay.Settings["tier"] != float64(3) || pay.Settings["loud"] != false {
		t.Fatalf("settings were not all captured: %+v", pay)
	}
	if _, ok := got.Mods["plain"]; !ok {
		t.Fatal("every mod is in the profile")
	}
	st, err := m.Status()
	if err != nil || st.Active != "Vanilla+" || st.Edited || st.CanUndo {
		t.Fatalf("status after save: %+v %v", st, err)
	}

	// Editing marks it edited and does not save.
	if err := f.SetEnabled("plain", false); err != nil {
		t.Fatal(err)
	}
	st, _ = m.Status()
	if !st.Edited {
		t.Fatal("a mod switched off after saving should show as edited")
	}
	again, _ := ForPaths(f.p).Get("Vanilla+")
	if !again.Mods["plain"].Enabled {
		t.Fatal("editing must not write the profile")
	}
	if err := f.SetSetting("payouts", "tier", int64(5)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SaveActive(); err != nil {
		t.Fatal(err)
	}
	st, _ = m.Status()
	if st.Edited {
		t.Fatal("Save clears the edited flag")
	}
	saved, _ := ForPaths(f.p).Get("Vanilla+")
	if saved.Mods["plain"].Enabled || saved.Mods["payouts"].Settings["tier"] != float64(5) || saved.Created != p.Created {
		t.Fatalf("save should update the mods and keep the creation time: %+v", saved)
	}
	if saved.Note != "my note" {
		t.Fatal("save keeps the note")
	}
}

func TestSaveWithoutActive(t *testing.T) {
	f := newFixture(t)
	if _, err := f.mgr().SaveActive(); err == nil {
		t.Fatal("Save with no active profile should say so")
	}
}

func TestApplyThroughRealSettingsCode(t *testing.T) {
	f := newFixture(t)
	m := f.mgr()
	if _, err := m.SaveAs("Base", ""); err != nil {
		t.Fatal(err)
	}
	// Hand-edit the stored profile with values the settings code must fix or refuse.
	path := filepath.Join(f.p.ProfilesDir, "base.json")
	data, _ := os.ReadFile(path)
	var raw map[string]any
	_ = json.Unmarshal(data, &raw)
	mm := raw["mods"].(map[string]any)
	mm["payouts"] = map[string]any{
		"enabled": true,
		"settings": map[string]any{
			"multiplier": 99.0,  // above max 10: clamped
			"tier":       2.6,   // int: rounded to 3
			"loud":       "yes", // wrong type: ignored
			"bogus":      1.0,   // unknown key: ignored
		},
	}
	mm["ghost"] = map[string]any{"enabled": true}
	out, _ := json.Marshal(raw)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := m.Apply("base")
	if err != nil {
		t.Fatal(err)
	}
	pay := f.mod("payouts")
	if pay.Values["multiplier"] != 10.0 {
		t.Errorf("multiplier should clamp to 10, got %v", pay.Values["multiplier"])
	}
	if pay.Values["tier"] != int64(3) || pay.Values["loud"] != false {
		t.Errorf("values: %+v", pay.Values)
	}
	if !contains(plan.Adjusted, "Money multiplier") || !contains(plan.Ignored, "bogus") || !contains(plan.Ignored, "Loud") || !contains(plan.Ignored, "ghost") {
		t.Errorf("the plan should say what was fixed and what was skipped: %+v", plan)
	}
	// A value equal to the default is not stored as an override.
	vals, _ := mods.LoadValues(f.p.SettingsFile)
	if _, has := vals["payouts"]["tier"]; has {
		t.Errorf("a default value should reset, not store: %v", vals)
	}
}

func TestApplySwitchesOffMissingEntries(t *testing.T) {
	f := newFixture(t)
	m := f.mgr()
	if _, err := m.SaveAs("Both", ""); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.p.ProfilesDir, "both.json")
	data, _ := os.ReadFile(path)
	var raw map[string]any
	_ = json.Unmarshal(data, &raw)
	delete(raw["mods"].(map[string]any), "plain")
	out, _ := json.Marshal(raw)
	_ = os.WriteFile(path, out, 0o644)

	plan, err := m.Apply("Both")
	if err != nil {
		t.Fatal(err)
	}
	if f.mod("plain").Enabled {
		t.Fatal("a mod the profile does not list is switched off")
	}
	if len(plan.Changes) != 1 || plan.Changes[0].Kind != "off" || plan.Changes[0].Mod != "plain" {
		t.Fatalf("changes: %+v", plan.Changes)
	}
	if !f.mod("payouts").Enabled {
		t.Fatal("listed mods keep their state")
	}
}

func TestApplyMissingDownloadedMod(t *testing.T) {
	f := newFixture(t)
	f.download()
	m := f.mgr()
	if _, err := m.SaveAs("With pretty", ""); err != nil {
		t.Fatal(err)
	}
	p, _ := ForPaths(f.p).Get("With pretty")
	e := p.Mods["pretty-mod"]
	if !e.Downloaded || e.NexusID != 31 || e.Version != "1.0" || e.Name != "Pretty Mod" || e.SHA256 == "" ||
		e.NexusURL != "https://www.nexusmods.com/cyberpunk2077/mods/31" || len(e.Settings) != 0 {
		t.Fatalf("downloaded entry: %+v", e)
	}
	// Remove it, then apply: listed as missing, nothing breaks, the rest applies.
	if err := f.removeDownload("pretty-mod"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetEnabled("plain", false); err != nil {
		t.Fatal(err)
	}
	plan, err := m.Apply("With pretty")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Missing) != 1 || plan.Missing[0].ID != "pretty-mod" || plan.Missing[0].NexusID != 31 ||
		plan.Missing[0].URL != "https://www.nexusmods.com/cyberpunk2077/mods/31" || plan.Missing[0].Name != "Pretty Mod" {
		t.Fatalf("missing: %+v", plan.Missing)
	}
	if !f.mod("plain").Enabled {
		t.Fatal("the other mods still apply")
	}
	st, _ := m.Status()
	if st.Edited {
		t.Fatalf("a missing mod is not an edit: %+v", st)
	}
}

func TestExportHoldsNoFiles(t *testing.T) {
	f := newFixture(t)
	f.download()
	m := f.mgr()
	if _, err := m.SaveAs("Share me", "for a friend"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "share"+Extension)
	if err := m.Export("share me", file); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	text := string(data)
	if !strings.Contains(text, `"exported_by": "PatchWire `) || !strings.Contains(text, `"nexus_id": 31`) || !strings.Contains(text, "nexusmods.com/cyberpunk2077/mods/31") {
		t.Errorf("export is missing fields:\n%s", text)
	}
	for _, banned := range []string{"public class", "p.reds", "r6/scripts", f.p.Repo, "files"} {
		if strings.Contains(text, banned) {
			t.Errorf("export must hold no file contents or paths, found %q:\n%s", banned, text)
		}
	}
	var back Profile
	if err := json.Unmarshal(data, &back); err != nil || back.ExportedBy == "" {
		t.Fatalf("export is not a profile: %v", err)
	}
}

func TestImportPreviewAndSave(t *testing.T) {
	f := newFixture(t)
	m := f.mgr()
	file := filepath.Join(t.TempDir(), "in"+Extension)
	body := `{
  "schema": 1, "name": "From a friend", "note": "hi", "created": "x", "updated": "y",
  "exported_by": "PatchWire 0.1.0",
  "mods": {
    "payouts": {"enabled": true, "settings": {"multiplier": 50, "tier": 5, "loud": true, "nope": 1}},
    "plain": {"enabled": false},
    "stranger": {"enabled": true},
    "../evil": {"enabled": true},
    "pretty-mod": {"enabled": true, "downloaded": true, "name": "Pretty Mod", "nexus_id": 31, "nexus_url": "https://evil.example/x", "version": "1.0", "sha256": "ab12"},
    "other-dl": {"enabled": true, "downloaded": true, "name": "Other", "sha256": "not hex!"}
  }
}`
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pv, err := m.PreviewImport(file)
	if err != nil {
		t.Fatal(err)
	}
	if pv.Name != "From a friend" || pv.Renamed || pv.Note != "hi" {
		t.Fatalf("preview header: %+v", pv)
	}
	kinds := map[string]string{}
	for _, c := range pv.Plan.Changes {
		kinds[c.Mod+"/"+c.Key] = c.Kind + ":" + c.To
	}
	if kinds["plain/"] != "off:" || kinds["payouts/multiplier"] != "setting:10.0" || kinds["payouts/tier"] != "setting:5" || kinds["payouts/loud"] != "setting:on" {
		t.Errorf("changes: %v", kinds)
	}
	if len(pv.Plan.Missing) != 2 || pv.Plan.Missing[0].ID != "other-dl" || pv.Plan.Missing[1].URL != "https://www.nexusmods.com/cyberpunk2077/mods/31" {
		t.Errorf("missing: %+v", pv.Plan.Missing)
	}
	if !contains(pv.Plan.Ignored, "stranger") || !contains(pv.Plan.Ignored, "nope") || !contains(pv.Plan.Ignored, "not a mod name") {
		t.Errorf("ignored: %v", pv.Plan.Ignored)
	}
	if !contains(pv.Plan.Adjusted, "Money multiplier") {
		t.Errorf("adjusted: %v", pv.Plan.Adjusted)
	}
	// The preview writes nothing, not even to settings.
	if _, err := os.Stat(f.p.ProfilesDir); err == nil {
		t.Fatal("a preview must not create the profiles folder")
	}
	if !f.mod("plain").Enabled {
		t.Fatal("a preview must not change mods")
	}

	saved, err := m.Import(file)
	if err != nil || saved.Name != "From a friend" {
		t.Fatalf("import: %+v %v", saved, err)
	}
	if !f.mod("plain").Enabled || f.mod("payouts").Values["multiplier"] != 2.0 {
		t.Fatal("import must not apply the profile")
	}
	got, _ := ForPaths(f.p).Get("From a friend")
	if got.Mods["payouts"].Settings["multiplier"] != 10.0 || got.Mods["payouts"].Settings["nope"] != nil {
		t.Errorf("stored values should be clamped and cleaned: %+v", got.Mods["payouts"])
	}
	if _, ok := got.Mods["stranger"]; ok {
		t.Error("unknown mods are not stored")
	}
	if got.Mods["pretty-mod"].NexusURL != "https://www.nexusmods.com/cyberpunk2077/mods/31" {
		t.Errorf("the link is rebuilt from the id: %+v", got.Mods["pretty-mod"])
	}
	if got.Mods["other-dl"].SHA256 != "" || got.ExportedBy != "" {
		t.Errorf("bad hash and exported_by are dropped: %+v", got)
	}
	// Importing the same file again takes a free name.
	second, err := m.Import(file)
	if err != nil || second.Name != "From a friend (2)" {
		t.Fatalf("second import: %+v %v", second, err)
	}
	pv2, _ := m.PreviewImport(file)
	if pv2.Name != "From a friend (3)" || !pv2.Renamed {
		t.Fatalf("preview should show the name it will take: %+v", pv2)
	}
	// Applying the import is a separate step.
	plan, err := m.Apply("From a friend")
	if err != nil || len(plan.Changes) == 0 {
		t.Fatalf("apply: %+v %v", plan, err)
	}
	if f.mod("payouts").Values["multiplier"] != 10.0 || f.mod("plain").Enabled {
		t.Fatal("apply did not take effect")
	}
}

func TestImportRefusals(t *testing.T) {
	f := newFixture(t)
	m := f.mgr()
	dir := t.TempDir()
	cases := map[string]string{
		"not json":      "{{{",
		"no schema":     `{"name":"x","mods":{}}`,
		"future schema": `{"schema":2,"name":"x","mods":{}}`,
		"array":         `[1,2]`,
	}
	for label, body := range cases {
		file := filepath.Join(dir, label+Extension)
		_ = os.WriteFile(file, []byte(body), 0o644)
		if _, err := m.PreviewImport(file); err == nil {
			t.Errorf("%s should be refused", label)
		}
		if _, err := m.Import(file); err == nil {
			t.Errorf("%s should not import", label)
		}
	}
	if _, err := m.PreviewImport(filepath.Join(dir, "missing"+Extension)); err == nil {
		t.Error("a missing file is an error")
	}
	big := filepath.Join(dir, "big"+Extension)
	_ = os.WriteFile(big, []byte(`{"schema":1,"name":"`+strings.Repeat("a", 2<<20)+`"}`), 0o644)
	if _, err := m.PreviewImport(big); err == nil {
		t.Error("an oversized file is refused")
	}
	// A bad name in a valid file is repaired, not refused.
	odd := filepath.Join(dir, "odd"+Extension)
	_ = os.WriteFile(odd, []byte(`{"schema":1,"name":"`+strings.Repeat("a", 60)+`","mods":{}}`), 0o644)
	pv, err := m.PreviewImport(odd)
	if err != nil || len([]rune(pv.Name)) != 40 || !pv.Renamed {
		t.Fatalf("long name: %+v %v", pv, err)
	}
}

func TestRenameDuplicateDelete(t *testing.T) {
	f := newFixture(t)
	m := f.mgr()
	if _, err := m.SaveAs("One", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Duplicate("one", "Two"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Duplicate("one", "ONE"); err == nil {
		t.Fatal("a duplicate cannot reuse a name")
	}
	if _, err := m.Rename("Two", "one"); err == nil {
		t.Fatal("rename cannot take another profile's name")
	}
	if _, err := m.Rename("One", "ONE!"); err != nil {
		t.Fatal(err)
	}
	st, _ := m.Status()
	if st.Active != "ONE!" || len(st.Profiles) != 2 {
		t.Fatalf("the active name follows a rename: %+v", st)
	}
	if _, err := m.Rename("ONE!", "One!"); err != nil {
		t.Fatalf("a case-only rename is allowed: %v", err)
	}
	if err := m.Delete("one!"); err != nil {
		t.Fatal(err)
	}
	st, _ = m.Status()
	if st.Active != "" || len(st.Profiles) != 1 {
		t.Fatalf("deleting the active profile clears it: %+v", st)
	}
	s, _ := state.Load(f.p.StateFile)
	if s.ActiveProfile() != "" {
		t.Fatal("state still names the deleted profile")
	}
	if err := m.Delete("nope"); err == nil {
		t.Fatal("deleting a missing profile is an error")
	}
}

func TestLastWorkingRotation(t *testing.T) {
	f := newFixture(t)
	if last, _ := LastWorking(f.p); last != nil {
		t.Fatal("none before the first build")
	}
	if err := WriteLastWorking(f.p); err != nil {
		t.Fatal(err)
	}
	first, _ := LastWorking(f.p)
	if first == nil || !first.Mods["plain"].Enabled {
		t.Fatalf("first: %+v", first)
	}
	if prev, _ := PreviousWorking(f.p); prev != nil {
		t.Fatal("no previous after one build")
	}
	// Same setup again: nothing rotates.
	if err := WriteLastWorking(f.p); err != nil {
		t.Fatal(err)
	}
	if prev, _ := PreviousWorking(f.p); prev != nil {
		t.Fatal("an identical setup must not push the last one into previous")
	}
	// A different setup rotates.
	_ = f.SetEnabled("plain", false)
	if err := WriteLastWorking(f.p); err != nil {
		t.Fatal(err)
	}
	last, _ := LastWorking(f.p)
	prev, _ := PreviousWorking(f.p)
	if last.Mods["plain"].Enabled || prev == nil || !prev.Mods["plain"].Enabled {
		t.Fatalf("rotation: last=%+v prev=%+v", last, prev)
	}
	// Reserved files are not in the list.
	list, _ := ForPaths(f.p).List()
	if len(list) != 0 {
		t.Fatalf("reserved files must not be listed: %+v", list)
	}
	if ForPaths(f.p).Has("Last working build") {
		t.Fatal("the reserved profile is not findable by name")
	}
}

func TestUndo(t *testing.T) {
	f := newFixture(t)
	m := f.mgr()
	if _, err := m.Undo(); err == nil {
		t.Fatal("undo with no last working build should say so")
	}
	if st, _ := m.Status(); st.CanUndo {
		t.Fatal("CanUndo is false with none")
	}
	_ = mods.SetValue(f.p.SettingsFile, "payouts", "multiplier", 3.0)
	if err := WriteLastWorking(f.p); err != nil {
		t.Fatal(err)
	}
	if st, _ := m.Status(); !st.CanUndo {
		t.Fatal("CanUndo after a good build")
	}
	// A bad change after the good build.
	_ = f.SetEnabled("plain", false)
	_ = f.SetSetting("payouts", "multiplier", 9.0)
	plan, err := m.Undo()
	if err != nil || len(plan.Changes) != 2 {
		t.Fatalf("undo: %+v %v", plan, err)
	}
	if !f.mod("plain").Enabled || f.mod("payouts").Values["multiplier"] != 3.0 {
		t.Fatal("undo did not restore the last working setup")
	}
	plan, _ = m.Undo()
	if len(plan.Changes) != 0 {
		t.Fatal("a second undo has nothing to change")
	}
}

func TestExportCarriesNotesAndTagsButSavedProfilesDoNot(t *testing.T) {
	f := newFixture(t)
	if err := notesFor(t, f.p.ModNotesFile, "plain", "keep the quiet one"); err != nil {
		t.Fatal(err)
	}
	m := f.mgr()
	if _, err := m.SaveAs("Quiet", ""); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "quiet"+Extension)
	if err := m.Export("quiet", file); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	var back Profile
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Mods["plain"].Note != "keep the quiet one" || !reflect.DeepEqual(back.Mods["plain"].Tags, []string{"quiet"}) {
		t.Fatalf("export lost the note or tags: %+v", back.Mods["plain"])
	}
	saved, err := m.store().Get("Quiet")
	if err != nil {
		t.Fatal(err)
	}
	if saved.Mods["plain"].Note != "" || saved.Mods["plain"].Tags != nil {
		t.Fatalf("a saved profile holds notes: %+v", saved.Mods["plain"])
	}
}

// notesFor writes a note and one tag for mod into the notes file at path.
func notesFor(t *testing.T, path, mod, note string) error {
	t.Helper()
	s := notes.Store{}
	if _, err := s.SetNote(mod, note); err != nil {
		return err
	}
	if _, err := s.AddTag(mod, "quiet"); err != nil {
		return err
	}
	return s.Save(path)
}

func TestImportMergesNotesAndTags(t *testing.T) {
	f := newFixture(t)
	if err := notesFor(t, f.p.ModNotesFile, "plain", "keep the quiet one"); err != nil {
		t.Fatal(err)
	}
	m := f.mgr()
	file := filepath.Join(t.TempDir(), "notes"+Extension)
	body := `{
  "schema": 1, "name": "With notes", "created": "x", "updated": "y",
  "mods": {
    "plain": {"enabled": true, "note": "from the file", "tags": ["quiet", "night", "bad!"]},
    "payouts": {"enabled": true, "note": "pays well", "tags": ["one", "two", "three", "four", "five", "six", "seven", "eight", "nine"]},
    "stranger": {"enabled": true, "note": "not installed", "tags": ["ignored"]}
  }
}`
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pv, err := m.PreviewImport(file)
	if err != nil {
		t.Fatal(err)
	}
	// payouts: one note, eight tags (the ninth does not fit). plain: one new
	// tag, and its note stays. The stranger and the invalid tag add nothing.
	if pv.NotesAdded != 1 || pv.TagsAdded != 9 {
		t.Fatalf("preview counts: notes %d, tags %d; want 1 and 9", pv.NotesAdded, pv.TagsAdded)
	}
	if s, _ := notes.Load(f.p.ModNotesFile); s.Get("payouts").Note != "" {
		t.Fatal("preview wrote to the notes file")
	}
	saved, err := m.Import(file)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Mods["plain"].Note != "" || saved.Mods["plain"].Tags != nil || saved.Mods["payouts"].Note != "" {
		t.Fatalf("a saved profile holds notes: %+v", saved.Mods)
	}
	s, err := notes.Load(f.p.ModNotesFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Get("plain"); got.Note != "keep the quiet one" || !reflect.DeepEqual(got.Tags, []string{"quiet", "night"}) {
		t.Fatalf("plain after import: %+v", got)
	}
	if got := s.Get("payouts"); got.Note != "pays well" || len(got.Tags) != notes.MaxTags || got.Tags[7] != "eight" {
		t.Fatalf("payouts after import: %+v", got)
	}
	if _, ok := s["stranger"]; ok {
		t.Fatal("a mod the profile does not name gained a note")
	}
}
