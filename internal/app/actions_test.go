package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

func (f *fake) FindGames() []setup.Candidate { return f.games }

func (f *fake) InstallRedscript(s tui.Session) error {
	f.calls = append(f.calls, "install")
	s.Say("downloading")
	return f.installErr
}

// two questions, like the real code: the main one, then the compiler files.
func (f *fake) ask(s tui.Session) {
	f.confirms = append(f.confirms, s.Confirm("first"), s.Confirm("second"))
}

func (f *fake) Reset(s tui.Session) error {
	f.calls = append(f.calls, "reset")
	f.ask(s)
	s.Say("Stock cache restored.")
	return f.resetErr
}

func (f *fake) Uninstall(s tui.Session) error {
	f.calls = append(f.calls, "uninstall")
	f.ask(s)
	s.Say("Deleted a thing.")
	return f.uninstErr
}

func TestFindGamesIsMapped(t *testing.T) {
	a, _, f := newApp(t)
	if got := a.FindGames(); got == nil || len(got) != 0 {
		t.Errorf("no games must be an empty list, got %#v", got)
	}
	f.games = []setup.Candidate{{Path: "/g", Source: "Steam", Version: "2.3"}}
	got := a.FindGames()
	if len(got) != 1 || got[0] != (GameCandidate{Path: "/g", Source: "Steam", Version: "2.3"}) {
		t.Errorf("games = %+v", got)
	}
}

// goodGame makes a folder that passes the terminal app's game folder check.
func goodGame(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"r6", "Cyberpunk2077.app/Contents"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plist := filepath.Join(dir, "Cyberpunk2077.app", "Contents", "Info.plist")
	if err := os.WriteFile(plist, []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSetGameDirUsesTheTerminalValidation(t *testing.T) {
	t.Setenv("PATCHWIRE_GAME_DIR", "")
	a, r, _ := newApp(t)
	empty := t.TempDir()
	if _, err := a.SetGameDir(empty); err == nil || !strings.Contains(err.Error(), "is not the game folder. Missing:") {
		t.Errorf("bad folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.p.Repo, "config.local.json")); err == nil {
		t.Error("a bad folder must not be saved")
	}
	if _, err := a.SetGameDir("  "); err == nil {
		t.Error("an empty path must be refused")
	}
	good := goodGame(t)
	res, err := a.SetGameDir(good)
	if err != nil || !res.OK || !strings.Contains(res.Line, good) {
		t.Fatalf("good folder: %+v, %v", res, err)
	}
	saved, err := os.ReadFile(filepath.Join(r.p.Repo, "config.local.json"))
	if err != nil || !strings.Contains(string(saved), "game_dir") {
		t.Errorf("config.local.json = %q, %v", saved, err)
	}
}

func TestPickGameDir(t *testing.T) {
	t.Setenv("PATCHWIRE_GAME_DIR", "")
	a, _, _ := newApp(t)
	if _, err := a.PickGameDir(); err == nil {
		t.Error("no chooser must be an error")
	}
	a.PickDir = func() (string, error) { return "", nil }
	res, err := a.PickGameDir()
	if err != nil || res.OK || res.Line != "" {
		t.Errorf("cancel: %+v, %v", res, err)
	}
	a.PickDir = func() (string, error) { return "", errors.New("no window") }
	if _, err := a.PickGameDir(); err == nil {
		t.Error("a chooser error must come through")
	}
	good := goodGame(t)
	a.PickDir = func() (string, error) { return good, nil }
	if res, err := a.PickGameDir(); err != nil || !res.OK {
		t.Errorf("chosen: %+v, %v", res, err)
	}
	a.PickDir = func() (string, error) { return t.TempDir(), nil }
	if _, err := a.PickGameDir(); err == nil || !strings.Contains(err.Error(), "not the game folder") {
		t.Errorf("chosen bad folder: %v", err)
	}
}

func TestInstallRedscriptPassThrough(t *testing.T) {
	a, _, f := newApp(t)
	if p := a.InstallRedscriptPreview(); !strings.Contains(p, setup.DefaultRelease.Version) || !strings.Contains(p, "1.9 MB") {
		t.Errorf("preview = %q", p)
	}
	res, err := a.InstallRedscript()
	if err != nil || !res.OK || len(res.Output) != 1 || res.Output[0] != "downloading" ||
		!strings.Contains(res.Line, setup.DefaultRelease.Version) {
		t.Errorf("result = %+v, %v", res, err)
	}
	f.installErr = errors.New("download failed")
	if _, err := a.InstallRedscript(); err == nil || err.Error() != "download failed" {
		t.Errorf("error = %v", err)
	}
	if strings.Join(f.calls, ",") != "install,install" {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestResetPassThrough(t *testing.T) {
	a, _, f := newApp(t)
	res, err := a.Reset()
	if err != nil || !res.OK || len(res.Output) != 1 || len(res.Kept) != 2 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	// the page confirmed once; any second question is a no
	if len(f.confirms) != 2 || !f.confirms[0] || f.confirms[1] {
		t.Errorf("confirms = %v", f.confirms)
	}
	f.resetErr = errors.New("Could not restore")
	if _, err := a.Reset(); err == nil || err.Error() != "Could not restore" {
		t.Errorf("error = %v", err)
	}
	if a.Uninstalled() {
		t.Error("reset is not an uninstall")
	}
	if err := a.SetEnabled("plain", true); err != nil {
		t.Errorf("writes still work after a reset: %v", err)
	}
}

func TestUninstallPassThroughAndEndState(t *testing.T) {
	a, _, f := newApp(t)
	f.uninstErr = userError("Quit the game first.")
	if _, err := a.Uninstall(); err == nil || err.Error() != "Quit the game first." {
		t.Fatalf("error = %v", err)
	}
	if a.Uninstalled() {
		t.Fatal("a failed uninstall must not end the app")
	}
	if err := a.SetEnabled("plain", true); err != nil {
		t.Fatalf("writes work after a failed uninstall: %v", err)
	}

	f.uninstErr = nil
	f.confirms = nil
	res, err := a.Uninstall()
	if err != nil || !res.OK || !strings.HasPrefix(res.Line, "Uninstalled.") || len(res.Output) != 1 || len(res.Kept) != 1 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if len(f.confirms) != 2 || !f.confirms[0] || f.confirms[1] {
		t.Errorf("confirms = %v", f.confirms)
	}
	if !a.Uninstalled() {
		t.Fatal("not marked uninstalled")
	}
	// everything that writes is refused now
	if err := a.SetEnabled("plain", false); !errors.Is(err, ErrUninstalled) {
		t.Errorf("SetEnabled: %v", err)
	}
	if _, err := a.SetValue("gig_money", "multiplier", 3.0); !errors.Is(err, ErrUninstalled) {
		t.Errorf("SetValue: %v", err)
	}
	if _, err := a.ResetValue("gig_money", "multiplier"); !errors.Is(err, ErrUninstalled) {
		t.Errorf("ResetValue: %v", err)
	}
	if _, err := a.Build(); !errors.Is(err, ErrUninstalled) {
		t.Errorf("Build: %v", err)
	}
	if _, err := a.Launch(); !errors.Is(err, ErrUninstalled) {
		t.Errorf("Launch: %v", err)
	}
	if _, err := a.Reset(); !errors.Is(err, ErrUninstalled) {
		t.Errorf("Reset: %v", err)
	}
	if _, err := a.Uninstall(); !errors.Is(err, ErrUninstalled) {
		t.Errorf("Uninstall: %v", err)
	}
	if _, err := a.InstallRedscript(); !errors.Is(err, ErrUninstalled) {
		t.Errorf("InstallRedscript: %v", err)
	}
	if _, err := a.SetGameDir(t.TempDir()); !errors.Is(err, ErrUninstalled) {
		t.Errorf("SetGameDir: %v", err)
	}
	if strings.Join(f.calls, ",") != "uninstall,uninstall" {
		t.Errorf("the backend ran after the uninstall: %v", f.calls)
	}
}

func TestPreviewsPassThrough(t *testing.T) {
	a, _, _ := newApp(t)
	got := a.ResetPreview()
	if len(got) == 0 || !strings.HasPrefix(got[0], "Restore the stock cache") {
		t.Errorf("reset preview = %v", got)
	}
	all := strings.Join(got, "\n")
	if strings.Contains(all, "Ask before") || !strings.Contains(all, "Keep scc and libscc_lib.dylib in ") {
		t.Errorf("the preview promises a question the app does not ask: %v", got)
	}
	if got := a.UninstallPreview(); len(got) == 0 {
		t.Error("uninstall preview is empty")
	}
}

const boolModJSON = `{
  "description": "Has a switch",
  "title": "Switchy",
  "summary": "Switch is {value}",
  "enabled": true,
  "settings": {
    "hardcore": {"type": "bool", "default": false, "label": "Hardcore", "help": "Harder.",
      "details": ["More text."]},
    "tier": {"type": "int", "default": 3, "min": 1, "max": 5, "label": "Tier", "help": "x"}
  }
}`

func TestBoolSetting(t *testing.T) {
	a, r, _ := newApp(t)
	dir := filepath.Join(r.p.ModsDir, "switchy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "switchy.reds"), []byte("// s"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mod.json"), []byte(boolModJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err := a.ListMods()
	if err != nil {
		t.Fatal(err)
	}
	var m ModInfo
	for _, x := range list {
		if x.ID == "switchy" {
			m = x
		}
	}
	s := m.Settings[0]
	if s.Type != "bool" || s.Default != false || m.Values["hardcore"] != false {
		t.Fatalf("setting = %+v values = %v", s, m.Values)
	}

	got, err := a.SetValue("switchy", "hardcore", true)
	if err != nil || got.Value != true || got.Summary != "Switch is on" {
		t.Fatalf("set true: %+v, %v", got, err)
	}
	vals, _ := mods.LoadValues(r.p.SettingsFile)
	if vals["switchy"]["hardcore"] != true {
		t.Errorf("settings.json = %v", vals)
	}
	got, err = a.SetValue("switchy", "hardcore", false)
	if err != nil || got.Value != false || got.Summary != "Switch is off" {
		t.Errorf("set false: %+v, %v", got, err)
	}
	if _, err := a.SetValue("switchy", "hardcore", 1.0); err == nil || !strings.Contains(err.Error(), "on or off") {
		t.Errorf("number into a bool: %v", err)
	}
	if _, err := a.SetValue("switchy", "tier", true); err == nil || !strings.Contains(err.Error(), "not on or off") {
		t.Errorf("bool into an int: %v", err)
	}
	if _, err := a.SetValue("switchy", "hardcore", "yes"); err == nil {
		t.Error("a string must be refused")
	}
	if _, err := a.SetValue("switchy", "hardcore", true); err != nil {
		t.Fatal(err)
	}
	got, err = a.ResetValue("switchy", "hardcore")
	if err != nil || got.Value != false {
		t.Errorf("reset: %+v, %v", got, err)
	}
}
