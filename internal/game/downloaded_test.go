package game

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/importer"
)

func zipTo(t *testing.T, path string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for n, body := range files {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	_ = out.Close()
}

func TestResetRemovesDownloadedModsFromTheGame(t *testing.T) {
	p := newFixture(t)
	src := filepath.Join(t.TempDir(), "Dl Mod-5-1-0-1700000000.zip")
	zipTo(t, src, map[string]string{"r6/scripts/D/d.reds": "public class D {}\n"})
	if _, err := importer.New(p).Install(src); err != nil {
		t.Fatal(err)
	}
	if _, err := build.Run(p, buildOpts(&okCompiler{})); err != nil {
		t.Fatal(err)
	}
	deployed := filepath.Join(p.OwnedScripts, "dl-mod", "D", "d.reds")
	if !exists(deployed) {
		t.Fatalf("the build did not deploy %s", deployed)
	}
	if err := Reset(p, ResetOptions{Confirm: func(string) bool { return true }, Notify: func(string) {}}); err != nil {
		t.Fatal(err)
	}
	if exists(deployed) || exists(p.OwnedScripts) {
		t.Fatal("Reset left the downloaded mod in the game")
	}
	if !exists(filepath.Join(p.DownloadedDir, "dl-mod", "patchwire.json")) {
		t.Fatal("Reset deleted the downloaded mod store")
	}
}

func TestUninstallRemovesDownloadedModsFromTheGame(t *testing.T) {
	p := installed(t)
	deployed := filepath.Join(p.OwnedScripts, "dl-mod", "D", "d.reds")
	write(t, deployed, "public class D {}\n")
	write(t, filepath.Join(p.DownloadedDir, "dl-mod", "patchwire.json"), "{}")
	err := Uninstall(p, UninstallOptions{Confirm: confirmYes, Notify: func(string) {}, Runner: fakeRunner{code: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if exists(deployed) || exists(p.OwnedScripts) {
		t.Fatal("Uninstall left the downloaded mod in the game")
	}
	if !exists(filepath.Join(p.DownloadedDir, "dl-mod", "patchwire.json")) {
		t.Fatal("Uninstall deleted the downloaded mod store")
	}
}
