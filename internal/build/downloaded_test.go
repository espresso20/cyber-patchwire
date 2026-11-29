package build

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/importer"
)

// downloadZip writes a Nexus-named zip with the given files in the fake game's
// sibling downloads folder and returns its path.
func (f *fakeGame) downloadZip(name string, files map[string]string) string {
	f.t.Helper()
	dir := filepath.Join(filepath.Dir(f.repo), "dl")
	mustMkdir(f.t, dir)
	p := filepath.Join(dir, name)
	out, err := os.Create(p)
	if err != nil {
		f.t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for n, body := range files {
		w, err := zw.Create(n)
		if err != nil {
			f.t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		f.t.Fatal(err)
	}
	_ = out.Close()
	return p
}

func TestDownloadedModsGoThroughTheSameBuild(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	im := importer.New(f.p)
	if res, _ := f.build(Options{}); res.Status != "ok" {
		t.Fatalf("first build: %s", res.Status)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); pending {
		t.Fatal("pending right after a build")
	}

	// Installing marks the build pending and leaves the game folder alone.
	if _, err := im.Install(f.downloadZip("Extra Mod-10-1-0-1700000000.zip", map[string]string{"Extra/r6/scripts/Extra/extra.reds": "public class Extra {}\n"})); err != nil {
		t.Fatal(err)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("install did not mark the build pending")
	}
	if _, err := os.Stat(f.owned("extra-mod")); err == nil {
		t.Fatal("install touched the game folder")
	}

	res, lines := f.build(Options{})
	if res.Status != "ok" || !res.Compiled {
		t.Fatalf("build: %s %v", res.Status, lines)
	}
	if got := strings.Join(res.Enabled, ","); got != "good,extra-mod" {
		t.Fatalf("enabled: %s", got)
	}
	deployed := f.owned("extra-mod", "Extra", "extra.reds")
	if got := readFile(t, deployed); got != "public class Extra {}\n" {
		t.Fatalf("deployed file: %q", got)
	}
	if !strings.Contains(string(f.readCache()), "public class Extra {}") {
		t.Fatal("compiled cache does not include the downloaded mod")
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); pending {
		t.Fatal("pending right after building the downloaded mod")
	}

	// Disable: pending, and the next build drops it from the game.
	if err := im.SetEnabled("extra-mod", false); err != nil {
		t.Fatal(err)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("disable did not mark the build pending")
	}
	f.build(Options{})
	if _, err := os.Stat(f.owned("extra-mod")); err == nil {
		t.Fatal("disabled mod is still deployed")
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); pending {
		t.Fatal("still pending after building the disable")
	}

	// Enable, build, then remove: pending, and the build clears the folder.
	if err := im.SetEnabled("extra-mod", true); err != nil {
		t.Fatal(err)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("enable did not mark the build pending")
	}
	f.build(Options{})
	if _, err := os.Stat(deployed); err != nil {
		t.Fatal("enabled mod was not deployed")
	}
	if err := im.Remove("extra-mod"); err != nil {
		t.Fatal(err)
	}
	if pending, _ := WouldRebuild(f.p, f.loadState()); !pending {
		t.Fatal("remove did not mark the build pending")
	}
	f.build(Options{})
	if _, err := os.Stat(f.owned("extra-mod")); err == nil {
		t.Fatal("removed mod is still deployed")
	}
}

func TestErrorInADownloadedModIsAttributedToIt(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	if _, err := importer.New(f.p).Install(f.downloadZip("Bad Mod-11-1-0-1700000000.zip", map[string]string{"r6/scripts/Bad/bad.reds": "BROKEN\n"})); err != nil {
		t.Fatal(err)
	}
	res, _ := f.build(Options{})
	if res.Status != "failed" || len(res.Attributed["bad-mod"]) == 0 || len(res.Attributed["good"]) != 0 {
		t.Fatalf("%s %v", res.Status, res.Attributed)
	}
}

func TestSafeModeBuildsWithoutDownloadedMods(t *testing.T) {
	f := newFakeGame(t)
	if _, err := importer.New(f.p).Install(f.downloadZip("Safe Mod-12-1-0-1700000000.zip", map[string]string{"r6/scripts/S/s.reds": goodReds})); err != nil {
		t.Fatal(err)
	}
	res, _ := f.build(Options{ZeroMods: true})
	if res.Status != "ok" || len(res.Enabled) != 0 {
		t.Fatalf("%s %v", res.Status, res.Enabled)
	}
	if _, err := os.Stat(f.owned("safe-mod")); err == nil {
		t.Fatal("safe mode deployed a downloaded mod")
	}
}

func TestSlottedLine(t *testing.T) {
	n := func(v int) *int { return &v }
	cases := []struct {
		mods int
		w    *int
		want string
	}{
		{1, n(0), "Build preem. 1 mod slotted, 0 warnings."},
		{2, n(0), "Build preem. 2 mods slotted, 0 warnings."},
		{2, n(1), "Build done. 2 mods slotted, 1 warning."},
		{3, n(4), "Build done. 3 mods slotted, 4 warnings."},
		{1, nil, "Build done. 1 mod slotted."},
		{0, nil, "Build done. 0 mods slotted."},
	}
	for _, c := range cases {
		if got := SlottedLine(c.mods, c.w); got != c.want {
			t.Errorf("SlottedLine(%d, %v) = %q, want %q", c.mods, c.w, got, c.want)
		}
	}
}
