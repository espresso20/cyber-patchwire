package cli

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zipAt(t *testing.T, dir, name string, files map[string]string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	out, err := os.Create(p)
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
	return p
}

func (h *harness) downloads() string { return filepath.Join(filepath.Dir(h.p.Repo), "dl") }

func (h *harness) goodZip(name string) string {
	return zipAt(h.t, h.downloads(), name, map[string]string{"Pretty/r6/scripts/Pretty/p.reds": "module Pretty\n"})
}

func TestAddAsksThenInstalls(t *testing.T) {
	h := newHarness(t, "y\n")
	file := h.goodZip("Pretty Mod-31-1-0-1700000000.zip")
	code, out, _ := h.run("add", file)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, want := range []string{"Pretty Mod v1.0 (Nexus mod 31)", "kind: redscript", "r6/scripts/patchwire/pretty-mod/Pretty/p.reds", "Install Pretty Mod? [y/N]", "Slotted in.", "patchwire build"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(h.p.DownloadedDir, "pretty-mod", "patchwire.json")); err != nil {
		t.Fatal("manifest missing")
	}
	if _, err := os.Stat(h.p.OwnedScripts); err == nil {
		t.Fatal("add touched the game folder")
	}
}

func TestAddDeclined(t *testing.T) {
	h := newHarness(t, "n\n")
	file := h.goodZip("Pretty Mod-31-1-0-1700000000.zip")
	code, out, _ := h.run("add", file)
	if code != 0 || !strings.Contains(out, "Cancelled. Nothing was installed.") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(h.p.DownloadedDir); err == nil {
		t.Fatal("declined add created the store")
	}
}

func TestAddYesSkipsTheQuestionAndEmptyInputWouldDecline(t *testing.T) {
	h := newHarness(t, "")
	file := h.goodZip("Pretty Mod-31-1-0-1700000000.zip")
	if code, out, _ := h.run("add", file); code != 0 || !strings.Contains(out, "Cancelled") {
		t.Fatalf("empty input should decline: %d %s", code, out)
	}
	code, out, _ := h.run("add", "--yes", file)
	if code != 0 || strings.Contains(out, "[y/N]") || !strings.Contains(out, "Slotted in.") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestAddRefusedExplainsAndExitsNonZero(t *testing.T) {
	h := newHarness(t, "")
	file := zipAt(t, h.downloads(), "Cet Mod-32-1-0-1700000001.zip", map[string]string{
		"bin/x64/plugins/cyber_engine_tweaks/mods/c/init.lua": "x",
		"red4ext/plugins/C/C.dll":                             "MZ",
	})
	code, out, _ := h.run("add", "--yes", file)
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"Can't install this one", "Cyber Engine Tweaks", "RED4ext"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(h.p.DownloadedDir); err == nil {
		t.Fatal("a refused add created the store")
	}
}

func TestAddAlreadyInstalled(t *testing.T) {
	h := newHarness(t, "")
	file := h.goodZip("Pretty Mod-31-1-0-1700000000.zip")
	h.run("add", "--yes", file)
	code, out, _ := h.run("add", file)
	if code != 0 || !strings.Contains(out, "Already installed") || strings.Contains(out, "[y/N]") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestAddUpdate(t *testing.T) {
	h := newHarness(t, "")
	h.run("add", "--yes", h.goodZip("Pretty Mod-31-1-0-1700000000.zip"))
	h.run("mods", "disable", "pretty-mod")
	newer := zipAt(t, h.downloads(), "Pretty Mod-31-2-0-1700000100.zip", map[string]string{"r6/scripts/Pretty/p.reds": "module Pretty2\n"})
	code, out, _ := h.run("add", "--yes", newer)
	if code != 0 || !strings.Contains(out, "Update: Replaces Pretty Mod v1.0.") || !strings.Contains(out, "Patched up.") || !strings.Contains(out, "still off") {
		t.Fatalf("%d %s", code, out)
	}
}

func TestAddNeedsAFile(t *testing.T) {
	h := newHarness(t, "")
	code, _, errOut := h.run("add")
	if code != 1 || !strings.Contains(errOut, "say which file") {
		t.Fatalf("%d %s", code, errOut)
	}
	if code, _, errOut = h.run("add", filepath.Join(h.downloads(), "nope.zip")); code != 1 || !strings.Contains(errOut, "cannot open") {
		t.Fatalf("%d %s", code, errOut)
	}
}

func TestModsListMarksDownloaded(t *testing.T) {
	h := newHarness(t, "")
	h.run("add", "--yes", h.goodZip("Pretty Mod-31-1-0-1700000000.zip"))
	_, out, _ := h.run("mods", "list")
	line := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "pretty-mod") {
			line = l
		}
	}
	if !strings.Contains(line, "downloaded") || !strings.Contains(line, "[x]") || !strings.Contains(line, "Pretty Mod") {
		t.Fatalf("list:\n%s", out)
	}
	if !strings.Contains(out, "gig_money") {
		t.Fatalf("bundled mods vanished:\n%s", out)
	}
}

func TestDownloadedModEnableDisable(t *testing.T) {
	h := newHarness(t, "")
	h.run("add", "--yes", h.goodZip("Pretty Mod-31-1-0-1700000000.zip"))
	if code, out, _ := h.run("mods", "disable", "pretty-mod"); code != 0 || !strings.Contains(out, "disabled") {
		t.Fatalf("%d %s", code, out)
	}
	_, out, _ := h.run("mods", "list")
	if !strings.Contains(out, "[ ]") || !strings.Contains(out, "pretty-mod") {
		t.Fatalf("not disabled:\n%s", out)
	}
	if code, _, _ := h.run("mods", "enable", "pretty-mod"); code != 0 {
		t.Fatal("enable failed")
	}
	if code, out, _ := h.run("mods", "show", "pretty-mod"); code != 0 || !strings.Contains(out, "r6/scripts/Pretty/p.reds") {
		t.Fatalf("show: %d %s", code, out)
	}
}

func TestModsRemoveAsksFirst(t *testing.T) {
	h := newHarness(t, "n\ny\n")
	h.run("add", "--yes", h.goodZip("Pretty Mod-31-1-0-1700000000.zip"))
	dir := filepath.Join(h.p.DownloadedDir, "pretty-mod")
	code, out, _ := h.run("mods", "remove", "pretty-mod")
	if code != 0 || !strings.Contains(out, "Remove 'pretty-mod' and its files? [y/N]") || !strings.Contains(out, "Cancelled") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("n removed it anyway")
	}
	if code, out, _ = h.run("mods", "remove", "pretty-mod"); code != 0 || !strings.Contains(out, "Jacked out.") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("y did not remove it")
	}
}

func TestModsRemoveYesAndBundled(t *testing.T) {
	h := newHarness(t, "")
	h.run("add", "--yes", h.goodZip("Pretty Mod-31-1-0-1700000000.zip"))
	if code, out, _ := h.run("mods", "remove", "--yes", "pretty-mod"); code != 0 || strings.Contains(out, "[y/N]") {
		t.Fatalf("%d %s", code, out)
	}
	code, _, errOut := h.run("mods", "remove", "--yes", "gig_money")
	if code != 1 || !strings.Contains(errOut, "Only downloaded mods can be removed") {
		t.Fatalf("%d %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(h.p.ModsDir, "gig_money")); err != nil {
		t.Fatal("a bundled mod was touched")
	}
}

func TestAddScan(t *testing.T) {
	h := newHarness(t, "")
	h.goodZip("Pretty Mod-31-1-0-1700000000.zip")
	zipAt(t, h.downloads(), "Lua Mod-32-1-0-1700000001.zip", map[string]string{"x/init.lua": "x"})
	zipAt(t, h.downloads(), "random.zip", map[string]string{"r6/scripts/a/a.reds": "x"})
	code, out, _ := h.run("add", "--scan", h.downloads())
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, want := range []string{"Pretty Mod-31-1-0-1700000000.zip", "can install", "Lua Mod-32-1-0-1700000001.zip", "refused", "Cyber Engine Tweaks"} {
		if !strings.Contains(out, want) {
			t.Errorf("scan lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "random.zip") {
		t.Errorf("a folder other than ~/Downloads should list any archive:\n%s", out)
	}
	h.run("add", "--yes", filepath.Join(h.downloads(), "Pretty Mod-31-1-0-1700000000.zip"))
	if _, out, _ = h.run("add", "--scan", h.downloads()); !strings.Contains(out, "installed") {
		t.Errorf("installed state missing:\n%s", out)
	}
	empty := t.TempDir()
	if _, out, _ = h.run("add", "--scan", empty); !strings.Contains(out, "Nothing that looks like a Nexus download") {
		t.Errorf("empty scan:\n%s", out)
	}
}

func TestAddFolderSavesAndChecks(t *testing.T) {
	h := newHarness(t, "")
	dir := t.TempDir()
	code, out, _ := h.run("add", "--folder", dir)
	if code != 0 || !strings.Contains(out, "Mods folder set to "+dir+".") {
		t.Fatalf("%d %s", code, out)
	}
	saved, err := os.ReadFile(filepath.Join(h.p.Repo, "config.local.json"))
	if err != nil || !strings.Contains(string(saved), `"mods_folder"`) || !strings.Contains(string(saved), dir) {
		t.Fatalf("config.local.json = %q, %v", saved, err)
	}
	missing := filepath.Join(t.TempDir(), "nope")
	if code, _, errOut := h.run("add", "--folder", missing); code != 1 || !strings.Contains(errOut, "does not exist") {
		t.Fatalf("missing folder: %d %s", code, errOut)
	}
}

func TestAddScanDefaultsToDownloads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	h := newHarness(t, "")
	dl := filepath.Join(home, "Downloads")
	zipAt(t, dl, "Pretty Mod-31-1-0-1700000000.zip", map[string]string{"r6/scripts/P/p.reds": "module P\n"})
	zipAt(t, dl, "random.zip", map[string]string{"r6/scripts/a/a.reds": "x"})
	if _, out, _ := h.run("add", "--scan"); !strings.Contains(out, "Pretty Mod-31-1-0-1700000000.zip") || strings.Contains(out, "random.zip") {
		t.Fatalf("~/Downloads must keep the Nexus-only rule:\n%s", out)
	}
}
