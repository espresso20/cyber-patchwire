package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/setup"
)

// cliDownloader serves a fixed body and never touches the network.
type cliDownloader struct {
	body  []byte
	calls int
}

func (d *cliDownloader) Get(_ string, w io.Writer) error {
	d.calls++
	_, err := w.Write(d.body)
	return err
}

// quietRunner pretends no file is quarantined.
type quietRunner struct{}

func (quietRunner) Run([]string, time.Duration) (int, string, string) { return 1, "", "" }

// redscriptZip builds a zip with engine/tools/scc and the dylib under one folder.
func redscriptZip(t *testing.T) ([]byte, setup.Release) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"redscript-1.0.2/engine/tools/scc":              "scc-bin",
		"redscript-1.0.2/engine/tools/libscc_lib.dylib": "dylib-bin",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), setup.Release{
		Version: "1.0.2",
		URL:     "https://example.invalid/redscript.zip",
		SHA256:  hex.EncodeToString(sum[:]),
		Size:    int64(buf.Len()),
	}
}

// steamHome builds a fake home with a Steam library that holds the game.
func steamHome(t *testing.T, gameDir string) string {
	t.Helper()
	home := t.TempDir()
	lib := filepath.Join(home, "lib")
	steamDir := filepath.Join(home, "Library", "Application Support", "Steam")
	write(t, filepath.Join(steamDir, "steamapps", "libraryfolders.vdf"),
		`"libraryfolders" { "1" { "path" "`+lib+`" } }`)
	if err := os.MkdirAll(filepath.Join(lib, "steamapps", "common"), 0o755); err != nil {
		t.Fatal(err)
	}
	if gameDir != "" {
		if err := os.Rename(gameDir, filepath.Join(lib, "steamapps", "common", "Cyberpunk 2077")); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestSetupFindGameListsSteamCandidateWithVersion(t *testing.T) {
	h := newHarness(t, "")
	home := steamHome(t, h.p.GameDir)
	h.app.Home = home
	h.app.Applications = t.TempDir()
	code, out, errOut := h.run("setup", "find-game")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	want := filepath.Join(home, "lib", "steamapps", "common", "Cyberpunk 2077") + "  Steam  2.5.0\n"
	if out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

func TestSetupFindGameNoneExitsOne(t *testing.T) {
	h := newHarness(t, "")
	h.app.Home = t.TempDir()
	h.app.Applications = t.TempDir()
	code, out, errOut := h.run("setup", "find-game")
	if code != 1 {
		t.Fatalf("exit %d, output %q", code, out)
	}
	if !strings.Contains(errOut, "No game folder found.") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestSetupSetGameValidatesAndSaves(t *testing.T) {
	h := newHarness(t, "")
	code, out, errOut := h.run("setup", "set-game", h.p.GameDir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if strings.TrimSpace(out) != h.p.GameDir {
		t.Errorf("printed %q, want the saved path", out)
	}
	data, err := os.ReadFile(filepath.Join(h.p.Repo, "config.local.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"game_dir": "`+h.p.GameDir+`"`) {
		t.Errorf("config.local.json = %s", data)
	}
}

func TestSetupSetGameRejectsBadFolder(t *testing.T) {
	h := newHarness(t, "")
	bad := t.TempDir()
	code, _, errOut := h.run("setup", "set-game", bad)
	if code == 0 {
		t.Fatal("set-game accepted a folder without the game")
	}
	if !strings.Contains(errOut, "Missing: ") && !strings.Contains(errOut, "is not the game folder") {
		t.Errorf("stderr = %q", errOut)
	}
	if _, err := os.Stat(filepath.Join(h.p.Repo, "config.local.json")); !os.IsNotExist(err) {
		t.Errorf("config.local.json written for a bad folder: %v", err)
	}
}

func TestSetupInstallRedscriptYesInstallsWithFakeDownloader(t *testing.T) {
	h := newHarness(t, "")
	zipBytes, rel := redscriptZip(t)
	dl := &cliDownloader{body: zipBytes}
	h.app.Downloader = dl
	h.app.Release = rel
	h.app.Runner = quietRunner{}
	code, out, errOut := h.run("setup", "install-redscript", "--yes")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if dl.calls != 1 {
		t.Errorf("downloader calls = %d", dl.calls)
	}
	for _, want := range []string{"Downloading redscript 1.0.2", "Checksum OK", "Installed scc and libscc_lib.dylib into"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if data, _ := os.ReadFile(h.p.SCC); string(data) != "scc-bin" {
		t.Errorf("scc = %q", data)
	}
	if data, _ := os.ReadFile(h.p.Dylib); string(data) != "dylib-bin" {
		t.Errorf("dylib = %q", data)
	}
}

func TestSetupInstallRedscriptAskedAndDeclined(t *testing.T) {
	h := newHarness(t, "n\n")
	zipBytes, rel := redscriptZip(t)
	dl := &cliDownloader{body: zipBytes}
	h.app.Downloader = dl
	h.app.Release = rel
	h.app.Runner = quietRunner{}
	code, out, _ := h.run("setup", "install-redscript")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	wantQ := "Download redscript 1.0.2 from GitHub and install it into " + filepath.Join(h.p.GameDir, "engine", "tools") + "? [y/N] "
	if !strings.Contains(out, wantQ) {
		t.Errorf("question missing:\n%s", out)
	}
	if !strings.Contains(out, "Nothing changed.") {
		t.Errorf("no decline message:\n%s", out)
	}
	if dl.calls != 0 {
		t.Errorf("downloaded after a no")
	}
	if data, _ := os.ReadFile(h.p.SCC); string(data) != "fake" {
		t.Errorf("scc changed after a no: %q", data)
	}
}

func TestSetupInstallRedscriptNeedsAGameFolder(t *testing.T) {
	h := newHarness(t, "")
	h.app.Paths.GameDir = filepath.Join(t.TempDir(), "missing")
	h.app.Downloader = &cliDownloader{}
	code, _, _ := h.run("setup", "install-redscript", "--yes")
	if code == 0 {
		t.Fatal("install ran without a game folder")
	}
}
