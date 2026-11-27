package setup

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
)

// Release is one pinned redscript download.
type Release struct {
	Version string
	URL     string
	SHA256  string
	Size    int64
}

// DefaultRelease is the redscript build this tool installs.
var DefaultRelease = Release{
	Version: "1.0.2",
	URL:     "https://github.com/jac3km4/redscript/releases/download/v1.0.2/redscript-v1.0.2-macos.zip",
	SHA256:  "2400719765f6002566862dacf2fcd6c9680e19ba6121488ec1a4d81815270d45",
	Size:    1915063,
}

// downloadTimeout bounds the whole HTTP download.
const downloadTimeout = 2 * time.Minute

// Downloader fetches url into w.
type Downloader interface {
	Get(url string, w io.Writer) error
}

// HTTPDownloader is the real Downloader. It fails on any status but 200.
type HTTPDownloader struct{}

// Get implements Downloader with net/http.
func (HTTPDownloader) Get(url string, w io.Writer) error {
	client := &http.Client{Timeout: downloadTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

// InstallRedscript downloads rel into <repo>/staging, checks it, and writes
// the scc binary and the dylib into the game. Lines for the user go to say.
// Nothing is written into the game before the checksum matches. The
// quarantine attribute is checked through run and never cleared here.
func InstallRedscript(p config.Paths, rel Release, dl Downloader, run doctor.Runner, say func(string)) error {
	if run == nil {
		run = doctor.ExecRunner{}
	}
	stagingDir := filepath.Join(p.Repo, "staging")
	staged := filepath.Join(stagingDir, "redscript-v"+rel.Version+"-macos.zip")

	say(fmt.Sprintf("Downloading redscript %s (%.1f MB) from GitHub", rel.Version, float64(rel.Size)/1e6))
	if err := download(dl, rel.URL, stagingDir, staged); err != nil {
		return err
	}

	if err := checkStaged(staged, rel); err != nil {
		return err
	}
	say("Checksum OK")

	files, err := zipFiles(staged)
	if err != nil {
		return err
	}
	scc, dylib := files.scc, files.dylib
	sccSame := sameBytes(p.SCC, scc)
	dylibSame := sameBytes(p.Dylib, dylib)
	if sccSame && dylibSame {
		say("already installed")
	} else {
		if !sccSame {
			if err := writeAtomic(p.SCC, scc, 0o755); err != nil {
				return fmt.Errorf("write %s: %w", p.SCC, err)
			}
		}
		if !dylibSame {
			if err := writeAtomic(p.Dylib, dylib, 0o644); err != nil {
				return fmt.Errorf("write %s: %w", p.Dylib, err)
			}
		}
	}

	var quarantined []string
	for _, path := range []string{p.SCC, p.Dylib} {
		code, _, _ := run.Run([]string{"xattr", "-p", "com.apple.quarantine", path}, 10*time.Second)
		if code == 0 {
			say("quarantine attribute set on " + path)
			quarantined = append(quarantined, path)
		}
	}
	if len(quarantined) > 0 {
		return fmt.Errorf("macOS marked the files as downloaded from the internet. Run: xattr -d com.apple.quarantine %s",
			strings.Join(quarantined, " "))
	}

	if !sccSame || !dylibSame {
		say(fmt.Sprintf("Installed scc and libscc_lib.dylib into %s", filepath.Join(p.GameDir, "engine", "tools")))
	}
	if err := os.Remove(staged); err != nil {
		return fmt.Errorf("remove staged zip: %w", err)
	}
	return nil
}

// download writes url into staged. A failed download leaves nothing behind.
func download(dl Downloader, url, stagingDir, staged string) error {
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return err
	}
	f, err := os.Create(staged)
	if err != nil {
		return err
	}
	err = dl.Get(url, f)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("download redscript: %w", err)
	}
	return nil
}

// checkStaged compares the staged file with the pinned size and sha256. On a
// mismatch the file is deleted.
func checkStaged(path string, rel Release) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	_ = f.Close()
	if err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if n == rel.Size && got == rel.SHA256 {
		return nil
	}
	_ = os.Remove(path)
	return fmt.Errorf("redscript download failed the check: expected sha256 %s and %d bytes, got sha256 %s and %d bytes",
		rel.SHA256, rel.Size, got, n)
}

// zipPayload holds the two files taken from the zip.
type zipPayload struct {
	scc, dylib []byte
}

// zipFiles reads engine/tools/scc and engine/tools/libscc_lib.dylib from the
// zip. One leading folder is allowed. Any entry with ".." in its path is an
// error.
func zipFiles(path string) (zipPayload, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return zipPayload{}, fmt.Errorf("open redscript zip: %w", err)
	}
	defer func() { _ = zr.Close() }()

	var names []string
	var sccEntry, dylibEntry *zip.File
	for _, f := range zr.File {
		if strings.Contains(f.Name, "..") {
			return zipPayload{}, fmt.Errorf("redscript zip has an unsafe entry path: %q", f.Name)
		}
		names = append(names, f.Name)
		switch {
		case matchesTool(f.Name, "scc"):
			sccEntry = f
		case matchesTool(f.Name, "libscc_lib.dylib"):
			dylibEntry = f
		}
	}
	if sccEntry == nil || dylibEntry == nil {
		shown := names
		if len(shown) > 20 {
			shown = shown[:20]
		}
		return zipPayload{}, fmt.Errorf("redscript zip does not hold engine/tools/scc and engine/tools/libscc_lib.dylib. Entries: %s",
			strings.Join(shown, ", "))
	}
	scc, err := readEntry(sccEntry)
	if err != nil {
		return zipPayload{}, err
	}
	dylib, err := readEntry(dylibEntry)
	if err != nil {
		return zipPayload{}, err
	}
	return zipPayload{scc: scc, dylib: dylib}, nil
}

// matchesTool reports whether name is engine/tools/<file>, optionally under
// one leading folder.
func matchesTool(name, file string) bool {
	parts := strings.Split(name, "/")
	n := len(parts)
	if n < 3 || n > 4 {
		return false
	}
	tail := parts[n-3:]
	return tail[0] == "engine" && tail[1] == "tools" && tail[2] == file
}

func readEntry(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

// sameBytes reports whether path exists and holds exactly want.
func sameBytes(path string, want []byte) bool {
	got, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return bytes.Equal(got, want)
}
