package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/steam"
)

const testLocalConfig = "\"UserLocalConfigStore\"\n{\n\t\"Software\"\n\t{\n\t\t\"Valve\"\n\t\t{\n\t\t\t\"Steam\"\n\t\t\t{\n\t\t\t\t\"apps\"\n\t\t\t\t{\n" +
	"\t\t\t\t\t\"1091500\"\n\t\t\t\t\t{\n\t\t\t\t\t\t\"LaunchOptions\"\t\t\"%command% --launcher-skip\"\n\t\t\t\t\t}\n\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n}\n"

func withLaunchSeams(t *testing.T, steamOn, game bool, spawned *[]string) {
	t.Helper()
	old := launchSeams
	launchSeams.steamRunning = func() bool { return steamOn }
	launchSeams.gameRunning = func() bool { return game }
	launchSeams.spawn = func(argv []string) error { *spawned = argv; return nil }
	t.Cleanup(func() { launchSeams = old })
}

func TestSkipStartScreenWritesWithSteamClosed(t *testing.T) {
	h := newFrameworkApp(t)
	env, _ := h.a.be.FrameworkEnv()
	cfg := filepath.Join(env.SteamUserdata, "1", "config", "localconfig.vdf")
	_ = os.MkdirAll(filepath.Dir(cfg), 0o755)
	if err := os.WriteFile(cfg, []byte(testLocalConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	var spawned []string
	withLaunchSeams(t, false, false, &spawned)
	if st := h.a.LaunchOptions(); !st.Available || st.SkipStartScreen || st.Options != "%command% --launcher-skip" {
		t.Fatalf("state = %+v", st)
	}
	ch, err := h.a.SetSkipStartScreen(true)
	if err != nil || !ch.Done || spawned != nil {
		t.Fatalf("change = %+v %v %v", ch, err, spawned)
	}
	if got, _ := steam.ReadLaunchOptions(cfg); got != "%command% --launcher-skip -skipStartScreen" {
		t.Fatalf("options = %q", got)
	}
	if st := h.a.LaunchOptions(); !st.SkipStartScreen || !st.SkipLauncher {
		t.Fatalf("after start screen: %+v", st)
	}
	if _, err := h.a.SetSkipLauncher(false); err != nil {
		t.Fatal(err)
	}
	if got, _ := steam.ReadLaunchOptions(cfg); got != "%command% -skipStartScreen" {
		t.Fatalf("options = %q", got)
	}
	if h.a.LaunchOptions().SkipLauncher {
		t.Fatal("launcher still on")
	}
}

func TestSkipStartScreenWithSteamRunningSpawnsHelper(t *testing.T) {
	h := newFrameworkApp(t)
	env, _ := h.a.be.FrameworkEnv()
	cfg := filepath.Join(env.SteamUserdata, "1", "config", "localconfig.vdf")
	_ = os.MkdirAll(filepath.Dir(cfg), 0o755)
	_ = os.WriteFile(cfg, []byte(testLocalConfig), 0o600)
	bin := t.TempDir()
	_ = os.WriteFile(filepath.Join(bin, "patchwire"), []byte("#!/bin/sh\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var spawned []string
	withLaunchSeams(t, true, true, &spawned)
	if _, err := h.a.SetSkipStartScreen(true); err == nil || !strings.Contains(err.Error(), "Close Cyberpunk") {
		t.Fatalf("game running: %v", err)
	}
	withLaunchSeams(t, true, false, &spawned)
	h.a.ErrorLogPath = "/x/errors.log"
	ch, err := h.a.SetSkipStartScreen(true)
	if err != nil || !ch.Restarting {
		t.Fatalf("change = %+v %v", ch, err)
	}
	got := strings.Join(spawned[1:], " ")
	if got != "launch-options --skip-start-screen=on --close-steam --restart-steam --error-log /x/errors.log" {
		t.Fatalf("argv = %q", got)
	}
	if o, _ := steam.ReadLaunchOptions(cfg); o != "%command% --launcher-skip" {
		t.Fatal("wrote while Steam runs")
	}
}

func TestFixFrameworkLoaders(t *testing.T) {
	h := newFrameworkApp(t)
	if _, err := h.a.InstallFrameworks([]string{"red4ext"}); err != nil {
		t.Fatal(err)
	}
	reg := frameworks.PrefixUserReg(h.p)
	_ = os.MkdirAll(filepath.Dir(reg), 0o755)
	_ = os.WriteFile(reg, []byte("WINE REGISTRY Version 2\n"), 0o644)
	h.running = true
	if r, _ := h.a.FixFrameworkLoaders(); r.OK {
		t.Fatal("fixed while the game runs")
	}
	h.running = false
	r, err := h.a.FixFrameworkLoaders()
	if err != nil || !r.OK || len(r.Output) != 1 || len(h.a.FrameworkProblems()) != 0 {
		t.Fatalf("fix = %+v %v %v", r, err, h.a.FrameworkProblems())
	}
	if r, _ := h.a.FixFrameworkLoaders(); !strings.HasPrefix(r.Line, "Nothing to fix") {
		t.Fatalf("second = %+v", r)
	}
}
