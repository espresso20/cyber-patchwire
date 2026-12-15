package frameworks

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// fakeSource serves one zip as the latest release of every framework.
type fakeSource struct {
	tag  string
	zip  []byte
	sum  string // published digest; empty means the zip's real hash
	gets int
}

func (s *fakeSource) Latest(f Framework) (Release, error) {
	sum := s.sum
	if sum == "" {
		h := sha256.Sum256(s.zip)
		sum = hex.EncodeToString(h[:])
	}
	return Release{Tag: s.tag, Asset: f.Name + ".zip", URL: "https://example.invalid/" + f.Name, SHA256: sum, Size: int64(len(s.zip))}, nil
}

func (s *fakeSource) Get(_ string, w io.Writer) error {
	s.gets++
	_, err := w.Write(s.zip)
	return err
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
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
	return buf.Bytes()
}

func linuxPaths(t *testing.T) config.Paths {
	t.Helper()
	root := t.TempDir()
	game := filepath.Join(root, "steamapps", "common", "Cyberpunk 2077")
	if err := os.MkdirAll(filepath.Join(game, "bin", "x64"), 0o755); err != nil {
		t.Fatal(err)
	}
	return config.BuildFor(config.Linux, filepath.Join(root, "repo"), game, "", "", "")
}

func quiet(string) {}

func TestInstallUpdateRemove(t *testing.T) {
	p := linuxPaths(t)
	red, _ := Find("red4ext")
	src := &fakeSource{tag: "v1.0.0", zip: makeZip(t, map[string]string{
		"red4ext/RED4ext.dll": "one",
		"red4ext/old.txt":     "old",
		"bin/x64/winmm.dll":   "loader",
	})}
	v, err := Install(p, red, src, quiet)
	if err != nil || v != "1.0.0" {
		t.Fatalf("install: %q %v", v, err)
	}
	if !Present(p, red) {
		t.Fatal("marker missing after install")
	}
	// Same release again: no download.
	if _, err := Install(p, red, src, quiet); err != nil || src.gets != 1 {
		t.Fatalf("reinstall downloaded again (%d) or failed: %v", src.gets, err)
	}
	// Update drops a file the new release no longer ships.
	src.tag, src.zip = "v1.1.0", makeZip(t, map[string]string{"red4ext/RED4ext.dll": "two", "bin/x64/winmm.dll": "loader"})
	if v, err := Install(p, red, src, quiet); err != nil || v != "1.1.0" {
		t.Fatalf("update: %q %v", v, err)
	}
	if _, err := os.Stat(filepath.Join(p.GameDir, "red4ext", "old.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("old.txt survived the update")
	}
	// A file changed by hand is kept on remove; the rest go, and so does the
	// red4ext folder once empty... except it holds the kept file.
	if err := os.WriteFile(filepath.Join(p.GameDir, "bin", "x64", "winmm.dll"), []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Remove(p, red, quiet); err != nil {
		t.Fatal(err)
	}
	if Present(p, red) {
		t.Fatal("RED4ext.dll survived remove")
	}
	if _, err := os.Stat(filepath.Join(p.GameDir, "red4ext")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the empty red4ext folder the install created is still there")
	}
	if _, err := os.Stat(filepath.Join(p.GameDir, "bin", "x64", "winmm.dll")); err != nil {
		t.Fatal("the edited winmm.dll was deleted")
	}
	if _, err := os.Stat(filepath.Join(p.GameDir, "bin", "x64")); err != nil {
		t.Fatal("a folder the install did not create was removed")
	}
}

func TestBadDownloadsAreRefused(t *testing.T) {
	p := linuxPaths(t)
	cet, _ := Find("cet")
	src := &fakeSource{tag: "v1", zip: makeZip(t, map[string]string{"bin/x64/plugins/cyber_engine_tweaks.asi": "x"}), sum: strings.Repeat("0", 64)}
	if _, err := Install(p, cet, src, quiet); err == nil || !strings.Contains(err.Error(), "failed the check") {
		t.Fatalf("checksum mismatch: %v", err)
	}
	if Present(p, cet) {
		t.Fatal("a file was written despite the bad checksum")
	}
	src = &fakeSource{tag: "v1", zip: makeZip(t, map[string]string{"../evil.dll": "x"})}
	if _, err := Install(p, cet, src, quiet); err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("zip slip: %v", err)
	}
}

func TestMacRefuses(t *testing.T) {
	root := t.TempDir()
	p := config.BuildFor(config.Mac, root, root, "", "", "")
	cet, _ := Find("cet")
	if _, err := Install(p, cet, &fakeSource{}, quiet); err == nil {
		t.Fatal("installed a framework on the Mac game")
	}
}

func TestMissingFollowsDependencies(t *testing.T) {
	p := linuxPaths(t)
	got := strings.Join(Missing(p, []string{"codeware"}), ",")
	if got != "red4ext,redscript,codeware" {
		t.Fatalf("missing = %s", got)
	}
	marker := filepath.Join(p.GameDir, "red4ext", "RED4ext.dll")
	_ = os.MkdirAll(filepath.Dir(marker), 0o755)
	_ = os.WriteFile(marker, nil, 0o644)
	if got := strings.Join(Missing(p, []string{"codeware"}), ","); got != "redscript,codeware" {
		t.Fatalf("missing after red4ext = %s", got)
	}
}

func TestLoaderProblems(t *testing.T) {
	p := linuxPaths(t)
	for _, m := range []string{"red4ext/RED4ext.dll", "bin/x64/plugins/cyber_engine_tweaks.asi"} {
		f := filepath.Join(p.GameDir, filepath.FromSlash(m))
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		_ = os.WriteFile(f, nil, 0o644)
	}
	if n := len(LoaderProblems(p, "")); n != 2 {
		t.Fatalf("no overrides: %d problems", n)
	}
	if n := len(LoaderProblems(p, LaunchOverride)); n != 0 {
		t.Fatalf("launch option: %d problems", n)
	}
	reg := PrefixUserReg(p)
	_ = os.MkdirAll(filepath.Dir(reg), 0o755)
	body := "[Software\\\\Wine\\\\DllOverrides] 1\n\"winmm\"=\"native,builtin\"\n\n[Other]\n\"version\"=\"native\"\n"
	if err := os.WriteFile(reg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := LoaderProblems(p, "")
	if len(got) != 1 || !strings.Contains(got[0], "Cyber Engine Tweaks") {
		t.Fatalf("registry: %q", got)
	}
}
