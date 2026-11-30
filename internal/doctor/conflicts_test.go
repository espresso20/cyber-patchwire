package doctor

import (
	"path/filepath"
	"strings"
	"testing"
)

func (g *testGame) setScript(name, body string) {
	g.t.Helper()
	mustWrite(g.t, filepath.Join(g.p.ModsDir, name, "main.reds"), body)
}

func TestScriptConflictCheckLevels(t *testing.T) {
	g := newTestGame(t)
	g.addMod("a", true)
	g.addMod("b", true)
	env, _, runner, _ := g.env()
	check := func() Check {
		t.Helper()
		checks, _, err := CheckReport(g.p, runner, env.SteamUserdata)
		if err != nil {
			t.Fatal(err)
		}
		c, ok := findCheck(checks, "script conflicts")
		if !ok {
			t.Fatal("no script conflicts check")
		}
		return c
	}

	if c := check(); c.Status != "PASS" || c.Detail != "none among 2 enabled script mod(s)" || len(c.Extra) != 0 {
		t.Fatalf("%+v", c)
	}

	g.setScript("a", "@replaceMethod(X) func F() {}")
	g.setScript("b", "@wrapMethod(X) func F() {}")
	if c := check(); c.Status != "PASS" || !strings.Contains(c.Detail, "1 note(s)") || len(c.Extra) != 1 {
		t.Fatalf("info is not a warning: %+v", c)
	}

	g.setScript("b", "@replaceMethod(X) func F() {}")
	c := check()
	if c.Status != "WARN" || len(c.Extra) != 1 || !strings.HasPrefix(c.Extra[0], "Only one of these mods' changes to X.F takes effect: ") {
		t.Fatalf("%+v", c)
	}

	g.setScript("a", "@addMethod(X) func F() {}")
	g.setScript("b", "@addMethod(X) func F() {}")
	// The conflict check is WARN, so it never sets the report's exit code to 1.
	checks, _, err := CheckReport(g.p, runner, env.SteamUserdata)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range checks {
		if c.Label == "script conflicts" && c.Status == "FAIL" {
			t.Fatalf("%+v", c)
		}
	}
	if c := check(); c.Status != "WARN" || len(c.Extra) != 1 || !strings.Contains(c.Extra[0], "The build will probably fail") {
		t.Fatalf("%+v", c)
	}

	// A disabled mod takes no part.
	g.addMod("b", false)
	g.setScript("b", "@addMethod(X) func F() {}")
	if c := check(); c.Status != "PASS" {
		t.Fatalf("%+v", c)
	}
}

func TestDoctorLogsExplainsTheErrorsFirst(t *testing.T) {
	g := newTestGame(t)
	g.addMod("hello", true)
	mustWrite(t, filepath.Join(g.p.LogsDir, "build-20261127-010101.log"),
		"[INFO - 2026-11-27T01:01:01Z] Running REDscript 1.0.2\n"+
			"[ERROR - 2026-11-27T01:01:01Z] r6/scripts/patchwire/hello/main.reds:3:4: Unresolved function 'Nope'\n")
	env, lines, _, _ := g.env()
	if code, err := Logs(g.p, env.Notify); err != nil || code != 0 {
		t.Fatalf("%d %v", code, err)
	}
	got := (*lines)[1:3]
	if got[0] != "hello: the script calls a function that doesn't exist (Nope) in main.reds, line 3." || got[1] != "Details:" {
		t.Fatalf("lines %q", *lines)
	}
}
