package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/selfupdate"
)

const upTeam = "TEAMID0001"

// upRunner stands in for ditto, codesign, spctl and plutil.
type upRunner struct {
	mu    sync.Mutex
	calls []string
	// failOn makes the command with this prefix fail, or print this text.
	failOn string
	team   string
}

func (r *upRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	if r.failOn != "" && strings.HasPrefix(name+" "+args[0], r.failOn) {
		return "", errors.New("exit 1")
	}
	switch name {
	case "ditto":
		return "", os.MkdirAll(filepath.Join(args[len(args)-1], "PatchWire.app", "Contents"), 0o755)
	case "codesign":
		if args[0] == "-dv" {
			team := r.team
			if team == "" {
				team = upTeam
			}
			return "TeamIdentifier=" + team + "\n", nil
		}
		return "", nil
	case "spctl":
		return "accepted\nsource=Notarized Developer ID\n", nil
	case "plutil":
		return "1.3.0\n", nil
	}
	return "", errors.New("unexpected " + name)
}

// upWorld is an app over a temp repo, a fake GitHub (API and asset on one
// local server), a fake runner and a stub swapper. Nothing leaves the machine.
type upWorld struct {
	a        *App
	f        *fake
	r        repo
	run      *upRunner
	srv      *httptest.Server
	apiHits  int32
	dlHits   int32
	status   int
	rel      func(base string) string
	asset    []byte
	hold     chan struct{} // when set, the asset download waits for it
	started  [][]string
	revealed []string
	quit     chan struct{}
	events   chan string
	mu       sync.Mutex
}

func newUpWorld(t *testing.T, current string) *upWorld {
	t.Helper()
	a, r, f := newApp(t)
	w := &upWorld{a: a, f: f, r: r, run: &upRunner{}, status: 200, asset: []byte(strings.Repeat("z", 2048)), quit: make(chan struct{}, 4), events: make(chan string, 64)}
	w.rel = func(base string) string {
		out, _ := json.Marshal(map[string]any{
			"tag_name": "v1.3.0", "body": "Notes line one.\nLine two.", "published_at": "2026-12-01T10:00:00Z",
			"assets": []map[string]any{{"name": selfupdate.AssetName("v1.3.0"), "size": len(w.asset), "state": "uploaded", "browser_download_url": base + "/asset.zip"}},
		})
		return string(out)
	}
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch {
		case strings.HasPrefix(req.URL.Path, "/repos/"):
			atomic.AddInt32(&w.apiHits, 1)
			rw.WriteHeader(w.status)
			if w.status == 200 {
				_, _ = rw.Write([]byte(w.rel("http://" + req.Host)))
			}
		case req.URL.Path == "/asset.zip":
			atomic.AddInt32(&w.dlHits, 1)
			if w.hold != nil {
				rw.Header().Set("Content-Length", fmt.Sprint(len(w.asset)))
				rw.WriteHeader(200)
				_, _ = rw.Write(w.asset[:100])
				rw.(http.Flusher).Flush()
				select {
				case <-w.hold:
				case <-req.Context().Done():
					return
				}
			}
			rw.Header().Set("Content-Length", fmt.Sprint(len(w.asset)))
			_, _ = rw.Write(w.asset)
		default:
			http.NotFound(rw, req)
		}
	}))
	t.Cleanup(w.srv.Close)
	home := filepath.Join(t.TempDir(), "Applications")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	f.Update = &UpdateHooks{
		Version: current, TeamID: upTeam, Base: w.srv.URL, Insecure: true, Run: w.run,
		Swap: &selfupdate.Swapper{
			Exe: filepath.Join(home, "PatchWire.app", "Contents", "MacOS", "PatchWire"), Pid: 4242,
			Writable: func(string) bool { return true },
			Start: func(s string, args ...string) error {
				w.mu.Lock()
				w.started = append(w.started, append([]string{s}, args...))
				w.mu.Unlock()
				return nil
			},
			Reveal: func(p string) error { w.mu.Lock(); w.revealed = append(w.revealed, p); w.mu.Unlock(); return nil },
		},
	}
	a.Quit = func() { w.quit <- struct{}{} }
	a.Emit = func(event string, data ...any) {
		name := event
		if p, ok := data[0:min(len(data), 1)], len(data) > 0; ok && len(p) == 1 {
			if pr, isP := p[0].(selfupdate.Progress); isP {
				name += ":" + pr.Phase
			}
		}
		select {
		case w.events <- name:
		default:
		}
	}
	return w
}

func (w *upWorld) startedCount() int { w.mu.Lock(); defer w.mu.Unlock(); return len(w.started) }

func (w *upWorld) drain() []string {
	var out []string
	for {
		select {
		case e := <-w.events:
			out = append(out, e)
		default:
			return out
		}
	}
}

func (w *upWorld) workDirs(t *testing.T) []string {
	t.Helper()
	entries, _ := os.ReadDir(w.r.p.Repo)
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "update-") {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestPillShowsAfterACheckAndStaysWhenNothingIsInstalled(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	if st, _ := w.a.Status(); st.UpdateVersion != "" {
		t.Fatalf("pill before any check: %q", st.UpdateVersion)
	}
	info, err := w.a.CheckSelfUpdate()
	if err != nil || !info.Available || info.Version != "1.3.0" || !info.CanInstall || !info.AssetFound || info.Notes != "Notes line one.\nLine two." {
		t.Fatalf("%+v %v", info, err)
	}
	if st, _ := w.a.Status(); st.UpdateVersion != "1.3.0" {
		t.Fatalf("pill = %q", st.UpdateVersion)
	}
	// A declined or cancelled install changes nothing about the pill.
	w.a.CancelUpdate()
	if st, _ := w.a.Status(); st.UpdateVersion != "1.3.0" {
		t.Fatalf("pill after a cancel = %q", st.UpdateVersion)
	}
	// It survives a restart, which reads the cache and asks nobody.
	hits := atomic.LoadInt32(&w.apiHits)
	again := New(w.f)
	if st, _ := again.Status(); st.UpdateVersion != "1.3.0" {
		t.Fatalf("pill after a restart = %q", st.UpdateVersion)
	}
	if atomic.LoadInt32(&w.apiHits) != hits {
		t.Error("reading the status made a request")
	}
	// The switch hides it, and turning it back on shows it again.
	if err := w.a.SetSelfUpdateCheck(false); err != nil {
		t.Fatal(err)
	}
	if st, _ := w.a.Status(); st.UpdateVersion != "" {
		t.Errorf("pill with the check off = %q", st.UpdateVersion)
	}
	if err := w.a.SetSelfUpdateCheck(true); err != nil {
		t.Fatal(err)
	}
	if st, _ := w.a.Status(); st.UpdateVersion != "1.3.0" {
		t.Errorf("pill back on = %q", st.UpdateVersion)
	}
}

func TestSwitchIsStoredAndOffMeansNoBackgroundRequest(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	if !w.a.SelfUpdateInfo().Enabled {
		t.Fatal("the check must default to on")
	}
	if err := w.a.SetSelfUpdateCheck(false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(w.r.p.Repo, "config.local.json"))
	if !strings.Contains(string(data), `"selfupdate_check": false`) {
		t.Errorf("config.local.json = %s", data)
	}
	p, err := config.LoadMode(config.Dev, w.r.p.Repo, func(string) (string, bool) { return "", false })
	if err != nil || p.SelfUpdateCheck {
		t.Errorf("reloaded: %v %v", p.SelfUpdateCheck, err)
	}
	w.a.StartBackgroundChecks()
	time.Sleep(150 * time.Millisecond)
	if atomic.LoadInt32(&w.apiHits) != 0 {
		t.Error("the switch is off but PatchWire asked GitHub")
	}
}

func waitFor(t *testing.T, w *upWorld, want string) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case e := <-w.events:
			if e == want {
				return
			}
		case <-deadline:
			t.Fatalf("no %q event", want)
		}
	}
}

func TestStartupChecksOncePerDayInTheBackground(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	w.a.StartBackgroundChecks()
	waitFor(t, w, EventSelfUpdateChecked)
	if atomic.LoadInt32(&w.apiHits) != 1 {
		t.Fatalf("hits = %d", w.apiHits)
	}
	w.a.StartBackgroundChecks() // the next start, the same day
	time.Sleep(150 * time.Millisecond)
	if atomic.LoadInt32(&w.apiHits) != 1 {
		t.Errorf("asked twice in a day: %d", w.apiHits)
	}
}

func TestStartupDoesNotWaitForGitHub(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { <-release; rw.WriteHeader(404) }))
	t.Cleanup(slow.Close)
	t.Cleanup(func() { time.Sleep(300 * time.Millisecond) }) // let the background check finish writing
	t.Cleanup(func() { close(release) })
	w.f.Update.Base = slow.URL
	start := time.Now()
	w.a.StartBackgroundChecks()
	_ = w.a.SelfUpdateInfo()
	if _, err := w.a.Status(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Errorf("start-up waited %v", time.Since(start))
	}
}

func TestDevBuildHasNoPillAndNoRequests(t *testing.T) {
	w := newUpWorld(t, "v0.1.0-3-gabc1234-dirty")
	w.a.StartBackgroundChecks()
	info, err := w.a.CheckSelfUpdate()
	time.Sleep(100 * time.Millisecond)
	if err != nil || info.Available || !info.Dev || info.Current != "v0.1.0-3-gabc1234-dirty" {
		t.Fatalf("%+v %v", info, err)
	}
	if atomic.LoadInt32(&w.apiHits) != 0 {
		t.Error("a development build asked GitHub")
	}
	if _, err := w.a.InstallUpdate(); err == nil || !strings.Contains(err.Error(), "development build") {
		t.Errorf("install on a dev build: %v", err)
	}
	if st, _ := w.a.Status(); st.UpdateVersion != "" {
		t.Errorf("pill = %q", st.UpdateVersion)
	}
}

func TestNoGitHubReleaseIsQuiet(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	w.status = 404
	info, err := w.a.CheckSelfUpdate()
	if err != nil || info.Available || !info.NoInfo {
		t.Fatalf("%+v %v", info, err)
	}
	if st, _ := w.a.Status(); st.UpdateVersion != "" {
		t.Error("pill on a 404")
	}
}

func TestInstallUpdateVerifiesThenHandsOverAndQuits(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	if _, err := w.a.CheckSelfUpdate(); err != nil {
		t.Fatal(err)
	}
	w.drain()
	res, err := w.a.InstallUpdate()
	if err != nil || !res.Restarting || res.Revealed != "" {
		t.Fatalf("%+v %v", res, err)
	}
	w.mu.Lock()
	started := w.started
	w.mu.Unlock()
	if len(started) != 1 {
		t.Fatalf("started = %v", started)
	}
	args := started[0]
	// script, pid, old bundle, new bundle, work folder
	if len(args) != 5 || filepath.Base(args[0]) != "apply.sh" || args[1] != "4242" || !strings.HasSuffix(args[2], "/Applications/PatchWire.app") || filepath.Base(args[3]) != "PatchWire.app" {
		t.Fatalf("helper args = %v", args)
	}
	if !strings.HasPrefix(args[4], w.r.p.Repo) || !strings.HasPrefix(filepath.Base(args[4]), "update-") {
		t.Errorf("work folder = %s", args[4])
	}
	// The checks ran in the order the spec gives.
	var tools []string
	for _, c := range w.run.calls {
		tools = append(tools, strings.Join(strings.Fields(c)[:2], " "))
	}
	if strings.Join(tools, "|") != "ditto -x|codesign --verify|codesign -dv|spctl -a|plutil -extract" {
		t.Errorf("calls = %v", w.run.calls)
	}
	// Progress reached the page, then the app quit.
	events := w.drain()
	for _, want := range []string{"selfupdate:progress:download", "selfupdate:progress:unzip", "selfupdate:progress:verify", "selfupdate:progress:ready"} {
		found := false
		for _, e := range events {
			found = found || e == want
		}
		if !found {
			t.Errorf("no %s in %v", want, events)
		}
	}
	select {
	case <-w.quit:
	case <-time.After(3 * time.Second):
		t.Fatal("the app did not quit")
	}
	// Until it quits, nothing else may start.
	if _, err := w.a.Build(); !errors.Is(err, ErrBusy) {
		t.Errorf("a build could start during the swap: %v", err)
	}
}

func TestInstallRefusesWhileABuildRuns(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	if _, err := w.a.CheckSelfUpdate(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.a.begin(); err != nil {
		t.Fatal(err)
	}
	_, err := w.a.InstallUpdate()
	if err == nil || !strings.Contains(err.Error(), "a build is running") {
		t.Fatalf("err = %v", err)
	}
	if atomic.LoadInt32(&w.dlHits) != 0 || w.startedCount() != 0 {
		t.Error("it went on")
	}
	w.a.end()
}

// bisecting is a backend where a search for the broken mod is running.
type bisecting struct{ *fake }

func (bisecting) BisectStatus() (*doctor.BisectView, error) { return &doctor.BisectView{}, nil }

func TestInstallRefusesWhileTheSearchRuns(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	if _, err := w.a.CheckSelfUpdate(); err != nil {
		t.Fatal(err)
	}
	a := New(bisecting{w.f})
	_, err := a.InstallUpdate()
	if err == nil || !strings.Contains(err.Error(), "search for the broken mod") {
		t.Fatalf("err = %v", err)
	}
	if atomic.LoadInt32(&w.dlHits) != 0 || w.startedCount() != 0 {
		t.Error("it went on")
	}
}

func TestVerificationFailureStopsTheInstall(t *testing.T) {
	for name, set := range map[string]func(r *upRunner){
		"bad signature": func(r *upRunner) { r.failOn = "codesign --verify" },
		"other team":    func(r *upRunner) { r.team = "OTHERTEAM1" },
		"spctl":         func(r *upRunner) { r.failOn = "spctl -a" },
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpWorld(t, "1.2.0")
			set(w.run)
			if _, err := w.a.CheckSelfUpdate(); err != nil {
				t.Fatal(err)
			}
			_, err := w.a.InstallUpdate()
			if err == nil || !strings.Contains(err.Error(), "Nothing was installed") {
				t.Fatalf("err = %v", err)
			}
			if w.startedCount() != 0 || len(w.quit) != 0 {
				t.Error("the helper started or the app quit")
			}
			if dirs := w.workDirs(t); len(dirs) != 0 {
				t.Errorf("work folders left: %v", dirs)
			}
			// The app is usable again: a build can start.
			sess, err := w.a.begin()
			if err != nil || sess == nil {
				t.Fatalf("the app stayed busy: %v", err)
			}
			w.a.end()
			if st, _ := w.a.Status(); st.UpdateVersion != "1.3.0" {
				t.Errorf("the pill went away after a failed install: %q", st.UpdateVersion)
			}
		})
	}
}

func TestInstallFallsBackWhenTheFolderIsNotWritable(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	w.f.Update.Swap.Writable = func(string) bool { return false }
	if _, err := w.a.CheckSelfUpdate(); err != nil {
		t.Fatal(err)
	}
	res, err := w.a.InstallUpdate()
	if err != nil || res.Restarting || res.Revealed == "" || !strings.Contains(res.Message, "Drag PatchWire into Applications, replacing the old one.") {
		t.Fatalf("%+v %v", res, err)
	}
	if len(w.revealed) != 1 || w.revealed[0] != res.Revealed || w.startedCount() != 0 {
		t.Errorf("revealed %v started %d", w.revealed, w.startedCount())
	}
	time.Sleep(900 * time.Millisecond)
	if len(w.quit) != 0 {
		t.Error("the app quit though it did not swap")
	}
	if _, err := os.Stat(res.Revealed); err != nil {
		t.Error("the verified app is gone")
	}
	if sess, err := w.a.begin(); err != nil || sess == nil {
		t.Errorf("the app stayed busy: %v", err)
	}
}

func TestBuildWithoutTeamIDOnlyDownloads(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	w.f.Update.TeamID = ""
	info, err := w.a.CheckSelfUpdate()
	if err != nil || !info.Available || info.CanInstall {
		t.Fatalf("%+v %v", info, err)
	}
	res, err := w.a.InstallUpdate()
	if err != nil || res.Restarting || !strings.HasSuffix(res.Revealed, selfupdate.AssetName("v1.3.0")) || !strings.Contains(res.Message, "did not install it") {
		t.Fatalf("%+v %v", res, err)
	}
	if len(w.run.calls) != 0 || w.startedCount() != 0 {
		t.Errorf("it ran %v", w.run.calls)
	}
	if got, _ := os.ReadFile(res.Revealed); len(got) != len(w.asset) {
		t.Errorf("the zip is %d bytes", len(got))
	}
}

func TestReleaseWithoutTheAppZipCannotBeInstalled(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	w.rel = func(string) string {
		return `{"tag_name":"v1.3.0","assets":[{"name":"patchwire-cli-v1.3.0-macos-arm64.zip","size":1,"browser_download_url":"https://x.invalid/c.zip"}]}`
	}
	info, err := w.a.CheckSelfUpdate()
	if err != nil || !info.Available || info.AssetFound {
		t.Fatalf("%+v %v", info, err)
	}
	if st, _ := w.a.Status(); st.UpdateVersion != "1.3.0" {
		t.Errorf("pill = %q", st.UpdateVersion)
	}
	_, err = w.a.InstallUpdate()
	if err == nil || !strings.Contains(err.Error(), "has no PatchWire-v1.3.0-macos-arm64.zip") {
		t.Fatalf("err = %v", err)
	}
	if atomic.LoadInt32(&w.dlHits) != 0 {
		t.Error("it downloaded")
	}
}

func TestCancelStopsTheDownload(t *testing.T) {
	w := newUpWorld(t, "1.2.0")
	w.hold = make(chan struct{})
	t.Cleanup(func() { close(w.hold) })
	if _, err := w.a.CheckSelfUpdate(); err != nil {
		t.Fatal(err)
	}
	type result struct {
		res InstallResult
		err error
	}
	done := make(chan result, 1)
	go func() { r, err := w.a.InstallUpdate(); done <- result{r, err} }()
	deadline := time.Now().Add(3 * time.Second)
	for atomic.LoadInt32(&w.dlHits) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !w.a.SelfUpdateInfo().Busy {
		t.Error("Busy is false during the download")
	}
	// A second install while one runs is refused.
	if _, err := w.a.InstallUpdate(); err == nil || !strings.Contains(err.Error(), "already downloading") {
		t.Errorf("second install: %v", err)
	}
	w.a.CancelUpdate()
	select {
	case r := <-done:
		if r.err == nil || !strings.Contains(r.err.Error(), "cancelled") {
			t.Fatalf("err = %v", r.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not stop the download")
	}
	if dirs := w.workDirs(t); len(dirs) != 0 {
		t.Errorf("work folders left: %v", dirs)
	}
	if w.a.SelfUpdateInfo().Busy {
		t.Error("still busy after the cancel")
	}
	if st, _ := w.a.Status(); st.UpdateVersion != "1.3.0" {
		t.Errorf("the pill went away: %q", st.UpdateVersion)
	}
}

func TestUnavailableBackendHasNoUpdates(t *testing.T) {
	a := New(Unavailable(os.ErrNotExist))
	info := a.SelfUpdateInfo()
	if info.Available || info.Enabled {
		t.Errorf("%+v", info)
	}
	if _, err := a.CheckSelfUpdate(); err == nil {
		t.Error("check without a service")
	}
	if _, err := a.InstallUpdate(); err == nil {
		t.Error("install without a service")
	}
	a.StartBackgroundChecks()
}
