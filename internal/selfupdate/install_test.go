package selfupdate

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const teamID = "ABCDE12345"

// fakeRunner stands in for ditto, codesign, spctl and plutil. It records each
// command and answers from a script. Nothing real runs.
type fakeRunner struct {
	calls   []string
	unzip   func(dest string) error // what ditto leaves in the folder
	answers map[string]fakeAnswer   // by "tool first-arg"
}

type fakeAnswer struct {
	out string
	err error
}

func goodAnswers() map[string]fakeAnswer {
	return map[string]fakeAnswer{
		"codesign --verify": {},
		"codesign -dv":      {out: "Executable=/x/PatchWire\nIdentifier=com.wails.PatchWire\nAuthority=Developer ID Application: Test (" + teamID + ")\nTeamIdentifier=" + teamID + "\nSealed Resources version=2\n"},
		"spctl -a":          {out: "/x/PatchWire.app: accepted\nsource=Notarized Developer ID\norigin=Developer ID Application: Test (" + teamID + ")\n"},
		"plutil -extract":   {out: "1.3.0\n"},
	}
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if name == "ditto" {
		if f.unzip != nil {
			return "", f.unzip(args[len(args)-1])
		}
		return "", nil
	}
	key := name + " " + args[0]
	a, ok := f.answers[key]
	if !ok {
		return "", errors.New("unexpected command " + key)
	}
	return a.out, a.err
}

func (f *fakeRunner) tools() []string {
	var out []string
	for _, c := range f.calls {
		out = append(out, strings.Fields(c)[0]+" "+strings.Fields(c)[1])
	}
	return out
}

func appOnly(dest string) error {
	return os.MkdirAll(filepath.Join(dest, "PatchWire.app", "Contents", "MacOS"), 0o755)
}

type site struct {
	srv  *httptest.Server
	hits int32
	body []byte
	// chunked sends no Content-Length.
	chunked bool
	status  int
}

func newSite(t *testing.T, body []byte) *site {
	t.Helper()
	s := &site{body: body, status: 200}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&s.hits, 1)
		if s.status != 200 {
			w.WriteHeader(s.status)
			return
		}
		if s.chunked {
			fl, _ := w.(http.Flusher)
			for i := 0; i < len(s.body); i += 1024 {
				end := min(i+1024, len(s.body))
				if _, err := w.Write(s.body[i:end]); err != nil {
					return
				}
				fl.Flush()
			}
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(s.body)))
		_, _ = w.Write(s.body)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *site) hitCount() int { return int(atomic.LoadInt32(&s.hits)) }

func release(s *site, size int64) Release {
	return Release{Tag: "v1.3.0", Version: "1.3.0", AssetName: AssetName("v1.3.0"), AssetURL: s.srv.URL + "/PatchWire.zip", AssetSize: size}
}

func newInstaller(t *testing.T, r Runner) (*Installer, string) {
	t.Helper()
	root := t.TempDir()
	return &Installer{Root: root, TeamID: teamID, Run: r, Insecure: true, Log: filepath.Join(root, "patchwire.log")}, root
}

func workDirs(t *testing.T, root string) []string {
	t.Helper()
	entries, _ := os.ReadDir(root)
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), workPrefix) {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestPrepareDownloadsUnzipsAndVerifiesInOrder(t *testing.T) {
	zip := []byte(strings.Repeat("z", 5000))
	s := newSite(t, zip)
	run := &fakeRunner{unzip: appOnly, answers: goodAnswers()}
	in, root := newInstaller(t, run)
	var phases []string
	in.Progress = func(p Progress) {
		if len(phases) == 0 || phases[len(phases)-1] != p.Phase {
			phases = append(phases, p.Phase)
		}
	}
	p, err := in.Prepare(context.Background(), release(s, int64(len(zip))))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p.App) != "PatchWire.app" || !strings.HasPrefix(p.Dir, root) {
		t.Fatalf("%+v", p)
	}
	if _, err := os.Stat(p.App); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "PatchWire.zip")); err == nil {
		t.Error("the zip was kept")
	}
	// ditto first, then the four checks in the order the spec gives.
	want := []string{"ditto -x", "codesign --verify", "codesign -dv", "spctl -a", "plutil -extract"}
	got := run.tools()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("commands = %v", run.calls)
	}
	for i, flag := range []string{"-x -k", "--verify --deep --strict", "-dv", "-a -t exec", "CFBundleShortVersionString"} {
		if !strings.Contains(run.calls[i], flag) {
			t.Errorf("call %d = %q, want %q", i, run.calls[i], flag)
		}
	}
	if strings.Join(phases, ",") != "download,unzip,verify,ready" {
		t.Errorf("phases = %v", phases)
	}
	p.Discard()
	if len(workDirs(t, root)) != 0 {
		t.Error("Discard left the folder")
	}
}

func TestEachVerificationFailureStopsAndCleansUp(t *testing.T) {
	cases := []struct {
		name  string
		spoil func(a map[string]fakeAnswer)
		want  string
		after []string // commands that must not have run
	}{
		{"signature invalid", func(a map[string]fakeAnswer) { a["codesign --verify"] = fakeAnswer{err: errors.New("exit 1")} }, "signature is not valid", []string{"codesign -dv", "spctl -a", "plutil -extract"}},
		{"another team", func(a map[string]fakeAnswer) {
			a["codesign -dv"] = fakeAnswer{out: "TeamIdentifier=ZZZZZZZZZZ\n"}
		}, "different developer", []string{"spctl -a", "plutil -extract"}},
		{"no team", func(a map[string]fakeAnswer) { a["codesign -dv"] = fakeAnswer{out: "TeamIdentifier=not set\n"} }, "different developer", []string{"spctl -a"}},
		{"a team that only contains ours", func(a map[string]fakeAnswer) {
			a["codesign -dv"] = fakeAnswer{out: "TeamIdentifier=" + teamID + "X\n"}
		}, "different developer", []string{"spctl -a"}},
		{"unreadable signer", func(a map[string]fakeAnswer) { a["codesign -dv"] = fakeAnswer{err: errors.New("exit 1")} }, "could not read who signed", []string{"spctl -a"}},
		{"spctl rejects", func(a map[string]fakeAnswer) {
			a["spctl -a"] = fakeAnswer{out: "/x: rejected\nsource=no usable signature\n", err: errors.New("exit 3")}
		}, "notarised", []string{"plutil -extract"}},
		{"accepted but not notarised", func(a map[string]fakeAnswer) {
			a["spctl -a"] = fakeAnswer{out: "/x: accepted\nsource=Developer ID\n"}
		}, "notarised", []string{"plutil -extract"}},
		{"notarised but not accepted", func(a map[string]fakeAnswer) { a["spctl -a"] = fakeAnswer{out: "source=Notarized Developer ID\n"} }, "notarised", nil},
		{"wrong version in the plist", func(a map[string]fakeAnswer) { a["plutil -extract"] = fakeAnswer{out: "1.2.9\n"} }, `says it is version "1.2.9"`, nil},
		{"no version in the plist", func(a map[string]fakeAnswer) { a["plutil -extract"] = fakeAnswer{err: errors.New("exit 1")} }, "says it is version", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newSite(t, []byte("zip"))
			ans := goodAnswers()
			c.spoil(ans)
			run := &fakeRunner{unzip: appOnly, answers: ans}
			in, root := newInstaller(t, run)
			_, err := in.Prepare(context.Background(), release(s, 3))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if !strings.Contains(err.Error(), "Nothing was installed") {
				t.Errorf("the message does not say nothing was installed: %v", err)
			}
			if len(workDirs(t, root)) != 0 {
				t.Errorf("work folder left behind: %v", workDirs(t, root))
			}
			for _, bad := range c.after {
				for _, got := range run.tools() {
					if got == bad {
						t.Errorf("%s ran after the failure", bad)
					}
				}
			}
			log, _ := os.ReadFile(in.Log)
			if !strings.Contains(string(log), "stopped") {
				t.Errorf("log = %q", log)
			}
		})
	}
}

func TestUnzipShapes(t *testing.T) {
	cases := map[string]struct {
		unzip func(string) error
		want  string
	}{
		"ditto fails":   {func(string) error { return errors.New("exit 1") }, "could not be unzipped"},
		"empty":         {func(string) error { return nil }, "no PatchWire.app"},
		"another app":   {func(d string) error { return os.MkdirAll(filepath.Join(d, "Other.app"), 0o755) }, "more than PatchWire.app"},
		"two things":    {func(d string) error { _ = appOnly(d); return os.WriteFile(filepath.Join(d, "extra.txt"), nil, 0o644) }, "more than PatchWire.app"},
		"app is a file": {func(d string) error { return os.WriteFile(filepath.Join(d, "PatchWire.app"), []byte("x"), 0o644) }, "more than PatchWire.app"},
		"app is a link": {func(d string) error { return os.Symlink("/Applications", filepath.Join(d, "PatchWire.app")) }, "more than PatchWire.app"},
		"nested folder": {func(d string) error { return os.MkdirAll(filepath.Join(d, "x", "PatchWire.app"), 0o755) }, "more than PatchWire.app"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := newSite(t, []byte("zip"))
			run := &fakeRunner{unzip: c.unzip, answers: goodAnswers()}
			in, root := newInstaller(t, run)
			_, err := in.Prepare(context.Background(), release(s, 3))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v", err)
			}
			if len(workDirs(t, root)) != 0 {
				t.Error("work folder left behind")
			}
			for _, c := range run.calls {
				if strings.HasPrefix(c, "codesign") {
					t.Errorf("verification ran on a bad unzip: %s", c)
				}
			}
		})
	}
	// A __MACOSX folder beside the app is tolerated.
	s := newSite(t, []byte("zip"))
	run := &fakeRunner{unzip: func(d string) error { _ = os.MkdirAll(filepath.Join(d, "__MACOSX"), 0o755); return appOnly(d) }, answers: goodAnswers()}
	in, _ := newInstaller(t, run)
	if _, err := in.Prepare(context.Background(), release(s, 3)); err != nil {
		t.Errorf("__MACOSX: %v", err)
	}
}

func TestNoTeamIDMeansNoInstallAndNoRequest(t *testing.T) {
	s := newSite(t, []byte("zip"))
	in, root := newInstaller(t, &fakeRunner{})
	in.TeamID = ""
	if _, err := in.Prepare(context.Background(), release(s, 3)); !errors.Is(err, ErrNoTeamID) {
		t.Fatalf("err = %v", err)
	}
	if s.hitCount() != 0 || len(workDirs(t, root)) != 0 {
		t.Error("it downloaded anyway")
	}
}

func TestReleaseWithoutTheAssetIsRefused(t *testing.T) {
	s := newSite(t, []byte("zip"))
	in, _ := newInstaller(t, &fakeRunner{})
	for name, rel := range map[string]Release{
		"no url":     {Tag: "v1.3.0", Version: "1.3.0"},
		"wrong name": {Tag: "v1.3.0", Version: "1.3.0", AssetName: "PatchWire-v1.2.0-macos-arm64.zip", AssetURL: s.srv.URL},
	} {
		if _, err := in.Prepare(context.Background(), rel); err == nil || !strings.Contains(err.Error(), "has no PatchWire-v1.3.0-macos-arm64.zip") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if s.hitCount() != 0 {
		t.Error("it made a request")
	}
}

func TestDownloadMustBeHTTPS(t *testing.T) {
	s := newSite(t, []byte("zip"))
	in, _ := newInstaller(t, &fakeRunner{})
	in.Insecure = false
	if _, err := in.Prepare(context.Background(), release(s, 3)); err == nil || !strings.Contains(err.Error(), "not HTTPS") {
		t.Fatalf("err = %v", err)
	}
	if s.hitCount() != 0 {
		t.Error("it made a request")
	}
}

func TestRedirectsMustStayOnHTTPS(t *testing.T) {
	in, _ := newInstaller(t, &fakeRunner{})
	in.Insecure = false
	plain, _ := http.NewRequest(http.MethodGet, "http://example.invalid/", http.NoBody)
	if err := in.client().CheckRedirect(plain, nil); err == nil {
		t.Error("a redirect to http was allowed")
	}
	secure, _ := http.NewRequest(http.MethodGet, "https://example.invalid/", http.NoBody)
	if err := in.client().CheckRedirect(secure, nil); err != nil {
		t.Errorf("a redirect to https was refused: %v", err)
	}
	if err := in.client().CheckRedirect(secure, make([]*http.Request, 5)); err == nil {
		t.Error("a redirect loop was followed")
	}
}

func TestSizeCap(t *testing.T) {
	t.Run("the release already says it is too big", func(t *testing.T) {
		s := newSite(t, []byte("zip"))
		in, root := newInstaller(t, &fakeRunner{})
		in.MaxBytes = 1000
		_, err := in.Prepare(context.Background(), release(s, 2000))
		if err == nil || !strings.Contains(err.Error(), "limit") || s.hitCount() != 0 || len(workDirs(t, root)) != 0 {
			t.Fatalf("err = %v, hits %d", err, s.hitCount())
		}
	})
	t.Run("Content-Length is over the cap", func(t *testing.T) {
		s := newSite(t, make([]byte, 5000))
		in, root := newInstaller(t, &fakeRunner{})
		in.MaxBytes = 4096
		if _, err := in.Prepare(context.Background(), release(s, 0)); err == nil || !strings.Contains(err.Error(), "limit") {
			t.Fatalf("err = %v", err)
		}
		if len(workDirs(t, root)) != 0 {
			t.Error("work folder left behind")
		}
	})
	t.Run("a stream with no length is cut at the cap", func(t *testing.T) {
		s := newSite(t, make([]byte, 50_000))
		s.chunked = true
		in, root := newInstaller(t, &fakeRunner{})
		in.MaxBytes = 4096
		if _, err := in.Prepare(context.Background(), release(s, 0)); err == nil || !strings.Contains(err.Error(), "larger than the") {
			t.Fatalf("err = %v", err)
		}
		if len(workDirs(t, root)) != 0 {
			t.Error("work folder left behind")
		}
	})
	t.Run("the real cap is 100 MB", func(t *testing.T) {
		if MaxDownload != 100<<20 {
			t.Fatal(MaxDownload)
		}
		in, _ := newInstaller(t, &fakeRunner{})
		if in.max() != 100<<20 {
			t.Fatal(in.max())
		}
	})
}

func TestSizeMustMatchTheRelease(t *testing.T) {
	s := newSite(t, []byte("zip"))
	in, root := newInstaller(t, &fakeRunner{unzip: appOnly, answers: goodAnswers()})
	if _, err := in.Prepare(context.Background(), release(s, 999)); err == nil || !strings.Contains(err.Error(), "GitHub lists 999") {
		t.Fatalf("err = %v", err)
	}
	if len(workDirs(t, root)) != 0 {
		t.Error("work folder left behind")
	}
}

func TestCancelStopsTheDownloadAndCleansUp(t *testing.T) {
	s := newSite(t, make([]byte, 400_000))
	s.chunked = true
	run := &fakeRunner{unzip: appOnly, answers: goodAnswers()}
	in, root := newInstaller(t, run)
	ctx, cancel := context.WithCancel(context.Background())
	in.Progress = func(p Progress) {
		if p.Phase == PhaseDownload {
			cancel()
		}
	}
	_, err := in.Prepare(ctx, release(s, 400_000))
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v", err)
	}
	if len(workDirs(t, root)) != 0 {
		t.Error("work folder left behind")
	}
	if len(run.calls) != 0 {
		t.Errorf("ran %v after cancel", run.calls)
	}
}

func TestDownloadErrors(t *testing.T) {
	s := newSite(t, nil)
	s.status = 404
	in, root := newInstaller(t, &fakeRunner{})
	if _, err := in.Prepare(context.Background(), release(s, 0)); err == nil || !strings.Contains(err.Error(), "(404)") {
		t.Fatalf("err = %v", err)
	}
	if len(workDirs(t, root)) != 0 {
		t.Error("work folder left behind")
	}
	s.srv.Close()
	if _, err := in.Prepare(context.Background(), release(s, 0)); err == nil || !strings.Contains(err.Error(), "connection") {
		t.Fatalf("err = %v", err)
	}
}

func TestStaleWorkFoldersAreClearedButOnlyOurs(t *testing.T) {
	s := newSite(t, []byte("zip"))
	run := &fakeRunner{unzip: appOnly, answers: goodAnswers()}
	in, root := newInstaller(t, run)
	old := filepath.Join(root, "update-old")
	keep := filepath.Join(root, "mods")
	young := filepath.Join(root, "update-young")
	for _, d := range []string{old, keep, young} {
		if err := os.MkdirAll(filepath.Join(d, "x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-3 * time.Hour)
	for _, d := range []string{old, keep} {
		if err := os.Chtimes(d, past, past); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := in.Prepare(context.Background(), release(s, 3)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the old work folder stayed")
	}
	for _, d := range []string{keep, young} {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s was removed", d)
		}
	}
}

func TestDownloadOnlyForABuildThatCannotVerify(t *testing.T) {
	body := []byte(strings.Repeat("q", 3000))
	s := newSite(t, body)
	in, root := newInstaller(t, &fakeRunner{})
	in.TeamID = ""
	path, err := in.Download(context.Background(), release(s, 3000))
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(root, "updates", "PatchWire-v1.3.0-macos-arm64.zip") {
		t.Errorf("path = %s", path)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(body) {
		t.Error("content differs")
	}
	if entries, _ := os.ReadDir(filepath.Join(root, "updates")); len(entries) != 1 {
		t.Errorf("leftovers: %v", entries)
	}
	// The cap applies, and a refused download leaves no partial file.
	in.MaxBytes = 1000
	if _, err := in.Download(context.Background(), release(s, 0)); err == nil {
		t.Error("the cap was ignored")
	}
}
