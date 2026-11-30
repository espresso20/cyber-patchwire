package state

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const fixture = "testdata/python_state.json"

func TestMissingFileGivesEmptyState(t *testing.T) {
	st, err := Load(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if st.StockSHA256() != "" || st.StockGameVersion() != "" {
		t.Fatalf("expected no stock record, got %q %q", st.StockSHA256(), st.StockGameVersion())
	}
	lb, err := st.LastBuild()
	if err != nil || lb != nil {
		t.Fatalf("expected no last_build, got %+v, %v", lb, err)
	}
}

func TestPythonFixtureLoadsFields(t *testing.T) {
	st, err := Load(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.StockGameVersion(); got != "2.5.0" {
		t.Errorf("stock version = %q", got)
	}
	if got := st.StockSHA256(); got != "7a5a798fe88c5e4afd64b91e265deccd091c2c5c94241003a11abbd70fb6785c" {
		t.Errorf("stock sha = %q", got)
	}
	lb, err := st.LastBuild()
	if err != nil {
		t.Fatal(err)
	}
	if lb == nil || lb.Result != "ok" || len(lb.Mods) != 6 || lb.Mods["gig_xp"] == "" {
		t.Fatalf("unexpected last_build: %+v", lb)
	}
	if lb.SCCExitCode == nil || *lb.SCCExitCode != 0 || lb.Errors == nil || *lb.Errors != 0 {
		t.Errorf("exit code or errors not decoded: %+v", lb)
	}
	if lb.LogPath != nil {
		t.Errorf("log_path should be null in the fixture")
	}
	ll, err := st.LastLaunch()
	if err != nil || ll == nil || ll.Time != "2026-11-27T11:29:36-06:00" {
		t.Errorf("last_launch: %+v, %v", ll, err)
	}
}

func TestRoundTripMatchesPythonBytes(t *testing.T) {
	want, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	st, err := Load(fixture)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "state.json")
	if err := st.Save(out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Go output differs from Python output:\n--- got\n%s\n--- want\n%s", got, want)
	}
}

func TestUnknownKeysSurviveSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte(`{"future_key": {"a": 1}, "stock_sha256": null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Save(path); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := again.Data["future_key"]; !ok {
		t.Fatal("unknown key was dropped")
	}
}

func TestSaveLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	st := Empty()
	st.SetStock("abc", "2.5.0")
	if err := st.Save(path); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("unexpected files in state dir: %v", entries)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("state file mode = %v, want 0600 like the Python tool", info.Mode().Perm())
	}
}

func TestEmptyBuildContainersWriteAsEmptyJSON(t *testing.T) {
	st := Empty()
	st.SetLastBuild(&Build{Time: "t", Result: "ok"})
	path := filepath.Join(t.TempDir(), "state.json")
	if err := st.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"mods": {}`, `"notes": []`} {
		if !bytes.Contains(data, []byte(want)) {
			t.Errorf("missing %s in:\n%s", want, data)
		}
	}
}

func TestPlayerHashesRoundTrip(t *testing.T) {
	s := Empty()
	if got := s.PlayerHashes(); got != nil {
		t.Fatalf("empty state has hashes: %v", got)
	}
	s.SetPlayerHashes(map[string]string{"my_mod": "abc"})
	path := filepath.Join(t.TempDir(), "state.json")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := back.PlayerHashes(); got["my_mod"] != "abc" || len(got) != 1 {
		t.Fatalf("after a round trip: %v", got)
	}
	s.SetPlayerHashes(nil)
	if _, ok := s.Data["player_mod_hashes"]; ok {
		t.Fatal("nil did not remove the key")
	}
}
