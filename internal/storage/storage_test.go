package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

func write(t *testing.T, path string, n int, mod time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", n)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func TestReportSizes(t *testing.T) {
	root := t.TempDir()
	p := config.Build(filepath.Join(root, "repo"), filepath.Join(root, "game"), "", filepath.Join(root, "ud"), filepath.Join(root, "crash"))
	now := time.Now()
	write(t, filepath.Join(p.DownloadedDir, "a", "f.bin"), 100, now)
	write(t, filepath.Join(p.DownloadedDir, "a", "sub", "g.bin"), 50, now)
	write(t, filepath.Join(p.SaveBackupsDir, "b.zip"), 10, now)
	write(t, filepath.Join(p.LogsDir, "patchwire.log"), 7, now)
	write(t, filepath.Join(p.BackupsDir, "stock"), 1000, now)
	got := map[string]Item{}
	for _, it := range Report(p) {
		got[it.ID] = it
	}
	if got[Downloads].Bytes != 150 || got[SaveBacks].Bytes != 10 || got[BuildLogs].Bytes != 7 || got[Stock].Bytes != 1000 {
		t.Fatalf("sizes: %+v", got)
	}
	if got[Staging].Exists || got[Reports].Exists || got[Staging].Bytes != 0 {
		t.Fatalf("missing folders: %+v", got)
	}
	if Dir(p, Stock) != p.BackupsDir || Dir(p, "nope") != "" {
		t.Fatal("Dir lookup")
	}
}

func TestOldBuildLogsAreListedThenDeleted(t *testing.T) {
	root := t.TempDir()
	p := config.Build(filepath.Join(root, "repo"), filepath.Join(root, "game"), "", filepath.Join(root, "ud"), filepath.Join(root, "crash"))
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	old := now.Add(-45 * 24 * time.Hour)
	recent := now.Add(-5 * 24 * time.Hour)
	write(t, filepath.Join(p.LogsDir, "build-20261001-010101.log"), 100, old)
	write(t, filepath.Join(p.LogsDir, "build-20261001-010101", "scc.txt"), 40, old)
	write(t, filepath.Join(p.LogsDir, "build-20261002-010101.log"), 10, old)
	write(t, filepath.Join(p.LogsDir, "build-20261124-010101.log"), 10, recent)
	write(t, filepath.Join(p.LogsDir, "patchwire.log"), 5, old)
	write(t, filepath.Join(p.ReportsDir, "r.txt"), 5, old)

	plan := OldBuildLogs(p, now, LogAge)
	if len(plan.Paths) != 3 || plan.Bytes != 150 {
		t.Fatalf("plan %+v", plan)
	}
	if _, err := os.Stat(filepath.Join(p.LogsDir, "build-20261001-010101.log")); err != nil {
		t.Fatal("listing deleted something")
	}
	done, err := DeleteOldBuildLogs(p, now, LogAge)
	if err != nil || len(done.Paths) != 3 || done.Bytes != 150 {
		t.Fatalf("done %+v, %v", done, err)
	}
	for _, keep := range []string{"build-20261124-010101.log", "patchwire.log"} {
		if _, err := os.Stat(filepath.Join(p.LogsDir, keep)); err != nil {
			t.Fatalf("%s was deleted", keep)
		}
	}
	if _, err := os.Stat(filepath.Join(p.ReportsDir, "r.txt")); err != nil {
		t.Fatal("a report was deleted")
	}
	if _, err := os.Stat(filepath.Join(p.LogsDir, "build-20261001-010101")); err == nil {
		t.Fatal("old build folder survived")
	}
}

func TestNewestBuildIsKeptEvenWhenOld(t *testing.T) {
	root := t.TempDir()
	p := config.Build(filepath.Join(root, "repo"), filepath.Join(root, "game"), "", filepath.Join(root, "ud"), filepath.Join(root, "crash"))
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	write(t, filepath.Join(p.LogsDir, "build-20260901-000000.log"), 1, now.Add(-90*24*time.Hour))
	write(t, filepath.Join(p.LogsDir, "build-20261001-000000.log"), 1, now.Add(-60*24*time.Hour))
	plan := OldBuildLogs(p, now, LogAge)
	if len(plan.Paths) != 1 || !strings.HasSuffix(plan.Paths[0], "build-20260901-000000.log") {
		t.Fatalf("plan %+v", plan)
	}
	if got := OldBuildLogs(config.Paths{LogsDir: filepath.Join(root, "none")}, now, LogAge); len(got.Paths) != 0 {
		t.Fatal("missing folder")
	}
}
