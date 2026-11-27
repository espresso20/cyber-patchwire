package build

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"howett.net/plist"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

var (
	stockBytes   = bytes.Repeat([]byte("STOCK-CACHE-BYTES\n"), 500)
	updatedBytes = bytes.Repeat([]byte("UPDATED-CACHE-BYTES\n"), 500)
)

const builtMarker = "PATCHWIRE-STUB-BUILT\n"

// fakeGame is a temp repo and game folder. Nothing outside the temp dir is touched.
type fakeGame struct {
	t     *testing.T
	p     config.Paths
	repo  string
	game  string
	calls int
}

func newFakeGame(t *testing.T) *fakeGame {
	t.Helper()
	root := t.TempDir()
	f := &fakeGame{t: t, repo: filepath.Join(root, "repo"), game: filepath.Join(root, "game")}
	mustMkdir(t, filepath.Join(f.repo, "mods"))
	mustMkdir(t, filepath.Join(f.game, "r6", "scripts"))
	mustMkdir(t, filepath.Join(f.game, "r6", "cache"))
	mustMkdir(t, filepath.Join(f.game, "engine", "tools"))
	mustMkdir(t, filepath.Join(f.game, "Cyberpunk2077.app", "Contents"))
	scc := filepath.Join(f.game, "engine", "tools", "scc")
	f.p = config.Build(f.repo, f.game, scc, "", "")
	f.setVersion("2.5.0")
	mustWrite(t, scc, "fake scc")
	mustChmod(t, scc, 0o755)
	mustWrite(t, f.p.ScriptCache, string(stockBytes))
	return f
}

func (f *fakeGame) setVersion(v string) {
	f.t.Helper()
	data, err := plist.Marshal(map[string]any{"CFBundleShortVersionString": v}, plist.XMLFormat)
	if err != nil {
		f.t.Fatal(err)
	}
	mustWrite(f.t, f.p.InfoPlist, string(data))
}

// addMod writes mods/<name> with the given files and a mod.json.
func (f *fakeGame) addMod(name string, files map[string]string) {
	f.t.Helper()
	dir := filepath.Join(f.repo, "mods", name)
	for rel, body := range files {
		mustWrite(f.t, filepath.Join(dir, filepath.FromSlash(rel)), body)
	}
	f.writeModJSON(name, true)
}

func (f *fakeGame) writeModJSON(name string, enabled bool) {
	f.t.Helper()
	data, _ := json.Marshal(map[string]any{"description": "test mod " + name, "enabled": enabled})
	mustWrite(f.t, filepath.Join(f.repo, "mods", name, "mod.json"), string(data))
}

func (f *fakeGame) setEnabled(name string, enabled bool) {
	f.t.Helper()
	f.writeModJSON(name, enabled)
}

func (f *fakeGame) build(opts Options) (Result, []string) {
	f.t.Helper()
	var lines []string
	opts.Notify = func(s string) { lines = append(lines, s) }
	if opts.Compiler == nil {
		opts.Compiler = f
	}
	res, err := Run(f.p, opts)
	if err != nil {
		f.t.Fatalf("build returned error: %v", err)
	}
	return res, lines
}

func (f *fakeGame) buildErr(opts Options) error {
	f.t.Helper()
	opts.Notify = func(string) {}
	opts.Compiler = f
	_, err := Run(f.p, opts)
	return err
}

// Compile emulates the scc stub the Python tests use. A .reds file containing
// BROKEN fails the compile and leaves a partial cache behind.
func (f *fakeGame) Compile(_ string, root string, _ time.Duration) (CompileOutput, error) {
	f.calls++
	cache := f.p.ScriptCache
	if data, err := os.ReadFile(cache); err == nil && !strings.HasPrefix(string(data), builtMarker) {
		mustWrite(f.t, f.p.ScriptCacheBK, string(data))
	}
	var reds []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, _ error) error {
		if d != nil && !d.IsDir() && strings.HasSuffix(p, ".reds") {
			reds = append(reds, p)
		}
		return nil
	})
	sort.Strings(reds)
	var out strings.Builder
	errs := 0
	var body strings.Builder
	for _, p := range reds {
		data, _ := os.ReadFile(p)
		if bytes.Contains(data, []byte("BROKEN")) {
			fmt.Fprintf(&out, "[ERROR] %s:1:1: BROKEN token\n", p)
			errs++
		}
		body.Write(data)
	}
	if errs > 0 {
		mustWrite(f.t, cache, "PARTIAL")
		fmt.Fprintf(&out, "Completed with 0 warnings and %d errors\n", errs)
		return CompileOutput{Output: out.String(), ExitCode: 1}, nil
	}
	mustWrite(f.t, cache, builtMarker+body.String())
	out.WriteString("Compilation successful\nCompleted with 0 warnings and 0 errors\n")
	return CompileOutput{Output: out.String(), ExitCode: 0}, nil
}

func (f *fakeGame) sccRuns() int { return f.calls }

func (f *fakeGame) owned(parts ...string) string {
	return filepath.Join(append([]string{f.p.OwnedScripts}, parts...)...)
}

func (f *fakeGame) readCache() []byte {
	f.t.Helper()
	data, err := os.ReadFile(f.p.ScriptCache)
	if err != nil {
		f.t.Fatal(err)
	}
	return data
}

func (f *fakeGame) loadState() *state.State {
	f.t.Helper()
	st, err := state.Load(f.p.StateFile)
	if err != nil {
		f.t.Fatal(err)
	}
	return st
}

func (f *fakeGame) sha(path string) string {
	f.t.Helper()
	s, err := Sha256File(path)
	if err != nil {
		f.t.Fatal(err)
	}
	return s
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
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustChmod(t *testing.T, p string, mode fs.FileMode) {
	t.Helper()
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func contains(lines []string, sub string) bool {
	for _, l := range lines {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}
