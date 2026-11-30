package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/state"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

const modJSON = `{
  "description": "Doubles money",
  "title": "Gig payouts",
  "summary": "{value} money from gigs",
  "about": ["First paragraph.", "Second paragraph."],
  "enabled": true,
  "settings": {
    "multiplier": {
      "type": "float", "default": 2.0, "min": 1.0, "max": 10.0, "step": 0.25, "unit": "×",
      "label": "Money multiplier", "help": "Scales gig pay.",
      "preview": ["A 1,000 gig pays {x:1000}."],
      "ranges": [{"up_to": 2.0, "tone": "mild", "text": "Gentle."}, {"tone": "extreme", "text": "Wild."}]
    },
    "tier": {"type": "int", "default": 3, "min": 1, "max": 5, "label": "Tier", "help": "x"}
  }
}`

// repo is a throwaway PatchWire folder with one mod and a fake game folder.
type repo struct {
	p     config.Paths
	cache string
}

func newRepo(t *testing.T) repo {
	t.Helper()
	root := t.TempDir()
	game := filepath.Join(root, "game")
	p := config.Build(filepath.Join(root, "repo"), game, "", filepath.Join(root, "ud"), filepath.Join(root, "crash"))
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(p.ModsDir, "gig_money", "gig_money.reds"), "// gig")
	write(filepath.Join(p.ModsDir, "gig_money", "mod.json"), modJSON)
	write(filepath.Join(p.ModsDir, "plain", "plain.reds"), "// plain")
	write(filepath.Join(p.ModsDir, "plain", "mod.json"), `{"description": "No settings", "enabled": false}`)
	write(p.ScriptCache, "cache bytes")
	return repo{p: p, cache: p.ScriptCache}
}

// recordBuild writes a successful last_build for what is on disk right now,
// which is what a real build does.
func (r repo) recordBuild(t *testing.T) {
	t.Helper()
	cat, err := importer.Discover(r.p)
	if err != nil {
		t.Fatal(err)
	}
	sig := map[string]string{}
	for _, m := range cat.Enabled() {
		sig[m.Name] = m.SHA256
	}
	sum := sha256.Sum256([]byte("cache bytes"))
	hexSum := hex.EncodeToString(sum[:])
	st := state.Empty()
	st.SetLastBuild(&state.Build{Time: "2026-11-29T10:00:00Z", Result: "ok", Mods: sig, CacheSHA256: &hexSum})
	if err := st.Save(r.p.StateFile); err != nil {
		t.Fatal(err)
	}
}

// fake keeps the real mods code and replaces everything that touches the game.
type fake struct {
	*Real
	buildRes  build.Result
	buildErr  error
	launchRes game.LaunchResult
	say       []string
	steps     []setup.Step
	checks    []doctor.Check

	games      []setup.Candidate
	installErr error
	resetErr   error
	uninstErr  error
	confirms   []bool // what each question the code asked was answered
	calls      []string
}

func (f *fake) Build(s tui.Session) (build.Result, error) {
	for _, l := range f.say {
		s.Say(l)
	}
	if s.Confirm("anything?") {
		return build.Result{}, errors.New("the app must not confirm")
	}
	return f.buildRes, f.buildErr
}

func (f *fake) Launch(s tui.Session) (game.LaunchResult, error) {
	for _, l := range f.say {
		s.Say(l)
	}
	return f.launchRes, nil
}
func (f *fake) Setup() []setup.Step { return f.steps }
func (f *fake) Checks() ([]doctor.Check, int, error) {
	return f.checks, 0, nil
}

func newApp(t *testing.T) (*App, repo, *fake) {
	t.Helper()
	r := newRepo(t)
	f := &fake{Real: NewReal(r.p)}
	return New(f), r, f
}

func TestListModsShape(t *testing.T) {
	a, _, _ := newApp(t)
	list, err := a.ListMods()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "gig_money" || list[1].ID != "plain" {
		t.Fatalf("mods = %+v", list)
	}
	m := list[0]
	if m.Title != "Gig payouts" || m.Summary != "{value} money from gigs" || !m.Enabled || len(m.About) != 2 {
		t.Errorf("mod = %+v", m)
	}
	if list[1].Enabled || list[1].Settings == nil || len(list[1].About) != 0 {
		t.Errorf("plain mod = %+v", list[1])
	}
	s := m.Settings[0]
	if s.Key != "multiplier" || s.Type != "float" || s.Unit != "×" || s.Step != 0.25 || *s.Min != 1 || *s.Max != 10 {
		t.Errorf("setting = %+v", s)
	}
	if len(s.Ranges) != 2 || *s.Ranges[0].UpTo != 2 || s.Ranges[1].UpTo != nil {
		t.Errorf("ranges = %+v", s.Ranges)
	}
	if m.Values["multiplier"] != 2.0 {
		t.Errorf("values = %v", m.Values)
	}
	// The page reads this as JSON: the open-ended range has no up_to key.
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `{"tone":"extreme","text":"Wild."}`) {
		t.Errorf("json = %s", raw)
	}
}

func TestSetValueRoundsClampsAndPersists(t *testing.T) {
	a, r, _ := newApp(t)
	got, err := a.SetValue("gig_money", "multiplier", 3.3333)
	if err != nil {
		t.Fatal(err)
	}
	if got.Value != 3.33 || got.Summary != "3.33× money from gigs" {
		t.Errorf("result = %+v", got)
	}
	got, err = a.SetValue("gig_money", "multiplier", 99.0)
	if err != nil || got.Value != 10.0 {
		t.Fatalf("clamp high: %+v %v", got, err)
	}
	got, err = a.SetValue("gig_money", "multiplier", -4.0)
	if err != nil || got.Value != 1.0 {
		t.Fatalf("clamp low: %+v %v", got, err)
	}
	got, err = a.SetValue("gig_money", "tier", 3.6)
	if err != nil || got.Value != int64(4) {
		t.Fatalf("int: %+v %v", got, err)
	}
	// On disk, in the file the terminal app reads.
	vals, err := mods.LoadValues(r.p.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if vals["gig_money"]["multiplier"] != 1.0 || vals["gig_money"]["tier"] != 4.0 {
		t.Errorf("settings.json = %v", vals)
	}
}

// The app writes through tui.Real, the same Backend the terminal app uses, so
// a value set here lands in the same settings.json and leaves the same line in
// the action log as a change made in the terminal.
func TestWritesGoThroughTheTerminalBackend(t *testing.T) {
	a, r, _ := newApp(t)
	if _, err := a.SetValue("gig_money", "multiplier", 4.1); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(r.p.ToolLog)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "mods set gig_money multiplier") {
		t.Errorf("action log = %q", log)
	}
	vals, _ := mods.LoadValues(r.p.SettingsFile)
	if vals["gig_money"]["multiplier"] != 4.1 {
		t.Errorf("settings.json = %v", vals)
	}
}

func TestSetValueErrors(t *testing.T) {
	a, _, _ := newApp(t)
	if _, err := a.SetValue("nope", "multiplier", 2); err == nil || !strings.Contains(err.Error(), `no mod named "nope"`) {
		t.Errorf("unknown mod: %v", err)
	}
	if _, err := a.SetValue("gig_money", "nope", 2); err == nil || !strings.Contains(err.Error(), `no setting "nope"`) {
		t.Errorf("unknown setting: %v", err)
	}
}

func TestResetValue(t *testing.T) {
	a, r, _ := newApp(t)
	if _, err := a.SetValue("gig_money", "multiplier", 7.0); err != nil {
		t.Fatal(err)
	}
	got, err := a.ResetValue("gig_money", "multiplier")
	if err != nil {
		t.Fatal(err)
	}
	if got.Value != 2.0 || got.Summary != "2.0× money from gigs" {
		t.Errorf("result = %+v", got)
	}
	vals, _ := mods.LoadValues(r.p.SettingsFile)
	if _, kept := vals["gig_money"]["multiplier"]; kept {
		t.Errorf("settings.json still has the value: %v", vals)
	}
}

func TestSetEnabledPersists(t *testing.T) {
	a, r, _ := newApp(t)
	if err := a.SetEnabled("plain", true); err != nil {
		t.Fatal(err)
	}
	if err := a.SetEnabled("gig_money", false); err != nil {
		t.Fatal(err)
	}
	cat, err := mods.Discover(r.p.ModsDir, r.p.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !cat.Mods[1].Enabled || cat.Mods[0].Enabled {
		t.Errorf("enabled = %v %v", cat.Mods[0].Enabled, cat.Mods[1].Enabled)
	}
	if err := a.SetEnabled("missing", true); err == nil {
		t.Error("enabling a missing mod must fail")
	}
}

func TestStatusPendingFlips(t *testing.T) {
	a, r, _ := newApp(t)

	st, err := a.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.BuildState != BuildNever || st.BuildOK || st.ModsOn != 1 || st.ModsTotal != 2 || st.Game != "unknown" {
		t.Errorf("fresh = %+v", st)
	}

	r.recordBuild(t)
	if st, _ = a.Status(); st.BuildState != BuildOK || !st.BuildOK || st.LastBuild == "" {
		t.Errorf("after build = %+v", st)
	}

	if _, err := a.SetValue("gig_money", "multiplier", 5.0); err != nil {
		t.Fatal(err)
	}
	if st, _ = a.Status(); st.BuildState != BuildPending || st.BuildOK {
		t.Errorf("after value change = %+v", st)
	}

	r.recordBuild(t) // the next build picks the change up
	if st, _ = a.Status(); st.BuildState != BuildOK {
		t.Errorf("after rebuild = %+v", st)
	}

	if err := a.SetEnabled("plain", true); err != nil {
		t.Fatal(err)
	}
	if st, _ = a.Status(); st.BuildState != BuildPending || st.ModsOn != 2 {
		t.Errorf("after toggle = %+v", st)
	}

	// A failed last build shows as failed, not pending.
	failed := state.Empty()
	failed.SetLastBuild(&state.Build{Time: "2026-11-29T11:00:00Z", Result: "failed"})
	if err := failed.Save(r.p.StateFile); err != nil {
		t.Fatal(err)
	}
	if st, _ = a.Status(); st.BuildState != BuildFailed {
		t.Errorf("after failed build = %+v", st)
	}
}

func TestBuildResults(t *testing.T) {
	a, _, f := newApp(t)
	zero, two := 0, 2
	var events []string
	a.Emit = func(event string, data ...any) { events = append(events, event+":"+data[0].(string)) }

	f.say = []string{"Compiling 1 file"}
	f.buildRes = build.Result{Status: "ok", Warnings: &two, Enabled: []string{"gig_money"}}
	got, err := a.Build()
	if err != nil {
		t.Fatal(err)
	}
	if !got.OK || got.Line != "Build done. 1 mod slotted, 2 warnings." || got.Warnings != 2 || got.Error != "" {
		t.Errorf("ok = %+v", got)
	}
	if len(events) != 1 || events[0] != "build:line:Compiling 1 file" || len(got.Output) != 1 {
		t.Errorf("events = %v, output = %v", events, got.Output)
	}

	f.buildRes = build.Result{Status: "skipped", Warnings: &zero, Enabled: []string{"a", "b"}}
	if got, _ = a.Build(); !got.OK || !got.Skipped || got.Line != "Nothing changed. 2 mods already slotted." {
		t.Errorf("skipped = %+v", got)
	}

	f.say = []string{"[ERROR - x] bad token"}
	f.buildRes = build.Result{Status: "failed", Errors: &two, LogPath: "/tmp/b.log"}
	got, err = a.Build()
	if err != nil {
		t.Fatal(err)
	}
	want := "The build failed with 2 errors. [ERROR - x] bad token Log: /tmp/b.log"
	if got.OK || got.Error != want {
		t.Errorf("failed = %+v, want error %q", got, want)
	}

	f.buildErr = errors.New("scc is missing")
	if _, err := a.Build(); err == nil || err.Error() != "scc is missing" {
		t.Errorf("build error = %v", err)
	}
}

func TestLaunch(t *testing.T) {
	a, _, f := newApp(t)
	zero := 0
	f.launchRes = game.LaunchResult{Built: true, Build: build.Result{Status: "skipped", Warnings: &zero, Enabled: []string{"a"}}}
	got, err := a.Launch()
	if err != nil || !got.OK || !got.Launched || !strings.HasSuffix(got.Line, "Starting the game through Steam.") {
		t.Errorf("launch = %+v %v", got, err)
	}
	f.launchRes = game.LaunchResult{Failed: true, Build: build.Result{Status: "failed"}}
	if got, _ = a.Launch(); got.OK || got.Launched || got.Error == "" {
		t.Errorf("failed launch = %+v", got)
	}
}

func TestBuildRefusesToRunTwice(t *testing.T) {
	a, _, _ := newApp(t)
	if _, err := a.begin(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Build(); !errors.Is(err, ErrBusy) {
		t.Errorf("err = %v", err)
	}
	if _, err := a.Launch(); !errors.Is(err, ErrBusy) {
		t.Errorf("err = %v", err)
	}
	a.end()
}

func TestSetupAndDoctorAreMapped(t *testing.T) {
	a, _, f := newApp(t)
	f.steps = []setup.Step{
		{Key: "game", Title: "Game found", State: setup.Done, Detail: "ok"},
		{Key: setup.LaunchKey, Title: "Skip", State: setup.Needed, Todo: []string{"a"}, Action: "copy_launch_option"},
		{Key: "x", Title: "X", State: setup.Blocked},
		{Key: "y", Title: "Y", State: setup.Unknown},
	}
	got := a.SetupSteps()
	states := []string{got[0].State, got[1].State, got[2].State, got[3].State}
	if strings.Join(states, ",") != "done,needed,blocked,unknown" || got[1].Copy != setup.LaunchOption || got[0].Copy != "" {
		t.Errorf("steps = %+v", got)
	}
	f.checks = []doctor.Check{
		{Status: "PASS", Label: "A"}, {Status: "WARN", Label: "B"}, {Status: "FAIL", Label: "C"}, {Status: "INFO", Label: "D"},
	}
	checks, err := a.DoctorChecks()
	if err != nil {
		t.Fatal(err)
	}
	var cs []string
	for _, c := range checks {
		cs = append(cs, c.State)
	}
	if strings.Join(cs, ",") != "ok,warn,fail,info" {
		t.Errorf("checks = %v", cs)
	}
}

func TestLogLinesReadsNewestBuildLog(t *testing.T) {
	a, r, _ := newApp(t)
	if got := a.LogLines(); len(got) != 0 {
		t.Fatalf("no log yet, got %v", got)
	}
	if err := os.MkdirAll(r.p.LogsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	log := "[INFO - t] Running REDscript 1.2.3\nplain line\n[WARN - t] careful\n"
	if err := os.WriteFile(filepath.Join(r.p.LogsDir, "build-20261129.log"), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	got := a.LogLines()
	if len(got) != 3 || got[0].Level != "info" || got[1].Level != "" || got[2].Level != "warn" {
		t.Errorf("lines = %+v", got)
	}
	r.recordBuild(t)
	if st, _ := a.Status(); st.Redscript != "1.2.3" {
		t.Errorf("redscript = %q", st.Redscript)
	}
}

// RevealPath is faked so no test opens Finder.
func (f *fake) RevealPath(path string) error {
	f.calls = append(f.calls, "reveal "+path)
	return nil
}

func TestRevealUnplacedOnlyShowsListedPaths(t *testing.T) {
	a, _, f := newApp(t)
	f.checks = []doctor.Check{{
		Status: "WARN", Label: doctor.UnplacedLabel, Detail: "1 file or folder",
		Extra: []string{"r6/scripts/loose.reds"}, Paths: []string{"/game/r6/scripts/loose.reds"},
	}}
	info, err := a.DoctorChecks()
	if err != nil {
		t.Fatal(err)
	}
	if len(info) != 1 || len(info[0].Files) != 1 || info[0].Files[0].Path != "/game/r6/scripts/loose.reds" {
		t.Fatalf("files = %+v", info)
	}
	if err := a.RevealUnplaced("/game/r6/scripts/loose.reds"); err != nil {
		t.Fatal(err)
	}
	if err := a.RevealUnplaced("/etc/passwd"); err == nil {
		t.Fatal("a path the check does not list was revealed")
	}
	if len(f.calls) != 1 || f.calls[0] != "reveal /game/r6/scripts/loose.reds" {
		t.Fatalf("calls = %q", f.calls)
	}
}

func TestArchiveHealthReadsDownloadedArchives(t *testing.T) {
	a, r, _ := newApp(t)
	dl := filepath.Join(filepath.Dir(r.p.Repo), "dl")
	good, err := os.ReadFile(filepath.Join("..", "archive", "testdata", "sample.archive"))
	if err != nil {
		t.Fatal(err)
	}
	zipPath := downloadZip(t, dl, "Arch Mod-40-1-0-1700000002.zip", map[string]string{
		"archive/pc/mod/good.archive": string(good),
		"archive/pc/mod/bad.archive":  "not an archive at all",
	})
	r.recordBuild(t)
	if _, err := a.InstallDownload(zipPath); err != nil {
		t.Fatalf("install: %v", err)
	}
	if _, err := a.ArchiveHealth("nope"); err == nil {
		t.Fatal("an unknown mod has no archive health")
	}
	got, err := a.ArchiveHealth("arch-mod")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]ArchiveHealth{}
	for _, h := range got {
		byName[h.Name] = h
	}
	if g := byName["good.archive"]; g.Resources == 0 || !g.CRCOK {
		t.Errorf("good.archive = %+v", g)
	}
	if b := byName["bad.archive"]; b.Resources != 0 || b.CRCOK {
		t.Errorf("bad.archive = %+v", b)
	}
	if len(got) != 2 {
		t.Errorf("health = %+v", got)
	}
}
