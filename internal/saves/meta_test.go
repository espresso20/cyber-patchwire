package saves

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const fullMeta = `{"RootType":"saveMetadataContainer","Data":{"metadata":{
  "name": "AutoSave-0",
  "timestampString": "20:08:16, 27.11.2026",
  "level": 42.0,
  "streetCred": 17.0,
  "lifePath": "Nomad",
  "difficulty": "Very Hard",
  "playTime": 15240.5,
  "buildPatch": "2.5",
  "trackedQuestEntry": "quests/main_quest/prologue/q004_braindance/evelyn/go_to_nightclub",
  "trackedQuest": "LocKey#1234",
  "locationName": "LocKey#5678",
  "platform": "Steam"
}}}`

// makeSave writes a save folder under root with a sav.dat and, when meta is not
// empty, metadata.0.json. It returns the folder path.
func makeSave(t *testing.T, root, name, meta string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sav.dat"), []byte("sav"), 0o644); err != nil {
		t.Fatal(err)
	}
	if meta != "" {
		if err := os.WriteFile(filepath.Join(dir, "metadata.0.json"), []byte(meta), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestReadSaveFullMetadata(t *testing.T) {
	dir := makeSave(t, t.TempDir(), "AutoSave-0", fullMeta)
	info, err := ReadSave(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Partial {
		t.Fatal("Partial is set for a save with full metadata")
	}
	checks := []struct {
		name      string
		got, want any
	}{
		{"Name", info.Name, "AutoSave-0"},
		{"Kind", info.Kind, "Auto"},
		{"Timestamp", info.Timestamp, time.Date(2026, 11, 27, 20, 8, 16, 0, time.Local)},
		{"Level", info.Level, 42.0},
		{"StreetCred", info.StreetCred, 17.0},
		{"LifePath", info.LifePath, "Nomad"},
		{"Difficulty", info.Difficulty, "Very Hard"},
		{"PlayTime", info.PlayTime, time.Duration(15240.5 * float64(time.Second))},
		{"BuildPatch", info.BuildPatch, "2.5"},
		{"QuestLabel", info.QuestLabel, "Braindance"},
		{"Platform", info.Platform, "Steam"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if info.Modified.IsZero() {
		t.Error("Modified is zero, want the folder mtime")
	}
}

func TestReadSaveMissingMetadata(t *testing.T) {
	dir := makeSave(t, t.TempDir(), "QuickSave-3", "")
	when := time.Date(2026, 10, 2, 9, 30, 0, 0, time.Local)
	if err := os.Chtimes(dir, when, when); err != nil {
		t.Fatal(err)
	}
	info, err := ReadSave(dir)
	if err != nil {
		t.Fatalf("ReadSave returned error %v, want nil", err)
	}
	if !info.Partial {
		t.Error("Partial is not set when metadata is missing")
	}
	if info.Name != "QuickSave-3" {
		t.Errorf("Name = %q, want QuickSave-3", info.Name)
	}
	if info.Kind != "Quick" {
		t.Errorf("Kind = %q, want Quick", info.Kind)
	}
	if !info.Modified.Equal(when) {
		t.Errorf("Modified = %v, want %v", info.Modified, when)
	}
}

func TestReadSaveBadJSON(t *testing.T) {
	dir := makeSave(t, t.TempDir(), "ManualSave-12", `{"Data": {"metadata": `)
	info, err := ReadSave(dir)
	if err != nil {
		t.Fatalf("ReadSave returned error %v, want nil", err)
	}
	if !info.Partial {
		t.Error("Partial is not set for bad JSON")
	}
	if info.Name != "ManualSave-12" || info.Kind != "Manual" {
		t.Errorf("Name, Kind = %q, %q; want ManualSave-12, Manual", info.Name, info.Kind)
	}
}

func TestReadSaveMissingFolderIsError(t *testing.T) {
	if _, err := ReadSave(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("ReadSave on a missing folder returned no error")
	}
}

func TestReadSaveHighestMetadataWins(t *testing.T) {
	dir := makeSave(t, t.TempDir(), "AutoSave-0", "")
	low := `{"Data":{"metadata":{"lifePath":"Corpo","level":5}}}`
	high := `{"Data":{"metadata":{"lifePath":"Streetkid","level":30}}}`
	if err := os.WriteFile(filepath.Join(dir, "metadata.2.json"), []byte(low), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metadata.10.json"), []byte(high), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := ReadSave(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.LifePath != "Streetkid" || info.Level != 30 {
		t.Errorf("read LifePath %q, Level %v; want the metadata.10.json values", info.LifePath, info.Level)
	}
}

func TestQuestLabel(t *testing.T) {
	cases := map[string]string{
		"quests/main_quest/prologue/q004_braindance/evelyn/go_to_nightclub": "Braindance",
		"quests/main_quest/prologue":                                        "",
		"misc/x/y/some_thing":                                               "Some thing",
		"":                                                                  "",
	}
	for in, want := range cases {
		if got := questLabel(in); got != want {
			t.Errorf("questLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatPlayTime(t *testing.T) {
	cases := map[time.Duration]string{
		15240 * time.Second: "4 h 14 min",
		59 * time.Second:    "0 min",
		3600 * time.Second:  "1 h 0 min",
		0:                   "0 min",
		-5 * time.Second:    "0 min",
	}
	for in, want := range cases {
		if got := FormatPlayTime(in); got != want {
			t.Errorf("FormatPlayTime(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestSaveKind(t *testing.T) {
	cases := map[string]string{
		"AutoSave-0":            "Auto",
		"QuickSave-3":           "Quick",
		"ManualSave-12":         "Manual",
		"PointOfNoReturnSave-0": "Point of no return",
		"EndGameSave-0":         "End game",
		"Mystery-1":             "Other",
		"AutoSaveX-0":           "Other",
	}
	for in, want := range cases {
		if got := saveKind(in); got != want {
			t.Errorf("saveKind(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseTimestamp(t *testing.T) {
	good := buildSave("AutoSave-0", time.Time{}, []byte(`{"Data":{"metadata":{"timestampString":"20:08:16, 27.11.2026"}}}`), true)
	want := time.Date(2026, 11, 27, 20, 8, 16, 0, time.Local)
	if !good.Timestamp.Equal(want) {
		t.Errorf("Timestamp = %v, want %v", good.Timestamp, want)
	}
	bad := buildSave("AutoSave-0", time.Time{}, []byte(`{"Data":{"metadata":{"timestampString":"yesterday"}}}`), true)
	if !bad.Timestamp.IsZero() {
		t.Errorf("Timestamp = %v for a bad string, want zero", bad.Timestamp)
	}
	if bad.Partial {
		t.Error("a bad timestamp made the save Partial, want only a zero Timestamp")
	}
}

func TestListSavesSortsNewestFirst(t *testing.T) {
	root := t.TempDir()
	makeSave(t, root, "AutoSave-0", `{"Data":{"metadata":{"timestampString":"10:00:00, 01.11.2026"}}}`)
	makeSave(t, root, "QuickSave-1", `{"Data":{"metadata":{"timestampString":"12:00:00, 03.11.2026"}}}`)
	makeSave(t, root, "ManualSave-2", `{"Data":{"metadata":{"timestampString":"09:00:00, 02.11.2026"}}}`)
	list, err := ListSaves(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"QuickSave-1", "ManualSave-2", "AutoSave-0"}
	if len(list) != len(want) {
		t.Fatalf("got %d saves, want %d", len(list), len(want))
	}
	for i, w := range want {
		if list[i].Name != w {
			t.Errorf("position %d = %s, want %s", i, list[i].Name, w)
		}
	}
}

func TestListSavesFallsBackToModified(t *testing.T) {
	root := t.TempDir()
	// Timestamp is set for one save and zero for the other, so the sort must use
	// Modified for the partial one.
	makeSave(t, root, "AutoSave-0", `{"Data":{"metadata":{"timestampString":"10:00:00, 01.11.2026"}}}`)
	old := makeSave(t, root, "QuickSave-1", "")
	newer := makeSave(t, root, "EndGameSave-0", "")
	if err := os.Chtimes(old, time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer, time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local), time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	list, err := ListSaves(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"EndGameSave-0", "AutoSave-0", "QuickSave-1"}
	for i, w := range want {
		if list[i].Name != w {
			t.Errorf("position %d = %s, want %s", i, list[i].Name, w)
		}
	}
}

func TestListSavesSkipsFolderWithoutSavDat(t *testing.T) {
	root := t.TempDir()
	makeSave(t, root, "AutoSave-0", fullMeta)
	if err := os.MkdirAll(filepath.Join(root, "NotASave"), 0o755); err != nil {
		t.Fatal(err)
	}
	list, err := ListSaves(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "AutoSave-0" {
		t.Errorf("ListSaves = %+v, want only AutoSave-0", list)
	}
}

func TestListSavesMissingFolderIsEmpty(t *testing.T) {
	list, err := ListSaves(filepath.Join(t.TempDir(), "absent"))
	if err != nil {
		t.Fatalf("ListSaves returned error %v, want nil", err)
	}
	if list == nil || len(list) != 0 {
		t.Errorf("ListSaves = %#v, want an empty non-nil slice", list)
	}
}
