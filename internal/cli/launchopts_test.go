package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/steam"
)

func TestLaunchOptionsCommand(t *testing.T) {
	ud := t.TempDir()
	cfg := filepath.Join(ud, "7", "config", "localconfig.vdf")
	_ = os.MkdirAll(filepath.Dir(cfg), 0o755)
	text := "\"UserLocalConfigStore\"\n{\n\t\"Software\"\n\t{\n\t\t\"Valve\"\n\t\t{\n\t\t\t\"Steam\"\n\t\t\t{\n\t\t\t\t\"apps\"\n\t\t\t\t{\n\t\t\t\t\t\"1091500\"\n\t\t\t\t\t{\n\t\t\t\t\t}\n\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n}\n"
	if err := os.WriteFile(cfg, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	running := []string{"1"}
	a := &App{Out: &out, Err: &out, SteamUserdata: ud, SteamPIDs: func() []string { return running }, GameRunning: func() bool { return false }}
	if err := a.launchOptions(map[string]string{steam.SkipStartScreen: "on"}, false, false); err == nil || !strings.Contains(err.Error(), "close Steam first") {
		t.Fatalf("steam running: %v", err)
	}
	running = nil
	if err := a.launchOptions(map[string]string{steam.SkipStartScreen: "on"}, false, false); err != nil {
		t.Fatal(err)
	}
	if o, _ := steam.ReadLaunchOptions(cfg); o != "-skipStartScreen" {
		t.Fatalf("on: %q", o)
	}
	if err := a.launchOptions(map[string]string{steam.SkipStartScreen: "on"}, false, false); err != nil || !strings.Contains(out.String(), "Already set") {
		t.Fatalf("again: %v %s", err, out.String())
	}
	if err := a.launchOptions(map[string]string{steam.SkipStartScreen: "off", steam.LauncherSkip: "on"}, false, false); err != nil {
		t.Fatal(err)
	}
	if o, _ := steam.ReadLaunchOptions(cfg); o != "--launcher-skip" {
		t.Fatalf("off and launcher on: %q", o)
	}
	if err := a.launchOptions(map[string]string{steam.LauncherSkip: "maybe"}, false, false); err == nil {
		t.Fatal("bad value")
	}
}
