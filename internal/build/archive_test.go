package build

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
)

func (f *fakeGame) arch(parts ...string) string {
	return filepath.Join(append([]string{f.p.ArchiveDir}, parts...)...)
}

func (f *fakeGame) ledger() modarchive.Ledger {
	f.t.Helper()
	l, err := modarchive.Load(f.p)
	if err != nil {
		f.t.Fatal(err)
	}
	return l
}

func (f *fakeGame) install(zip string) importer.Manifest {
	f.t.Helper()
	m, err := importer.New(f.p).Install(zip)
	if err != nil {
		f.t.Fatal(err)
	}
	return m
}

func exists2(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestArchiveOnlyModIsPlacedAndCreatesTheFolder(t *testing.T) {
	f := newFakeGame(t)
	if exists2(f.p.ArchiveDir) {
		t.Fatal("a stock install has no archive/Mac/mod")
	}
	f.install(f.downloadZip("Menu Music-20-1-0-1700000000.zip", map[string]string{"archive/pc/mod/Menu Music.archive": "AUDIO"}))
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("install did not mark the build pending")
	}
	if exists2(f.p.ArchiveDir) {
		t.Fatal("install touched the game folder")
	}

	res, lines := f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("build: %s %v", res.Status, lines)
	}
	if got := readFile(t, f.arch("Menu Music.archive")); got != "AUDIO" {
		t.Fatalf("placed file: %q", got)
	}
	if !contains(lines, "Placed archive Menu Music.archive (menu-music).") {
		t.Fatalf("no placement line: %v", lines)
	}
	if f.sccRuns() != 0 {
		t.Fatal("an archive-only mod ran scc")
	}
	if exists2(f.owned("menu-music")) {
		t.Fatal("an archive-only mod got a scripts folder")
	}
	l := f.ledger()
	if !l.CreatedDir || len(l.Files) != 1 || l.Files[0].Name != "Menu Music.archive" || l.Files[0].Mod != "menu-music" || l.Files[0].SHA256 != f.sha(f.arch("Menu Music.archive")) {
		t.Fatalf("ledger: %+v", l)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); pending {
		t.Fatal("pending right after the build")
	}
	// A second build changes nothing.
	if res, _ := f.build(Options{}); res.Status != "skipped" {
		t.Fatalf("second build: %s", res.Status)
	}
}

func TestEverySourceLayoutLandsFlatWithTheOriginalName(t *testing.T) {
	for _, src := range []string{"archive/pc/mod/Zed Menu.archive", "archive/Mac/mod/Zed Menu.archive", "Zed Menu.archive", "Wrapper/Zed Menu.archive"} {
		t.Run(src, func(t *testing.T) {
			f := newFakeGame(t)
			f.install(f.downloadZip("Zed-21-1-0-1700000000.zip", map[string]string{src: "A"}))
			f.build(Options{})
			if got := readFile(t, f.arch("Zed Menu.archive")); got != "A" {
				t.Fatalf("placed file: %q", got)
			}
			entries, _ := os.ReadDir(f.p.ArchiveDir)
			if len(entries) != 1 {
				t.Fatalf("archive folder holds %d entries", len(entries))
			}
		})
	}
}

func TestMixedModDeploysScriptsAndArchives(t *testing.T) {
	f := newFakeGame(t)
	f.install(f.downloadZip("Both-22-1-0-1700000000.zip", map[string]string{
		"r6/scripts/B/b.reds":         "public class B {}\n",
		"archive/pc/mod/both.archive": "BIN",
	}))
	res, lines := f.build(Options{})
	if res.Status != "ok" || !res.Compiled || f.sccRuns() != 1 {
		t.Fatalf("build: %s %v", res.Status, lines)
	}
	if got := readFile(t, f.owned("both", "B", "b.reds")); got != "public class B {}\n" {
		t.Fatalf("script: %q", got)
	}
	if got := readFile(t, f.arch("both.archive")); got != "BIN" {
		t.Fatalf("archive: %q", got)
	}
}

func TestDisablingAnArchiveModRemovesItAtTheNextBuild(t *testing.T) {
	f := newFakeGame(t)
	im := importer.New(f.p)
	f.install(f.downloadZip("Menu-23-1-0-1700000000.zip", map[string]string{"menu.archive": "A"}))
	f.build(Options{})

	if err := im.SetEnabled("menu", false); err != nil {
		t.Fatal(err)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("disabling an archive mod did not mark the build pending")
	}
	if !exists2(f.arch("menu.archive")) {
		t.Fatal("disable touched the game before the build")
	}
	_, lines := f.build(Options{})
	if exists2(f.arch("menu.archive")) {
		t.Fatal("disabled archive is still in the game")
	}
	if !contains(lines, "Removed archive menu.archive (menu).") {
		t.Fatalf("no removal line: %v", lines)
	}
	if len(f.ledger().Files) != 0 {
		t.Fatalf("ledger still lists files: %+v", f.ledger())
	}
	if !exists2(f.p.ArchiveDir) {
		t.Fatal("a build removed the archive folder; only Reset and Uninstall do")
	}

	// Enabling brings it back, and toggling changes the signature both ways.
	if err := im.SetEnabled("menu", true); err != nil {
		t.Fatal(err)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("enabling did not mark the build pending")
	}
	f.build(Options{})
	if !exists2(f.arch("menu.archive")) {
		t.Fatal("re-enabled archive was not placed")
	}
}

func TestRemovingAnArchiveModRemovesItAtTheNextBuild(t *testing.T) {
	f := newFakeGame(t)
	f.install(f.downloadZip("Gone-24-1-0-1700000000.zip", map[string]string{"gone.archive": "A"}))
	f.build(Options{})
	if err := importer.New(f.p).Remove("gone"); err != nil {
		t.Fatal(err)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("remove did not mark the build pending")
	}
	f.build(Options{})
	if exists2(f.arch("gone.archive")) {
		t.Fatal("removed mod's archive is still in the game")
	}
}

func TestSignatureNamesTheEnabledArchives(t *testing.T) {
	f := newFakeGame(t)
	f.install(f.downloadZip("Sig-25-1-0-1700000000.zip", map[string]string{"Sig.archive": "A"}))
	set, err := discoverMods(f.p, false)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := set.signature["archive:sig.archive"]
	if !ok || got != f.sha(filepath.Join(f.p.DownloadedDir, "sig", "Sig.archive")) {
		t.Fatalf("signature: %v", set.signature)
	}
	if err := importer.New(f.p).SetEnabled("sig", false); err != nil {
		t.Fatal(err)
	}
	set, _ = discoverMods(f.p, false)
	if _, ok := set.signature["archive:sig.archive"]; ok {
		t.Fatalf("a disabled mod's archive is in the signature: %v", set.signature)
	}
}

func TestAHandEditedArchiveIsKeptWithAWarning(t *testing.T) {
	f := newFakeGame(t)
	im := importer.New(f.p)
	f.install(f.downloadZip("Edited-26-1-0-1700000000.zip", map[string]string{"edited.archive": "ORIGINAL"}))
	f.build(Options{})
	mustWrite(t, f.arch("edited.archive"), "HAND MADE")

	if err := im.SetEnabled("edited", false); err != nil {
		t.Fatal(err)
	}
	_, lines := f.build(Options{})
	if got := readFile(t, f.arch("edited.archive")); got != "HAND MADE" {
		t.Fatalf("a hand-edited file was deleted or replaced: %q", got)
	}
	if !contains(lines, "Kept archive edited.archive: it was changed after PatchWire placed it") {
		t.Fatalf("no warning: %v", lines)
	}

	// Enabled again, it is still not overwritten.
	if err := im.SetEnabled("edited", true); err != nil {
		t.Fatal(err)
	}
	_, lines = f.build(Options{})
	if got := readFile(t, f.arch("edited.archive")); got != "HAND MADE" {
		t.Fatalf("a hand-edited file was overwritten: %q", got)
	}
	if !contains(lines, "won't overwrite") {
		t.Fatalf("no warning: %v", lines)
	}
}

func TestUnmanagedArchiveIsNeverTouchedAndBlocksASameNameInstall(t *testing.T) {
	f := newFakeGame(t)
	mustWrite(t, f.arch("Main Menu Music.archive"), "MINE")
	f.install(f.downloadZip("Other-27-1-0-1700000000.zip", map[string]string{"other.archive": "A"}))
	f.build(Options{})
	if got := readFile(t, f.arch("Main Menu Music.archive")); got != "MINE" {
		t.Fatalf("unmanaged file changed: %q", got)
	}
	if l := f.ledger(); l.CreatedDir {
		t.Fatal("PatchWire claimed a folder it did not create")
	}

	for _, name := range []string{"Main Menu Music.archive", "main menu music.ARCHIVE"} {
		rep, err := importer.New(f.p).Inspect(f.downloadZip("Clash-28-1-0-1700000000.zip", map[string]string{"archive/pc/mod/" + name: "X"}))
		if err != nil {
			t.Fatal(err)
		}
		if rep.Verdict != importer.VerdictRefused || !strings.Contains(strings.Join(rep.Reasons, " "), "Main Menu Music.archive") {
			t.Fatalf("%q: %s %v", name, rep.Verdict, rep.Reasons)
		}
		if _, err := importer.New(f.p).Install(rep.File); err == nil {
			t.Fatal("Install accepted a clashing archive")
		} else {
			var re *importer.RefusedError
			if !errors.As(err, &re) {
				t.Fatalf("error is %T: %v", err, err)
			}
		}
	}
}

func TestTwoDownloadedModsCannotShareAnArchiveName(t *testing.T) {
	f := newFakeGame(t)
	f.install(f.downloadZip("First-29-1-0-1700000000.zip", map[string]string{"Same.archive": "A"}))
	rep, err := importer.New(f.p).Inspect(f.downloadZip("Second-30-1-0-1700000000.zip", map[string]string{"archive/pc/mod/same.ARCHIVE": "B"}))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Verdict != importer.VerdictRefused || !strings.Contains(strings.Join(rep.Reasons, " "), "downloaded mod 'First'") {
		t.Fatalf("%s %v", rep.Verdict, rep.Reasons)
	}
}

func TestUpdatedArchiveReplacesTheOldOne(t *testing.T) {
	f := newFakeGame(t)
	f.install(f.downloadZip("Up-31-1-0-1700000000.zip", map[string]string{"up.archive": "V1"}))
	f.build(Options{})
	f.install(f.downloadZip("Up-31-2-0-1700000100.zip", map[string]string{"up.archive": "V2"}))
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("update did not mark the build pending")
	}
	f.build(Options{})
	if got := readFile(t, f.arch("up.archive")); got != "V2" {
		t.Fatalf("placed file: %q", got)
	}
	if l := f.ledger(); len(l.Files) != 1 || l.Files[0].SHA256 != f.sha(f.arch("up.archive")) {
		t.Fatalf("ledger: %+v", l)
	}
}

func TestSafeModeRemovesPlacedArchives(t *testing.T) {
	f := newFakeGame(t)
	f.install(f.downloadZip("Safe-32-1-0-1700000000.zip", map[string]string{"safe.archive": "A"}))
	f.build(Options{})
	f.build(Options{ZeroMods: true})
	if exists2(f.arch("safe.archive")) {
		t.Fatal("safe mode left a placed archive in the game")
	}
}

func TestLedgerFileFormat(t *testing.T) {
	f := newFakeGame(t)
	f.install(f.downloadZip("Fmt-33-1-0-1700000000.zip", map[string]string{"fmt.archive": "A"}))
	f.build(Options{})
	data, err := os.ReadFile(f.p.ArchiveLedger)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["schema"] != float64(1) || raw["created_dir"] != true || filepath.Base(f.p.ArchiveLedger) != "archives.json" || filepath.Base(filepath.Dir(f.p.ArchiveLedger)) != "state" {
		t.Fatalf("ledger: %s at %s", data, f.p.ArchiveLedger)
	}
}
