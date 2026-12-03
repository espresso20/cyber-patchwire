package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// okCompiler stands in for scc. It succeeds unless a .reds file says BROKEN.
type okCompiler struct{}

func (okCompiler) Compile(_, root string, _ time.Duration) (build.CompileOutput, error) {
	var out strings.Builder
	broken := false
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			if data, _ := os.ReadFile(p); strings.Contains(string(data), "BROKEN") {
				broken = true
				out.WriteString("[ERROR] " + p + ":1:1: broken\n")
			}
		}
		return nil
	})
	if broken {
		out.WriteString("Completed with 0 warnings and 1 errors\n")
		return build.CompileOutput{Output: out.String(), ExitCode: 1}, nil
	}
	out.WriteString("Compilation successful\nCompleted with 0 warnings and 0 errors\n")
	return build.CompileOutput{Output: out.String()}, nil
}

type recordingOpener struct{ urls []string }

func (r *recordingOpener) Open(url string) error {
	r.urls = append(r.urls, url)
	return nil
}

type harness struct {
	t      *testing.T
	app    *App
	out    *bytes.Buffer
	errBuf *bytes.Buffer
	opener *recordingOpener
	p      config.Paths
}

func newHarness(t *testing.T, input string) *harness {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	game := filepath.Join(root, "game")
	scc := filepath.Join(game, "engine", "tools", "scc")
	p := config.Build(repo, game, scc, filepath.Join(root, "ud"), filepath.Join(root, "crash"))
	for _, d := range []string{p.ModsDir, p.ScriptsRoot, filepath.Dir(p.ScriptCache), filepath.Dir(scc), filepath.Dir(p.InfoPlist)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, scc, "fake")
	if err := os.Chmod(scc, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, p.InfoPlist, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>2.5.0</string></dict></plist>
`)
	write(t, p.ScriptCache, "stock")
	write(t, filepath.Join(p.ModsDir, "gig_money", "gig_money.reds"), "module PatchWire.GigMoney\n")
	write(t, filepath.Join(p.ModsDir, "gig_money", "mod.json"), `{
  "title": "Gig Money",
  "summary": "Pays {value} times the usual",
  "description": "Doubles money",
  "enabled": true,
  "settings": {
    "multiplier": {"type": "float", "default": 2.0, "min": 1.0, "max": 10.0, "label": "Money multiplier", "unit": "x"}
  }
}`)
	write(t, filepath.Join(p.ModsDir, "hello", "hello.reds"), "module PatchWire.Hello\n")
	write(t, filepath.Join(p.ModsDir, "hello", "mod.json"), `{"description": "Smoke test", "enabled": false}`)

	out := &bytes.Buffer{}
	errBuf := &bytes.Buffer{}
	op := &recordingOpener{}
	app := &App{
		Paths:    p,
		In:       bufio.NewReader(strings.NewReader(input)),
		Out:      out,
		Err:      errBuf,
		Compiler: okCompiler{},
		Opener:   op,
		Getenv:   func(string) string { return "" },
	}
	return &harness{t: t, app: app, out: out, errBuf: errBuf, opener: op, p: p}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run executes args and returns the exit code and the stdout and stderr text.
func (h *harness) run(args ...string) (int, string, string) {
	h.out.Reset()
	h.errBuf.Reset()
	code := h.app.Run(args)
	return code, h.out.String(), h.errBuf.String()
}

func TestModsListFormat(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("mods", "list")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "NAME       TITLE      SUMMARY                    STATE  DESCRIPTION\n" +
		"---------  ---------  -------------------------  -----  -------------\n" +
		"gig_money  Gig Money  Pays 2.0x times the usual  [x]    Doubles money\n" +
		"hello      hello      Smoke test                 [ ]    Smoke test\n"
	if out != want {
		t.Fatalf("output:\n%q\nwant:\n%q", out, want)
	}
}

func TestModsListShowsTitleAndSummary(t *testing.T) {
	h := newHarness(t, "")
	_, out, _ := h.run("mods", "list")
	if !strings.Contains(out, "Gig Money") || !strings.Contains(out, "Pays 2.0x times the usual") {
		t.Fatalf("output: %s", out)
	}
}

func TestModsListReportsInvalidFolders(t *testing.T) {
	h := newHarness(t, "")
	write(t, filepath.Join(h.p.ModsDir, "Bad Name", "x.reds"), "")
	_, out, _ := h.run("mods", "list")
	if !strings.Contains(out, "INVALID") || !strings.Contains(out, "name does not match") || !strings.Contains(out, "(skipped)") {
		t.Fatalf("output: %s", out)
	}
}

func TestEnableDisableWritesModJSONAndKeepsSettings(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("mods", "disable", "gig_money")
	if code != 0 || !strings.Contains(out, "Mod 'gig_money' disabled.") {
		t.Fatalf("exit %d, output %q", code, out)
	}
	data, err := os.ReadFile(filepath.Join(h.p.ModsDir, "gig_money", "mod.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["enabled"] != false || doc["settings"] == nil {
		t.Fatalf("mod.json after disable: %s", data)
	}
}

func TestNewModPromptsWhenArgsMissing(t *testing.T) {
	h := newHarness(t, "fresh-mod\nA new mod\n")
	code, out, _ := h.run("mods", "new")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out, "Mod name") || !strings.Contains(out, "Created ") {
		t.Fatalf("output: %s", out)
	}
	if _, err := os.Stat(filepath.Join(h.p.ModsDir, "fresh-mod", "fresh-mod.reds")); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsListsValueDefaultAndRange(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("mods", "settings", "gig_money")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	want := "multiplier       Money multiplier         value 2.0x   default 2.0   step 0.1   unit x   range 1.0 to 10.0\n"
	if out != want {
		t.Fatalf("output %q, want %q", out, want)
	}
}

func TestSetValidatesAndWrites(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("mods", "set", "gig_money", "multiplier", "4")
	if code != 0 || !strings.Contains(out, "Set gig_money.multiplier to 4.0.") {
		t.Fatalf("exit %d, output %q", code, out)
	}
	_, out, _ = h.run("mods", "settings", "gig_money")
	if !strings.Contains(out, "value 4.0") {
		t.Fatalf("value not applied: %s", out)
	}

	code, _, errOut := h.run("mods", "set", "gig_money", "multiplier", "11")
	if code != 1 || !strings.Contains(errOut, "between 1.0 and 10.0") {
		t.Fatalf("out-of-range accepted: exit %d, err %q", code, errOut)
	}
	code, _, errOut = h.run("mods", "set", "gig_money", "nope", "1")
	if code != 1 || !strings.Contains(errOut, "has no setting") {
		t.Fatalf("unknown key: exit %d, err %q", code, errOut)
	}
	code, _, errOut = h.run("mods", "set", "hello", "multiplier", "1")
	if code != 1 || !strings.Contains(errOut, "has no setting 'multiplier'") {
		t.Fatalf("hello has no settings: exit %d, err %q", code, errOut)
	}
}

func TestUnknownModIsAnError(t *testing.T) {
	h := newHarness(t, "")
	code, _, errOut := h.run("mods", "show", "missing")
	if code != 1 || !strings.Contains(errOut, "Error: no mod named 'missing'") {
		t.Fatalf("exit %d, err %q", code, errOut)
	}
}

func TestBuildAndStatusRun(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("build")
	if code != 0 || !strings.Contains(out, "Build preem.") {
		t.Fatalf("build exit %d, output %s", code, out)
	}
	code, out, _ = h.run("status")
	if code != 0 || !strings.Contains(out, "Last build") || !strings.Contains(out, "ok at") {
		t.Fatalf("status exit %d, output %s", code, out)
	}
}

func TestFailedBuildExitsOne(t *testing.T) {
	h := newHarness(t, "")
	write(t, filepath.Join(h.p.ModsDir, "gig_money", "gig_money.reds"), "BROKEN\n")
	code, out, _ := h.run("build")
	if code != 1 || !strings.Contains(out, "Errors in mod 'gig_money'") {
		t.Fatalf("exit %d, output %s", code, out)
	}
}

func TestLaunchOpensSteamURL(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("launch")
	if code != 0 {
		t.Fatalf("exit %d, output %s", code, out)
	}
	if len(h.opener.urls) != 1 || h.opener.urls[0] != "steam://rungameid/1091500" {
		t.Fatalf("opened %v", h.opener.urls)
	}
	if !strings.Contains(out, "If the game crashes, run: patchwire doctor crash") {
		t.Fatalf("missing crash hint: %s", out)
	}
}

func TestResetCancelledByDefault(t *testing.T) {
	h := newHarness(t, "n\n")
	code, out, _ := h.run("reset")
	if code != 0 || !strings.Contains(out, "Reset cancelled.") {
		t.Fatalf("exit %d, output %s", code, out)
	}
}

// cliRunner stands in for xattr, pgrep and log show.
type cliRunner struct{ quarantined bool }

func (r cliRunner) Run(argv []string, _ time.Duration) (int, string, string) {
	switch argv[0] {
	case "xattr":
		if r.quarantined {
			return 0, "", ""
		}
		return 1, "", "No such xattr"
	case "pgrep":
		return 0, "", ""
	}
	return 127, "", "not faked"
}

func TestDoctorWithoutActionPrintsUsageAndExits2(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("doctor")
	if code != 2 || out != "usage: patchwire doctor {check,logs,crash,safe,bisect}\n" {
		t.Fatalf("exit %d, output %q", code, out)
	}
}

func TestDoctorCheckRunsAndExitsOneOnFail(t *testing.T) {
	h := newHarness(t, "")
	h.app.Runner = cliRunner{}
	h.app.SteamUserdata = filepath.Join(t.TempDir(), "userdata")
	code, out, _ := h.run("doctor", "check")
	// The harness has no stock backup, so the check fails and exits 1.
	if code != 1 || !strings.Contains(out, "[FAIL]  stock backup") || !strings.Contains(out, "missing: ") {
		t.Fatalf("exit %d, output %q", code, out)
	}
	if !strings.Contains(out, "[ OK ]  quarantine") || !strings.Contains(out, "not set on scc") {
		t.Errorf("quarantine line missing from %q", out)
	}
}

func TestDoctorBisectAbortWithoutSession(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("doctor", "bisect", "--abort")
	if code != 0 || out != "No bisect session in progress.\n" {
		t.Fatalf("exit %d, output %q", code, out)
	}
}

func TestDoctorBisectNeedsTwoEnabledMods(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("doctor", "bisect")
	if code != 1 || out != "Bisect needs at least 2 enabled mods. Enabled now: 1.\n" {
		t.Fatalf("exit %d, output %q", code, out)
	}
}

func TestDoctorAbortFlagOnlyOnBisect(t *testing.T) {
	h := newHarness(t, "")
	if code, _, _ := h.run("doctor", "check", "--abort"); code == 0 {
		t.Error("check accepted --abort")
	}
}

func TestPreflightErrorExitsTwo(t *testing.T) {
	h := newHarness(t, "")
	if err := os.Chmod(h.p.SCC, 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := h.run("build")
	if code != 2 || !strings.Contains(errOut, "Missing: scc is not executable") {
		t.Fatalf("exit %d, err %q", code, errOut)
	}
}

// notRunning answers pgrep with "no match", so the uninstall is not refused.
type notRunning struct{}

func (notRunning) Run([]string, time.Duration) (int, string, string) {
	return 1, "", ""
}

// uninstallHarness adds a stock backup, so the restore has a source.
func uninstallHarness(t *testing.T, input string) *harness {
	h := newHarness(t, input)
	h.app.Runner = notRunning{}
	write(t, h.p.StockBackup, "stock")
	write(t, filepath.Join(h.p.Repo, "config.local.json"), `{"game_dir": "/g"}`)
	return h
}

func TestResetUninstallYesRemovesToolFilesAndKeepsMods(t *testing.T) {
	h := uninstallHarness(t, "")
	code, out, errOut := h.run("reset", "--uninstall", "--yes")
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	if !strings.Contains(out, "Restore the stock cache at ") || !strings.Contains(out, "Uninstalled. The game is back to stock.") {
		t.Fatalf("output: %s", out)
	}
	if _, err := os.Stat(h.p.StockBackup); !os.IsNotExist(err) {
		t.Error("stock backup still exists")
	}
	if _, err := os.Stat(filepath.Join(h.p.ModsDir, "hello", "hello.reds")); err != nil {
		t.Error("mods were removed")
	}
}

func TestResetUninstallCancelExitsZeroAndChangesNothing(t *testing.T) {
	h := uninstallHarness(t, "n\n")
	code, out, _ := h.run("reset", "--uninstall")
	if code != 0 || !strings.Contains(out, "Uninstall cancelled.") {
		t.Fatalf("exit %d, output %s", code, out)
	}
	if _, err := os.Stat(h.p.StockBackup); err != nil {
		t.Error("stock backup was removed on cancel")
	}
}

func TestResetUninstallRefusedWhileGameRunsExitsOne(t *testing.T) {
	h := uninstallHarness(t, "")
	h.app.Runner = cliRunner{}
	code, _, errOut := h.run("reset", "--uninstall", "--yes")
	if code != 1 || !strings.Contains(errOut, "Quit the game first.") {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
}

func TestResetYesNeedsUninstall(t *testing.T) {
	h := uninstallHarness(t, "")
	code, _, errOut := h.run("reset", "--yes")
	if code != 1 || !strings.Contains(errOut, "--yes needs --uninstall") {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
}

func (h *harness) fakeSaves() {
	write(h.t, filepath.Join(h.p.SavesDir, "ManualSave-1", "sav.dat"), "one")
	write(h.t, filepath.Join(h.p.SavesDir, "AutoSave-0", "sav.dat"), "two")
}

func TestBuildBacksUpSavesFirstAndSkipsWhenUnchanged(t *testing.T) {
	h := newHarness(t, "")
	h.fakeSaves()
	code, out, _ := h.run("build")
	if code != 0 || !strings.Contains(out, "Backed up 2 saves (") {
		t.Fatalf("exit %d, output %s", code, out)
	}
	code, out, _ = h.run("build", "--force")
	if code != 0 || !strings.Contains(out, "Saves unchanged since the last backup.") {
		t.Fatalf("exit %d, output %s", code, out)
	}
}

func TestBuildWithoutSavesSaysSo(t *testing.T) {
	h := newHarness(t, "")
	_, out, _ := h.run("build")
	if !strings.Contains(out, "No saves to back up.") {
		t.Fatalf("output %s", out)
	}
}

func TestBuildStopsWhenSaveBackupFails(t *testing.T) {
	h := newHarness(t, "")
	h.fakeSaves()
	write(h.t, h.p.SaveBackupsDir, "a file where the folder should be")
	code, out, errOut := h.run("build")
	if code != 1 || !strings.Contains(errOut, "The build was stopped") || strings.Contains(out, "Build preem.") {
		t.Fatalf("exit %d, out %s, err %s", code, out, errOut)
	}
}

func TestBuildSkipsSavesWhenSettingIsOff(t *testing.T) {
	h := newHarness(t, "")
	h.fakeSaves()
	h.app.Paths.BackupSavesBeforeBuild = false
	code, out, _ := h.run("build")
	if code != 0 || strings.Contains(out, "saves") && strings.Contains(out, "Backed up") {
		t.Fatalf("exit %d, output %s", code, out)
	}
	if _, err := os.Stat(h.p.SaveBackupsDir); err == nil {
		t.Fatal("a backup was made with the setting off")
	}
}

func TestModsChangedListsEditedPlayerMods(t *testing.T) {
	h := newHarness(t, "")
	dir := filepath.Join(h.p.ModsDir, "mine")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mine.reds"), []byte("// mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mod.json"), []byte(`{"description": "mine", "enabled": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st := state.Empty()
	st.SetPlayerHashes(map[string]string{"mine": "an old hash"})
	if err := st.Save(h.p.StateFile); err != nil {
		t.Fatal(err)
	}
	code, out, _ := h.run("mods", "changed")
	if code != 0 || !strings.Contains(out, "Changed since the last build:") || !strings.Contains(out, "  mine") {
		t.Fatalf("exit %d, output %s", code, out)
	}

	cat, err := importer.Discover(h.p)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range cat.Mods {
		if m.Name == "mine" {
			st.SetPlayerHashes(map[string]string{"mine": m.SHA256})
		}
	}
	if err := st.Save(h.p.StateFile); err != nil {
		t.Fatal(err)
	}
	code, out, _ = h.run("mods", "changed")
	if code != 0 || !strings.Contains(out, "No mod you made has changed since the last build.") {
		t.Fatalf("after recording: exit %d, output %s", code, out)
	}
}

func TestModNoteAndTagCommands(t *testing.T) {
	h := newHarness(t, "")
	write(t, filepath.Join(h.p.ModsDir, "plain", "mod.json"), `{"description": "plain", "enabled": true}`)
	write(t, filepath.Join(h.p.ModsDir, "plain", "plain.reds"), "// plain")

	if code, out, _ := h.run("mods", "note", "plain", "keep", "this", "one"); code != 0 || !strings.Contains(out, "Note saved on 'plain'.") {
		t.Fatalf("set note: exit %d, output %s", code, out)
	}
	if code, out, _ := h.run("mods", "note", "plain"); code != 0 || strings.TrimSpace(out) != "keep this one" {
		t.Fatalf("show note: exit %d, output %q", code, out)
	}
	if code, out, _ := h.run("mods", "tag", "plain", "add", "Night Time"); code != 0 || !strings.Contains(out, "Tags on 'plain': night time.") {
		t.Fatalf("add tag: exit %d, output %s", code, out)
	}
	if code, out, _ := h.run("mods", "tag", "plain", "add", "quiet"); code != 0 || !strings.Contains(out, "night time, quiet.") {
		t.Fatalf("second tag: exit %d, output %s", code, out)
	}
	if code, out, _ := h.run("mods", "tag", "plain"); code != 0 || strings.TrimSpace(out) != "night time, quiet" {
		t.Fatalf("list tags: exit %d, output %q", code, out)
	}
	if code, out, _ := h.run("mods", "tag", "plain", "remove", "night time"); code != 0 || !strings.Contains(out, "Tags on 'plain': quiet.") {
		t.Fatalf("remove tag: exit %d, output %s", code, out)
	}
	if code, _, _ := h.run("mods", "tag", "plain", "add", "bad_tag"); code == 0 {
		t.Fatal("a tag with an underscore was accepted")
	}
	if code, _, _ := h.run("mods", "tag", "plain", "sideways", "x"); code == 0 {
		t.Fatal("a verb other than add or remove was accepted")
	}
	if code, _, _ := h.run("mods", "note", "nobody", "hi"); code == 0 {
		t.Fatal("a note on an unknown mod was accepted")
	}
	if code, out, _ := h.run("mods", "note", "plain", ""); code != 0 || !strings.Contains(out, "Note cleared on 'plain'.") {
		t.Fatalf("clear note: exit %d, output %s", code, out)
	}
}

func TestBuildPrintsWhatChanged(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("build")
	if code != 0 || !strings.Contains(out, "First build. 1 mod enabled.") {
		t.Fatalf("first build: exit %d, output %s", code, out)
	}
	write(t, filepath.Join(h.p.ModsDir, "plain", "mod.json"), `{"description": "plain", "enabled": true}`)
	write(t, filepath.Join(h.p.ModsDir, "plain", "plain.reds"), "// plain")
	code, out, _ = h.run("build")
	if code != 0 || !strings.Contains(out, "Added plain.") {
		t.Fatalf("second build: exit %d, output %s", code, out)
	}
}
