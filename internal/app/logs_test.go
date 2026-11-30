package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// quietRunner answers every command with success and no output.
type quietRunner struct{}

func (quietRunner) Run([]string, time.Duration) (int, string, string) { return 0, "", "" }

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAppLogsFlow(t *testing.T) {
	a, r, f := newApp(t)
	var shown []string
	f.Reveal = func(p string) error { shown = append(shown, p); return nil }
	f.Runner = quietRunner{}

	// Nothing exists yet: four empty sources, and a read that is empty, not an error.
	src := a.LogSources()
	if len(src) != 4 || src[0].ID != "activity" || src[3].ID != "crashes" {
		t.Fatalf("sources: %+v", src)
	}
	for _, s := range src {
		if s.Exists || s.Files == nil || len(s.Files) != 0 {
			t.Errorf("%s should be empty with [] files: %+v", s.ID, s)
		}
	}
	if rd, err := a.ReadLog("builds", "", 100); err != nil || rd.Lines == nil || len(rd.Lines) != 0 {
		t.Fatalf("empty read: %+v, %v", rd, err)
	}
	if err := a.RevealLog("builds", ""); err == nil {
		t.Error("revealing a missing folder should say so")
	}

	put(t, filepath.Join(r.p.LogsDir, "build-20261128-020202.log"), "[INFO - x] one\n[ERROR - x] two\n")
	put(t, filepath.Join(r.p.GameDir, "r6", "logs", "redscript_rCURRENT.log"), "[WARN - x] hmm\n")
	src = a.LogSources()
	if len(src[1].Files) != 1 || src[1].Files[0].Name != "build-20261128-020202.log" || src[1].Files[0].Size == 0 {
		t.Fatalf("builds: %+v", src[1])
	}
	rd, err := a.ReadLog("builds", "build-20261128-020202.log", 1)
	if err != nil || !rd.Cut || rd.Total != 2 || len(rd.Lines) != 1 || rd.Lines[0].Level != "error" {
		t.Fatalf("read: %+v, %v", rd, err)
	}
	if _, err := a.ReadLog("builds", "../repo/config.local.json", 10); err == nil {
		t.Error("an escaping path must be refused")
	}
	if err := a.RevealLog("redscript", "redscript_rCURRENT.log"); err != nil || len(shown) != 1 || !strings.HasSuffix(shown[0], "redscript_rCURRENT.log") {
		t.Fatalf("reveal: %v %v", err, shown)
	}

	// The bundle is written under reports/ and shown in Finder.
	put(t, filepath.Join(r.p.SavesDir, "AutoSave-0", "sav.dat"), "SAVE-BYTES")
	path, err := a.SaveSupportBundle()
	if err != nil || !strings.Contains(path, "reports") {
		t.Fatalf("bundle: %q, %v", path, err)
	}
	if len(shown) != 2 || !strings.Contains(shown[1], "reports") {
		t.Errorf("the bundle was not shown: %v", shown)
	}
	entries, _ := os.ReadDir(r.p.ReportsDir)
	if len(entries) != 1 {
		t.Fatalf("reports: %v", entries)
	}
	_ = filepath.WalkDir(filepath.Join(r.p.ReportsDir, entries[0].Name()), func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			if data, _ := os.ReadFile(p); strings.Contains(string(data), "SAVE-BYTES") {
				t.Errorf("%s holds a save", p)
			}
		}
		return nil
	})
}

func TestUnavailableBackendLogs(t *testing.T) {
	a := New(Unavailable(os.ErrNotExist))
	if len(a.LogSources()) != 0 {
		t.Error("no sources without a folder")
	}
	if _, err := a.ReadLog("builds", "", 1); err == nil {
		t.Error("want the reason")
	}
	if _, err := a.SaveSupportBundle(); err == nil {
		t.Error("want the reason")
	}
}
