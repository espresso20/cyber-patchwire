package build

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/saves"
)

// builtGame returns a fake game that has had one good build on 2.5.0, with a
// save folder holding one file.
func builtGame(t *testing.T) *fakeGame {
	t.Helper()
	f := newFakeGame(t)
	f.p.SavesDir = filepath.Join(filepath.Dir(f.repo), "saves")
	mustWrite(t, filepath.Join(f.p.SavesDir, "manual_1", "sav.dat"), "save")
	f.addMod("good", map[string]string{"good.reds": goodReds})
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("setup build: %s", res.Status)
	}
	return f
}

func TestOnlyAVersionChangeIsAGameUpdate(t *testing.T) {
	f := builtGame(t)
	if got := PendingGameUpdate(f.p, f.loadState()); got != nil {
		t.Fatalf("same version: %+v", got)
	}
	// A different cache with the same version is not an update.
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	if got := PendingGameUpdate(f.p, f.loadState()); got != nil {
		t.Fatalf("cache change only: %+v", got)
	}
	f.setVersion("2.5.1")
	got := PendingGameUpdate(f.p, f.loadState())
	if got == nil || got.Old != "2.5.0" || got.New != "2.5.1" || got.Stock != "" {
		t.Fatalf("version change: %+v", got)
	}
	f.setVersion("2.5.0")
	if got := PendingGameUpdate(f.p, f.loadState()); got != nil {
		t.Fatalf("version back: %+v", got)
	}
}

func TestNoRecordedVersionIsNotAnUpdate(t *testing.T) {
	f := newFakeGame(t)
	if got := PendingGameUpdate(f.p, f.loadState()); got != nil {
		t.Fatalf("fresh install: %+v", got)
	}
}

func TestBuildRefusedOnAnUpdatedGameAndSavesBackedUpOnce(t *testing.T) {
	f := builtGame(t)
	f.setVersion("2.5.1")
	stockBefore := f.sha(f.p.StockBackup)
	runs := f.sccRuns()

	for range 2 {
		err := f.buildErr(Options{})
		var ge *GameUpdatedError
		if !errors.As(err, &ge) {
			t.Fatalf("expected GameUpdatedError, got %v", err)
		}
		if err.Error() != "Cyberpunk updated to 2.5.1 (was 2.5.0). Open Setup to update PatchWire for it." {
			t.Fatalf("message = %q", err.Error())
		}
	}
	if f.sccRuns() != runs {
		t.Fatal("the compiler ran on an updated game")
	}
	if f.sha(f.p.StockBackup) != stockBefore {
		t.Fatal("the stock backup changed")
	}
	list, err := saves.ForPaths(f.p).List()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, b := range list {
		if b.Reason == saves.ReasonGameUpdate {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("game-update backups = %d, want 1 (%+v)", n, list)
	}
	rec := f.loadState().GameUpdate()
	if rec == nil || rec.Detected == "" || rec.SavesBackup == "" || rec.Old != "2.5.0" || rec.New != "2.5.1" {
		t.Fatalf("record = %+v", rec)
	}
	// A second new version gets its own backup.
	f.setVersion("2.5.2")
	_ = f.buildErr(Options{})
	list, _ = saves.ForPaths(f.p).List()
	n = 0
	for _, b := range list {
		if b.Reason == saves.ReasonGameUpdate {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("after a second update: %d backups", n)
	}
}

func TestGameUpdateBackupSurvivesPrune(t *testing.T) {
	f := builtGame(t)
	f.setVersion("2.5.1")
	_ = f.buildErr(Options{})
	s := saves.ForPaths(f.p)
	for i := range saves.KeepPreBuild + 2 {
		mustWrite(t, filepath.Join(f.p.SavesDir, "manual_1", "sav.dat"), strings.Repeat("x", i+2))
		if err := s.BeforeBuild(nil); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := s.List()
	for _, b := range list {
		if b.Reason == saves.ReasonGameUpdate {
			return
		}
	}
	t.Fatal("the game-update backup was pruned")
}

func TestRefreshTakesNewStockWhenUpdateReplacedTheScripts(t *testing.T) {
	f := builtGame(t)
	f.setVersion("2.5.1")
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	// The scc copy of the old scripts is left over from before the update.
	mustWrite(t, f.p.ScriptCacheBK, string(stockBytes))
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(f.p.ScriptCacheBK, past, past); err != nil {
		t.Fatal(err)
	}
	_ = f.buildErr(Options{}) // records the update

	st := f.loadState()
	res, err := RefreshStock(f.p, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stock != StockNew || res.Archived != "final.redscripts.stock.2.5.0" {
		t.Fatalf("result = %+v", res)
	}
	if got, _ := os.ReadFile(filepath.Join(f.p.BackupsDir, res.Archived)); string(got) != string(stockBytes) {
		t.Fatal("the old backup was not archived")
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(updatedBytes) {
		t.Fatal("the new stock is not the updated cache")
	}
	if _, err := os.Stat(f.p.ScriptCacheBK); err == nil {
		t.Error("the stale .bk is still in place")
	}
	if _, err := os.Stat(filepath.Join(f.p.BackupsDir, "final.redscripts.bk.2.5.0")); err != nil {
		t.Error("the stale .bk was not parked")
	}
	st = f.loadState()
	if st.StockGameVersion() != "2.5.1" || st.StockSHA256() != f.sha(f.p.StockBackup) || st.GameUpdate().Stock != StockNew {
		t.Fatalf("state: %q %q %+v", st.StockGameVersion(), st.StockSHA256(), st.GameUpdate())
	}

	// The rebuild runs and clears the update.
	res2, _ := f.build(Options{})
	if res2.Status != "ok" {
		t.Fatalf("rebuild: %s", res2.Status)
	}
	st = f.loadState()
	if st.GameUpdate() != nil || PendingGameUpdate(f.p, st) != nil {
		t.Fatalf("update not cleared: %+v", st.GameUpdate())
	}
	if !strings.HasPrefix(string(f.readCache()), builtMarker) {
		t.Fatal("the cache is not the new build")
	}
}

func TestRefreshKeepsStockWhenCacheStillHoldsTheBuild(t *testing.T) {
	f := builtGame(t)
	f.setVersion("2.5.1")
	stockBefore := f.sha(f.p.StockBackup)
	cacheBefore := f.sha(f.p.ScriptCache)
	_ = f.buildErr(Options{})

	res, err := RefreshStock(f.p, f.loadState(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stock != StockKept || res.Archived != "" {
		t.Fatalf("result = %+v", res)
	}
	if f.sha(f.p.StockBackup) != stockBefore || f.sha(f.p.ScriptCache) != cacheBefore {
		t.Fatal("a file changed")
	}
	if _, err := os.Stat(filepath.Join(f.p.BackupsDir, "final.redscripts.stock.2.5.0")); err == nil {
		t.Fatal("the old backup was archived")
	}

	// Nothing else changed, but the rebuild still compiles.
	runs := f.sccRuns()
	res2, _ := f.build(Options{})
	if res2.Status != "ok" || f.sccRuns() != runs+1 {
		t.Fatalf("rebuild: %s, scc runs %d to %d", res2.Status, runs, f.sccRuns())
	}
	st := f.loadState()
	if st.GameUpdate() != nil || st.StockGameVersion() != "2.5.1" {
		t.Fatalf("state: %+v %q", st.GameUpdate(), st.StockGameVersion())
	}
}

func TestRefreshKeepsStockWhenCacheStillEqualsTheStock(t *testing.T) {
	f := newFakeGame(t)
	if res, _ := f.build(Options{}); res.Status != "ok" { // no mods: the cache stays stock
		t.Fatalf("build: %s", res.Status)
	}
	f.setVersion("2.5.1")
	_ = f.buildErr(Options{})
	res, err := RefreshStock(f.p, f.loadState(), nil)
	if err != nil || res.Stock != StockKept {
		t.Fatalf("result %+v, err %v", res, err)
	}
}

func TestRefreshStopsWhenTheCacheLooksLikeAForeignBuild(t *testing.T) {
	f := builtGame(t)
	f.setVersion("2.5.1")
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	mustWrite(t, f.p.ScriptCacheBK, "scc copy")
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(f.p.ScriptCacheBK, future, future); err != nil {
		t.Fatal(err)
	}
	_ = f.buildErr(Options{})
	stockBefore := f.sha(f.p.StockBackup)

	_, err := RefreshStock(f.p, f.loadState(), nil)
	var se *StockError
	if !errors.As(err, &se) || !strings.Contains(err.Error(), "Verify the game files in Steam") {
		t.Fatalf("expected a stock error, got %v", err)
	}
	if f.sha(f.p.StockBackup) != stockBefore {
		t.Fatal("the stock backup changed")
	}
	if rec := f.loadState().GameUpdate(); rec == nil || rec.Stock != "" {
		t.Fatalf("record = %+v", rec)
	}
	// Still refused.
	if err := f.buildErr(Options{}); err == nil {
		t.Fatal("the build ran")
	}
}

func TestRefreshStopsWhenTheCacheIsMissingOrTheBackupIsDamaged(t *testing.T) {
	f := builtGame(t)
	f.setVersion("2.5.1")
	_ = f.buildErr(Options{})
	mustWrite(t, f.p.StockBackup, "damaged")
	if _, err := RefreshStock(f.p, f.loadState(), nil); err == nil || !strings.Contains(err.Error(), "does not match its record") {
		t.Fatalf("damaged backup: %v", err)
	}
	if err := os.Remove(f.p.ScriptCache); err != nil {
		t.Fatal(err)
	}
	if _, err := RefreshStock(f.p, f.loadState(), nil); err == nil || !strings.Contains(err.Error(), "cache is missing") {
		t.Fatalf("missing cache: %v", err)
	}
}

func TestRestoreStockRefusesAnOldVersionBackup(t *testing.T) {
	f := builtGame(t)
	f.setVersion("2.5.1")
	before := f.sha(f.p.ScriptCache)
	err := RestoreStock(f.p, f.loadState())
	if err == nil || !strings.Contains(err.Error(), "Restoring it would break the game") {
		t.Fatalf("err = %v", err)
	}
	if f.sha(f.p.ScriptCache) != before {
		t.Fatal("the cache was overwritten")
	}
}

func TestEnsureStockDoesNotAutoRefreshOnAVersionChange(t *testing.T) {
	f := builtGame(t)
	f.setVersion("2.5.1")
	mustWrite(t, f.p.ScriptCache, string(updatedBytes))
	err := EnsureStock(f.p, f.loadState(), nil)
	var ge *GameUpdatedError
	if !errors.As(err, &ge) {
		t.Fatalf("err = %v", err)
	}
	if got, _ := os.ReadFile(f.p.StockBackup); string(got) != string(stockBytes) {
		t.Fatal("the stock backup changed")
	}
}
