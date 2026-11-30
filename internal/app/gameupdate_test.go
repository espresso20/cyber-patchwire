package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

type recordingOpener struct{ urls []string }

func (o *recordingOpener) Open(url string) error { o.urls = append(o.urls, url); return nil }

func setPlist(t *testing.T, r repo, version string) {
	t.Helper()
	body := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>` + version + `</string></dict></plist>
`
	if err := os.MkdirAll(filepath.Dir(r.p.InfoPlist), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.p.InfoPlist, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// updatedApp is an app whose game was 2.5.0 with the stock backed up, and is
// now 2.5.1. The cache holds what the test says.
func updatedApp(t *testing.T, cache string) (*App, repo, *fake, *recordingOpener) {
	t.Helper()
	r := newRepo(t)
	r.p.SavesDir = filepath.Join(filepath.Dir(r.p.Repo), "saves")
	if err := os.MkdirAll(filepath.Join(r.p.SavesDir, "manual_1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.p.SavesDir, "manual_1", "sav.dat"), []byte("save"), 0o644); err != nil {
		t.Fatal(err)
	}
	setPlist(t, r, "2.5.0")
	if err := os.MkdirAll(r.p.BackupsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.p.StockBackup, []byte("old stock"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := build.Sha256File(r.p.StockBackup)
	if err != nil {
		t.Fatal(err)
	}
	st := state.Empty()
	st.SetStock(sum, "2.5.0")
	if err := st.Save(r.p.StateFile); err != nil {
		t.Fatal(err)
	}
	setPlist(t, r, "2.5.1")
	if err := os.WriteFile(r.p.ScriptCache, []byte(cache), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &fake{Real: NewReal(r.p)}
	op := &recordingOpener{}
	f.Real.Opener = op
	return New(f), r, f, op
}

func TestGameUpdateDetectsOnceAndBacksUpSaves(t *testing.T) {
	a, r, _, _ := updatedApp(t, "new stock")
	if st, _ := a.Status(); !st.GameUpdated {
		t.Fatal("the strip does not show the update")
	}
	for range 2 {
		info, err := a.GameUpdate()
		if err != nil {
			t.Fatal(err)
		}
		if !info.Pending || info.Old != "2.5.0" || info.New != "2.5.1" || info.Stock != "" || !info.Untested {
			t.Fatalf("info = %+v", info)
		}
		if info.Message != "Cyberpunk updated to 2.5.1 (was 2.5.0). Open Setup to update PatchWire for it." {
			t.Fatalf("message = %q", info.Message)
		}
		if !strings.Contains(info.Note, "Only 2.5.0 is tested") {
			t.Fatalf("note = %q", info.Note)
		}
	}
	list, _ := saves.ForPaths(r.p).List()
	if len(list) != 1 || list[0].Reason != saves.ReasonGameUpdate {
		t.Fatalf("backups = %+v", list)
	}
	if list[0].ID == "" || !strings.HasSuffix(list[0].ID, "-game-update") {
		t.Fatalf("id = %q", list[0].ID)
	}
	if got := backupInfo(list[0]); got.Reason != "game-update" {
		t.Fatalf("backup info = %+v", got)
	}
}

func TestNoUpdateWhenTheVersionMatches(t *testing.T) {
	a, r, _, _ := updatedApp(t, "x")
	setPlist(t, r, "2.5.0")
	info, err := a.GameUpdate()
	if err != nil || info.Pending {
		t.Fatalf("info %+v err %v", info, err)
	}
	if st, _ := a.Status(); st.GameUpdated {
		t.Fatal("the pill shows without an update")
	}
}

func TestBuildAndLaunchRefusalIsAnErrorLine(t *testing.T) {
	a, _, f, _ := updatedApp(t, "x")
	f.buildErr = &build.GameUpdatedError{Old: "2.5.0", New: "2.5.1"}
	res, err := a.Build()
	if err != nil || res.OK || res.Error != "Cyberpunk updated to 2.5.1 (was 2.5.0). Open Setup to update PatchWire for it." {
		t.Fatalf("build: %+v %v", res, err)
	}
}

func TestRefreshStockTakesTheNewScripts(t *testing.T) {
	a, r, _, _ := updatedApp(t, "new stock")
	res, err := a.RefreshStock()
	if err != nil || !res.OK {
		t.Fatalf("res %+v err %v", res, err)
	}
	if got, _ := os.ReadFile(r.p.StockBackup); string(got) != "new stock" {
		t.Fatalf("stock = %q", got)
	}
	if _, err := os.Stat(filepath.Join(r.p.BackupsDir, "final.redscripts.stock.2.5.0")); err != nil {
		t.Fatal("the old backup was not archived")
	}
	info, _ := a.GameUpdate()
	if !info.Pending || info.Stock != "new" {
		t.Fatalf("info = %+v", info)
	}
}

func TestRefreshStockStopsWhenTheCacheIsMissing(t *testing.T) {
	a, r, _, _ := updatedApp(t, "x")
	if err := os.Remove(r.p.ScriptCache); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RefreshStock(); err == nil || !strings.Contains(err.Error(), "cache is missing") {
		t.Fatalf("err = %v", err)
	}
}

func TestLaunchWithoutModsOnAnUpdatedGame(t *testing.T) {
	a, r, _, op := updatedApp(t, "new stock")
	res, err := a.LaunchWithoutMods()
	if err != nil || !res.OK {
		t.Fatalf("res %+v err %v", res, err)
	}
	if got, _ := os.ReadFile(r.p.ScriptCache); string(got) != "new stock" {
		t.Fatalf("cache = %q: the old stock went over the new game", got)
	}
	if len(op.urls) != 1 {
		t.Fatalf("opened %v", op.urls)
	}
}

func TestCheckRedscriptShape(t *testing.T) {
	a, _, f, _ := updatedApp(t, "x")
	f.Real.LatestRedscript = func() (string, error) { return "9.9.9", nil }
	got := a.CheckRedscript()
	// No build log yet, so the installed version is not known.
	if got.Latest != "9.9.9" || got.Level != "info" || got.Release == "" || got.CanInstall {
		t.Fatalf("got %+v", got)
	}
}
