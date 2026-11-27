package game

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// okCompiler pretends scc succeeded and counts runs.
type okCompiler struct{ runs int }

func (c *okCompiler) Compile(_, _ string, _ time.Duration) (build.CompileOutput, error) {
	c.runs++
	return build.CompileOutput{Output: "Compilation successful\nCompleted with 0 warnings and 0 errors\n"}, nil
}

// badCompiler pretends scc failed.
type badCompiler struct{}

func (badCompiler) Compile(_, _ string, _ time.Duration) (build.CompileOutput, error) {
	return build.CompileOutput{Output: "[ERROR] patchwire/bad/bad.reds:1:1: broken\n", ExitCode: 1}, nil
}

type fakeOpener struct {
	urls []string
}

func (o *fakeOpener) Open(url string) error {
	o.urls = append(o.urls, url)
	return nil
}

type failingOpener struct{}

func (failingOpener) Open(string) error { return errors.New("no open command") }

func newFixture(t *testing.T) config.Paths {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	game := filepath.Join(root, "game")
	for _, d := range []string{
		filepath.Join(repo, "mods"),
		filepath.Join(game, "r6", "scripts"),
		filepath.Join(game, "r6", "cache"),
		filepath.Join(game, "engine", "tools"),
		filepath.Join(game, "Cyberpunk2077.app", "Contents"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	scc := filepath.Join(game, "engine", "tools", "scc")
	p := config.Build(repo, game, scc, "", "")
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>2.5.0</string></dict></plist>
`
	write(t, p.InfoPlist, plist)
	write(t, p.ScriptCache, "stock")
	write(t, scc, "fake")
	if err := os.Chmod(scc, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, "mods", "good", "good.reds"), "public class Good {}\n")
	write(t, filepath.Join(repo, "mods", "good", "mod.json"), `{"description": "d", "enabled": true}`)
	return p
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

func buildOpts(c build.Compiler) build.Options {
	return build.Options{Notify: func(string) {}, Compiler: c}
}

func TestStatusReportsStockRecordedFromBackupWithoutWritingState(t *testing.T) {
	p := newFixture(t)
	write(t, p.StockBackup, "stock")
	digest, err := build.Sha256File(p.StockBackup)
	if err != nil {
		t.Fatal(err)
	}
	write(t, p.StockSHAFile, digest+"  x\n")
	lines, err := StatusLines(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lines[0], "(stock recorded: 2.5.0)") {
		t.Fatalf("version line: %s", lines[0])
	}
	if _, err := os.Stat(p.StateFile); err == nil {
		t.Fatal("status must not write state.json")
	}
}

func TestStatusLinesOnEmptyInstall(t *testing.T) {
	p := newFixture(t)
	lines, err := StatusLines(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Game version:     2.5.0 (stock recorded: none)",
		"Game folder:      " + p.GameDir + " (present)",
		"scc:              present",
		"Stock backup:     missing (" + p.StockBackup + ")",
		"Stock record:     none",
		"Cache state:      unknown (final.redscripts)",
		"Cache .bk file:   absent (final.redscripts.bk)",
		"Enabled mods:     1 (good)",
		"Last build:       none recorded",
		"Last launch:      none recorded",
		"Note: the live cache matches neither the stock backup nor the last build.",
	}
	if got := strings.Join(lines, "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("status lines:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

func TestLaunchRecordsTimeAndOpensSteam(t *testing.T) {
	p := newFixture(t)
	if err := os.Chmod(p.SCC, 0o755); err != nil {
		t.Fatal(err)
	}
	c := &okCompiler{}
	opener := &fakeOpener{}
	res, err := Launch(p, buildOpts(c), opener)
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed || c.runs != 1 {
		t.Fatalf("result %+v, scc runs %d", res, c.runs)
	}
	if len(opener.urls) != 1 || opener.urls[0] != "steam://rungameid/1091500" {
		t.Fatalf("opened %v", opener.urls)
	}
	st, err := state.Load(p.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	ll, err := st.LastLaunch()
	if err != nil || ll == nil || ll.Time == "" || ll.BuildSHA256 == nil {
		t.Fatalf("last_launch = %+v, %v", ll, err)
	}
}

func TestLaunchStopsWhenBuildFails(t *testing.T) {
	p := newFixture(t)
	if err := os.Chmod(p.SCC, 0o755); err != nil {
		t.Fatal(err)
	}
	opener := &fakeOpener{}
	res, err := Launch(p, buildOpts(badCompiler{}), opener)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Failed || len(opener.urls) != 0 {
		t.Fatalf("result %+v, opened %v", res, opener.urls)
	}
}

func TestLaunchReportsOpenFailure(t *testing.T) {
	p := newFixture(t)
	if err := os.Chmod(p.SCC, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Launch(p, buildOpts(&okCompiler{}), failingOpener{}); err == nil {
		t.Fatal("expected the open failure to be returned")
	}
}

func TestResetCancelledChangesNothing(t *testing.T) {
	p := newFixture(t)
	write(t, filepath.Join(p.OwnedScripts, "good", "good.reds"), "x")
	err := Reset(p, ResetOptions{Confirm: func(string) bool { return false }, Notify: func(string) {}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.OwnedScripts); err != nil {
		t.Fatal("owned scripts were removed by a cancelled reset")
	}
}

func TestResetRemovesOwnedFilesAndKeepsSCCWhenDeclined(t *testing.T) {
	p := newFixture(t)
	write(t, p.StockBackup, "stock")
	digest, err := build.Sha256File(p.StockBackup)
	if err != nil {
		t.Fatal(err)
	}
	st := state.Empty()
	st.SetStock(digest, "2.5.0")
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(p.OwnedScripts, "good", "good.reds"), "x")
	write(t, p.ScriptCacheBK, "bk")
	write(t, p.Dylib, "dylib")
	var prompts []string
	confirm := func(prompt string) bool {
		prompts = append(prompts, prompt)
		return len(prompts) == 1
	}
	if err := Reset(p, ResetOptions{Confirm: confirm, Notify: func(string) {}}); err != nil {
		t.Fatal(err)
	}
	if len(prompts) != 2 || !strings.Contains(prompts[1], "scc and libscc_lib.dylib") {
		t.Fatalf("prompts = %v", prompts)
	}
	if _, err := os.Stat(p.OwnedScripts); err == nil {
		t.Error("owned scripts survived reset")
	}
	if _, err := os.Stat(p.ScriptCacheBK); err == nil {
		t.Error(".bk file survived reset")
	}
	if got, _ := os.ReadFile(p.ScriptCache); string(got) != "stock" {
		t.Errorf("cache after reset = %q", got)
	}
	if _, err := os.Stat(p.SCC); err != nil {
		t.Error("scc was deleted although the user declined")
	}
	if _, err := os.Stat(p.Dylib); err != nil {
		t.Error("dylib was deleted although the user declined")
	}
}

func TestResetRemovesLegacyScriptsAndArchive(t *testing.T) {
	p := newFixture(t)
	write(t, p.StockBackup, "stock")
	digest, err := build.Sha256File(p.StockBackup)
	if err != nil {
		t.Fatal(err)
	}
	st := state.Empty()
	st.SetStock(digest, "2.5.0")
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(p.LegacyOwnedScripts, "good", "good.reds"), "x")
	write(t, p.LegacyOverrideArchive, "archive")
	if err := Reset(p, ResetOptions{Confirm: func(string) bool { return true }, Notify: func(string) {}}); err != nil {
		t.Fatal(err)
	}
	if exists(p.LegacyOwnedScripts) || exists(p.LegacyOverrideArchive) {
		t.Error("legacy cp2077 files survived reset")
	}
}
