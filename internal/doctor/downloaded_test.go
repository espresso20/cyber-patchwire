package doctor

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/importer"
)

func (g *testGame) addDownloaded(slugName string) {
	g.t.Helper()
	p := filepath.Join(g.root, slugName+"-7-1-0-1700000000.zip")
	out, err := os.Create(p)
	if err != nil {
		g.t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	w, _ := zw.Create("r6/scripts/D/d.reds")
	_, _ = w.Write([]byte("// " + slugName + "\n"))
	_ = zw.Close()
	_ = out.Close()
	if _, err := importer.New(g.p).Install(p); err != nil {
		g.t.Fatal(err)
	}
}

func TestCheckSeesDownloadedModsInSync(t *testing.T) {
	g := newTestGame(t)
	g.addMod("a", true)
	g.addDownloaded("dl")
	env, _, runner, _ := g.env()
	res, err := build.Run(g.p, build.Options{Notify: func(string) {}, Compiler: env.Compiler})
	if err != nil || res.Status != "ok" {
		t.Fatalf("build: %v %+v", err, res)
	}
	checks, _, err := CheckReport(g.p, runner, env.SteamUserdata)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := findCheck(checks, "owned scripts")
	if !ok || c.Status != "PASS" || !strings.Contains(c.Detail, "2 enabled") {
		t.Fatalf("owned scripts check: %+v", c)
	}
	// A downloaded mod that is switched off but still deployed is a difference.
	if err := importer.New(g.p).SetEnabled("dl", false); err != nil {
		t.Fatal(err)
	}
	checks, _, _ = CheckReport(g.p, runner, env.SteamUserdata)
	if c, _ = findCheck(checks, "owned scripts"); c.Status != "WARN" {
		t.Fatalf("expected a warning after disabling: %+v", c)
	}
}

func TestBisectCanFindADownloadedCulprit(t *testing.T) {
	g := newTestGame(t)
	g.addMod("a", true)
	g.addMod("b", true)
	g.addDownloaded("dl")
	// Candidates are a, b, dl. First half is a,b; the crash is not there, so "g".
	// Then dl alone is left.
	env, lines, _, _ := g.env("g")
	code, err := Bisect(g.p, env, false)
	if err != nil || code != 0 {
		t.Fatalf("code %d err %v lines %q", code, err, *lines)
	}
	if !contains(*lines, "Culprit: dl") {
		t.Fatalf("lines = %q", *lines)
	}
	cat, _ := importer.Discover(g.p)
	if len(cat.Enabled()) != 3 {
		t.Fatalf("the original set was not restored: %d enabled", len(cat.Enabled()))
	}
}

func TestCheckListsUnmanagedArchivesAsInfo(t *testing.T) {
	g := newTestGame(t)
	g.addMod("a", true)
	if err := os.MkdirAll(g.p.ArchiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Main Menu Music.archive", ".DS_Store", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(g.p.ArchiveDir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env, _, runner, _ := g.env()
	checks, _, err := CheckReport(g.p, runner, env.SteamUserdata)
	if err != nil {
		t.Fatal(err)
	}
	var got []Check
	for _, c := range checks {
		if c.Label == "archive files" {
			got = append(got, c)
		}
	}
	if len(got) != 1 || got[0].Status != "INFO" || got[0].Detail != "Not managed by PatchWire: Main Menu Music.archive" {
		t.Fatalf("archive checks: %+v", got)
	}
}
