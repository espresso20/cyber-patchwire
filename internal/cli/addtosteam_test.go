package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/steam"
)

func TestAddToSteamWritesShortcutArtAndMenuEntry(t *testing.T) {
	old := config.Host
	config.Host = config.Linux
	t.Cleanup(func() { config.Host = old })
	home := t.TempDir()
	ud := filepath.Join(home, ".local/share/Steam/userdata")
	if err := os.MkdirAll(filepath.Join(ud, "45597214", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(home, "bin", "patchwire-app")
	_ = os.MkdirAll(filepath.Dir(app), 0o755)
	_ = os.WriteFile(app, []byte("#!/bin/sh\n"), 0o755)
	var out, errb bytes.Buffer
	running := []string{"100"}
	a := &App{Out: &out, Err: &errb, Home: home, SteamUserdata: ud, SteamPIDs: func() []string { return running }}
	if err := a.addToSteam(app, false); err == nil || !strings.Contains(err.Error(), "close Steam first") {
		t.Fatalf("with Steam running: %v", err)
	}
	running = nil
	if err := a.addToSteam(app, false); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(ud, "45597214", "config")
	data, err := os.ReadFile(filepath.Join(cfg, "shortcuts.vdf"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := steam.ParseBinary(data)
	if err != nil {
		t.Fatal(err)
	}
	e := root.Get("shortcuts").Get("0")
	if e == nil || e.Get("AppName").Str != "PatchWire" || e.Get("Exe").Str != `"`+app+`"` {
		t.Fatalf("entry = %+v", e)
	}
	id := steam.ShortcutID(app, "PatchWire")
	for _, f := range []string{"p.png", ".png", "_hero.png", "_logo.png"} {
		if _, err := os.Stat(filepath.Join(cfg, "grid", strings.TrimSpace(itoa(id))+f)); err != nil {
			t.Errorf("art %s: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".local/share/applications/patchwire.desktop")); err != nil {
		t.Error(err)
	}
	if !strings.Contains(out.String(), "Added PatchWire") {
		t.Errorf("out = %q", out.String())
	}
	out.Reset()
	if err := a.addToSteam(app, false); err != nil || !strings.Contains(out.String(), "Updated PatchWire") {
		t.Fatalf("second run: %v %q", err, out.String())
	}
}

func itoa(v uint32) string { return strconv.FormatUint(uint64(v), 10) }

func TestWaitGoneIgnoresARestartedSteam(t *testing.T) {
	calls := 0
	pids := func() []string {
		calls++
		if calls < 3 {
			return []string{"100", "101"}
		}
		return []string{"200"} // Game Mode started a new Steam
	}
	if !waitGone([]string{"100", "101"}, pids, 5e9) {
		t.Fatal("waitGone gave up")
	}
	if waitGone([]string{"7"}, func() []string { return []string{"7"} }, 0) {
		t.Fatal("waitGone returned true for a live process")
	}
}
