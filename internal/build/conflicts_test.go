package build

import (
	"os"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/scriptscan"
)

func TestDuplicateDefinitionStopsTheBuildBeforeScc(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("alpha", map[string]string{"alpha.reds": "@addMethod(PlayerPuppet) public func Ping() {}\n"})
	f.addMod("beta", map[string]string{"beta.reds": "@addMethod(PlayerPuppet) public func Ping() {}\n"})
	res, lines := f.build(Options{})
	if res.Status != "failed" || f.sccRuns() != 0 {
		t.Fatalf("status %s, scc runs %d", res.Status, f.sccRuns())
	}
	if !contains(lines, "These mods both define PlayerPuppet.Ping, so the build will fail: alpha, beta.") ||
		!contains(lines, "The build stopped before compiling.") {
		t.Fatalf("lines = %q", lines)
	}
	if string(f.readCache()) != string(stockBytes) {
		t.Fatal("the cache changed")
	}
	if _, err := os.Stat(f.owned("alpha")); err == nil {
		t.Fatal("nothing should be deployed when the build stops early")
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Level != scriptscan.Fail || res.SCCExit != nil {
		t.Fatalf("%+v", res)
	}
	lb, err := f.loadState().LastBuild()
	if err != nil || lb == nil || lb.Result != "failed" || lb.LogPath == nil {
		t.Fatalf("last build %+v %v", lb, err)
	}
	log, err := os.ReadFile(*lb.LogPath)
	if err != nil || !strings.Contains(string(log), "so the build will fail") {
		t.Fatalf("log %q %v", log, err)
	}
	// Switching one off lets the build run, since the failed run is never "unchanged".
	f.setEnabled("beta", false)
	res, _ = f.build(Options{})
	if res.Status != "ok" || f.sccRuns() != 1 {
		t.Fatalf("status %s, scc runs %d", res.Status, f.sccRuns())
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
