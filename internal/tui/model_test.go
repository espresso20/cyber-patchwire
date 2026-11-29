package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	tea "charm.land/bubbletea/v2"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// fakeBackend answers every call from memory. It never touches the game.
type fakeBackend struct {
	mods         []mods.Mod
	invalid      []mods.Invalid
	enabled      []string
	settings     []string
	reset        []string
	created      []string
	removed      []string
	buildRes     build.Result
	launchRes    game.LaunchResult
	checks       []doctor.Check
	checkCode    int
	doctorLog    []string
	resetErr     error
	setErr       error
	bisectIn     string
	bisectOut    string
	resetNeed    bool
	uninstalls   int
	uninstallErr error
	pending      bool
	launched     int
	steps        []setup.Step
	copied       []string
	copyErr      error

	candidates []setup.Candidate
	gameDirs   []string
	gameDirErr error
	// onGameDir and onInstall run after the matching call, so a test can
	// change the steps the way a real install would.
	onGameDir  func()
	installs   int
	installErr error
	onInstall  func()
}

func (f *fakeBackend) Status() (game.Snapshot, error) {
	return game.Snapshot{Bar: ui.Bar{Game: "2.5.0", GameLevel: ui.LOK, Mods: "1/1", Build: "OK 11:12", BuildLevel: ui.LOK, Cache: "built", CacheLevel: ui.LOK}}, nil
}

func (f *fakeBackend) Catalog() (mods.Catalog, error) {
	return mods.Catalog{Mods: f.mods, Invalid: f.invalid}, nil
}

func (f *fakeBackend) ModFiles(name string) ([]string, error) {
	return []string{name + ".reds", "mod.json"}, nil
}

func (f *fakeBackend) SetEnabled(name string, on bool) error {
	f.pending = true
	f.enabled = append(f.enabled, fmt.Sprintf("%s=%v", name, on))
	for i := range f.mods {
		if f.mods[i].Name == name {
			f.mods[i].Enabled = on
		}
	}
	return nil
}

func (f *fakeBackend) SetSetting(mod, key string, v mods.Value) error {
	f.pending = true
	f.settings = append(f.settings, fmt.Sprintf("%s.%s=%v", mod, key, v))
	if f.setErr == nil {
		for i := range f.mods {
			if f.mods[i].Name == mod {
				f.mods[i].Values[key] = v
			}
		}
	}
	return f.setErr
}

func (f *fakeBackend) ResetSetting(mod, key string) error {
	f.pending = true
	f.reset = append(f.reset, mod+"."+key)
	for i := range f.mods {
		if f.mods[i].Name != mod {
			continue
		}
		for _, st := range f.mods[i].Settings {
			if st.Key == key {
				f.mods[i].Values[key] = st.Default
			}
		}
	}
	return nil
}

func (f *fakeBackend) RemoveDownload(slug string) error {
	f.removed = append(f.removed, slug)
	f.pending = true
	for i := range f.mods {
		if f.mods[i].Name == slug {
			f.mods = append(f.mods[:i], f.mods[i+1:]...)
			break
		}
	}
	return nil
}

func (f *fakeBackend) NewMod(name, description string) error {
	f.created = append(f.created, name+"|"+description)
	return nil
}

func (f *fakeBackend) Checks() ([]doctor.Check, int, error) {
	return f.checks, f.checkCode, nil
}

func (f *fakeBackend) Build(s Session) (build.Result, error) {
	s.Say("Compiling 1 mod")
	return f.buildRes, nil
}

func (f *fakeBackend) Launch(s Session) (game.LaunchResult, error) {
	f.launched++
	s.Say("Compiling 1 mod")
	return f.launchRes, nil
}

func (f *fakeBackend) Doctor(s Session, name string, _ bool) (int, error) {
	switch name {
	case "logs":
		for _, l := range f.doctorLog {
			s.Say(l)
		}
	case "bisect":
		if f.bisectIn != "" {
			answer, _ := s.Input(f.bisectIn)
			f.bisectOut = answer
		}
		s.Say("Round 1: testing 1 mod")
	}
	return 0, nil
}

func (f *fakeBackend) Reset(s Session) error {
	if !s.Confirm("Restore the stock cache? [y/N] ") {
		return nil
	}
	if f.resetNeed {
		if !s.Confirm("Also delete scc? [y/N] ") {
			s.Say("Kept scc.")
		}
	}
	return f.resetErr
}

func (f *fakeBackend) ResetPreview() []string { return []string{"Restore the stock cache."} }

func (f *fakeBackend) Uninstall(s Session) error {
	f.uninstalls++
	if !s.Confirm("Uninstall everything listed above? This deletes the stock backup after restoring it. [y/N] ") {
		return nil
	}
	s.Say("Uninstalled. The game is back to stock.")
	return f.uninstallErr
}

func (f *fakeBackend) UninstallPreview() []string {
	return []string{"Restore the stock cache at /game/cache.", "Kept: mods/, config/settings.json, logs/, reports/."}
}

func (f *fakeBackend) Pending() bool { return f.pending }

func (f *fakeBackend) SteamURL() string { return "steam://rungameid/1091500" }

func (f *fakeBackend) Setup() []setup.Step { return f.steps }

func (f *fakeBackend) CopyText(text string) error {
	f.copied = append(f.copied, text)
	return f.copyErr
}

func (f *fakeBackend) FindGames() []setup.Candidate { return f.candidates }

func (f *fakeBackend) SetGameDir(dir string) error {
	f.gameDirs = append(f.gameDirs, dir)
	if f.gameDirErr != nil {
		return f.gameDirErr
	}
	if f.onGameDir != nil {
		f.onGameDir()
	}
	return nil
}

func (f *fakeBackend) InstallRedscript(s Session) error {
	f.installs++
	s.Say("Checksum OK")
	if f.onInstall != nil {
		f.onInstall()
	}
	return f.installErr
}

func sample() *fakeBackend {
	return &fakeBackend{
		mods: []mods.Mod{
			{
				Name: "gig_money", Enabled: true, Title: "Gig payouts", Description: "Doubles money", Path: "/m/gig_money", RedsFiles: []string{"gig_money.reds"},
				Settings: []mods.Setting{{Key: "multiplier", Kind: mods.Kind("float"), Label: "Money multiplier", Min: ptr(1), Max: ptr(10), Step: 0.25, Unit: "×", Help: "Scales money paid by fixer gig rewards.", Default: 2.0}},
				Values:   map[string]mods.Value{"multiplier": 2.0},
			},
			{Name: "hello", Enabled: false, Description: "Smoke test", Path: "/m/hello", RedsFiles: []string{"hello.reds"}},
		},
	}
}

func ptr(v float64) *float64 { return &v }

// keyMsg builds a key press for a name the tests use: a single character, or
// enter, esc, space, up or down.
func keyMsg(name string) tea.KeyPressMsg {
	switch name {
	case "enter":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter})
	case "esc":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape})
	case "space":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeySpace, Text: " "})
	case "up":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyUp})
	case "down":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyDown})
	case "left":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyLeft})
	case "right":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyRight})
	case "shift+right":
		return tea.KeyPressMsg(tea.Key{Code: tea.KeyRight, Mod: tea.ModShift})
	}
	r := []rune(name)[0]
	return tea.KeyPressMsg(tea.Key{Code: r, Text: name})
}

func press(t *testing.T, m *Model, names ...string) {
	t.Helper()
	for _, n := range names {
		_, _ = m.Update(keyMsg(n))
	}
}

// drain reads the running operation's messages to the end, as the program
// would, and answers prompts with answers in order.
func drain(t *testing.T, m *Model, answers ...string) {
	t.Helper()
	for m.run != nil && m.run.active {
		msg := <-m.run.ch
		if p, ok := msg.(promptMsg); ok {
			if len(answers) == 0 {
				t.Fatalf("unexpected question: %s", p.text)
			}
			_, _ = m.Update(msg)
			_, _ = m.Update(keyMsg(answers[0]))
			answers = answers[1:]
			continue
		}
		_, _ = m.Update(msg)
	}
}

func newModel(t *testing.T, be Backend) *Model {
	t.Helper()
	return New(be, ui.Plain(80), func(string) string { return "" })
}

func TestMenuHotkeysOpenScreens(t *testing.T) {
	m := newModel(t, sample())
	press(t, m, "2")
	if m.screen != screenMods {
		t.Fatalf("hotkey 2 opened screen %v", m.screen)
	}
	press(t, m, "esc")
	if m.screen != screenMenu {
		t.Fatalf("esc did not return to the menu: %v", m.screen)
	}
	press(t, m, "1")
	press(t, m, "q")
	if m.screen != screenMenu {
		t.Fatalf("q did not return to the menu from status: %v", m.screen)
	}
	_, cmd := m.Update(keyMsg("q"))
	if cmd == nil {
		t.Fatal("q on the menu should quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q on the menu should return QuitMsg")
	}
}

func TestMenuArrowsAndEnterChooseEntry(t *testing.T) {
	m := newModel(t, sample())
	press(t, m, "down", "j")
	if m.cursor != 2 {
		t.Fatalf("cursor = %d, want 2", m.cursor)
	}
	press(t, m, "up", "k")
	if m.cursor != 0 {
		t.Fatalf("cursor = %d after moving back to the top", m.cursor)
	}
	press(t, m, "down", "down", "enter")
	if m.screen != screenMods {
		t.Fatalf("enter on row 2 opened %v", m.screen)
	}
}

func TestModsToggleWritesThroughBackend(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "2", "space")
	if len(be.enabled) != 1 || be.enabled[0] != "gig_money=false" {
		t.Fatalf("toggle calls: %v", be.enabled)
	}
	if !strings.Contains(m.flash, "changes take effect on next build") {
		t.Fatalf("flash = %q", m.flash)
	}
	press(t, m, "down", "space")
	if be.enabled[len(be.enabled)-1] != "hello=true" {
		t.Fatalf("second toggle: %v", be.enabled)
	}
}

func TestSettingsSavesValidValueAndRejectsOutOfRange(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "2", "s", "enter")
	if !m.editing {
		t.Fatal("enter on a setting should start editing")
	}
	m.input.SetValue("99")
	press(t, m, "enter")
	if len(be.settings) != 0 || m.fieldErr == "" {
		t.Fatalf("out of range value was saved: calls %v, field error %q", be.settings, m.fieldErr)
	}
	m.input.SetValue("3.5")
	press(t, m, "enter")
	if len(be.settings) != 1 || be.settings[0] != "gig_money.multiplier=3.5" {
		t.Fatalf("settings calls: %v", be.settings)
	}
	if m.editing {
		t.Fatal("still editing after a saved value")
	}
}

func TestSettingsResetCallsBackend(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "2", "s", "r")
	if len(be.reset) != 1 || be.reset[0] != "gig_money.multiplier" {
		t.Fatalf("reset calls: %v", be.reset)
	}
}

func TestSettingsEscapeCancelsEditing(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "2", "s", "enter", "esc")
	if m.editing || len(be.settings) != 0 {
		t.Fatalf("editing %v, saved %v", m.editing, be.settings)
	}
}

func TestNewModAsksForNameThenDescription(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "2", "n")
	m.input.SetValue("neo")
	press(t, m, "enter")
	m.input.SetValue("A test mod")
	press(t, m, "enter")
	if len(be.created) != 1 || be.created[0] != "neo|A test mod" {
		t.Fatalf("created: %v", be.created)
	}
	if m.screen != screenMods {
		t.Fatalf("screen after create = %v", m.screen)
	}
}

func TestNewModRequiresAName(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "2", "n", "enter")
	if m.problem == "" || len(be.created) != 0 {
		t.Fatalf("empty name accepted: problem %q, created %v", m.problem, be.created)
	}
}

func TestBuildRunsInTheSessionAndShowsPanel(t *testing.T) {
	be := sample()
	be.buildRes = build.Result{Status: "ok", Enabled: []string{"gig_money"}, Warnings: intPtr(0)}
	m := newModel(t, be)
	press(t, m, "3")
	if m.screen != screenRun || !m.run.active {
		t.Fatalf("build did not start: screen %v active %v", m.screen, m.run != nil && m.run.active)
	}
	drain(t, m)
	if !strings.Contains(m.run.result, "Build preem. 1 mod slotted, 0 warnings.") {
		t.Fatalf("result panel: %q", m.run.result)
	}
	if len(m.run.lines) != 1 || m.run.lines[0] != "Compiling 1 mod" {
		t.Fatalf("lines: %v", m.run.lines)
	}
	press(t, m, "esc")
	if m.screen != screenMenu {
		t.Fatalf("esc after a build returned to %v", m.screen)
	}
}

func TestLaunchFailedBuildDoesNotJackIn(t *testing.T) {
	be := sample()
	be.launchRes = game.LaunchResult{Failed: true, Build: build.Result{Status: "failed"}}
	m := newModel(t, be)
	press(t, m, "4")
	drain(t, m)
	if !strings.Contains(m.run.result, "not launched") || strings.Contains(m.run.result, "Jacking in") {
		t.Fatalf("result: %q", m.run.result)
	}
}

func TestLaunchShowsJackingIn(t *testing.T) {
	be := sample()
	be.launchRes = game.LaunchResult{Built: true, Time: "now", Build: build.Result{Status: "skipped"}}
	m := newModel(t, be)
	press(t, m, "4")
	drain(t, m)
	for _, want := range []string{"Up to date", "Jacking in", "steam://rungameid/1091500", "patchwire doctor crash"} {
		if !strings.Contains(m.run.result, want) {
			t.Errorf("result missing %q: %q", want, m.run.result)
		}
	}
}

func TestResetNeedsYesOnThePanel(t *testing.T) {
	be := sample()
	be.resetNeed = true
	m := newModel(t, be)
	press(t, m, "6", "1", "n")
	if m.screen != screenMenu {
		t.Fatalf("n on the reset panel went to %v", m.screen)
	}
	press(t, m, "6", "1", "y")
	drain(t, m, "n")
	if !strings.Contains(strings.Join(m.run.lines, "\n"), "Kept scc.") {
		t.Fatalf("lines: %v", m.run.lines)
	}
}

func TestBisectVerdictKeysReachTheSession(t *testing.T) {
	be := sample()
	be.bisectIn = "Did the problem happen? [g]ood / [b]ad / [q]uit: "
	m := newModel(t, be)
	press(t, m, "5", "5")
	if m.screen != screenRun {
		t.Fatalf("bisect screen = %v", m.screen)
	}
	drain(t, m, "b")
	if be.bisectOut != "b" {
		t.Fatalf("verdict sent = %q", be.bisectOut)
	}
}

func TestDoctorCheckShowsTable(t *testing.T) {
	be := sample()
	be.checks = []doctor.Check{{Status: "PASS", Label: "game folder", Detail: "/g"}, {Status: "FAIL", Label: "stock backup", Detail: "missing"}}
	be.checkCode = 1
	m := newModel(t, be)
	press(t, m, "5", "1")
	if m.screen != screenCheck {
		t.Fatalf("screen = %v", m.screen)
	}
	body := m.checkBody()
	if !strings.Contains(body, "[ OK ]") || !strings.Contains(body, "[FAIL]") || !strings.Contains(body, "Some checks failed.") {
		t.Fatalf("check body:\n%s", body)
	}
}

func TestDoctorLogsOpenInViewport(t *testing.T) {
	be := sample()
	be.doctorLog = []string{"line one", "line two"}
	m := newModel(t, be)
	press(t, m, "5", "2")
	if m.screen != screenLogs {
		t.Fatalf("screen = %v", m.screen)
	}
	if !strings.Contains(m.logs.View(), "line two") {
		t.Fatalf("logs view: %q", m.logs.View())
	}
	press(t, m, "esc")
	if m.screen != screenDoctor {
		t.Fatalf("esc from logs went to %v", m.screen)
	}
}

func TestWindowResizeClampsWidth(t *testing.T) {
	m := newModel(t, sample())
	_, _ = m.Update(tea.WindowSizeMsg{Width: 300, Height: 50})
	if m.th.Width != 100 {
		t.Fatalf("width = %d, want 100", m.th.Width)
	}
	_, _ = m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	if m.th.Width != 60 {
		t.Fatalf("width = %d, want 60", m.th.Width)
	}
}

func TestMenuViewShowsEntriesAndHelp(t *testing.T) {
	m := newModel(t, sample())
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	view := m.render()
	for _, want := range []string{"PATCHWIRE - MOD SYSTEM FOR CYBERPUNK 2077", "0   Setup", "1   Status", "4   Launch (jack in)", "6   Reset to stock", "q   Quit", "quit"} {
		if !strings.Contains(view, want) {
			t.Errorf("menu view missing %q:\n%s", want, view)
		}
	}
}

func TestMenuBannerIsSmallUntilFirstSize(t *testing.T) {
	m := New(sample(), ui.Styled(80), func(k string) string {
		if k == "PATCHWIRE_SPLASH" {
			return "ascii"
		}
		return ""
	})
	if got, want := m.splash(), m.th.Banner(); got != want {
		t.Fatalf("before WindowSizeMsg the menu shows %q, want the small banner", got)
	}
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	if got := m.splash(); !strings.Contains(got, "____  ___") {
		t.Fatalf("after WindowSizeMsg the menu does not show the splash:\n%s", got)
	}
}

func TestMenuSplashTiers(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == "PATCHWIRE_SPLASH" {
				return v
			}
			return ""
		}
	}
	size := tea.WindowSizeMsg{Width: 100, Height: 40}
	m := New(sample(), ui.Styled(100), env("off"))
	_, _ = m.Update(size)
	if m.splash() != "" || strings.Contains(m.render(), "PATCHWIRE //") {
		t.Fatal("off still draws a splash")
	}
	m = New(sample(), ui.Styled(100), env("pixels"))
	_, _ = m.Update(size)
	if got := m.splash(); !strings.Contains(got, "▀") || !strings.Contains(got, "MOD SYSTEM FOR CYBERPUNK 2077 // macOS") {
		t.Fatalf("pixels tier missing art or tagline:\n%s", got)
	}
	m = New(sample(), ui.Styled(100), env("image"))
	_, _ = m.Update(size)
	if strings.Contains(m.splash(), "▀") == false {
		t.Fatal("image tier without a pre-program image should fall back to pixels")
	}
	m.imageShown = true
	if got := m.splash(); strings.Contains(got, "\n") {
		t.Fatalf("image tier after the image should be the one-line banner:\n%s", got)
	}
}

func TestSplashGlitchTicksStopAtFinalFrame(t *testing.T) {
	m := New(sample(), ui.Styled(80), nil)
	if m.Init() == nil {
		t.Fatal("styled Init schedules no splash tick")
	}
	for i := 1; i <= 4; i++ {
		_, cmd := m.Update(splashTickMsg{})
		if (cmd == nil) != (i == 4) {
			t.Fatalf("tick %d: cmd nil = %v, want %v", i, cmd == nil, i == 4)
		}
	}
	if m.splashFrame != ui.SplashFinalFrame {
		t.Fatalf("splash frame = %d, want %d", m.splashFrame, ui.SplashFinalFrame)
	}
	_, cmd := m.Update(splashTickMsg{})
	if cmd != nil || m.splashFrame != ui.SplashFinalFrame {
		t.Fatal("a tick after the final frame scheduled more ticks")
	}
}

func TestPlainModeHasNoSplashTicks(t *testing.T) {
	m := newModel(t, sample())
	if m.Init() != nil {
		t.Fatal("plain Init schedules a splash tick")
	}
}

func TestEditorArgvPrefersVisualThenEditorThenOpen(t *testing.T) {
	env := func(vals map[string]string) func(string) string {
		return func(k string) string { return vals[k] }
	}
	cases := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"visual", map[string]string{"VISUAL": "code -w", "EDITOR": "vim"}, []string{"code", "-w", "/x.reds"}},
		{"editor", map[string]string{"EDITOR": "vim"}, []string{"vim", "/x.reds"}},
		{"fallback", map[string]string{}, []string{"open", "-t", "/x.reds"}},
	}
	for _, c := range cases {
		got := editorArgv(env(c.env), "/x.reds")
		if strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMainFileFallsBackToFirstReds(t *testing.T) {
	dir := t.TempDir()
	m := mods.Mod{Name: "hello", Path: dir, RedsFiles: []string{"other.reds"}}
	if got := mainFile(m); got != filepath.Join(dir, "other.reds") {
		t.Fatalf("mainFile = %s", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "hello.reds"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := mainFile(m); got != filepath.Join(dir, "hello.reds") {
		t.Fatalf("mainFile = %s", got)
	}
}

func TestBackendErrorsShowAsProblems(t *testing.T) {
	be := sample()
	be.setErr = errors.New("disk full")
	m := newModel(t, be)
	press(t, m, "2", "s", "enter")
	m.input.SetValue("3")
	press(t, m, "enter")
	if m.problem == "" {
		t.Fatal("a backend error should be shown")
	}
}

func intPtr(v int) *int { return &v }

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func stripANSI(s string) string { return ansiRE.ReplaceAllString(s, "") }

// styledMods returns a styled model at 80x40 on the mods screen.
func styledMods(t *testing.T, be Backend) *Model {
	t.Helper()
	m := New(be, ui.Styled(80), func(string) string { return "" })
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	press(t, m, "2")
	return m
}

func titled() *fakeBackend {
	be := sample()
	be.mods[0].Title = "Gig payouts"
	be.mods[0].Summary = "2.0× money from gigs"
	be.mods[1].Title = "Test message"
	be.mods[1].Summary = strings.Repeat("a very long summary ", 8)
	return be
}

func TestModsEnterOpensSettings(t *testing.T) {
	m := newModel(t, sample())
	press(t, m, "2", "enter")
	if m.screen != screenSettings || m.mod != "gig_money" {
		t.Fatalf("screen %v mod %q, want settings for gig_money", m.screen, m.mod)
	}
}

func TestModsEnterWithoutSettingsStays(t *testing.T) {
	m := newModel(t, sample())
	press(t, m, "2", "down", "enter")
	if m.screen != screenMods {
		t.Fatalf("enter on a mod without settings moved to %v", m.screen)
	}
	if !strings.Contains(m.View().Content, "This mod has no settings.") {
		t.Fatal("message missing from the frame")
	}
	press(t, m, "up")
	if strings.Contains(m.View().Content, "This mod has no settings.") {
		t.Fatal("message still shown after the highlight moved")
	}
}

func TestModsFOpensFiles(t *testing.T) {
	m := newModel(t, sample())
	press(t, m, "2", "f")
	if m.screen != screenModFiles {
		t.Fatalf("f opened %v, want the file list", m.screen)
	}
}

func TestModsFrameFirstRowAndTruncation(t *testing.T) {
	m := styledMods(t, titled())
	frame := stripANSI(m.View().Content)
	lines := strings.Split(frame, "\n")
	var rows []string
	for _, l := range lines {
		if strings.Contains(l, "[") && (strings.Contains(l, "Gig payouts") || strings.Contains(l, "Test message")) {
			rows = append(rows, l)
		}
	}
	if len(rows) != 2 {
		t.Fatalf("want 2 mod rows, got %d in:\n%s", len(rows), frame)
	}
	for _, want := range []string{"▶", "[■]", "Gig payouts", "2.0× money from gigs"} {
		if !strings.Contains(rows[0], want) {
			t.Fatalf("first row %q lacks %q", rows[0], want)
		}
	}
	if !strings.Contains(rows[1], "[ ]") || !strings.HasSuffix(strings.TrimRight(rows[1], " "), "…") {
		t.Fatalf("second row %q should be unchecked and end with an ellipsis", rows[1])
	}
	for _, want := range []string{"Gig payouts  (gig_money)", "Doubles money", "space on/off · enter settings · e edit code · f files · n new mod · esc back"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("frame lacks %q:\n%s", want, frame)
		}
	}
	t.Log("\n" + frame)
}

func TestModsListFitsEightyColumns(t *testing.T) {
	m := styledMods(t, titled())
	for _, l := range strings.Split(stripANSI(m.View().Content), "\n") {
		if w := lipgloss.Width(l); w > 80 {
			t.Fatalf("line is %d columns: %q", w, l)
		}
	}
}

func TestModsDescriptionWrapsInFull(t *testing.T) {
	const desc = "Doubles money paid by fixer gig rewards (sts_ reward records), and then keeps doubling every reward record the fixers hand out after that point in the game"
	be := titled()
	be.mods[0].Description = desc
	m := styledMods(t, be)
	frame := stripANSI(m.View().Content)
	lines := strings.Split(frame, "\n")
	start := -1
	for i, l := range lines {
		if strings.Contains(l, "(gig_money)") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		t.Fatalf("detail box missing:\n%s", frame)
	}
	var detail []string
	for _, l := range lines[start:] {
		if strings.Trim(strings.TrimSpace(l), "─") == "" {
			break
		}
		detail = append(detail, strings.TrimSpace(l))
	}
	if len(detail) < 2 {
		t.Fatalf("description should wrap onto several lines, got %q", detail)
	}
	if got := strings.Join(detail, " "); got != desc {
		t.Fatalf("description not shown in full:\n got %q\nwant %q", got, desc)
	}
	if strings.Contains(frame, "// MODS") {
		t.Fatalf("the Mods screen should not show the // title line:\n%s", frame)
	}
	for _, l := range lines {
		if w := lipgloss.Width(l); w > 80 {
			t.Fatalf("line is %d columns: %q", w, l)
		}
	}
}

func TestModsDetailShowsAboutNotDescription(t *testing.T) {
	be := titled()
	be.mods[0].Description = "Short technical line"
	be.mods[0].About = []string{"First paragraph about the mod.", "Second paragraph."}
	m := styledMods(t, be)
	frame := stripANSI(m.View().Content)
	if strings.Contains(frame, "Short technical line") {
		t.Fatalf("detail box shows description although about is set:\n%s", frame)
	}
	lines := strings.Split(frame, "\n")
	first, second := -1, -1
	for i, l := range lines {
		switch strings.TrimSpace(l) {
		case "First paragraph about the mod.":
			first = i
		case "Second paragraph.":
			second = i
		}
	}
	if first < 0 || second < 0 {
		t.Fatalf("about paragraphs missing:\n%s", frame)
	}
	if second != first+2 || strings.TrimSpace(lines[first+1]) != "" {
		t.Fatalf("want one empty line between paragraphs, got lines %d and %d:\n%s", first, second, frame)
	}
}

func TestModsDetailFallsBackToDescription(t *testing.T) {
	be := titled()
	be.mods[0].Description = "Short technical line"
	m := styledMods(t, be)
	if frame := stripANSI(m.View().Content); !strings.Contains(frame, "Short technical line") {
		t.Fatalf("detail box lacks description when about is empty:\n%s", frame)
	}
}

func TestSettingsShowsOnlyFirstAboutParagraph(t *testing.T) {
	be := titled()
	be.mods[0].About = []string{"Para one.", "Para two."}
	m := settingsModel(t, be)
	frame := stripANSI(m.View().Content)
	lines := strings.Split(frame, "\n")
	idx := func(text string) int {
		for i, l := range lines {
			if strings.TrimSpace(l) == text {
				return i
			}
		}
		return -1
	}
	title, one, row := idx("GIG PAYOUTS › SETTINGS"), idx("Para one."), -1
	for i, l := range lines {
		if strings.Contains(l, "Money multiplier") {
			row = i
			break
		}
	}
	if title < 0 || one < 0 || row < 0 {
		t.Fatalf("title %d, first paragraph %d, settings row %d:\n%s", title, one, row, frame)
	}
	if strings.Contains(frame, "Para two.") {
		t.Fatalf("header shows a second about paragraph:\n%s", frame)
	}
	if title >= one || one+2 != row || strings.TrimSpace(lines[one+1]) != "" {
		t.Fatalf("layout wrong: title %d, paragraph %d, settings row %d:\n%s", title, one, row, frame)
	}
	if !strings.HasPrefix(lines[one], "  Para one.") {
		t.Fatalf("paragraph not indented by two spaces: %q", lines[one])
	}
}

// settingsModel returns a styled model at 80x40 on the gig_money settings screen.
func settingsModel(t *testing.T, be Backend) *Model {
	t.Helper()
	m := styledMods(t, be)
	press(t, m, "enter")
	if m.screen != screenSettings {
		t.Fatalf("screen %v, want settings", m.screen)
	}
	return m
}

const savedLine = "Saved. Changes apply the next time you build or launch."

func TestSettingsArrowsChangeAndSave(t *testing.T) {
	be := sample()
	m := newModel(t, be)
	press(t, m, "2", "enter", "right")
	if len(be.settings) != 1 || be.settings[0] != "gig_money.multiplier=2.25" {
		t.Fatalf("saved: %v", be.settings)
	}
	press(t, m, "left", "left")
	if got := be.mods[0].Values["multiplier"]; got != 1.75 {
		t.Fatalf("value %v, want 1.75", got)
	}
	press(t, m, "shift+right")
	if got := be.mods[0].Values["multiplier"]; got != 4.25 {
		t.Fatalf("ten steps: %v, want 4.25", got)
	}
}

func TestSettingsClampAtBounds(t *testing.T) {
	be := sample()
	be.mods[0].Values["multiplier"] = 10.0
	m := newModel(t, be)
	press(t, m, "2", "enter", "right")
	if len(be.settings) != 0 || be.mods[0].Values["multiplier"] != 10.0 {
		t.Fatalf("right at max saved %v", be.settings)
	}
	be.mods[0].Values["multiplier"] = 1.0
	m.reload()
	press(t, m, "left")
	if len(be.settings) != 0 || be.mods[0].Values["multiplier"] != 1.0 {
		t.Fatalf("left at min saved %v", be.settings)
	}
}

func TestSettingsResetSavesDefault(t *testing.T) {
	be := sample()
	be.mods[0].Values["multiplier"] = 4.0
	m := newModel(t, be)
	press(t, m, "2", "enter", "r")
	if len(be.reset) != 1 || be.mods[0].Values["multiplier"] != 2.0 {
		t.Fatalf("reset calls %v, value %v", be.reset, be.mods[0].Values["multiplier"])
	}
	if !m.saved {
		t.Fatal("reset should show the saved line")
	}
}

func TestSettingsInvalidTypedValueShowsError(t *testing.T) {
	be := sample()
	m := settingsModel(t, be)
	press(t, m, "enter")
	m.input.SetValue("99")
	press(t, m, "enter")
	if len(be.settings) != 0 {
		t.Fatalf("saved %v", be.settings)
	}
	frame := stripANSI(m.View().Content)
	if !strings.Contains(frame, "Must be between 1.0 and 10.0") || !m.editing {
		t.Fatalf("error missing or input closed:\n%s", frame)
	}
	if strings.Contains(frame, savedLine) {
		t.Fatal("saved line shown for a rejected value")
	}
}

func TestSettingsSavedLineAfterFirstChange(t *testing.T) {
	m := settingsModel(t, sample())
	if strings.Contains(stripANSI(m.View().Content), savedLine) {
		t.Fatal("saved line shown before any change")
	}
	press(t, m, "right")
	if !strings.Contains(stripANSI(m.View().Content), savedLine) {
		t.Fatal("saved line missing after a change")
	}
	press(t, m, "down")
	if !strings.Contains(stripANSI(m.View().Content), savedLine) {
		t.Fatal("saved line should stay for the screen session")
	}
}

func TestSettingsDefaultTextAmberWhenChanged(t *testing.T) {
	m := settingsModel(t, sample())
	dim := m.th.Paint(ui.Dim, "default 2.0×")
	amber := m.th.Paint(ui.Warn, "default 2.0×")
	if f := m.View().Content; !strings.Contains(f, dim) || strings.Contains(f, amber) {
		t.Fatal("at the default the text should be dim")
	}
	press(t, m, "right")
	if f := m.View().Content; !strings.Contains(f, amber) || strings.Contains(f, dim) {
		t.Fatal("changed value should show the default in amber")
	}
}

func TestSettingsBoolToggles(t *testing.T) {
	be := sample()
	be.mods[0].Settings = []mods.Setting{{Key: "on", Kind: mods.KindBool, Label: "Enabled", Default: true, Help: "Turns it on."}}
	be.mods[0].Values = map[string]mods.Value{"on": true}
	m := newModel(t, be)
	press(t, m, "2", "enter", "space")
	if len(be.settings) != 1 || be.settings[0] != "gig_money.on=false" {
		t.Fatalf("saved %v", be.settings)
	}
	if !strings.Contains(m.View().Content, "[ OFF ]") {
		t.Fatal("OFF tag missing")
	}
	press(t, m, "right")
	if !strings.Contains(m.View().Content, "[ ON ]") {
		t.Fatal("ON tag missing")
	}
}

func TestSettingsFrameAtEightyColumns(t *testing.T) {
	m := settingsModel(t, titled())
	press(t, m, "right")
	frame := stripANSI(m.View().Content)
	for _, want := range []string{
		"GIG PAYOUTS › SETTINGS",
		"▶ Money multiplier",
		"◀ ━━━●─",
		"2.25×",
		"default 2.0×",
		"Scales money paid by fixer gig rewards.",
		"←/→ adjust · enter type a value · r reset to default · esc back",
		savedLine,
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("frame lacks %q:\n%s", want, frame)
		}
	}
	for _, l := range strings.Split(frame, "\n") {
		if w := lipgloss.Width(l); w > 80 {
			t.Fatalf("line is %d columns: %q", w, l)
		}
	}
	t.Log("\n" + frame)
}

const pendingLine = "Changes waiting: they apply on next launch. Press L to launch now."

func TestPendingLineAbsentBeforeAnyChange(t *testing.T) {
	m := styledMods(t, sample())
	if strings.Contains(stripANSI(m.View().Content), pendingLine) {
		t.Fatal("pending line on the mods screen before any change")
	}
	press(t, m, "enter")
	frame := stripANSI(m.View().Content)
	if strings.Contains(frame, pendingLine) || strings.Contains(frame, "PENDING") {
		t.Fatal("pending shown on the settings screen before any change")
	}
}

func TestPendingLineAfterSettingChange(t *testing.T) {
	m := settingsModel(t, sample())
	press(t, m, "right")
	frame := stripANSI(m.View().Content)
	if !strings.Contains(frame, pendingLine) {
		t.Fatalf("pending line missing on settings:\n%s", frame)
	}
	lines := strings.Split(frame, "\n")
	for i, l := range lines {
		if strings.Contains(l, pendingLine) && !strings.Contains(lines[i+1], "adjust") {
			t.Fatalf("pending line is not directly above the key hints: %q", lines[i+1])
		}
	}
	press(t, m, "esc")
	if m.screen != screenMods || !strings.Contains(stripANSI(m.View().Content), pendingLine) {
		t.Fatal("pending line missing on the mods screen")
	}
}

func TestPendingStatusBar(t *testing.T) {
	be := sample()
	m := styledMods(t, be)
	if strings.Contains(stripANSI(m.View().Content), "PENDING") {
		t.Fatal("PENDING shown while nothing is pending")
	}
	press(t, m, "space")
	frame := stripANSI(m.View().Content)
	if !strings.Contains(frame, "BUILD PENDING") || strings.Contains(frame, "OK 11:12") {
		t.Fatalf("status bar should show PENDING in place of the build text:\n%s", frame)
	}
}

func TestLaunchKeyOnModsAndSettings(t *testing.T) {
	be := sample()
	m := styledMods(t, be)
	press(t, m, "L")
	if m.screen != screenRun {
		t.Fatalf("L on mods opened %v, want the run screen", m.screen)
	}
	drain(t, m)
	if be.launched != 1 {
		t.Fatalf("launch calls after mods L: %d", be.launched)
	}
	m = settingsModel(t, be)
	press(t, m, "L")
	if m.screen != screenRun {
		t.Fatalf("L on settings opened %v, want the run screen", m.screen)
	}
	drain(t, m)
	if be.launched != 2 {
		t.Fatalf("launch calls after settings L: %d", be.launched)
	}
}
