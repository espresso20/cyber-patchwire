package setup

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

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// fakeDownloader writes body and never touches the network.
type fakeDownloader struct {
	body  []byte
	calls int
}

func (f *fakeDownloader) Get(_ string, w io.Writer) error {
	f.calls++
	_, err := w.Write(f.body)
	return err
}

// fakeRunner answers xattr -p. Paths in quarantined get exit 0.
type fakeRunner struct {
	quarantined map[string]bool
	argv        [][]string
}

func (f *fakeRunner) Run(argv []string, _ time.Duration) (int, string, string) {
	f.argv = append(f.argv, argv)
	if argv[0] == "xattr" && f.quarantined[argv[len(argv)-1]] {
		return 0, "0081;\n", ""
	}
	return 1, "", "No such xattr"
}

func makeZip(t *testing.T, entries map[string]string, modes map[string]os.FileMode) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if m, ok := modes[name]; ok {
			h.SetMode(m)
		}
		w, err := zw.CreateHeader(h)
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
	return buf.Bytes()
}

func releaseFor(zipBytes []byte) Release {
	sum := sha256.Sum256(zipBytes)
	return Release{
		Version: "1.0.2",
		URL:     "https://example.invalid/redscript.zip",
		SHA256:  hex.EncodeToString(sum[:]),
		Size:    int64(len(zipBytes)),
	}
}

type fixture struct {
	p   config.Paths
	dir string
}

func newInstallFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	game := filepath.Join(root, "game")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	return fixture{p: config.Build(repo, game, "", filepath.Join(root, "ud"), filepath.Join(root, "crash")), dir: root}
}

func goodEntries() map[string]string {
	return map[string]string{
		"redscript-1.0.2/engine/tools/scc":              "scc-binary",
		"redscript-1.0.2/engine/tools/libscc_lib.dylib": "dylib-binary",
		"redscript-1.0.2/README.md":                     "docs",
	}
}

func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestInstallRedscriptHappyPath(t *testing.T) {
	fx := newInstallFixture(t)
	zipBytes := makeZip(t, goodEntries(), nil)
	dl := &fakeDownloader{body: zipBytes}
	run := &fakeRunner{}
	var lines []string

	if err := InstallRedscript(fx.p, releaseFor(zipBytes), dl, run, func(s string) { lines = append(lines, s) }); err != nil {
		t.Fatal(err)
	}
	if dl.calls != 1 {
		t.Fatalf("downloader called %d times", dl.calls)
	}
	if got := mustRead(t, fx.p.SCC); got != "scc-binary" {
		t.Errorf("scc = %q", got)
	}
	if got := mustRead(t, fx.p.Dylib); got != "dylib-binary" {
		t.Errorf("dylib = %q", got)
	}
	if m := modeOf(t, fx.p.SCC); m != 0o755 {
		t.Errorf("scc mode %o", m)
	}
	if m := modeOf(t, fx.p.Dylib); m != 0o644 {
		t.Errorf("dylib mode %o", m)
	}
	if _, err := os.Stat(filepath.Join(fx.p.Repo, "staging", "redscript-v1.0.2-macos.zip")); !os.IsNotExist(err) {
		t.Errorf("staged zip still present: %v", err)
	}
	want := []string{
		"Downloading redscript 1.0.2 (0.0 MB) from GitHub",
		"Checksum OK",
		"Installed scc and libscc_lib.dylib into " + filepath.Join(fx.p.GameDir, "engine", "tools"),
	}
	if len(lines) != 3 || lines[1] != want[1] || !strings.HasPrefix(lines[2], "Installed scc and libscc_lib.dylib into ") {
		t.Errorf("say lines = %q", lines)
	}
	if len(run.argv) != 2 || run.argv[0][0] != "xattr" || run.argv[0][1] != "-p" {
		t.Errorf("runner calls = %q", run.argv)
	}
}

func TestInstallRedscriptChecksumMismatchWritesNothing(t *testing.T) {
	fx := newInstallFixture(t)
	zipBytes := makeZip(t, goodEntries(), nil)
	rel := releaseFor(zipBytes)
	rel.SHA256 = strings.Repeat("0", 64)
	dl := &fakeDownloader{body: zipBytes}

	err := InstallRedscript(fx.p, rel, dl, &fakeRunner{}, func(string) {})
	if err == nil {
		t.Fatal("expected checksum error")
	}
	if !strings.Contains(err.Error(), rel.SHA256) || !strings.Contains(err.Error(), releaseFor(zipBytes).SHA256) {
		t.Errorf("error does not name both hashes: %v", err)
	}
	if _, err := os.Stat(fx.p.SCC); !os.IsNotExist(err) {
		t.Errorf("scc written after mismatch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(fx.p.Repo, "staging", "redscript-v1.0.2-macos.zip")); !os.IsNotExist(err) {
		t.Errorf("zip kept after mismatch: %v", err)
	}
}

func TestInstallRedscriptMissingEntryListsEntries(t *testing.T) {
	fx := newInstallFixture(t)
	entries := map[string]string{"redscript-1.0.2/engine/tools/scc": "scc", "other/file.txt": "x"}
	zipBytes := makeZip(t, entries, nil)
	err := InstallRedscript(fx.p, releaseFor(zipBytes), &fakeDownloader{body: zipBytes}, &fakeRunner{}, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "libscc_lib.dylib") || !strings.Contains(err.Error(), "other/file.txt") {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(fx.p.SCC); !os.IsNotExist(err) {
		t.Errorf("scc written with a bad zip: %v", err)
	}
}

func TestInstallRedscriptRejectsDotDotEntry(t *testing.T) {
	fx := newInstallFixture(t)
	entries := goodEntries()
	entries["engine/tools/../../evil"] = "x"
	zipBytes := makeZip(t, entries, nil)
	err := InstallRedscript(fx.p, releaseFor(zipBytes), &fakeDownloader{body: zipBytes}, &fakeRunner{}, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "unsafe entry") {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(fx.p.SCC); !os.IsNotExist(err) {
		t.Errorf("scc written from an unsafe zip: %v", err)
	}
}

func TestInstallRedscriptAlreadyInstalled(t *testing.T) {
	fx := newInstallFixture(t)
	zipBytes := makeZip(t, goodEntries(), nil)
	writeFile(t, fx.p.SCC, "scc-binary", 0o755)
	writeFile(t, fx.p.Dylib, "dylib-binary", 0o644)
	var lines []string
	if err := InstallRedscript(fx.p, releaseFor(zipBytes), &fakeDownloader{body: zipBytes}, &fakeRunner{}, func(s string) {
		lines = append(lines, s)
	}); err != nil {
		t.Fatal(err)
	}
	if !containsLine(lines, "already installed") {
		t.Errorf("say lines = %q", lines)
	}
	if containsLine(lines, "Installed scc and libscc_lib.dylib into "+filepath.Join(fx.p.GameDir, "engine", "tools")) {
		t.Errorf("reported an install when nothing changed: %q", lines)
	}
}

func TestInstallRedscriptQuarantineIsReportedNotCleared(t *testing.T) {
	fx := newInstallFixture(t)
	zipBytes := makeZip(t, goodEntries(), nil)
	run := &fakeRunner{quarantined: map[string]bool{fx.p.SCC: true}}
	var lines []string
	err := InstallRedscript(fx.p, releaseFor(zipBytes), &fakeDownloader{body: zipBytes}, run, func(s string) {
		lines = append(lines, s)
	})
	if err == nil || !strings.Contains(err.Error(), "xattr -d com.apple.quarantine "+fx.p.SCC) {
		t.Fatalf("error = %v", err)
	}
	for _, call := range run.argv {
		if call[0] != "xattr" || call[1] != "-p" {
			t.Errorf("runner ran %q; only xattr -p is allowed", call)
		}
	}
	if !containsLine(lines, "quarantine attribute set on "+fx.p.SCC) {
		t.Errorf("say lines = %q", lines)
	}
}

func TestMatchesToolAcceptsOneLeadingFolderOnly(t *testing.T) {
	cases := map[string]bool{
		"engine/tools/scc":                        true,
		"redscript/engine/tools/scc":              true,
		"a/b/engine/tools/scc":                    false,
		"foo_engine/tools/scc":                    false,
		"engine/tools/scc.bak":                    false,
		"redscript/engine/tools/libscc_lib.dylib": true,
	}
	for name, want := range cases {
		file := "scc"
		if strings.HasSuffix(name, "dylib") {
			file = "libscc_lib.dylib"
		}
		if got := matchesTool(name, file); got != want {
			t.Errorf("matchesTool(%q) = %v, want %v", name, got, want)
		}
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func containsLine(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}
