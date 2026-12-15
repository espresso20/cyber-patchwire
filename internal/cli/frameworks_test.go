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

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
)

// zipSource serves a small zip per framework, holding its marker file.
type zipSource struct{ fetched []string }

func (s *zipSource) zip(f frameworks.Framework) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create(f.Marker)
	_, _ = w.Write([]byte(f.Name))
	_ = zw.Close()
	return buf.Bytes()
}

func (s *zipSource) Latest(f frameworks.Framework) (frameworks.Release, error) {
	data := s.zip(f)
	sum := sha256.Sum256(data)
	return frameworks.Release{Tag: "v1.0", Asset: f.Name + ".zip", URL: f.Name, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))}, nil
}

func (s *zipSource) Get(url string, w io.Writer) error {
	s.fetched = append(s.fetched, url)
	f, _ := frameworks.Find(url)
	_, err := w.Write(s.zip(f))
	return err
}

func TestFrameworksInstallWithNeedsOnLinux(t *testing.T) {
	h := newHarness(t, "")
	old := config.Host
	config.Host = config.Linux
	t.Cleanup(func() { config.Host = old })
	h.app.Paths = config.BuildFor(config.Linux, h.p.Repo, h.p.GameDir, "", "", "")
	h.app.SteamUserdata = filepath.Join(t.TempDir(), "userdata")
	src := &zipSource{}
	h.app.Frameworks = src
	h.app.GameRunning = func() bool { return false }

	code, out, errOut := h.run("frameworks", "install", "codeware", "--yes")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if got := strings.Join(src.fetched, ","); got != "red4ext,redscript,codeware" {
		t.Fatalf("installed %s", got)
	}
	if !strings.Contains(out, "RED4ext will not start") {
		t.Fatalf("no loader warning: %s", out)
	}
	if _, err := os.Stat(filepath.Join(h.p.GameDir, "red4ext", "plugins", "Codeware", "Codeware.dll")); err != nil {
		t.Fatal(err)
	}
	_, out, _ = h.run("frameworks")
	if !strings.Contains(out, "1.0 (installed by PatchWire)") {
		t.Fatalf("status: %s", out)
	}
}

func TestFrameworksRefuseOnMac(t *testing.T) {
	h := newHarness(t, "")
	code, _, errOut := h.run("frameworks", "install", "cet", "--yes")
	if code == 0 || !strings.Contains(errOut, "Windows game only") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
}
