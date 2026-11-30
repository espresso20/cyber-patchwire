package selfupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBundleOf(t *testing.T) {
	for in, want := range map[string]string{
		"/Applications/PatchWire.app/Contents/MacOS/PatchWire":        "/Applications/PatchWire.app",
		"/Users/x/Apps/PatchWire.app/Contents/MacOS/patchwire-app":    "/Users/x/Apps/PatchWire.app",
		"/Volumes/Mac HD/Apps/PatchWire.app/Contents/MacOS/PatchWire": "/Volumes/Mac HD/Apps/PatchWire.app",
	} {
		if got, ok := BundleOf(in); !ok || got != want {
			t.Errorf("BundleOf(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"/usr/local/bin/patchwire", "/Users/x/code/bin/patchwire", "patchwire", "", "/"} {
		if got, ok := BundleOf(in); ok {
			t.Errorf("BundleOf(%q) = %q", in, got)
		}
	}
}

func TestWritable(t *testing.T) {
	dir := t.TempDir()
	if !Writable(dir) {
		t.Error("a temp folder is writable")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Error("the probe file was left")
	}
	if Writable(filepath.Join(dir, "missing")) {
		t.Error("a missing folder is not writable")
	}
}

func prepared(t *testing.T) Prepared {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "update-x")
	app := filepath.Join(dir, "extract", "PatchWire.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	return Prepared{Dir: dir, App: app}
}

func TestSwapStartsTheHelperWithPaths(t *testing.T) {
	p := prepared(t)
	var script string
	var args []string
	sw := Swapper{
		Exe: "/Applications/PatchWire.app/Contents/MacOS/PatchWire", Pid: 4242,
		Writable: func(dir string) bool { return dir == "/Applications" },
		Start:    func(s string, a ...string) error { script, args = s, a; return nil },
		Reveal:   func(string) error { t.Error("revealed"); return nil },
	}
	out, err := sw.Swap(p)
	if err != nil || !out.Restarting || out.Revealed != "" {
		t.Fatalf("%+v %v", out, err)
	}
	if script != filepath.Join(p.Dir, "apply.sh") {
		t.Errorf("script = %s", script)
	}
	if strings.Join(args, "|") != "4242|/Applications/PatchWire.app|"+p.App+"|"+p.Dir {
		t.Errorf("args = %v", args)
	}
	info, err := os.Stat(script)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("script mode = %v, %v", info, err)
	}
	data, _ := os.ReadFile(script)
	if string(data) != helperScript {
		t.Error("the script on disk is not the one in the code")
	}
}

func TestSwapFallsBackToFinderWhenItCannotReplaceItself(t *testing.T) {
	cases := map[string]Swapper{
		"folder not writable": {Exe: "/Applications/PatchWire.app/Contents/MacOS/PatchWire", Writable: func(string) bool { return false }},
		"not in an app":       {Exe: "/usr/local/bin/patchwire", Writable: func(string) bool { return true }},
	}
	for name, sw := range cases {
		t.Run(name, func(t *testing.T) {
			p := prepared(t)
			if err := os.WriteFile(filepath.Join(p.Dir, "PatchWire.zip"), []byte("z"), 0o644); err != nil {
				t.Fatal(err)
			}
			var shown string
			sw.Start = func(string, ...string) error { t.Error("the helper started"); return nil }
			sw.Reveal = func(path string) error { shown = path; return nil }
			out, err := sw.Swap(p)
			if err != nil || out.Restarting || out.Revealed != p.App || shown != p.App {
				t.Fatalf("%+v %v shown=%q", out, err, shown)
			}
			if !strings.Contains(out.Message, "Drag PatchWire into Applications, replacing the old one.") {
				t.Errorf("message = %q", out.Message)
			}
			if _, err := os.Stat(p.App); err != nil {
				t.Error("the verified app must stay for the player to drag")
			}
			if _, err := os.Stat(filepath.Join(p.Dir, "PatchWire.zip")); err == nil {
				t.Error("the zip was kept")
			}
			if _, err := os.Stat(filepath.Join(p.Dir, "apply.sh")); err == nil {
				t.Error("a helper was written")
			}
		})
	}
}

func TestHelperScriptNeverDeletesAnApp(t *testing.T) {
	for _, bad := range []string{"rm -rf", "rm -r", "rm -fr", "rm -Rf", "rm -R", "rmdir -p", "find ", "ditto", "xargs", "sudo"} {
		if strings.Contains(helperScript, bad) {
			t.Errorf("the helper contains %q", bad)
		}
	}
	for _, want := range []string{".Trash", "kill -0", `mv "$old" "$dest"`, `mv "$new" "$old"`, `open "$old"`, `rm -f "$work/PatchWire.zip" "$0"`, "30 seconds"} {
		if !strings.Contains(helperScript, want) {
			t.Errorf("the helper lacks %q", want)
		}
	}
	// Every rm is a plain rm -f of named files.
	for _, line := range strings.Split(helperScript, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "rm ") && !strings.HasPrefix(strings.TrimSpace(line), "rm -f ") {
			t.Errorf("rm line: %s", line)
		}
	}
	if err := exec.Command("sh", "-n", "-c", helperScript).Run(); err != nil {
		t.Errorf("the helper is not valid sh: %v", err)
	}
}

// helperEnv is a fake Applications folder, home and Trash, and a PATH with a
// stub open that only records what it was asked to open. Nothing real is touched.
type helperEnv struct {
	t                *testing.T
	root, home, apps string
	old, new, work   string
	opened, script   string
	env              []string
}

func newHelperEnv(t *testing.T) *helperEnv {
	t.Helper()
	root := t.TempDir()
	e := &helperEnv{t: t, root: root, home: filepath.Join(root, "home"), apps: filepath.Join(root, "Applications")}
	e.work = filepath.Join(root, "support", "update-abc")
	e.old = filepath.Join(e.apps, "PatchWire.app")
	e.new = filepath.Join(e.work, "extract", "PatchWire.app")
	bin := filepath.Join(root, "bin")
	e.opened = filepath.Join(root, "opened.txt")
	e.script = filepath.Join(e.work, "apply.sh")
	for _, d := range []string{filepath.Join(e.home, ".Trash"), e.apps, filepath.Join(e.old, "Contents"), filepath.Join(e.new, "Contents"), bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.write(filepath.Join(e.old, "Contents", "id"), "old")
	e.write(filepath.Join(e.new, "Contents", "id"), "new")
	e.write(filepath.Join(e.work, "PatchWire.zip"), "zip")
	e.write(e.script, helperScript)
	if err := os.Chmod(e.script, 0o700); err != nil {
		t.Fatal(err)
	}
	// open records its arguments. osascript must never be needed here, and
	// fails loudly if the Trash move did not work.
	e.write(filepath.Join(bin, "open"), "#!/bin/sh\necho \"$@\" >> '"+e.opened+"'\n")
	e.write(filepath.Join(bin, "osascript"), "#!/bin/sh\necho osascript >> '"+e.opened+"'\nexit 1\n")
	for _, n := range []string{"open", "osascript"} {
		if err := os.Chmod(filepath.Join(bin, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.env = []string{"HOME=" + e.home, "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "PATCHWIRE_UPDATE_TICKS=4"}
	return e
}

func (e *helperEnv) write(path, text string) {
	e.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil { //nolint:gosec // a fixture in a temp dir
		e.t.Fatal(err)
	}
}

func (e *helperEnv) run(pid int) error {
	cmd := exec.Command("sh", e.script, strconv.Itoa(pid), e.old, e.new, e.work)
	cmd.Env = append(os.Environ(), e.env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Logf("helper: %s", out)
	}
	return err
}

func (e *helperEnv) read(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

func exited(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

func TestHelperSwapsMovesTheOldAppToTheTrashAndOpensTheNewOne(t *testing.T) {
	e := newHelperEnv(t)
	if err := e.run(exited(t)); err != nil {
		t.Fatal(err)
	}
	if got := e.read(filepath.Join(e.old, "Contents", "id")); got != "new" {
		t.Errorf("the app in place is %q", got)
	}
	if got := e.read(filepath.Join(e.home, ".Trash", "PatchWire.app", "Contents", "id")); got != "old" {
		t.Errorf("the Trash holds %q", got)
	}
	if got := e.read(e.opened); got != e.old {
		t.Errorf("opened %q", got)
	}
	// It cleaned up after itself, and only itself.
	for _, gone := range []string{e.script, filepath.Join(e.work, "PatchWire.zip"), e.work} {
		if _, err := os.Stat(gone); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
}

func TestHelperKeepsAnOlderAppInTheTrash(t *testing.T) {
	e := newHelperEnv(t)
	prior := filepath.Join(e.home, ".Trash", "PatchWire.app", "Contents")
	if err := os.MkdirAll(prior, 0o755); err != nil {
		t.Fatal(err)
	}
	e.write(filepath.Join(prior, "id"), "from last time")
	if err := e.run(exited(t)); err != nil {
		t.Fatal(err)
	}
	if got := e.read(filepath.Join(prior, "id")); got != "from last time" {
		t.Errorf("the earlier Trash item was replaced: %q", got)
	}
	entries, _ := os.ReadDir(filepath.Join(e.home, ".Trash"))
	if len(entries) != 2 {
		t.Errorf("Trash = %v", entries)
	}
}

func TestHelperWaitsForTheAppToQuitAndGivesUpWithoutChangingAnything(t *testing.T) {
	e := newHelperEnv(t)
	sleeper := exec.Command("sleep", "30")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sleeper.Process.Kill(); _ = sleeper.Wait() })
	start := time.Now()
	if err := e.run(sleeper.Process.Pid); err == nil {
		t.Fatal("it went on while the app was still running")
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("waited %v", time.Since(start))
	}
	if got := e.read(filepath.Join(e.old, "Contents", "id")); got != "old" {
		t.Errorf("the app was changed: %q", got)
	}
	if got := e.read(filepath.Join(e.new, "Contents", "id")); got != "new" {
		t.Errorf("the new app was moved: %q", got)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.home, ".Trash")); len(entries) != 0 {
		t.Errorf("Trash = %v", entries)
	}
	if _, err := os.Stat(e.script); err != nil {
		t.Error("the helper deleted itself without finishing")
	}
}

func TestHelperPutsTheOldAppBackWhenTheNewOneCannotMove(t *testing.T) {
	e := newHelperEnv(t)
	if err := os.RemoveAll(e.new); err != nil { // the new app vanished
		t.Fatal(err)
	}
	if err := e.run(exited(t)); err == nil {
		t.Fatal("it reported success")
	}
	if got := e.read(filepath.Join(e.old, "Contents", "id")); got != "old" {
		t.Errorf("the old app was not put back: %q", got)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.home, ".Trash")); len(entries) != 0 {
		t.Errorf("Trash = %v", entries)
	}
	if got := e.read(e.opened); got != e.old {
		t.Errorf("opened %q", got)
	}
}
