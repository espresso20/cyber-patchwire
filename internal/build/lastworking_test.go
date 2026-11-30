package build

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/profiles"
)

func TestLastWorkingWrittenOnlyAfterASuccessfulBuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	last := filepath.Join(f.p.ProfilesDir, profiles.LastWorkingFile)
	prev := filepath.Join(f.p.ProfilesDir, profiles.PreviousWorkingFile)

	// A failing first build records nothing.
	f.addMod("bad", map[string]string{"bad.reds": "BROKEN"})
	if res, _ := f.build(Options{}); res.Status != "failed" {
		t.Fatalf("expected a failed build, got %s", res.Status)
	}
	if _, err := os.Stat(last); err == nil {
		t.Fatal("a failed build must not write the last working file")
	}

	// Switching the broken mod off and building writes it.
	f.setEnabled("bad", false)
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("expected ok, got %s", res.Status)
	}
	p, err := profiles.LastWorking(f.p)
	if err != nil || p == nil || !p.Mods["good"].Enabled || p.Mods["bad"].Enabled {
		t.Fatalf("last working after a good build: %+v %v", p, err)
	}
	if _, err := os.Stat(prev); err == nil {
		t.Fatal("no previous file after the first good build")
	}

	// A later failure leaves it alone.
	f.setEnabled("bad", true)
	if res, _ := f.build(Options{}); res.Status != "failed" {
		t.Fatalf("expected a failed build, got %s", res.Status)
	}
	p, _ = profiles.LastWorking(f.p)
	if p == nil || p.Mods["bad"].Enabled {
		t.Fatalf("a failed build changed the last working file: %+v", p)
	}

	// A new good setup moves the old one to previous.
	f.setEnabled("bad", false)
	f.addMod("extra", map[string]string{"extra.reds": goodReds})
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("expected ok, got %s", res.Status)
	}
	p, _ = profiles.LastWorking(f.p)
	q, _ := profiles.PreviousWorking(f.p)
	if p == nil || !p.Mods["extra"].Enabled || q == nil || q.Mods["extra"].Enabled || !q.Mods["good"].Enabled {
		t.Fatalf("rotation: last=%+v previous=%+v", p, q)
	}
}
