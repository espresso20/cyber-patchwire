package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
)

// MaxDownload is the largest app zip PatchWire downloads.
const MaxDownload = 100 << 20

// Progress is reported while an update is prepared.
type Progress struct {
	Phase string `json:"phase"` // download, unzip, verify or ready
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// Phases of Progress.
const (
	PhaseDownload = "download"
	PhaseUnzip    = "unzip"
	PhaseVerify   = "verify"
	PhaseReady    = "ready"
)

// ErrCancelled is returned when the player cancels the download.
var ErrCancelled = errors.New("the update was cancelled. Nothing was installed")

// ErrNoTeamID is returned when this build has no signing identity to compare against.
var ErrNoTeamID = errors.New("this copy of PatchWire was not built with a signing identity, so it cannot check a download")

// Runner runs a command and returns what it printed to standard output and
// standard error together.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner runs real commands.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput() //nolint:gosec // fixed tools (ditto, codesign, spctl, plutil) with paths PatchWire made
	return string(out), err
}

// Installer downloads a release and checks it. It does not touch the running
// app: Swap does that, after the caller has checked that nothing else is busy.
type Installer struct {
	// Root is the data root. Downloads go in a new folder under it.
	Root string
	// TeamID is the Apple Team ID this build was signed with (version.TeamID).
	TeamID string
	Run    Runner
	HTTP   *http.Client
	// Insecure lets tests download from a plain HTTP server.
	Insecure bool
	// MaxBytes replaces MaxDownload. Tests use it.
	MaxBytes int64
	// Progress receives progress. It may be nil.
	Progress func(Progress)
	// Log is the activity log. Empty means none.
	Log string
}

// Prepared is a downloaded, unzipped and checked PatchWire.app.
type Prepared struct {
	// Dir is the folder holding everything the download made. The caller
	// deletes it with Discard unless the swap helper takes over.
	Dir string
	// App is Dir/extract/PatchWire.app.
	App string
}

// Discard removes the folder Prepare made.
func (p Prepared) Discard() { removeWork(p.Dir) }

func (in *Installer) max() int64 {
	if in.MaxBytes > 0 {
		return in.MaxBytes
	}
	return MaxDownload
}

func (in *Installer) runner() Runner {
	if in.Run != nil {
		return in.Run
	}
	return ExecRunner{}
}

func (in *Installer) report(p Progress) {
	if in.Progress != nil {
		in.Progress(p)
	}
}

func (in *Installer) record(action, result string) {
	if in.Log != "" {
		_ = actionlog.Record(in.Log, action, result, nil)
	}
}

func (in *Installer) client() *http.Client {
	if in.HTTP != nil {
		return in.HTTP
	}
	return &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" && !in.Insecure {
			return errors.New("a redirect to a page that is not HTTPS")
		}
		return nil
	}}
}

// workPrefix names the folders Prepare makes under the data root. Only folders
// with this prefix are ever removed.
const workPrefix = "update-"

func removeWork(dir string) {
	if dir != "" && strings.HasPrefix(filepath.Base(dir), workPrefix) {
		_ = os.RemoveAll(dir)
	}
}

// clearStale removes work folders a finished or crashed update left behind.
func (in *Installer) clearStale() {
	entries, err := os.ReadDir(in.Root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), workPrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			removeWork(filepath.Join(in.Root, e.Name()))
		}
	}
}

func (in *Installer) checkRelease(rel Release) error {
	if rel.AssetURL == "" || rel.AssetName != AssetName(rel.Tag) {
		return fmt.Errorf("release %s has no %s to download", rel.Tag, AssetName(rel.Tag))
	}
	if !strings.HasPrefix(rel.AssetURL, "https://") && (!in.Insecure || !strings.HasPrefix(rel.AssetURL, "http://")) {
		return errors.New("the download address is not HTTPS, so PatchWire will not use it")
	}
	if rel.AssetSize > in.max() {
		return fmt.Errorf("the download is %d MB, over the %d MB limit, so PatchWire will not fetch it", rel.AssetSize>>20, in.max()>>20)
	}
	return nil
}

// Prepare downloads the release zip, unzips it and checks the app inside. When
// it returns an error the work folder is already gone. When it succeeds the
// caller owns the folder.
func (in *Installer) Prepare(ctx context.Context, rel Release) (Prepared, error) {
	if config.Host == config.Linux {
		return Prepared{}, fmt.Errorf("PatchWire updates itself on macOS only. On Linux, download the new version from %s", ReleaseURL(rel.Tag))
	}
	if in.TeamID == "" {
		return Prepared{}, ErrNoTeamID
	}
	if err := in.checkRelease(rel); err != nil {
		return Prepared{}, err
	}
	if err := os.MkdirAll(in.Root, 0o755); err != nil {
		return Prepared{}, err
	}
	in.clearStale()
	dir, err := os.MkdirTemp(in.Root, workPrefix)
	if err != nil {
		return Prepared{}, err
	}
	fail := func(err error) (Prepared, error) {
		removeWork(dir)
		in.record("update", "stopped: "+err.Error())
		return Prepared{}, err
	}
	zip := filepath.Join(dir, "PatchWire.zip")
	if err := in.download(ctx, rel, zip); err != nil {
		return fail(err)
	}
	in.report(Progress{Phase: PhaseUnzip})
	extract := filepath.Join(dir, "extract")
	if err := os.Mkdir(extract, 0o700); err != nil {
		return fail(err)
	}
	if _, err := in.runner().Run(ctx, "ditto", "-x", "-k", zip, extract); err != nil {
		if ctx.Err() != nil {
			return fail(ErrCancelled)
		}
		return fail(errors.New("the download could not be unzipped. Nothing was installed"))
	}
	app, err := onlyApp(extract)
	if err != nil {
		return fail(err)
	}
	in.report(Progress{Phase: PhaseVerify})
	if err := in.verify(ctx, app, rel); err != nil {
		return fail(err)
	}
	// The zip is not needed any more.
	_ = os.Remove(zip)
	in.report(Progress{Phase: PhaseReady})
	return Prepared{Dir: dir, App: app}, nil
}

// onlyApp returns the one PatchWire.app in dir. Anything else beside it is
// refused, except the __MACOSX folder some zip tools add.
func onlyApp(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var found string
	for _, e := range entries {
		switch {
		case e.Name() == "__MACOSX" || e.Name() == ".DS_Store":
		case e.Name() == "PatchWire.app" && e.Type().IsDir():
			found = filepath.Join(dir, e.Name())
		default:
			return "", errors.New("the download holds more than PatchWire.app, so PatchWire will not install it")
		}
	}
	if found == "" {
		return "", errors.New("the download has no PatchWire.app in it, so nothing was installed")
	}
	return found, nil
}

var teamLine = regexp.MustCompile(`(?m)^TeamIdentifier=(\S+)\s*$`)

// verify runs the four checks. Each one must pass.
func (in *Installer) verify(ctx context.Context, app string, rel Release) error {
	run := in.runner()
	// 1. The signature is intact.
	if _, err := run.Run(ctx, "codesign", "--verify", "--deep", "--strict", app); err != nil {
		if ctx.Err() != nil {
			return ErrCancelled
		}
		return errors.New("the download's signature is not valid, so it is not the PatchWire build it claims to be. Nothing was installed")
	}
	// 2. It was signed by the same developer as this copy.
	out, err := run.Run(ctx, "codesign", "-dv", "--verbose=4", app)
	if err != nil {
		return errors.New("PatchWire could not read who signed the download. Nothing was installed")
	}
	m := teamLine.FindStringSubmatch(out)
	if m == nil || m[1] != in.TeamID {
		return errors.New("the download was signed by a different developer than this copy of PatchWire. Nothing was installed")
	}
	// 3. Apple accepts it as a notarised Developer ID app.
	out, err = run.Run(ctx, "spctl", "-a", "-t", "exec", "-vv", app)
	if err != nil || !strings.Contains(out, "accepted") || !strings.Contains(out, "source=Notarized Developer ID") {
		return errors.New("macOS does not accept the download as a notarised app. Nothing was installed")
	}
	// 4. It is the version the release says it is.
	out, err = run.Run(ctx, "plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-", filepath.Join(app, "Contents", "Info.plist"))
	got := strings.TrimSpace(out)
	if err != nil || got != rel.Version {
		return fmt.Errorf("the download says it is version %q, but the release is %s. Nothing was installed", got, rel.Version)
	}
	return nil
}

type countingReader struct {
	r     io.Reader
	n     int64
	limit int64
	on    func(n int64)
	last  time.Time
}

var errTooBig = errors.New("the download is larger than the limit")

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n > c.limit {
		return n, errTooBig
	}
	if c.on != nil && (time.Since(c.last) > 100*time.Millisecond || err == io.EOF) {
		c.last = time.Now()
		c.on(c.n)
	}
	return n, err
}

// download fetches rel's asset into dest. It stops at the size limit and when
// ctx is cancelled.
func (in *Installer) download(ctx context.Context, rel Release, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rel.AssetURL, http.NoBody)
	if err != nil {
		return errors.New("could not build the download request")
	}
	req.Header.Set("User-Agent", "PatchWire")
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := in.client().Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return ErrCancelled
		}
		return errors.New("could not download the update. Check your connection")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub answered the download with an error (%d)", resp.StatusCode)
	}
	total := resp.ContentLength
	if total > in.max() {
		return fmt.Errorf("the download is %d MB, over the %d MB limit, so PatchWire stopped", total>>20, in.max()>>20)
	}
	if total < 0 {
		total = rel.AssetSize
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // a file in the folder PatchWire just made
	if err != nil {
		return err
	}
	cr := &countingReader{r: resp.Body, limit: in.max(), on: func(n int64) { in.report(Progress{Phase: PhaseDownload, Done: n, Total: total}) }}
	n, copyErr := io.Copy(f, cr)
	if cerr := f.Close(); copyErr == nil {
		copyErr = cerr
	}
	switch {
	case errors.Is(copyErr, errTooBig):
		return fmt.Errorf("the download is larger than the %d MB limit, so PatchWire stopped", in.max()>>20)
	case ctx.Err() != nil:
		return ErrCancelled
	case copyErr != nil:
		return errors.New("the download was cut off. Check your connection")
	case rel.AssetSize > 0 && n != rel.AssetSize:
		return fmt.Errorf("the download is %d bytes but GitHub lists %d, so PatchWire discarded it", n, rel.AssetSize)
	}
	in.report(Progress{Phase: PhaseDownload, Done: n, Total: n})
	return nil
}

// Download fetches the zip into <Root>/updates for a build that cannot check
// it, and returns where it is. It installs nothing.
func (in *Installer) Download(ctx context.Context, rel Release) (string, error) {
	if err := in.checkRelease(rel); err != nil {
		return "", err
	}
	dir := filepath.Join(in.Root, "updates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, rel.AssetName)
	part := dest + ".part"
	if err := in.download(ctx, rel, part); err != nil {
		_ = os.Remove(part)
		return "", err
	}
	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return "", err
	}
	return dest, nil
}
