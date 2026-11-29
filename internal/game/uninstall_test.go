package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// fakeRunner answers pgrep with a fixed exit code.
type fakeRunner struct{ code int }

func (f fakeRunner) Run([]string, time.Duration) (int, string, string) { return f.code, "", "" }

// installed builds a fixture that looks like a machine with the tool set up:
// stock backup and state recorded, a modded cache and every owned file.
func installed(t *testing.T) config.Paths {
	t.Helper()
	p := newFixture(t)
	write(t, p.StockBackup, "stock")
	digest, err := build.Sha256File(p.StockBackup)
	if err != nil {
		t.Fatal(err)
	}
	write(t, p.StockSHAFile, digest+"  "+p.StockBackup+"\n")
	st := &state.State{Data: map[string]any{}}
	st.SetStock(digest, "2.5.0")
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	write(t, p.ScriptCache, "modded")
	write(t, p.ScriptCacheBK, "old")
	write(t, filepath.Join(p.OwnedScripts, "mod.reds"), "x")
	write(t, p.Dylib, "dylib")
	write(t, p.OverrideArchive, "archive")
	write(t, filepath.Join(p.Repo, "config.local.json"), `{"game_dir": "/g"}`)
	write(t, filepath.Join(p.Repo, "staging", "scc.zip"), "z")
	write(t, filepath.Join(p.Repo, "config", "settings.json"), "{}")
	write(t, filepath.Join(p.LogsDir, "cp2077.log"), "old line\n")
	write(t, filepath.Join(p.ReportsDir, "r.txt"), "r")
	return p
}

func confirmYes(string) bool { return true }

func TestUninstallHappyPathRemovesOwnedFilesAndKeepsRepoContent(t *testing.T) {
	p := installed(t)
	var notes []string
	err := Uninstall(p, UninstallOptions{
		Confirm: confirmYes,
		Notify:  func(s string) { notes = append(notes, s) },
		Runner:  fakeRunner{code: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	gone := []string{
		p.OwnedScripts, p.ScriptCacheBK, p.SCC, p.Dylib, p.OverrideArchive,
		filepath.Dir(p.OverrideArchive), p.StockBackup, p.StockSHAFile, p.StateFile,
		filepath.Join(p.Repo, "config.local.json"), filepath.Join(p.Repo, "staging"),
		p.BackupsDir, p.StateDir,
	}
	for _, path := range gone {
		if exists(path) {
			t.Errorf("%s still exists", path)
		}
	}
	kept := []string{p.ModsDir, p.SettingsFile, p.LogsDir, p.ReportsDir}
	for _, path := range kept {
		if !exists(path) {
			t.Errorf("%s was removed", path)
		}
	}
	if got, _ := os.ReadFile(p.ScriptCache); string(got) != "stock" {
		t.Errorf("cache = %q, want stock bytes", got)
	}
	logText, _ := os.ReadFile(p.ToolLog)
	if !strings.Contains(string(logText), "| uninstall | ok |") {
		t.Errorf("log has no uninstall line: %q", logText)
	}
	last := notes[len(notes)-1]
	if !strings.HasPrefix(last, "Uninstalled. The game is back to stock.") {
		t.Errorf("final notice = %q", last)
	}
}

func TestUninstallKeepsPatchFolderWhenItHoldsOtherFiles(t *testing.T) {
	p := installed(t)
	write(t, filepath.Join(filepath.Dir(p.OverrideArchive), "other.archive"), "o")
	if err := Uninstall(p, UninstallOptions{Confirm: confirmYes, Runner: fakeRunner{code: 1}}); err != nil {
		t.Fatal(err)
	}
	if exists(p.OverrideArchive) {
		t.Error("override archive still exists")
	}
	if !exists(filepath.Join(filepath.Dir(p.OverrideArchive), "other.archive")) {
		t.Error("patch folder's other file was removed")
	}
}

func TestUninstallRefusedWhileGameRuns(t *testing.T) {
	p := installed(t)
	err := Uninstall(p, UninstallOptions{Confirm: confirmYes, Runner: fakeRunner{code: 0}})
	if err == nil || err.Error() != "Quit the game first." {
		t.Fatalf("err = %v", err)
	}
	assertStillInstalled(t, p)
}

func TestUninstallCancelChangesNothing(t *testing.T) {
	p := installed(t)
	var notes []string
	err := Uninstall(p, UninstallOptions{
		Confirm: func(string) bool { return false },
		Notify:  func(s string) { notes = append(notes, s) },
		Runner:  fakeRunner{code: 1},
	})
	if err != nil || len(notes) != 1 || notes[0] != "Uninstall cancelled." {
		t.Fatalf("err = %v, notes = %q", err, notes)
	}
	assertStillInstalled(t, p)
}

func TestUninstallNilConfirmCancels(t *testing.T) {
	p := installed(t)
	if err := Uninstall(p, UninstallOptions{Runner: fakeRunner{code: 1}}); err != nil {
		t.Fatal(err)
	}
	assertStillInstalled(t, p)
}

func TestUninstallStopsWhenRestoredHashDoesNotMatchRecord(t *testing.T) {
	p := installed(t)
	st, err := state.Load(p.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	st.SetStock(strings.Repeat("0", 64), "2.5.0")
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(p, UninstallOptions{Confirm: confirmYes, Runner: fakeRunner{code: 1}}); err == nil {
		t.Fatal("want an error")
	}
	assertStillInstalled(t, p)
}

func TestUninstallRefusesOwnedScriptsOutsideScriptsRoot(t *testing.T) {
	p := installed(t)
	elsewhere := filepath.Join(filepath.Dir(p.ScriptsRoot), "elsewhere")
	write(t, filepath.Join(elsewhere, "x.reds"), "x")
	p.OwnedScripts = elsewhere
	err := Uninstall(p, UninstallOptions{Confirm: confirmYes, Runner: fakeRunner{code: 1}})
	if err == nil || !strings.Contains(err.Error(), "refusing to delete") {
		t.Fatalf("err = %v", err)
	}
	if !exists(filepath.Join(elsewhere, "x.reds")) {
		t.Error("folder outside ScriptsRoot was deleted")
	}
}

func TestUninstallPreviewListsOnlyWhatExists(t *testing.T) {
	p := newFixture(t)
	lines := UninstallPreview(p)
	// The fixture has scc, so only the scc line appears besides restore and kept.
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "Restore the stock cache at ") ||
		!strings.HasPrefix(lines[1], "Delete scc and libscc_lib.dylib in ") ||
		lines[2] != "Kept: mods/, downloaded/, config/settings.json, logs/, reports/." {
		t.Fatalf("lines = %q", lines)
	}
	p = installed(t)
	joined := strings.Join(UninstallPreview(p), "\n")
	for _, want := range []string{
		"Delete " + p.OwnedScripts + " (the tool's mod scripts in the game).",
		"Delete " + p.ScriptCacheBK + ".",
		"Delete scc and libscc_lib.dylib in " + filepath.Dir(p.SCC) + ".",
		"Delete " + p.OverrideArchive + ".",
		"Delete the stock backup, build state and config.local.json in the repo.",
		"Delete the staging folder in the repo.",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("preview lacks %q", want)
		}
	}
}

// assertStillInstalled checks that nothing the uninstall would delete was touched.
func assertStillInstalled(t *testing.T, p config.Paths) {
	t.Helper()
	for _, path := range []string{p.StockBackup, p.SCC, p.Dylib, p.OwnedScripts, filepath.Join(p.Repo, "config.local.json")} {
		if !exists(path) {
			t.Errorf("%s is gone", path)
		}
	}
}

func TestUninstallRemovesLegacyScriptsAndArchive(t *testing.T) {
	p := installed(t)
	write(t, filepath.Join(p.LegacyOwnedScripts, "good", "good.reds"), "x")
	write(t, p.LegacyOverrideArchive, "archive")
	preview := strings.Join(UninstallPreview(p), "\n")
	if !strings.Contains(preview, p.LegacyOwnedScripts) || !strings.Contains(preview, p.LegacyOverrideArchive) {
		t.Errorf("preview does not list the legacy files:\n%s", preview)
	}
	err := Uninstall(p, UninstallOptions{Confirm: confirmYes, Notify: func(string) {}, Runner: fakeRunner{code: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if exists(p.LegacyOwnedScripts) || exists(p.LegacyOverrideArchive) {
		t.Error("legacy cp2077 files survived uninstall")
	}
}

func TestUninstallPreviewOmitsLegacyFilesWhenAbsent(t *testing.T) {
	p := newFixture(t)
	preview := strings.Join(UninstallPreview(p), "\n")
	if strings.Contains(preview, p.LegacyOwnedScripts) || strings.Contains(preview, p.LegacyOverrideArchive) {
		t.Errorf("preview lists legacy files that are not there:\n%s", preview)
	}
}
