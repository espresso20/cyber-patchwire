package setup

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/espresso20/cp2077/internal/build"
	"github.com/espresso20/cp2077/internal/config"
	"github.com/espresso20/cp2077/internal/state"
	"github.com/espresso20/cp2077/internal/ui"
)

// fixtureGame builds a fake install with every file the steps look at, and a
// state file whose last build matches the current cache, so Mods built is Done.
// It returns the paths and the Steam userdata folder (empty, no localconfig).
func fixtureGame(t *testing.T) (config.Paths, string) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	game := filepath.Join(root, "game")
	scc := filepath.Join(game, "engine", "tools", "scc")
	p := config.Build(repo, game, scc, "", "")
	for _, d := range []string{p.ModsDir, p.ScriptsRoot, filepath.Dir(p.ScriptCache), filepath.Dir(scc), filepath.Dir(p.InfoPlist), p.BackupsDir, p.StateDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, scc, "fake")
	if err := os.Chmod(scc, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, p.Dylib, "dylib")
	write(t, p.InfoPlist, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>2.5.0</string></dict></plist>
`)
	write(t, p.StockBackup, "stock")
	write(t, p.StockSHAFile, "abc  final.redscripts.stock\n")
	write(t, p.ScriptCache, "cache")

	sum, err := build.Sha256File(p.ScriptCache)
	if err != nil {
		t.Fatal(err)
	}
	st := state.Empty()
	st.SetLastBuild(&state.Build{Result: "ok", Mods: map[string]string{}, CacheSHA256: &sum})
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	return p, filepath.Join(root, "userdata")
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

func stepByKey(t *testing.T, steps []Step, key string) Step {
	t.Helper()
	for _, s := range steps {
		if s.Key == key {
			return s
		}
	}
	t.Fatalf("no step %q", key)
	return Step{}
}

func withLaunchConfig(t *testing.T, userdata, text string) {
	t.Helper()
	write(t, filepath.Join(userdata, "111", "config", "localconfig.vdf"), text)
}

func TestStepsOrderAndKeys(t *testing.T) {
	p, ud := fixtureGame(t)
	var keys []string
	for _, s := range Steps(p, nil, ud) {
		keys = append(keys, s.Key)
	}
	want := []string{"game", "version", "redscript", "stock", "steam_launch_option", "build"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
}

func TestAllDoneExceptUnsetLaunchOption(t *testing.T) {
	p, ud := fixtureGame(t)
	withLaunchConfig(t, ud, `"x" { "apps" { "1091500" { "LaunchOptions" "-noIntro" } } }`)
	steps := Steps(p, nil, ud)
	for _, s := range steps {
		if s.Key == "steam_launch_option" {
			continue
		}
		if s.State != Done {
			t.Errorf("%s: state %d, detail %q; want Done", s.Key, s.State, s.Detail)
		}
		if len(s.Todo) != 0 {
			t.Errorf("%s: Done step has a todo list", s.Key)
		}
	}
	if got := stepByKey(t, steps, "game").Detail; got != p.GameDir {
		t.Errorf("game detail = %q, want the game path", got)
	}
	if got := stepByKey(t, steps, "version").Detail; got != "2.5.0" {
		t.Errorf("version detail = %q", got)
	}
}

func TestAllDone(t *testing.T) {
	p, ud := fixtureGame(t)
	withLaunchConfig(t, ud, fixtureVDF(t))
	steps := Steps(p, nil, ud)
	if n := Open(steps); n != 0 {
		t.Errorf("Open = %d, want 0", n)
	}
	if s := stepByKey(t, steps, "steam_launch_option"); s.State != Done || s.Detail != "-skipStartScreen is set" {
		t.Errorf("launch option: %d %q", s.State, s.Detail)
	}
}

func TestSccMissingMakesRedscriptNeeded(t *testing.T) {
	p, ud := fixtureGame(t)
	if err := os.Remove(p.SCC); err != nil {
		t.Fatal(err)
	}
	s := stepByKey(t, Steps(p, nil, ud), "redscript")
	if s.State != Needed {
		t.Fatalf("redscript state %d, want Needed", s.State)
	}
	if !strings.HasPrefix(s.Detail, "missing: ") || len(s.Todo) != 1 {
		t.Errorf("redscript detail %q todo %v", s.Detail, s.Todo)
	}
	if !strings.Contains(s.Todo[0], "github.com/jac3km4/redscript/releases") {
		t.Errorf("redscript todo = %q", s.Todo[0])
	}
}

func TestSccNotExecutableIsNeeded(t *testing.T) {
	p, ud := fixtureGame(t)
	if err := os.Chmod(p.SCC, 0o644); err != nil {
		t.Fatal(err)
	}
	if s := stepByKey(t, Steps(p, nil, ud), "redscript"); s.State != Needed || !strings.HasPrefix(s.Detail, "not executable: ") {
		t.Errorf("redscript: %d %q", s.State, s.Detail)
	}
}

func TestMissingGameIsBlocked(t *testing.T) {
	p, ud := fixtureGame(t)
	if err := os.Remove(p.InfoPlist); err != nil {
		t.Fatal(err)
	}
	steps := Steps(p, nil, ud)
	game := stepByKey(t, steps, "game")
	if game.State != Blocked || !strings.HasPrefix(game.Detail, "not found: ") || len(game.Todo) != 1 {
		t.Errorf("game: %d %q %v", game.State, game.Detail, game.Todo)
	}
	if v := stepByKey(t, steps, "version"); v.State != Unknown {
		t.Errorf("version with no plist: state %d, want Unknown", v.State)
	}
}

func TestStockBackupMissingIsNeeded(t *testing.T) {
	p, ud := fixtureGame(t)
	if err := os.Remove(p.StockSHAFile); err != nil {
		t.Fatal(err)
	}
	s := stepByKey(t, Steps(p, nil, ud), "stock")
	if s.State != Needed || len(s.Todo) != 1 || s.Todo[0] != "Run Build once. It backs up the game's original scripts first." {
		t.Errorf("stock: %d %v", s.State, s.Todo)
	}
}

func TestLaunchOptionMissingIsNeededWithFullTodo(t *testing.T) {
	p, ud := fixtureGame(t)
	withLaunchConfig(t, ud, `"x" { "apps" { "1091500" { "LaunchOptions" "-noIntro" } } }`)
	s := stepByKey(t, Steps(p, nil, ud), "steam_launch_option")
	if s.State != Needed || s.Detail != "-skipStartScreen is not set" {
		t.Errorf("launch option: %d %q", s.State, s.Detail)
	}
	if s.What != "What it does: skips the 'press any key' breach screen, so the game goes straight to the main menu. The intro videos before it still play." {
		t.Errorf("What = %q", s.What)
	}
}

func TestLaunchOptionUnknownWithoutLocalConfig(t *testing.T) {
	p, ud := fixtureGame(t)
	s := stepByKey(t, Steps(p, nil, ud), "steam_launch_option")
	if s.State != Unknown || !strings.Contains(s.Detail, "localconfig.vdf not found under") {
		t.Errorf("launch option: %d %q", s.State, s.Detail)
	}
	if len(s.Todo) != 6 {
		t.Errorf("Unknown launch option should still carry the todo list, got %d items", len(s.Todo))
	}
}

func TestNeverBuiltMeansBuildNeeded(t *testing.T) {
	p, ud := fixtureGame(t)
	if err := os.Remove(p.StateFile); err != nil {
		t.Fatal(err)
	}
	s := stepByKey(t, Steps(p, nil, ud), "build")
	if s.State != Needed || s.Detail != "never built" {
		t.Errorf("build: %d %q", s.State, s.Detail)
	}
}

func TestChangedCacheMeansPending(t *testing.T) {
	p, ud := fixtureGame(t)
	write(t, p.ScriptCache, "changed by a foreign build")
	s := stepByKey(t, Steps(p, nil, ud), "build")
	if s.State != Needed || s.Detail != "Changes waiting: launch or build to apply them" {
		t.Errorf("build: %d %q", s.State, s.Detail)
	}
}

func TestLaunchOptionTodoMatchesSpec(t *testing.T) {
	want := []string{
		"Open Steam and go to your Library.",
		"Right-click Cyberpunk 2077 and choose Properties.",
		"On the General tab, find Launch Options.",
		"Type -skipStartScreen into the box. If there is already text there, add a space and put it at the end.",
		"Close the Properties window. Steam saves it automatically.",
		"If this still shows as not set, quit Steam completely (Steam menu > Quit Steam) and come back. Steam writes the setting to disk when it quits.",
	}
	if !reflect.DeepEqual(launchTodo, want) {
		t.Errorf("launch todo differs from spec:\n%q", launchTodo)
	}
}

func TestBadgeTextPlain(t *testing.T) {
	cases := map[State]string{Done: "[ OK ]", Needed: "[TODO]", Blocked: "[FAIL]", Unknown: "[ ?? ]"}
	for s, want := range cases {
		if got := Badge(plainTheme(), s); got != want {
			t.Errorf("Badge(%d) = %q, want %q", s, got, want)
		}
	}
}

func TestOpenWaitingAndFirstOpen(t *testing.T) {
	steps := []Step{{State: Done}, {State: Unknown}, {State: Needed}, {State: Blocked}}
	if n := Open(steps); n != 3 {
		t.Errorf("Open = %d, want 3", n)
	}
	if n := Waiting(steps); n != 2 {
		t.Errorf("Waiting = %d, want 2", n)
	}
	if i := FirstOpen(steps); i != 1 {
		t.Errorf("FirstOpen = %d, want 1", i)
	}
	if i := FirstOpen([]Step{{State: Done}}); i != 0 {
		t.Errorf("FirstOpen all done = %d, want 0", i)
	}
}

func TestStepsWriteNothing(t *testing.T) {
	p, ud := fixtureGame(t)
	withLaunchConfig(t, ud, fixtureVDF(t))
	before := snapshot(t, filepath.Dir(p.Repo))
	Steps(p, nil, ud)
	if after := snapshot(t, filepath.Dir(p.Repo)); !reflect.DeepEqual(before, after) {
		t.Error("Steps changed files on disk")
	}
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[path] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// fixtureVDF is the doctor testdata localconfig.vdf, which sets -skipStartScreen.
func fixtureVDF(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "doctor", "testdata", "localconfig.vdf"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func plainTheme() ui.Theme { return ui.Plain(80) }
