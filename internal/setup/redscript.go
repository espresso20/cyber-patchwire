package setup

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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
	// Lib is the scc shared library in the zip, under engine/tools. Empty
	// means libscc_lib.dylib.
	Lib string
}

// lib is the shared library's file name.
func (r Release) lib() string {
	if r.Lib == "" {
		return "libscc_lib.dylib"
	}
	return r.Lib
}

// DefaultRelease is the redscript build this tool installs on macOS.
var DefaultRelease = Release{
	Version: "1.0.2",
	URL:     "https://github.com/jac3km4/redscript/releases/download/v1.0.2/redscript-v1.0.2-macos.zip",
	SHA256:  "2400719765f6002566862dacf2fcd6c9680e19ba6121488ec1a4d81815270d45",
	Size:    1915063,
}

// LinuxRelease is the redscript build this tool installs on Linux. redscript
// publishes no Linux build, so tools/redscript-linux.sh builds scc and
// libscc_lib.so from the redscript tag, and the zip is published as release
// redscript-v<version> of this repo. `setup install-redscript --from`
// installs a local build instead.
var LinuxRelease = Release{
	Version: "1.0.5",
	URL:     "https://github.com/espresso20/cyber-patchwire/releases/download/redscript-v1.0.5/redscript-v1.0.5-linux-x86_64.zip",
	SHA256:  "7ebf15e6c091a7b9c028c2280849c51f3b4bf8e27b5e51235087a86b06410866",
	Size:    2301844,
	Lib:     "libscc_lib.so",
}

// PinnedRelease is the redscript build this tool installs on the platform it
// runs on.
func PinnedRelease() Release {
	if config.Host == config.Linux {
		return LinuxRelease
	}
	return DefaultRelease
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
	if rel.SHA256 == "" {
		return fmt.Errorf("no checked download of redscript %s is pinned for %s yet. Build it (make redscript-linux) and run: patchwire setup install-redscript --from <folder or zip>",
			rel.Version, p.Platform.Label())
	}
	stagingDir := filepath.Join(p.Repo, "staging")
	staged := filepath.Join(stagingDir, filepath.Base(rel.URL))

	say(fmt.Sprintf("Downloading redscript %s (%.1f MB) from GitHub", rel.Version, float64(rel.Size)/1e6))
	if err := download(dl, rel.URL, stagingDir, staged); err != nil {
		return err
	}

	if err := checkStaged(staged, rel); err != nil {
		return err
	}
	say("Checksum OK")

	files, err := zipFiles(staged, rel.lib())
	if err != nil {
		return err
	}
	if err := placeRedscript(p, files, run, say); err != nil {
		return err
	}
	if err := os.Remove(staged); err != nil {
		return fmt.Errorf("remove staged zip: %w", err)
	}
	return nil
}

// InstallRedscriptFrom installs scc and its shared library from a local build:
// a folder that holds both (redscript's target/release, or an unzipped
// release), or a zip laid out like a release (engine/tools/...). It is how a
// Linux player installs a redscript they built themselves.
func InstallRedscriptFrom(p config.Paths, from string, run doctor.Runner, say func(string)) error {
	if run == nil {
		run = doctor.ExecRunner{}
	}
	lib := filepath.Base(p.Dylib)
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	var files zipPayload
	if info.IsDir() {
		for _, dir := range []string{from, filepath.Join(from, "engine", "tools")} {
			scc, err1 := os.ReadFile(filepath.Join(dir, "scc"))
			dylib, err2 := os.ReadFile(filepath.Join(dir, lib))
			if err1 == nil && err2 == nil {
				files = zipPayload{scc: scc, dylib: dylib}
				break
			}
		}
		if files.scc == nil {
			return fmt.Errorf("%s holds no scc and %s (looked in the folder and in engine/tools)", from, lib)
		}
	} else if files, err = zipFiles(from, lib); err != nil {
		return err
	}
	if err := checkNative(p.Platform, files.scc); err != nil {
		return err
	}
	say("Installing scc and " + lib + " from " + from)
	return placeRedscript(p, files, run, say)
}

// checkNative refuses an scc that will not run here: on Linux it must be an
// ELF program (a Windows scc.exe or a macOS build is the usual mistake).
func checkNative(pl config.Platform, scc []byte) error {
	if pl == config.Linux && !bytes.HasPrefix(scc, []byte("\x7fELF")) {
		return errors.New("that scc is not a Linux program. Use a Linux build of redscript (make redscript-linux)")
	}
	return nil
}

// placeRedscript writes scc and its library into the game when they differ
// from what is there. On macOS it then checks the quarantine attribute.
func placeRedscript(p config.Paths, files zipPayload, run doctor.Runner, say func(string)) error {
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
	for _, path := range quarantineChecked(p) {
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
		say(fmt.Sprintf("Installed scc and %s into %s", filepath.Base(p.Dylib), filepath.Dir(p.SCC)))
	}
	return nil
}

// quarantineChecked is the files whose quarantine attribute is checked: scc
// and its library on macOS, none elsewhere.
func quarantineChecked(p config.Paths) []string {
	if p.Platform == config.Linux {
		return nil
	}
	return []string{p.SCC, p.Dylib}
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

// zipFiles reads engine/tools/scc and engine/tools/<lib> from the zip. One
// leading folder is allowed. Any entry with ".." in its path is an error.
func zipFiles(path, lib string) (zipPayload, error) {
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
		case matchesTool(f.Name, lib):
			dylibEntry = f
		}
	}
	if sccEntry == nil || dylibEntry == nil {
		shown := names
		if len(shown) > 20 {
			shown = shown[:20]
		}
		return zipPayload{}, fmt.Errorf("redscript zip does not hold engine/tools/scc and engine/tools/%s. Entries: %s",
			lib, strings.Join(shown, ", "))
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
