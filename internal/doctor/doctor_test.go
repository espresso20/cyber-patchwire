package doctor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"howett.net/plist"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// fakeRunner replaces xattr, pgrep and log show and records every call.
type fakeRunner struct {
	xattr, pgrep, log struct {
		code   int
		stdout string
		stderr string
	}
	calls [][]string
}

func (f *fakeRunner) Run(argv []string, _ time.Duration) (int, string, string) {
	f.calls = append(f.calls, append([]string(nil), argv...))
	switch argv[0] {
	case "xattr":
		return f.xattr.code, f.xattr.stdout, f.xattr.stderr
	case "pgrep":
		return f.pgrep.code, f.pgrep.stdout, f.pgrep.stderr
	case "log":
		return f.log.code, f.log.stdout, f.log.stderr
	}
	return 127, "", "unknown command " + argv[0]
}

// fakeCompiler stands in for scc. It writes a marker plus the scripts to the
// cache, as the build tests do.
type fakeCompiler struct {
	cache string
	calls int
}

func (f *fakeCompiler) Compile(_ string, root string, _ time.Duration) (build.CompileOutput, error) {
	f.calls++
	var reds []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, _ error) error {
		if d != nil && !d.IsDir() && strings.HasSuffix(p, ".reds") {
			reds = append(reds, p)
		}
		return nil
	})
	var body strings.Builder
	for _, p := range reds {
		data, _ := os.ReadFile(p)
		body.Write(data)
	}
	if err := os.WriteFile(f.cache, []byte("BUILT\n"+body.String()), 0o644); err != nil { //nolint:gosec // test file
		return build.CompileOutput{}, err
	}
	return build.CompileOutput{Output: "Compilation successful\nCompleted with 0 warnings and 0 errors\n"}, nil
}

type testGame struct {
	t    *testing.T
	p    config.Paths
	root string
}

func newTestGame(t *testing.T) *testGame {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	game := filepath.Join(root, "game")
	g := &testGame{t: t, root: root}
	for _, d := range []string{
		filepath.Join(repo, "mods"),
		filepath.Join(game, "r6", "scripts"),
		filepath.Join(game, "r6", "cache"),
		filepath.Join(game, "engine", "tools"),
		filepath.Join(game, "Cyberpunk2077.app", "Contents"),
		filepath.Join(repo, "backups"),
	} {
		mustMkdir(t, d)
	}
	g.p = config.Build(repo, game, filepath.Join(game, "engine", "tools", "scc"), filepath.Join(root, "user"), filepath.Join(root, "crash"))
	mustWrite(t, g.p.SCC, "fake scc")
	mustChmod(t, g.p.SCC, 0o755)
	mustWrite(t, g.p.Dylib, "fake dylib")
	g.setVersion("2.5.0")
	mustWrite(t, g.p.ScriptCache, "STOCK-CACHE\n")
	mustWrite(t, g.p.StockBackup, "STOCK-CACHE\n")
	return g
}

func (g *testGame) setVersion(v string) {
	g.t.Helper()
	data, err := plist.Marshal(map[string]any{"CFBundleShortVersionString": v}, plist.XMLFormat)
	if err != nil {
		g.t.Fatal(err)
	}
	mustWrite(g.t, g.p.InfoPlist, string(data))
}

// addMod writes mods/<name>/ with one script and a mod.json.
func (g *testGame) addMod(name string, enabled bool) {
	g.t.Helper()
	dir := filepath.Join(g.p.ModsDir, name)
	mustMkdir(g.t, dir)
	mustWrite(g.t, filepath.Join(dir, "main.reds"), "// "+name+"\n")
	data, _ := json.Marshal(map[string]any{"description": "test mod " + name, "enabled": enabled})
	mustWrite(g.t, filepath.Join(dir, "mod.json"), string(data))
}

func (g *testGame) enabledNames() []string {
	g.t.Helper()
	cat, err := mods.Discover(g.p.ModsDir, g.p.SettingsFile)
	if err != nil {
		g.t.Fatal(err)
	}
	var out []string
	for _, m := range cat.Enabled() {
		out = append(out, m.Name)
	}
	return out
}

func (g *testGame) env(input ...string) (Env, *[]string, *fakeRunner, *fakeCompiler) {
	lines := &[]string{}
	run := &fakeRunner{}
	comp := &fakeCompiler{cache: g.p.ScriptCache}
	i := 0
	env := Env{
		Runner:   run,
		Compiler: comp,
		Notify:   func(s string) { *lines = append(*lines, s) },
		Input: func(string) (string, error) {
			if i >= len(input) {
				return "", errors.New("no more input")
			}
			i++
			return input[i-1], nil
		},
		SteamUserdata: filepath.Join(g.root, "userdata"),
		Now:           func() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local) },
	}
	return env, lines, run, comp
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p, body string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(p))
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil { //nolint:gosec // test file
		t.Fatal(err)
	}
}

func mustChmod(t *testing.T, p string, mode fs.FileMode) {
	t.Helper()
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func findCheck(checks []Check, label string) (Check, bool) {
	for _, c := range checks {
		if c.Label == label {
			return c, true
		}
	}
	return Check{}, false
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestQuarantineFailsAndOnlyReadsXattr(t *testing.T) {
	g := newTestGame(t)
	run := &fakeRunner{}
	run.xattr.code = 0
	checks, err := Checks(g.p, run, filepath.Join(g.root, "userdata"))
	if err != nil {
		t.Fatal(err)
	}
	q, ok := findCheck(checks, "quarantine")
	if !ok || q.Status != "FAIL" {
		t.Fatalf("quarantine = %+v", q)
	}
	for _, c := range run.calls {
		if c[0] != "xattr" && c[0] != "pgrep" {
			t.Errorf("unexpected command %v", c)
		}
		if c[0] == "xattr" && len(c) > 2 && c[1] != "-p" {
			t.Errorf("xattr was run with %v, want read only", c)
		}
	}
}

func TestMissingStockBackupFailsAndExitCodeIs1(t *testing.T) {
	g := newTestGame(t)
	if err := os.Remove(g.p.StockBackup); err != nil {
		t.Fatal(err)
	}
	env, lines, run, _ := g.env()
	code, err := RunCheck(g.p, run, env.SteamUserdata, env.Notify)
	if err != nil {
		t.Fatal(err)
	}
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !contains(*lines, "FAIL  stock backup: missing: "+g.p.StockBackup) {
		t.Errorf("lines = %q", *lines)
	}
}

func TestForeignScriptIsListed(t *testing.T) {
	g := newTestGame(t)
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "other", "x.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "a-b.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "a", "b.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "patchwire", "mine.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, ".hidden"), "x")
	checks, err := Checks(g.p, &fakeRunner{}, filepath.Join(g.root, "userdata"))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := findCheck(checks, "foreign scripts")
	want := []string{"a/b.reds", "a-b.reds", "other/x.reds"}
	if c.Status != "WARN" || strings.Join(c.Extra, "|") != strings.Join(want, "|") {
		t.Errorf("foreign scripts = %+v, want %v", c, want)
	}
}

func TestCheckLineFormat(t *testing.T) {
	c := Check{Status: "WARN", Label: "x", Detail: "y", Extra: []string{"item"}}
	got := c.Lines()
	if got[0] != "WARN  x: y" || got[1] != "        item" {
		t.Errorf("lines = %q", got)
	}
}

func TestLaunchOptionsFlagPresentPasses(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "111", "config", "localconfig.vdf"), fixture(t, "localconfig.vdf"))
	status, detail := LaunchOptionsCheck(dir)
	if status != "PASS" || detail != "-skipStartScreen is in the launch options" {
		t.Errorf("got %s %q", status, detail)
	}
}

func TestLaunchOptionsFlagMissingWarnsWithHowTo(t *testing.T) {
	dir := t.TempDir()
	text := `"x" { "apps" { "1091500" { "LaunchOptions" "-noIntro" } } }`
	mustWrite(t, filepath.Join(dir, "111", "config", "localconfig.vdf"), text)
	status, detail := LaunchOptionsCheck(dir)
	if status != "WARN" || !strings.HasPrefix(detail, "-skipStartScreen is not in the launch options. Add -skipStartScreen in Steam") {
		t.Errorf("got %s %q", status, detail)
	}
}

func TestNoLocalConfigIsInfo(t *testing.T) {
	status, detail := LaunchOptionsCheck(filepath.Join(t.TempDir(), "missing"))
	if status != "INFO" || !strings.Contains(detail, "localconfig.vdf not found under") {
		t.Errorf("got %s %q", status, detail)
	}
}

func TestLaunchOptionsFileIsNeverWritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "111", "config", "localconfig.vdf")
	mustWrite(t, path, fixture(t, "localconfig.vdf"))
	before, _ := os.Stat(path)
	LaunchOptionsCheck(dir)
	after, _ := os.Stat(path)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("localconfig.vdf was modified")
	}
}

func TestParseFixtureIPS(t *testing.T) {
	info, err := ParseIPS(filepath.Join("testdata", "Cyberpunk2077-sample.ips"))
	if err != nil {
		t.Fatal(err)
	}
	if info.ExceptionType != "EXC_BAD_ACCESS" || info.Signal != "SIGSEGV" {
		t.Errorf("exception = %q %q", info.ExceptionType, info.Signal)
	}
	if len(info.Frames) == 0 || frameText(info.Frames[0]) != "Cyberpunk2077 +0x18000 RedScript::Dispatch" {
		t.Errorf("top frame = %q", frameText(info.Frames[0]))
	}
}

func TestIPSKeepsTop15Frames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Cyberpunk2077-many.ips")
	var frames []string
	for i := 0; i < 30; i++ {
		frames = append(frames, fmt.Sprintf(`{"imageIndex":0,"imageOffset":%d,"symbol":"f%d"}`, i, i))
	}
	body := `{"usedImages":[{"name":"Cyberpunk2077"}],"threads":[{"frames":[` + strings.Join(frames, ",") + `]}],"faultingThread":0}`
	mustWrite(t, path, `{"app_version":"2.5.0","timestamp":"2026-11-27 01:02:03"}`+"\n"+body+"\n")
	info, err := ParseIPS(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Frames) != TopFrames {
		t.Errorf("frames = %d, want %d", len(info.Frames), TopFrames)
	}
}

func TestIPSHeaderOnlyIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Cyberpunk2077-h.ips")
	mustWrite(t, path, `{"app_version":"2.5.0"}`)
	if _, err := ParseIPS(path); err == nil {
		t.Error("no error for a file with no body")
	}
}

func TestPyJSONMatchesPython(t *testing.T) {
	v, err := decodeJSON(`{"b": [1, 2.5, true, null], "a": "é\"x"}`)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"a": "\u00e9\"x", "b": [1, 2.5, true, null]}`
	if got := pyJSON(v); got != want {
		t.Errorf("pyJSON = %s, want %s", got, want)
	}
}

func TestLogsPrintsLast80Lines(t *testing.T) {
	g := newTestGame(t)
	var b strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	mustWrite(t, filepath.Join(g.p.LogsDir, "build-20261127-010101.log"), b.String())
	env, lines, _, _ := g.env()
	code, err := Logs(g.p, env.Notify)
	if err != nil || code != 0 {
		t.Fatalf("code %d, err %v", code, err)
	}
	if (*lines)[0] != "Last build log: "+filepath.Join(g.p.LogsDir, "build-20261127-010101.log") {
		t.Errorf("first line %q", (*lines)[0])
	}
	if len(*lines) != 81 || (*lines)[1] != "line 20" || (*lines)[80] != "line 99" {
		t.Errorf("got %d lines, first body line %q", len(*lines), (*lines)[1])
	}
}

func TestLogsWithoutBuildLogSaysSo(t *testing.T) {
	g := newTestGame(t)
	env, lines, _, _ := g.env()
	code, _ := Logs(g.p, env.Notify)
	if code != 1 || (*lines)[0] != "No build log found. Run build first." {
		t.Errorf("code %d lines %q", code, *lines)
	}
}

func TestCrashBundleContainsRecentCrashAndSummary(t *testing.T) {
	g := newTestGame(t)
	now := time.Now()
	crashDir := g.p.CrashReports
	mustMkdir(t, crashDir)
	mustWrite(t, filepath.Join(crashDir, "Cyberpunk2077-2026-11-27-010203.ips"), fixture(t, "Cyberpunk2077-sample.ips"))
	old := filepath.Join(crashDir, "Cyberpunk2077-old.ips")
	mustWrite(t, old, fixture(t, "Cyberpunk2077-sample.ips"))
	past := now.Add(-3 * 24 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(crashDir, "Safari-2026.ips"), "not ours")

	env, lines, run, _ := g.env()
	run.log.stdout = "boot\nCyberpunk2077 crashed here\n"
	code, err := Crash(g.p, run, env.SteamUserdata, env.Notify, now)
	if err != nil || code != 0 {
		t.Fatalf("code %d, err %v", code, err)
	}
	bundles, _ := os.ReadDir(g.p.ReportsDir)
	if len(bundles) != 1 {
		t.Fatalf("bundles = %d", len(bundles))
	}
	bundle := filepath.Join(g.p.ReportsDir, bundles[0].Name())
	copied, _ := os.ReadDir(filepath.Join(bundle, "crash-reports"))
	if len(copied) != 1 || copied[0].Name() != "Cyberpunk2077-2026-11-27-010203.ips" {
		t.Errorf("crash copies = %v", copied)
	}
	summary, _ := os.ReadFile(filepath.Join(bundle, "summary.md"))
	for _, want := range []string{
		"EXC_BAD_ACCESS (SIGSEGV)",
		"Cyberpunk2077 +0x18000 RedScript::Dispatch",
		"Crashed: yes. 1 crash report(s)",
	} {
		if !strings.Contains(string(summary), want) {
			t.Errorf("summary lacks %q", want)
		}
	}
	if strings.Contains(string(summary), "old.ips") {
		t.Error("summary includes the old report")
	}
	unified, _ := os.ReadFile(filepath.Join(bundle, "unified.log"))
	if !strings.Contains(string(unified), "crashed here") {
		t.Errorf("unified log = %q", unified)
	}
	var logCall []string
	for _, c := range run.calls {
		if c[0] == "log" {
			logCall = c
		}
	}
	if !contains(logCall, "--start") || !contains(logCall, `process == "Cyberpunk2077"`) {
		t.Errorf("log show call = %v", logCall)
	}
	if !contains(*lines, "Crash report bundle: "+bundle) {
		t.Errorf("lines = %q", *lines)
	}
}

func TestLogShowFailureIsSkippedWithNote(t *testing.T) {
	g := newTestGame(t)
	env, _, run, _ := g.env()
	run.log.code = 1
	run.log.stderr = "permission denied"
	if _, err := Crash(g.p, run, env.SteamUserdata, env.Notify, time.Now()); err != nil {
		t.Fatal(err)
	}
	bundles, _ := os.ReadDir(g.p.ReportsDir)
	bundle := filepath.Join(g.p.ReportsDir, bundles[0].Name())
	if _, err := os.Stat(filepath.Join(bundle, "unified.log")); !errors.Is(err, fs.ErrNotExist) {
		t.Error("unified.log exists after a failed log show")
	}
	summary, _ := os.ReadFile(filepath.Join(bundle, "summary.md"))
	if !strings.Contains(string(summary), "skipped: log show exited 1 (permission denied)") || !strings.Contains(string(summary), "Crashed: no.") {
		t.Errorf("summary = %s", summary)
	}
}

func TestLaunchRecordSetsTheWindow(t *testing.T) {
	g := newTestGame(t)
	now := time.Now()
	crashDir := g.p.CrashReports
	mustWrite(t, filepath.Join(crashDir, "Cyberpunk2077-a.ips"), fixture(t, "Cyberpunk2077-sample.ips"))
	old := now.Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(crashDir, "Cyberpunk2077-a.ips"), old, old); err != nil {
		t.Fatal(err)
	}
	st := state.Empty()
	st.Data["last_launch"] = map[string]any{"time": now.Add(-10 * time.Minute).Format("2006-01-02T15:04:05-07:00"), "build_sha256": nil}
	if err := st.Save(g.p.StateFile); err != nil {
		t.Fatal(err)
	}
	env, _, run, _ := g.env()
	if _, err := Crash(g.p, run, env.SteamUserdata, env.Notify, now); err != nil {
		t.Fatal(err)
	}
	bundles, _ := os.ReadDir(g.p.ReportsDir)
	summary, _ := os.ReadFile(filepath.Join(g.p.ReportsDir, bundles[0].Name(), "summary.md"))
	if !strings.Contains(string(summary), "Crashed: no.") {
		t.Errorf("summary = %s", summary)
	}
}

func TestBisectSplitRoundsUp(t *testing.T) {
	if got := BisectSplit([]string{"a", "b", "c"}); strings.Join(got, ",") != "a,b" {
		t.Errorf("split = %v", got)
	}
}

func TestBisectNarrow(t *testing.T) {
	cands := []string{"a", "b", "c", "d"}
	bad, _ := BisectNarrow(cands, []string{"a", "b"}, "bad")
	good, _ := BisectNarrow(cands, []string{"a", "b"}, "good")
	if strings.Join(bad, ",") != "a,b" || strings.Join(good, ",") != "c,d" {
		t.Errorf("bad %v good %v", bad, good)
	}
	if _, err := BisectNarrow(cands, nil, "maybe"); err == nil {
		t.Error("no error for a bad verdict")
	}
}

func TestBisectFindsCulpritAndRestoresSet(t *testing.T) {
	g := newTestGame(t)
	for _, n := range []string{"a", "b", "c", "d"} {
		g.addMod(n, true)
	}
	env, lines, _, _ := g.env("b", "g")
	code, err := Bisect(g.p, env, false)
	if err != nil || code != 0 {
		t.Fatalf("code %d, err %v, lines %q", code, err, *lines)
	}
	if !contains(*lines, "Culprit: b") {
		t.Errorf("lines = %q", *lines)
	}
	if got := strings.Join(g.enabledNames(), ","); got != "a,b,c,d" {
		t.Errorf("enabled after bisect = %s", got)
	}
	if st, _ := state.Load(g.p.StateFile); st.Data["bisect"] != nil {
		t.Error("bisect session still in state")
	}
}

func TestBisectPauseThenAbortRestoresOriginal(t *testing.T) {
	g := newTestGame(t)
	for _, n := range []string{"a", "b", "c"} {
		g.addMod(n, true)
	}
	env, _, _, _ := g.env("q")
	if code, err := Bisect(g.p, env, false); err != nil || code != 0 {
		t.Fatalf("code %d, err %v", code, err)
	}
	if got := strings.Join(g.enabledNames(), ","); got != "a,b" {
		t.Errorf("enabled while paused = %s, want the first half a,b", got)
	}
	env2, lines2, _, _ := g.env()
	if code, err := Bisect(g.p, env2, true); err != nil || code != 0 {
		t.Fatalf("abort code %d, err %v", code, err)
	}
	if got := strings.Join(g.enabledNames(), ","); got != "a,b,c" {
		t.Errorf("enabled after abort = %s", got)
	}
	if !contains(*lines2, "Bisect aborted. The original mod set is restored in mod.json. Run build to rebuild with it.") {
		t.Errorf("abort lines = %q", *lines2)
	}
}

func TestBisectNeedsTwoEnabledMods(t *testing.T) {
	g := newTestGame(t)
	g.addMod("a", true)
	g.addMod("b", false)
	env, lines, _, _ := g.env()
	code, _ := Bisect(g.p, env, false)
	if code != 1 || (*lines)[0] != "Bisect needs at least 2 enabled mods. Enabled now: 1." {
		t.Errorf("code %d lines %q", code, *lines)
	}
}

func TestSafeBuildsZeroModsAndKeepsModJSON(t *testing.T) {
	g := newTestGame(t)
	g.addMod("a", true)
	g.addMod("b", true)
	before, _ := os.ReadFile(filepath.Join(g.p.ModsDir, "a", "mod.json"))
	env, lines, _, comp := g.env()
	code, err := Safe(g.p, env)
	if err != nil || code != 0 {
		t.Fatalf("code %d, err %v, lines %q", code, err, *lines)
	}
	if comp.calls != 0 {
		t.Errorf("scc calls = %d, want 0 with no enabled mods", comp.calls)
	}
	after, _ := os.ReadFile(filepath.Join(g.p.ModsDir, "a", "mod.json"))
	if !bytes.Equal(before, after) {
		t.Error("mod.json changed by safe")
	}
	cache, _ := os.ReadFile(g.p.ScriptCache)
	if string(cache) != "STOCK-CACHE\n" {
		t.Errorf("cache after safe = %q, want the stock cache", cache)
	}
	if !contains(*lines, "Run build to return to your enabled mods.") {
		t.Errorf("lines = %q", *lines)
	}
}

func TestSafeRefusedDuringBisect(t *testing.T) {
	g := newTestGame(t)
	st := state.Empty()
	st.Data["bisect"] = map[string]any{"original": []string{"a", "b"}}
	if err := st.Save(g.p.StateFile); err != nil {
		t.Fatal(err)
	}
	env, lines, _, _ := g.env()
	code, _ := Safe(g.p, env)
	if code != 1 || !contains(*lines, "A bisect session is in progress. Stop it first: patchwire doctor bisect --abort") {
		t.Errorf("code %d lines %q", code, *lines)
	}
}

func TestPythonTruthinessAndInts(t *testing.T) {
	if n, ok := asInt(json.Number("24")); !ok || n.Cmp(big.NewInt(24)) != 0 {
		t.Error("asInt(24)")
	}
	if _, ok := asInt(json.Number("1.5")); ok {
		t.Error("asInt(1.5) should not be an int")
	}
	if truthy("") || truthy(nil) || !truthy("x") {
		t.Error("truthy")
	}
}

func TestLegacyScriptsFolderWarnsAndIsNotForeign(t *testing.T) {
	g := newTestGame(t)
	mustWrite(t, filepath.Join(g.p.LegacyOwnedScripts, "old", "old.reds"), "x")
	checks, err := Checks(g.p, &fakeRunner{}, filepath.Join(g.root, "userdata"))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := findCheck(checks, "old scripts folder")
	if c.Status != "WARN" || !strings.Contains(c.Detail, "the next build removes it") {
		t.Errorf("old scripts folder check = %+v", c)
	}
	f, _ := findCheck(checks, "foreign scripts")
	if f.Status != "PASS" {
		t.Errorf("legacy files listed as foreign: %+v", f)
	}
}

func TestGeneratedSettingsFileIsExpectedOnlyWithSettings(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings []mods.Setting
		want     []string
	}{
		{"with settings", []mods.Setting{{}}, nil},
		{"without settings", nil, []string{"extra: patchwire/m/" + mods.GeneratedFile}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, owned := filepath.Join(dir, "src"), filepath.Join(dir, "owned")
			mustWrite(t, filepath.Join(src, "main.reds"), "// m\n")
			mustWrite(t, filepath.Join(owned, "m", "main.reds"), "// m\n")
			mustWrite(t, filepath.Join(owned, "m", mods.GeneratedFile), "// generated\n")
			m := mods.Mod{Name: "m", Path: src, RedsFiles: []string{"main.reds"}, Settings: tc.settings}
			got, err := syncProblems(owned, []mods.Mod{m})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("problems = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSupportBundleNeverCarriesSaves(t *testing.T) {
	g := newTestGame(t)
	saveDir := filepath.Join(g.p.SavesDir, "ManualSave-1")
	mustWrite(t, filepath.Join(saveDir, "sav.dat"), "SAVE-BYTES")
	mustWrite(t, filepath.Join(saveDir, "metadata.9.json"), "SAVE-META")
	// Even a stray .log inside the saves folder stays out of the bundle.
	mustWrite(t, filepath.Join(saveDir, "stray.log"), "SAVE-LOG")
	mustWrite(t, filepath.Join(g.p.UserData, "r6", "cache", "game.log"), "GAME-LOG")
	mustWrite(t, filepath.Join(g.p.GameDir, "r6", "logs", "redscript_rCURRENT.log"), "RED-LOG")

	bundle, err := SupportBundle(g.p, &fakeRunner{}, filepath.Join(g.root, "userdata"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(bundle) != g.p.ReportsDir {
		t.Errorf("bundle %q is not under reports/", bundle)
	}
	var files []string
	_ = filepath.WalkDir(bundle, func(path string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			data, _ := os.ReadFile(path)
			for _, bad := range []string{"SAVE-BYTES", "SAVE-META", "SAVE-LOG"} {
				if strings.Contains(string(data), bad) {
					t.Errorf("%s carries save content %q", path, bad)
				}
			}
			files = append(files, path)
		}
		return nil
	})
	for _, f := range files {
		if strings.Contains(f, "sav.dat") || strings.Contains(f, "ManualSave") || strings.HasSuffix(f, ".dat") {
			t.Errorf("bundle holds a save file: %s", f)
		}
	}
	for _, want := range []string{"summary.md", "doctor-check.txt", "mods.txt", filepath.Join("game-logs", "r6-logs", "redscript_rCURRENT.log")} {
		if _, err := os.Stat(filepath.Join(bundle, want)); err != nil {
			t.Errorf("bundle lacks %s", want)
		}
	}
}

func TestUnplacedFilesAreListedWithPaths(t *testing.T) {
	g := newTestGame(t)
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "loose.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "notes.txt"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "hand", "deep", "a.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "docs", "readme.txt"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, ".hidden.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "patchwire", "mine.reds"), "x")
	mustWrite(t, filepath.Join(g.p.LegacyOwnedScripts, "old.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ArchiveDir, "Hand Made.archive"), "x")
	mustWrite(t, filepath.Join(g.p.ArchiveDir, ".DS_Store"), "x")
	mustWrite(t, filepath.Join(g.p.ArchiveDir, "notes.txt"), "x")
	mustWrite(t, filepath.Join(g.p.ArchiveDir, "kept.archive"), "x")
	mustWrite(t, g.p.ArchiveLedger, `{"schema": 1, "created_dir": false, "files": [{"name": "kept.archive", "sha256": "", "mod": "kept"}]}`)
	checks, err := Checks(g.p, &fakeRunner{}, filepath.Join(g.root, "userdata"))
	if err != nil {
		t.Fatal(err)
	}
	c, ok := findCheck(checks, UnplacedLabel)
	if !ok || c.Status != "WARN" {
		t.Fatalf("unplaced check = %+v", c)
	}
	wantExtra := []string{"r6/scripts/hand/", "r6/scripts/loose.reds", "archive/Mac/mod/Hand Made.archive", "archive/Mac/mod/notes.txt"}
	wantPaths := []string{
		filepath.Join(g.p.ScriptsRoot, "hand"),
		filepath.Join(g.p.ScriptsRoot, "loose.reds"),
		filepath.Join(g.p.ArchiveDir, "Hand Made.archive"),
		filepath.Join(g.p.ArchiveDir, "notes.txt"),
	}
	if strings.Join(c.Extra, "|") != strings.Join(wantExtra, "|") {
		t.Errorf("extra = %q, want %q", c.Extra, wantExtra)
	}
	if strings.Join(c.Paths, "|") != strings.Join(wantPaths, "|") {
		t.Errorf("paths = %q, want %q", c.Paths, wantPaths)
	}
	if !strings.Contains(c.Detail, "4 files or folders") || !strings.Contains(c.Detail, "PatchWire leaves them alone") {
		t.Errorf("detail = %q", c.Detail)
	}
}

func TestUnplacedFilesPassWhenNothingIsLoose(t *testing.T) {
	g := newTestGame(t)
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "patchwire", "mine.reds"), "x")
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "readme.txt"), "x")
	checks, err := Checks(g.p, &fakeRunner{}, filepath.Join(g.root, "userdata"))
	if err != nil {
		t.Fatal(err)
	}
	c, ok := findCheck(checks, UnplacedLabel)
	if !ok || c.Status != "PASS" || len(c.Extra) != 0 {
		t.Errorf("unplaced check = %+v", c)
	}
}

func TestUnplacedSingleItemWording(t *testing.T) {
	g := newTestGame(t)
	mustWrite(t, filepath.Join(g.p.ScriptsRoot, "one.reds"), "x")
	checks, err := Checks(g.p, &fakeRunner{}, filepath.Join(g.root, "userdata"))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := findCheck(checks, UnplacedLabel)
	if !strings.HasPrefix(c.Detail, "1 file or folder PatchWire did not place.") {
		t.Errorf("detail = %q", c.Detail)
	}
}
