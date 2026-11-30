package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestModsConflictsWhenThereAreNone(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("mods", "conflicts")
	if code != 0 || !strings.Contains(out, "No script conflicts among 1 enabled script mod(s).") {
		t.Fatalf("exit %d, output %s", code, out)
	}
}

func TestModsConflictsWarnsAndFailsOnDuplicates(t *testing.T) {
	h := newHarness(t, "")
	write(t, filepath.Join(h.p.ModsDir, "hello", "mod.json"), `{"description": "Smoke test", "enabled": true}`)
	write(t, filepath.Join(h.p.ModsDir, "gig_money", "gig_money.reds"), "@replaceMethod(RPGManager)\npublic final static func GiveReward() {}\n")
	write(t, filepath.Join(h.p.ModsDir, "hello", "hello.reds"), "@replaceMethod(RPGManager) public final static func GiveReward() {}\n")
	code, out, _ := h.run("mods", "conflicts")
	if code != 0 {
		t.Fatalf("a conflict does not fail the command: exit %d, output %s", code, out)
	}
	for _, want := range []string{
		"Only one of these mods' changes to RPGManager.GiveReward takes effect: Gig Money, hello.",
		"gig_money: gig_money.reds, line 2",
		"hello: hello.reds, line 1",
		"When mods conflict",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}

	write(t, filepath.Join(h.p.ModsDir, "gig_money", "gig_money.reds"), "@addMethod(RPGManager) func Own() {}\n")
	write(t, filepath.Join(h.p.ModsDir, "hello", "hello.reds"), "@addMethod(RPGManager) func Own() {}\n")
	code, out, _ = h.run("mods", "conflicts")
	if code != 0 || !strings.Contains(out, "The build will probably fail: Gig Money, hello.") {
		t.Fatalf("exit %d, output %s", code, out)
	}
}

func TestBuildRunsAfterADuplicateAndSaysItWillProbablyFail(t *testing.T) {
	h := newHarness(t, "")
	write(t, filepath.Join(h.p.ModsDir, "hello", "mod.json"), `{"description": "Smoke test", "enabled": true}`)
	write(t, filepath.Join(h.p.ModsDir, "gig_money", "gig_money.reds"), "@addMethod(RPGManager) func Own() {}\n")
	write(t, filepath.Join(h.p.ModsDir, "hello", "hello.reds"), "@addMethod(RPGManager) func Own() {}\n")
	_, out, _ := h.run("build")
	if !strings.Contains(out, "These mods both define RPGManager.Own. The build will probably fail: Gig Money, hello.") {
		t.Fatalf("output %s", out)
	}
	if strings.Contains(out, "Stopped before compiling") || strings.Contains(out, "stopped before compiling") {
		t.Fatalf("the build should not stop early: %s", out)
	}
}
