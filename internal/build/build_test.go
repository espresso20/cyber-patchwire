package build

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

const goodReds = "public class Good {}\n"

func TestFirstBuildTakesStockBackup(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	res, lines := f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("status = %s", res.Status)
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(stockBytes) {
		t.Fatal("stock backup does not hold the stock cache")
	}
	st := f.loadState()
	if st.StockSHA256() != f.sha(f.p.StockBackup) || st.StockGameVersion() != "2.5.0" {
		t.Fatalf("stock record: %q %q", st.StockSHA256(), st.StockGameVersion())
	}
	if !contains(lines, "Stock cache backed up") {
		t.Errorf("missing backup notice in %v", lines)
	}
}

func TestStockSHA256FileIsShasumFormat(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	digest := f.sha(f.p.StockBackup)
	got, err := os.ReadFile(f.p.StockSHAFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != digest+"  "+f.p.StockBackup+"\n" {
		t.Fatalf("sha file = %q", got)
	}
}

func TestUpdateDetectionMovesOldBackupAside(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	f.setVersion("2.5.1")
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	res, lines := f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("status = %s", res.Status)
	}
	old := filepath.Join(f.p.BackupsDir, "final.redscripts.stock.2.5.0")
	if got, _ := os.ReadFile(old); string(got) != string(stockBytes) {
		t.Fatal("old backup was not kept as stock.2.5.0")
	}
	if _, err := os.Stat(old + ".sha256"); err != nil {
		t.Error("old .sha256 was not kept")
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(updatedBytes) {
		t.Fatal("new stock is not the live cache")
	}
	st := f.loadState()
	if st.StockGameVersion() != "2.5.1" || st.StockSHA256() != f.sha(f.p.StockBackup) {
		t.Fatalf("stock record after update: %q %q", st.StockGameVersion(), st.StockSHA256())
	}
	if !contains(lines, "Game update detected") {
		t.Errorf("missing update notice in %v", lines)
	}
}

func TestCacheChangeWithoutVersionChangeIsNotAnUpdate(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	res, lines := f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("status = %s", res.Status)
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(stockBytes) {
		t.Fatal("stock backup changed without a version change")
	}
	if _, err := os.Stat(filepath.Join(f.p.BackupsDir, "final.redscripts.stock.2.5.0")); err == nil {
		t.Error("unexpected move-aside")
	}
	if !contains(lines, "foreign or manual build") {
		t.Errorf("missing foreign build notice in %v", lines)
	}
}

func TestVersionChangeRefusedWhenLiveCacheIsOurBuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	f.setVersion("2.5.1")
	err := f.buildErr(Options{})
	var se *StockError
	if !errors.As(err, &se) || !strings.Contains(err.Error(), "Verify game files in Steam") {
		t.Fatalf("expected a stock error, got %v", err)
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(stockBytes) {
		t.Fatal("stock backup was changed")
	}
}

func TestVersionChangeRefusedWhenBKIsNewerThanCache(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	f.setVersion("2.5.1")
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	mustWrite(t, f.p.ScriptCacheBK, "scc copy")
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(f.p.ScriptCacheBK, future, future); err != nil {
		t.Fatal(err)
	}
	err := f.buildErr(Options{})
	if err == nil || !strings.Contains(err.Error(), "Verify game files in Steam") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(stockBytes) {
		t.Fatal("stock backup was changed")
	}
}

func TestExistingBackupRecordedWithoutUpdate(t *testing.T) {
	f := newFakeGame(t)
	mustWrite(t, f.p.StockBackup, string(stockBytes))
	digest := f.sha(f.p.StockBackup)
	mustWrite(t, f.p.StockSHAFile, digest+"  "+f.p.StockBackup+"\n")
	mustWrite(t, f.p.ScriptCache, builtMarker+string(updatedBytes))
	f.addMod("good", map[string]string{"good.reds": goodReds})
	res, lines := f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("status = %s", res.Status)
	}
	st := f.loadState()
	if st.StockSHA256() != digest || st.StockGameVersion() != "2.5.0" {
		t.Fatalf("stock record: %q %q", st.StockSHA256(), st.StockGameVersion())
	}
	if _, err := os.Stat(filepath.Join(f.p.BackupsDir, "final.redscripts.stock.2.5.0")); err == nil {
		t.Error("unexpected move-aside")
	}
	if !contains(lines, "Recorded existing stock backup") || contains(lines, "Game update") {
		t.Errorf("notices = %v", lines)
	}
}

func TestExistingBackupMismatchFails(t *testing.T) {
	f := newFakeGame(t)
	mustWrite(t, f.p.StockBackup, string(stockBytes))
	mustWrite(t, f.p.StockSHAFile, strings.Repeat("0", 64)+"  x\n")
	mustWrite(t, f.p.ScriptCache, builtMarker)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	err := f.buildErr(Options{})
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected mismatch error, got %v", err)
	}
	if f.loadState().StockSHA256() != "" {
		t.Error("nothing should be recorded after a mismatch")
	}
}

func TestForeignBuildSameVersionKeepsBackup(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	res, lines := f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("status = %s", res.Status)
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(stockBytes) {
		t.Fatal("backup changed")
	}
	if f.loadState().StockSHA256() != f.sha(f.p.StockBackup) {
		t.Fatal("stock record does not match the backup")
	}
	if !contains(lines, "foreign or manual build") {
		t.Errorf("notices = %v", lines)
	}
}

func TestAdoptStockDeclinedChangesNothing(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	var prompts []string
	res, err := Run(f.p, Options{
		Notify:     func(string) {},
		Compiler:   f,
		AdoptStock: true,
		Confirm: func(p string) bool {
			prompts = append(prompts, p)
			return false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "cancelled" || !strings.Contains(prompts[0], "[y/N]") {
		t.Fatalf("status %s, prompts %v", res.Status, prompts)
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(stockBytes) {
		t.Fatal("backup changed after a declined adopt")
	}
}

func TestAdoptStockConfirmedReplacesStock(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	res, err := Run(f.p, Options{Notify: func(string) {}, Compiler: f, AdoptStock: true, Confirm: func(string) bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" {
		t.Fatalf("status = %s", res.Status)
	}
	if got, _ := os.ReadFile(filepath.Join(f.p.BackupsDir, "final.redscripts.stock.2.5.0")); string(got) != string(stockBytes) {
		t.Fatal("old stock not kept")
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(updatedBytes) {
		t.Fatal("new stock is not the live cache")
	}
	if f.loadState().StockSHA256() != f.sha(f.p.StockBackup) {
		t.Fatal("stock record does not match")
	}
}

func TestRestoreRefusesTamperedBackup(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	mustWrite(t, f.p.StockBackup, "tampered")
	if err := RestoreStock(f.p, f.loadState()); err == nil {
		t.Fatal("expected refusal for a backup that does not match its recorded hash")
	}
}

func TestDeployAddsRemovesAndDeletesStaleFiles(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("a", map[string]string{"sub/x.reds": "public class X {}\n", "y.reds": "public class Y {}\n"})
	f.addMod("b", map[string]string{"b.reds": "public class B {}\n"})
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build status = %s", res.Status)
	}
	mustWrite(t, f.owned("a", "stale.reds"), "stale")
	mustWrite(t, f.owned("zzz", "junk.reds"), "junk")
	f.setEnabled("b", false)
	f.addMod("c", map[string]string{"c.reds": "public class C {}\n"})
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("second build status = %s", res.Status)
	}
	if _, err := os.Stat(f.owned("a", "stale.reds")); err == nil {
		t.Error("stale file in an enabled mod survived")
	}
	for _, gone := range []string{f.owned("b"), f.owned("zzz")} {
		if _, err := os.Stat(gone); err == nil {
			t.Errorf("%s should be deleted", gone)
		}
	}
	if _, err := os.Stat(f.owned("a", "sub", "x.reds")); err != nil {
		t.Error("nested file missing")
	}
	entries, _ := os.ReadDir(f.p.OwnedScripts)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "a,c" {
		t.Errorf("owned entries = %v", names)
	}
}

func TestModJSONIsNotDeployed(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("a", map[string]string{"a.reds": goodReds})
	f.build(Options{})
	if _, err := os.Stat(f.owned("a", "mod.json")); err == nil {
		t.Fatal("mod.json was deployed")
	}
}

func TestFailureRestoresStockCache(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("bad", map[string]string{"bad.reds": "BROKEN\n"})
	res, _ := f.build(Options{})
	if res.Status != "failed" || *res.SCCExit != 1 {
		t.Fatalf("status %s, exit %v", res.Status, res.SCCExit)
	}
	if string(f.readCache()) != string(stockBytes) {
		t.Fatal("stock cache not restored after failure")
	}
	st := f.loadState()
	lb, err := st.LastBuild()
	if err != nil || lb == nil || lb.Result != "failed" || *lb.SCCExitCode != 1 || lb.LogPath == nil {
		t.Fatalf("last_build = %+v, %v", lb, err)
	}
	if _, err := os.Stat(*lb.LogPath); err != nil {
		t.Errorf("log file missing: %v", err)
	}
}

func TestFailureDoesNotRestoreFromBKFile(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	if got, _ := os.ReadFile(f.p.ScriptCacheBK); string(got) != string(stockBytes) {
		t.Fatal("fake scc did not copy stock to .bk")
	}
	mustWrite(t, f.p.ScriptCacheBK, "not the stock file")
	f.addMod("bad", map[string]string{"bad.reds": "BROKEN\n"})
	res, _ := f.build(Options{})
	if res.Status != "failed" || string(f.readCache()) != string(stockBytes) {
		t.Fatalf("status %s, cache restored from .bk", res.Status)
	}
}

func TestErrorAttributedToFailingModOnly(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.addMod("bad", map[string]string{"bad.reds": "BROKEN\n"})
	res, lines := f.build(Options{})
	if res.Status != "failed" {
		t.Fatalf("status = %s", res.Status)
	}
	if len(res.Attributed) != 1 || len(res.Attributed["bad"]) == 0 {
		t.Fatalf("attributed = %v", res.Attributed)
	}
	for _, line := range res.Attributed["bad"] {
		if !strings.Contains(line, "patchwire/bad/") {
			t.Errorf("line not from bad: %s", line)
		}
	}
	if !contains(lines, "Errors in mod 'bad'") || contains(lines, "'good'") {
		t.Errorf("notices = %v", lines)
	}
}

func TestAttributionCapsShownLines(t *testing.T) {
	var out strings.Builder
	for i := 0; i < MaxShownLines+5; i++ {
		out.WriteString("patchwire/bad/bad.reds error\n")
	}
	var lines []string
	printAttribution(attribute(out.String(), "/g/r6/scripts/patchwire", []string{"bad"}), func(s string) { lines = append(lines, s) })
	if len(lines) != MaxShownLines+2 || lines[len(lines)-1] != "  ... more lines in the build log." {
		t.Fatalf("got %d lines, last %q", len(lines), lines[len(lines)-1])
	}
}

func TestSkipWhenUnchanged(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	if res, _ := f.build(Options{}); res.Status != "ok" || f.sccRuns() != 1 {
		t.Fatalf("first build: %s, runs %d", res.Status, f.sccRuns())
	}
	res, lines := f.build(Options{})
	if res.Status != "skipped" || f.sccRuns() != 1 || !contains(lines, "Skipped") {
		t.Fatalf("second build: %s, runs %d", res.Status, f.sccRuns())
	}
	mustWrite(t, filepath.Join(f.repo, "mods", "good", "good.reds"), "public class Good2 {}\n")
	if res, _ := f.build(Options{}); res.Status != "ok" || f.sccRuns() != 2 {
		t.Fatalf("after change: %s, runs %d", res.Status, f.sccRuns())
	}
	if res, _ := f.build(Options{Force: true}); res.Status != "ok" || f.sccRuns() != 3 {
		t.Fatalf("forced: %s, runs %d", res.Status, f.sccRuns())
	}
}

func TestSettingsChangeTriggersRebuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("gig", map[string]string{"gig.reds": goodReds})
	mustWrite(t, filepath.Join(f.repo, "mods", "gig", "mod.json"),
		`{"description":"d","enabled":true,"settings":{"multiplier":{"type":"float","default":2.0,"min":1.0,"max":10.0}}}`)
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build: %s", res.Status)
	}
	if res, _ := f.build(Options{}); res.Status != "skipped" {
		t.Fatalf("unchanged build: %s", res.Status)
	}
	mustWrite(t, filepath.Join(f.repo, "config", "settings.json"), `{"gig": {"multiplier": 4}}`)
	res, _ := f.build(Options{})
	if res.Status != "ok" || f.sccRuns() != 2 {
		t.Fatalf("after settings change: %s, runs %d", res.Status, f.sccRuns())
	}
	gen, err := os.ReadFile(f.owned("gig", "zz_settings.reds"))
	if err != nil || !strings.Contains(string(gen), "return 4.0;") {
		t.Fatalf("generated file: %q, %v", gen, err)
	}
}

func TestZeroEnabledModsRestoresStockWithoutScc(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	f.setEnabled("good", false)
	res, _ := f.build(Options{})
	if res.Status != "ok" || f.sccRuns() != 1 {
		t.Fatalf("status %s, runs %d", res.Status, f.sccRuns())
	}
	if string(f.readCache()) != string(stockBytes) {
		t.Fatal("stock cache not restored")
	}
	entries, _ := os.ReadDir(f.p.OwnedScripts)
	if len(entries) != 0 {
		t.Fatalf("owned scripts not empty: %d entries", len(entries))
	}
}

func TestZeroModsOptionBuildsStockWithoutTouchingModJSON(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	res, _ := f.build(Options{ZeroMods: true})
	if res.Status != "ok" || f.sccRuns() != 0 || len(res.Enabled) != 0 {
		t.Fatalf("status %s, runs %d, enabled %v", res.Status, f.sccRuns(), res.Enabled)
	}
	if !strings.Contains(readFile(t, filepath.Join(f.repo, "mods", "good", "mod.json")), `"enabled":true`) {
		t.Fatal("mod.json was changed by a zero-mods build")
	}
}

func TestMissingSCCIsPreflightError(t *testing.T) {
	f := newFakeGame(t)
	mustChmod(t, f.p.SCC, 0o644)
	err := f.buildErr(Options{})
	var pe *PreflightError
	if !errors.As(err, &pe) || !strings.Contains(pe.Problems[0], "not executable") {
		t.Fatalf("expected a preflight error, got %v", err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWouldRebuildWithoutPreviousBuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	got, err := WouldRebuild(f.p, f.loadState())
	if err != nil || !got {
		t.Fatalf("no previous build: got %v, %v; want true, nil", got, err)
	}
}

func TestWouldRebuildMatchesLastBuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build: %s", res.Status)
	}
	got, err := WouldRebuild(f.p, f.loadState())
	if err != nil || got {
		t.Fatalf("matching build: got %v, %v; want false, nil", got, err)
	}
}

func TestWouldRebuildEnabledFlagChanged(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build: %s", res.Status)
	}
	f.setEnabled("good", false)
	got, err := WouldRebuild(f.p, f.loadState())
	if err != nil || !got {
		t.Fatalf("enabled flag changed: got %v, %v; want true, nil", got, err)
	}
}

func TestWouldRebuildSettingChanged(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("gig", map[string]string{"gig.reds": goodReds})
	mustWrite(t, filepath.Join(f.repo, "mods", "gig", "mod.json"),
		`{"description":"d","enabled":true,"settings":{"multiplier":{"type":"float","default":2.0,"min":1.0,"max":10.0}}}`)
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build: %s", res.Status)
	}
	mustWrite(t, filepath.Join(f.repo, "config", "settings.json"), `{"gig": {"multiplier": 4}}`)
	got, err := WouldRebuild(f.p, f.loadState())
	if err != nil || !got {
		t.Fatalf("setting changed: got %v, %v; want true, nil", got, err)
	}
}

func TestWouldRebuildChangesNothing(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build: %s", res.Status)
	}
	f.setEnabled("good", false)
	root := filepath.Dir(f.repo)
	before := snapshotTree(t, root)
	if _, err := WouldRebuild(f.p, f.loadState()); err != nil {
		t.Fatal(err)
	}
	after := snapshotTree(t, root)
	if before != after {
		t.Fatalf("WouldRebuild changed files:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// snapshotTree lists every path under root with its size and content hash.
func snapshotTree(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			fmt.Fprintf(&b, "d %s\n", rel)
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "f %s %d %x\n", rel, len(data), sha256.Sum256(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestLegacyScriptsFolderIsRemovedByBuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	mustWrite(t, filepath.Join(f.p.LegacyOwnedScripts, "old", "old.reds"), "x")
	res, lines := f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("status = %s", res.Status)
	}
	if _, err := os.Stat(f.p.LegacyOwnedScripts); err == nil {
		t.Fatal("legacy cp2077 folder survived the build")
	}
	if !contains(lines, "Removed the old cp2077 scripts folder: "+f.p.LegacyOwnedScripts+".") {
		t.Errorf("missing removal notice in %v", lines)
	}
}

func TestWouldRebuildWithLegacyScriptsFolder(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	got, err := WouldRebuild(f.p, f.loadState())
	if err != nil || got {
		t.Fatalf("WouldRebuild = %v, %v; want false after a clean build", got, err)
	}
	mustWrite(t, filepath.Join(f.p.LegacyOwnedScripts, "old", "old.reds"), "x")
	got, err = WouldRebuild(f.p, f.loadState())
	if err != nil || !got {
		t.Fatalf("WouldRebuild = %v, %v; want true with the legacy folder present", got, err)
	}
	res, _ := f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("status = %s; the build must not skip while the legacy folder exists", res.Status)
	}
	if _, err := os.Stat(f.p.LegacyOwnedScripts); err == nil {
		t.Fatal("legacy cp2077 folder survived the build")
	}
}
