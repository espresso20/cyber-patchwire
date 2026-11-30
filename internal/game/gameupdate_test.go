package game

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

func setGameVersion(t *testing.T, version string, path string) {
	t.Helper()
	body := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>` + version + `</string></dict></plist>
`
	write(t, path, body)
}

func TestLaunchRefusedOnAnUpdatedGame(t *testing.T) {
	p := newFixture(t)
	c := &okCompiler{}
	op := &fakeOpener{}
	if _, err := Launch(p, buildOpts(c), op); err != nil {
		t.Fatal(err)
	}
	setGameVersion(t, "2.5.1", p.InfoPlist)
	runs, opened := c.runs, len(op.urls)
	_, err := Launch(p, buildOpts(c), op)
	var ge *build.GameUpdatedError
	if !errors.As(err, &ge) {
		t.Fatalf("err = %v", err)
	}
	if c.runs != runs || len(op.urls) != opened {
		t.Fatal("the build or the launch ran")
	}
}

func TestStatusShowsTheGameUpdate(t *testing.T) {
	p := newFixture(t)
	if _, err := Launch(p, buildOpts(&okCompiler{}), &fakeOpener{}); err != nil {
		t.Fatal(err)
	}
	setGameVersion(t, "2.5.1", p.InfoPlist)
	lines, err := StatusLines(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lines[0], "Game update:") || !strings.Contains(lines[0], "Cyberpunk updated to 2.5.1 (was 2.5.0)") {
		t.Fatalf("first line: %s", lines[0])
	}
}

func TestLaunchWithoutModsSettlesTheStockFirst(t *testing.T) {
	p := newFixture(t)
	if _, err := Launch(p, buildOpts(&okCompiler{}), &fakeOpener{}); err != nil {
		t.Fatal(err)
	}
	// The update replaced the scripts with new stock files.
	setGameVersion(t, "2.5.1", p.InfoPlist)
	write(t, p.ScriptCache, "new stock")

	op := &fakeOpener{}
	ok, err := LaunchWithoutMods(p, ResetOptions{Confirm: func(string) bool { return true }}, op)
	if err != nil || !ok {
		t.Fatalf("ok %v err %v", ok, err)
	}
	if got, _ := os.ReadFile(p.ScriptCache); string(got) != "new stock" {
		t.Fatalf("cache = %q: the old stock went over the new game", got)
	}
	if len(op.urls) != 1 || op.urls[0] != p.SteamLaunchURL {
		t.Fatalf("opened %v", op.urls)
	}
	st, _ := state.Load(p.StateFile)
	if st.GameUpdate() == nil || st.GameUpdate().Stock != build.StockNew {
		t.Fatalf("record = %+v", st.GameUpdate())
	}
}

func TestLaunchWithoutModsDeclinedDoesNothing(t *testing.T) {
	p := newFixture(t)
	if _, err := Launch(p, buildOpts(&okCompiler{}), &fakeOpener{}); err != nil {
		t.Fatal(err)
	}
	op := &fakeOpener{}
	built, _ := os.ReadFile(p.ScriptCache)
	ok, err := LaunchWithoutMods(p, ResetOptions{Confirm: func(string) bool { return false }}, op)
	if err != nil || ok || len(op.urls) != 0 {
		t.Fatalf("ok %v err %v opened %v", ok, err, op.urls)
	}
	if got, _ := os.ReadFile(p.ScriptCache); string(got) != string(built) {
		t.Fatal("the cache changed")
	}
}

func TestLaunchWithoutModsStopsWhenTheStockIsAmbiguous(t *testing.T) {
	p := newFixture(t)
	if _, err := Launch(p, buildOpts(&okCompiler{}), &fakeOpener{}); err != nil {
		t.Fatal(err)
	}
	setGameVersion(t, "2.5.1", p.InfoPlist)
	if err := os.Remove(p.ScriptCache); err != nil {
		t.Fatal(err)
	}
	op := &fakeOpener{}
	ok, err := LaunchWithoutMods(p, ResetOptions{Confirm: func(string) bool { return true }}, op)
	if err == nil || ok || len(op.urls) != 0 {
		t.Fatalf("ok %v err %v opened %v", ok, err, op.urls)
	}
}

func TestResetRefusesToRestoreAnOldStockOnAnUpdatedGame(t *testing.T) {
	p := newFixture(t)
	if _, err := Launch(p, buildOpts(&okCompiler{}), &fakeOpener{}); err != nil {
		t.Fatal(err)
	}
	setGameVersion(t, "2.5.1", p.InfoPlist)
	err := Reset(p, ResetOptions{Confirm: func(string) bool { return true }})
	if err == nil || !strings.Contains(err.Error(), "Restoring it would break the game") {
		t.Fatalf("err = %v", err)
	}
}
