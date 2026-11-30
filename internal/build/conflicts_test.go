package build

import (
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/scriptscan"
)

func TestDuplicateDefinitionSaysItWillProbablyFailAndRunsScc(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("alpha", map[string]string{"alpha.reds": "@addMethod(PlayerPuppet) public func Ping() {}\n"})
	f.addMod("beta", map[string]string{"beta.reds": "@addMethod(PlayerPuppet) public func Ping() {}\n"})
	res, lines := f.build(Options{})
	if res.Status != "ok" || f.sccRuns() != 1 {
		t.Fatalf("status %s, scc runs %d", res.Status, f.sccRuns())
	}
	if !contains(lines, "FAIL  These mods both define PlayerPuppet.Ping. The build will probably fail: alpha, beta.") {
		t.Fatalf("lines = %q", lines)
	}
	if contains(lines, "The build stopped before compiling.") {
		t.Fatalf("the build should not stop early: %q", lines)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Level != scriptscan.Fail {
		t.Fatalf("%+v", res.Conflicts)
	}
}

func TestReplaceConflictWarnsAndTheBuildGoesOn(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("alpha", map[string]string{"alpha.reds": "@replaceMethod(PlayerPuppet) public func OnGameAttached() {}\n"})
	f.addMod("beta", map[string]string{"beta.reds": "@replaceMethod(PlayerPuppet) public func OnGameAttached() {}\n"})
	res, lines := f.build(Options{})
	if res.Status != "ok" || f.sccRuns() != 1 {
		t.Fatalf("status %s, scc runs %d", res.Status, f.sccRuns())
	}
	if !contains(lines, "WARN  Only one of these mods' changes to PlayerPuppet.OnGameAttached takes effect: alpha, beta.") {
		t.Fatalf("lines = %q", lines)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Level != scriptscan.Warn {
		t.Fatalf("%+v", res.Conflicts)
	}
}

func TestSettingsFilesDoNotStopABuild(t *testing.T) {
	f := newFakeGame(t)
	for _, name := range []string{"alpha", "beta"} {
		f.addMod(name, map[string]string{name + ".reds": "module PatchWire.X" + name + "\n"})
	}
	res, lines := f.build(Options{})
	if res.Status != "ok" || len(res.Conflicts) != 0 || contains(lines, "WARN") {
		t.Fatalf("%s %+v %q", res.Status, res.Conflicts, lines)
	}
}
