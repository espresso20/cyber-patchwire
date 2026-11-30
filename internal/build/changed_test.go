package build

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestChangedPlayerModsFollowsLastSuccessfulBuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	changed := func() []string {
		t.Helper()
		got, err := ChangedPlayerMods(f.p)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := changed(); got != nil {
		t.Fatalf("before any build: %v", got)
	}
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build: %s", res.Status)
	}
	if got := changed(); got != nil {
		t.Fatalf("right after a build: %v", got)
	}

	file := filepath.Join(f.repo, "mods", "good", "good.reds")
	mustWrite(t, file, "public class Good2 {}\n")
	if got := changed(); !reflect.DeepEqual(got, []string{"good"}) {
		t.Fatalf("after an edit: %v", got)
	}

	mustWrite(t, file, "BROKEN\n")
	if res, _ := f.build(Options{}); res.Status != "failed" {
		t.Fatalf("broken build: %s", res.Status)
	}
	if got := changed(); !reflect.DeepEqual(got, []string{"good"}) {
		t.Fatalf("after a failed build: %v", got)
	}

	mustWrite(t, file, goodReds)
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("fixed build: %s", res.Status)
	}
	if got := changed(); got != nil {
		t.Fatalf("after the next good build: %v", got)
	}
}

func TestSkippedBuildRecordsDisabledModHashes(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.addMod("parked", map[string]string{"parked.reds": goodReds})
	f.setEnabled("parked", false)
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build: %s", res.Status)
	}
	mustWrite(t, filepath.Join(f.repo, "mods", "parked", "parked.reds"), "public class Parked2 {}\n")
	if res, _ := f.build(Options{}); res.Status != "skipped" {
		t.Fatalf("second build: %s", res.Status)
	}
	if got, _ := ChangedPlayerMods(f.p); got != nil {
		t.Fatalf("a skipped build left a disabled edit as CHANGED: %v", got)
	}
}
