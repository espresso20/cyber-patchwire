package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
)

// withArchiveMod installs a downloaded archive mod and builds, so the ledger
// and the placed file exist.
func withArchiveMod(t *testing.T, p config.Paths) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "Tune-6-1-0-1700000000.zip")
	zipTo(t, src, map[string]string{"archive/pc/mod/tune.archive": "AUDIO"})
	if _, err := importer.New(p).Install(src); err != nil {
		t.Fatal(err)
	}
	if _, err := build.Run(p, buildOpts(&okCompiler{})); err != nil {
		t.Fatal(err)
	}
	placed := filepath.Join(p.ArchiveDir, "tune.archive")
	if !exists(placed) {
		t.Fatalf("the build did not place %s", placed)
	}
	return placed
}

func TestResetRemovesOnlyLedgerArchivesAndTheFolderItCreated(t *testing.T) {
	p := newFixture(t)
	placed := withArchiveMod(t, p)
	var notes []string
	if err := Reset(p, ResetOptions{Confirm: func(string) bool { return true }, Notify: func(s string) { notes = append(notes, s) }}); err != nil {
		t.Fatal(err)
	}
	if exists(placed) || exists(p.ArchiveDir) {
		t.Fatalf("Reset left the archive or the folder it created: %v", notes)
	}
	if exists(p.ArchiveLedger) {
		t.Fatal("Reset left the ledger")
	}
	if !exists(filepath.Join(p.DownloadedDir, "tune", "patchwire.json")) {
		t.Fatal("Reset deleted the downloaded mod store")
	}
}

func TestResetKeepsUnmanagedFilesAndAFolderItDidNotCreate(t *testing.T) {
	p := newFixture(t)
	write(t, filepath.Join(p.ArchiveDir, "Main Menu Music.archive"), "MINE")
	placed := withArchiveMod(t, p)
	if err := Reset(p, ResetOptions{Confirm: func(string) bool { return true }, Notify: func(string) {}}); err != nil {
		t.Fatal(err)
	}
	if exists(placed) {
		t.Fatal("Reset left the placed archive")
	}
	if got, err := os.ReadFile(filepath.Join(p.ArchiveDir, "Main Menu Music.archive")); err != nil || string(got) != "MINE" {
		t.Fatalf("unmanaged file: %q %v", got, err)
	}
}

func TestResetKeepsACreatedFolderThatIsNotEmpty(t *testing.T) {
	p := newFixture(t)
	withArchiveMod(t, p)
	write(t, filepath.Join(p.ArchiveDir, "later.archive"), "ADDED AFTER")
	if err := Reset(p, ResetOptions{Confirm: func(string) bool { return true }, Notify: func(string) {}}); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(p.ArchiveDir, "later.archive")) {
		t.Fatal("Reset deleted a file PatchWire did not place")
	}
}

func TestResetKeepsAHandEditedArchive(t *testing.T) {
	p := newFixture(t)
	placed := withArchiveMod(t, p)
	write(t, placed, "HAND MADE")
	var notes []string
	if err := Reset(p, ResetOptions{Confirm: func(string) bool { return true }, Notify: func(s string) { notes = append(notes, s) }}); err != nil {
		t.Fatal(err)
	}
	if !exists(placed) || !strings.Contains(strings.Join(notes, "\n"), "Kept archive tune.archive") {
		t.Fatalf("hand-edited file: exists %v, notes %v", exists(placed), notes)
	}
}

func TestUninstallRemovesLedgerArchivesAndKeepsUnmanagedFiles(t *testing.T) {
	p := installed(t)
	write(t, filepath.Join(p.ArchiveDir, "mine.archive"), "MINE")
	write(t, filepath.Join(p.ArchiveDir, "tune.archive"), "AUDIO")
	sum, err := build.Sha256File(filepath.Join(p.ArchiveDir, "tune.archive"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, p.ArchiveLedger, `{"schema":1,"created_dir":false,"files":[{"name":"tune.archive","sha256":"`+sum+`","mod":"tune"}]}`)
	if preview := strings.Join(UninstallPreview(p), "\n"); !strings.Contains(preview, "tune.archive") || strings.Contains(preview, "mine.archive") {
		t.Fatalf("preview: %s", preview)
	}
	if err := Uninstall(p, UninstallOptions{Confirm: confirmYes, Notify: func(string) {}, Runner: fakeRunner{code: 1}}); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(p.ArchiveDir, "tune.archive")) {
		t.Fatal("Uninstall left the placed archive")
	}
	if !exists(filepath.Join(p.ArchiveDir, "mine.archive")) {
		t.Fatal("Uninstall deleted an unmanaged archive")
	}
	if exists(p.ArchiveLedger) {
		t.Fatal("Uninstall left the ledger")
	}
}

func TestUninstallRemovesTheFolderItCreated(t *testing.T) {
	p := installed(t)
	write(t, filepath.Join(p.ArchiveDir, "tune.archive"), "AUDIO")
	sum, _ := build.Sha256File(filepath.Join(p.ArchiveDir, "tune.archive"))
	write(t, p.ArchiveLedger, `{"schema":1,"created_dir":true,"files":[{"name":"tune.archive","sha256":"`+sum+`","mod":"tune"}]}`)
	if err := Uninstall(p, UninstallOptions{Confirm: confirmYes, Notify: func(string) {}, Runner: fakeRunner{code: 1}}); err != nil {
		t.Fatal(err)
	}
	if exists(p.ArchiveDir) {
		t.Fatal("Uninstall left the folder PatchWire created")
	}
}
