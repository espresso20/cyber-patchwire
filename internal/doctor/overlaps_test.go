package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/archive"
)

func (g *testGame) addArchive(name string, keys ...string) {
	g.t.Helper()
	if err := os.MkdirAll(g.p.ArchiveDir, 0o755); err != nil {
		g.t.Fatal(err)
	}
	var files []archive.File
	for _, k := range keys {
		files = append(files, archive.File{Key: k, Data: []byte("d " + k)})
	}
	if _, err := archive.WriteArchive(filepath.Join(g.p.ArchiveDir, name), files, 1); err != nil {
		g.t.Fatal(err)
	}
}

func TestArchiveOverlapCheck(t *testing.T) {
	g := newTestGame(t)
	g.addMod("a", true)
	env, _, runner, _ := g.env()
	check := func() (Check, bool) {
		t.Helper()
		checks, _, err := CheckReport(g.p, runner, env.SteamUserdata)
		if err != nil {
			t.Fatal(err)
		}
		return findCheck(checks, "archive overlaps")
	}

	if _, ok := check(); ok {
		t.Fatal("a check with no archives to compare is noise")
	}

	_, base, _ := CheckReport(g.p, runner, env.SteamUserdata)
	g.addArchive("one.archive", "base/x/1.mesh")
	g.addArchive("two.archive", "base/x/2.mesh")
	if c, ok := check(); !ok || c.Status != "PASS" || c.Detail != "none among 2 archive file(s)" {
		t.Fatalf("%+v %v", c, ok)
	}

	g.addArchive("two.archive", "base/x/1.mesh", "base/x/2.mesh")
	c, ok := check()
	if !ok || c.Status != "INFO" || len(c.Extra) != 1 ||
		!strings.HasPrefix(c.Extra[0], "Your file one.archive and your file two.archive both change 1 file. Your file one.archive probably wins") {
		t.Fatalf("%+v %v", c, ok)
	}
	checks, code, _ := CheckReport(g.p, runner, env.SteamUserdata)
	_ = checks
	if code != base {
		t.Errorf("an overlap changed the exit code from %d to %d", base, code)
	}
}
