package logview

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func age(t *testing.T, path string, ago time.Duration) {
	t.Helper()
	at := time.Now().Add(-ago)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// fixtures builds the four sources under a temp dir.
func fixtures(t *testing.T) config.Paths {
	t.Helper()
	root := t.TempDir()
	p := config.Build(filepath.Join(root, "repo"), filepath.Join(root, "game"), "", filepath.Join(root, "ud"), filepath.Join(root, "crash"))
	write(t, p.ToolLog, "2026-11-27T01:00:25-06:00 | status | ok | -\n")
	write(t, filepath.Join(p.LogsDir, "build-20261127-010101.log"), "[INFO - x] old\n")
	write(t, filepath.Join(p.LogsDir, "build-20261128-020202.log"), "[INFO - x] first\n[WARN - x] careful\n[ERROR - x] broke\nplain\n")
	if err := os.MkdirAll(filepath.Join(p.LogsDir, "build-20261128-020202"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(p.LogsDir, "notes.txt"), "not a log")
	rs := filepath.Join(p.GameDir, "r6", "logs")
	write(t, filepath.Join(rs, "redscript_rCURRENT.log"), "[INFO - x] Running REDscript\n")
	write(t, filepath.Join(rs, "redscript_r2026-11-27_19-39-47.log"), "[INFO - x] older\n")
	age(t, filepath.Join(rs, "redscript_r2026-11-27_19-39-47.log"), 48*time.Hour)
	write(t, filepath.Join(p.CrashReports, "Cyberpunk2077-2026-11-27-010203.ips"), mustRead(t, "../doctor/testdata/Cyberpunk2077-sample.ips"))
	write(t, filepath.Join(p.CrashReports, "Safari-2026.ips"), "not ours")
	return p
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSourcesListEachFolder(t *testing.T) {
	p := fixtures(t)
	by := map[string]Source{}
	for _, s := range Sources(p) {
		by[s.ID] = s
	}
	names := func(id string) []string {
		var out []string
		for _, f := range by[id].Files {
			out = append(out, f.Name)
		}
		return out
	}
	check := func(id string, want ...string) {
		t.Helper()
		if got := fmt.Sprint(names(id)); got != fmt.Sprint(want) {
			t.Errorf("%s files = %s, want %v", id, got, want)
		}
		if !by[id].Exists {
			t.Errorf("%s should exist", id)
		}
	}
	check(Activity, "patchwire.log")
	check(Builds, "build-20261128-020202.log", "build-20261127-010101.log")
	check(Redscript, "redscript_rCURRENT.log", "redscript_r2026-11-27_19-39-47.log")
	check(Crashes, "Cyberpunk2077-2026-11-27-010203.ips")
	if by[Builds].Dir != p.LogsDir || by[Redscript].Dir != filepath.Join(p.GameDir, "r6", "logs") {
		t.Errorf("dirs: %v %v", by[Builds].Dir, by[Redscript].Dir)
	}
}

func TestMissingFoldersAreEmptyNotErrors(t *testing.T) {
	root := t.TempDir()
	p := config.Build(filepath.Join(root, "repo"), filepath.Join(root, "game"), "", filepath.Join(root, "ud"), filepath.Join(root, "crash"))
	for _, s := range Sources(p) {
		if s.Exists || len(s.Files) != 0 || s.Dir == "" {
			t.Errorf("%s: %+v", s.ID, s)
		}
		r, err := Read(p, s.ID, "", 10)
		if err != nil || len(r.Lines) != 0 || r.Cut {
			t.Errorf("%s read: %+v %v", s.ID, r, err)
		}
	}
}

func TestReadTintsAndDefaultsToNewest(t *testing.T) {
	p := fixtures(t)
	r, err := Read(p, Builds, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "build-20261128-020202.log" || r.Total != 4 || r.Cut {
		t.Fatalf("%+v", r)
	}
	var levels []string
	for _, l := range r.Lines {
		levels = append(levels, l.Level)
	}
	if got := strings.Join(levels, ","); got != "info,warn,error," {
		t.Errorf("levels = %s", got)
	}
}

func TestLineCapKeepsTheEndAndSaysCut(t *testing.T) {
	p := fixtures(t)
	var b strings.Builder
	for i := 1; i <= 2500; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	write(t, filepath.Join(p.LogsDir, "build-20261129-999999.log"), b.String())
	r, err := Read(p, Builds, "build-20261129-999999.log", DefaultLines)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 2000 || !r.Cut || r.Total != 2500 || r.Lines[0].Text != "line 501" || r.Lines[1999].Text != "line 2500" {
		t.Errorf("cut read: %d lines, cut %v, total %d, first %q", len(r.Lines), r.Cut, r.Total, r.Lines[0].Text)
	}
	all, err := Read(p, Builds, "build-20261129-999999.log", 0)
	if err != nil || len(all.Lines) != 2500 || all.Cut {
		t.Errorf("load all: %d lines, cut %v, %v", len(all.Lines), all.Cut, err)
	}
	exact, _ := Read(p, Builds, "build-20261129-999999.log", 2500)
	if exact.Cut {
		t.Error("a log of exactly the cap is not cut")
	}
}

func TestPathsOutsideTheKnownFoldersAreRefused(t *testing.T) {
	p := fixtures(t)
	secret := filepath.Join(filepath.Dir(p.Repo), "secret.log")
	write(t, secret, "SECRET")
	if err := os.Symlink(secret, filepath.Join(p.LogsDir, "build-link.log")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ source, file string }{
		{Builds, "../secret.log"},
		{Builds, secret},
		{Builds, "notes.txt"},
		{Builds, "build-link.log"},
		{Builds, "build-20261128-020202"},
		{Crashes, "Safari-2026.ips"},
		{Redscript, "../../../repo/logs/patchwire.log"},
		{"saves", "x.log"},
		{"../logs", "patchwire.log"},
	} {
		r, err := Read(p, c.source, c.file, 10)
		if err == nil || len(r.Lines) != 0 {
			t.Errorf("%s/%s: want a refusal, got %+v, %v", c.source, c.file, r, err)
		}
		if _, err := Path(p, c.source, c.file); err == nil {
			t.Errorf("Path %s/%s was allowed", c.source, c.file)
		}
	}
}

func TestIPSHeaderFactsAndFirstLines(t *testing.T) {
	p := fixtures(t)
	r, err := Read(p, Crashes, "", CrashLines)
	if err != nil {
		t.Fatal(err)
	}
	facts := map[string]string{}
	for _, f := range r.Facts {
		facts[f.Label] = f.Value
	}
	if facts["App version"] != "2.5.0" || facts["Exception"] != "EXC_BAD_ACCESS (SIGSEGV)" || facts["Time"] == "" {
		t.Errorf("facts = %v", facts)
	}
	if len(r.Lines) == 0 || len(r.Lines) > CrashLines || !strings.HasPrefix(r.Lines[0].Text, `{"app_name"`) {
		t.Errorf("lines = %d, first %q", len(r.Lines), r.Lines[0].Text)
	}
	small, _ := Read(p, Crashes, "", 3)
	if len(small.Lines) != 3 || !small.Cut || small.Lines[0].Text != r.Lines[0].Text {
		t.Errorf("first-lines cap: %+v", small)
	}
}

func TestBrokenIPSStillReadsWithoutFacts(t *testing.T) {
	p := fixtures(t)
	write(t, filepath.Join(p.CrashReports, "Cyberpunk2077-bad.ips"), "oops\nnot json\n")
	r, err := Read(p, Crashes, "Cyberpunk2077-bad.ips", 10)
	if err != nil || len(r.Facts) != 0 || len(r.Lines) != 2 {
		t.Errorf("%+v %v", r, err)
	}
}

func TestBuildLogOfLastBuildGivesWhatChanged(t *testing.T) {
	p := fixtures(t)
	logA := filepath.Join(p.LogsDir, "build-20261129-100000.log")
	logB := filepath.Join(p.LogsDir, "build-20261129-110000.log")
	write(t, logA, "old build\n")
	write(t, logB, "new build\n")
	st := state.Empty()
	st.SetLastSummary(&state.BuildSummary{Time: "t", LogPath: logB, Compared: true, Enabled: 2, Lines: []string{"Added Gig payouts."}})
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	r, err := Read(p, Builds, "build-20261129-110000.log", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Facts) != 1 || r.Facts[0].Label != "What changed" || r.Facts[0].Value != "Added Gig payouts." {
		t.Fatalf("last build facts: %+v", r.Facts)
	}
	r, err = Read(p, Builds, "build-20261129-100000.log", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Facts) != 0 {
		t.Fatalf("an older build log got facts: %+v", r.Facts)
	}
}
