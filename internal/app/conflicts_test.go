package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/scriptscan"
)

func writeScript(t *testing.T, r repo, mod, body string) {
	t.Helper()
	p := filepath.Join(r.p.ModsDir, mod, mod+".reds")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScriptConflictsListsOnlyEnabledMods(t *testing.T) {
	a, r, _ := newApp(t)
	writeScript(t, r, "gig_money", "@replaceMethod(X) func F() {}")
	writeScript(t, r, "plain", "@replaceMethod(X) func F() {}")

	// plain is switched off in the fixture, so there is nothing to clash with.
	got, err := a.ScriptConflicts()
	if err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if err := a.SetEnabled("plain", true); err != nil {
		t.Fatal(err)
	}
	got, err = a.ScriptConflicts()
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	c := got[0]
	if c.Level != "warn" || c.Kind != "replace" || c.Target != "X.F" || strings.Join(c.Mods, ",") != "gig_money,plain" ||
		c.Titles[0] != "Gig payouts" || len(c.Places) != 2 || c.Places[0].Line != 1 {
		t.Fatalf("%+v", c)
	}
}

func TestBuildStoppedByAConflictSaysWhyInThePageText(t *testing.T) {
	a, _, f := newApp(t)
	f.buildRes = build.Result{Status: "failed", Conflicts: []scriptscan.Conflict{{
		Level: scriptscan.Fail, Kind: "add", Target: "X.F", Mods: []string{"a", "b"}, Titles: []string{"A", "B"},
		Message: "These mods both define X.F, so the build will fail: A, B.",
	}}}
	got, err := a.Build()
	if err != nil || got.OK {
		t.Fatalf("%+v %v", got, err)
	}
	want := "These mods both define X.F, so the build will fail: A, B. The build stopped before compiling. Switch off one of those mods and build again."
	if got.Error != want || len(got.Conflicts) != 1 || got.Conflicts[0].Level != "fail" {
		t.Fatalf("%+v", got)
	}
}

func TestFailedBuildCarriesSentencesAndRawLines(t *testing.T) {
	a, _, f := newApp(t)
	two := 2
	f.buildRes = build.Result{Status: "failed", Errors: &two, Problems: []build.Problem{
		{
			Mod: "gig_money", Title: "Gig payouts", File: "gig_money.reds", Line: 14, Kind: "unresolved",
			Sentence: "Gig payouts: the script calls a function that doesn't exist (GetPlayerMoney) in gig_money.reds, line 14.",
			Raw:      "[ERROR] r6/scripts/patchwire/gig_money/gig_money.reds:14:9: Unresolved function 'GetPlayerMoney'",
		},
	}}
	f.say = []string{"[ERROR] the raw line that must not leak into the text"}
	got, err := a.Build()
	if err != nil || got.OK || len(got.Problems) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if !strings.Contains(got.Error, "The build failed with 2 errors. Gig payouts: the script calls a function") || strings.Contains(got.Error, "raw line") {
		t.Fatalf("error = %q", got.Error)
	}
	if !strings.Contains(got.Problems[0].Raw, "Unresolved function") || got.Problems[0].Line != 14 {
		t.Fatalf("%+v", got.Problems[0])
	}
}

func TestLastBuildProblemsReadsTheNewestLog(t *testing.T) {
	a, r, _ := newApp(t)
	if got := a.LastBuildProblems(); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	log := filepath.Join(r.p.LogsDir, "build-20261127-010101.log")
	if err := os.MkdirAll(r.p.LogsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "[INFO - 2026-11-27T01:01:01Z] Compiling 1 files:\n" +
		"r6/scripts/patchwire/gig_money/gig_money.reds\n" +
		"[ERROR - 2026-11-27T01:01:01Z] r6/scripts/patchwire/gig_money/gig_money.reds:14:9: Unresolved function 'GetPlayerMoney'\n"
	if err := os.WriteFile(log, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := a.LastBuildProblems()
	if len(got) != 1 || got[0].Sentence != "Gig payouts: the script calls a function that doesn't exist (GetPlayerMoney) in gig_money.reds, line 14." {
		t.Fatalf("%+v", got)
	}
}
