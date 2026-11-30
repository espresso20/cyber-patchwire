package selfupdate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// gh is a local stand-in for api.github.com. Nothing here leaves the machine.
type gh struct {
	srv    *httptest.Server
	hits   int32
	status int
	body   string
	header http.Header
}

func newGH(t *testing.T) *gh {
	t.Helper()
	g := &gh{status: 200}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&g.hits, 1)
		g.header = r.Header.Clone()
		if r.URL.Path != "/repos/"+Repo+"/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(g.status)
		_, _ = w.Write([]byte(g.body))
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *gh) hitCount() int { return int(atomic.LoadInt32(&g.hits)) }

func releaseJSON(tag string, mods ...func(map[string]any)) string {
	m := map[string]any{
		"tag_name": tag, "draft": false, "prerelease": false,
		"body":         "Fixes the thing.\r\n\r\n- one\n- two <b>not bold</b>",
		"published_at": "2026-12-01T10:00:00Z",
		"assets": []map[string]any{
			{"name": "patchwire-cli-" + tag + "-macos-arm64.zip", "size": 10, "state": "uploaded", "browser_download_url": "https://example.invalid/cli.zip"},
			{"name": AssetName(tag), "size": 12345678, "state": "uploaded", "browser_download_url": "https://github.com/" + Repo + "/releases/download/" + tag + "/" + AssetName(tag)},
		},
	}
	for _, f := range mods {
		f(m)
	}
	out, _ := json.Marshal(m)
	return string(out)
}

func newService(t *testing.T, g *gh, current string) (*Service, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	return &Service{
		Path: filepath.Join(dir, "state", "selfupdate.json"), Log: filepath.Join(dir, "logs", "patchwire.log"),
		Current: current, Base: g.srv.URL, Insecure: true, Now: func() time.Time { return now },
	}, &now
}

func logText(t *testing.T, s *Service) string {
	t.Helper()
	data, _ := os.ReadFile(s.Log)
	return string(data)
}

func TestNewerReleaseIsOffered(t *testing.T) {
	g := newGH(t)
	g.body = releaseJSON("v1.3.0")
	s, _ := newService(t, g, "1.2.0")
	st, err := s.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !st.Available || st.Version != "1.3.0" || st.Tag != "v1.3.0" || !st.AssetFound || st.AssetSize != 12345678 || st.Dev || st.Current != "1.2.0" {
		t.Fatalf("%+v", st)
	}
	if st.ReleaseURL != "https://github.com/"+Repo+"/releases/tag/v1.3.0" || st.Published != "2026-12-01T10:00:00Z" {
		t.Errorf("%+v", st)
	}
	// The notes keep their line breaks and stay text.
	if st.Notes != "Fixes the thing.\n\n- one\n- two <b>not bold</b>" {
		t.Errorf("notes = %q", st.Notes)
	}
	// What GitHub was sent.
	if g.header.Get("Accept") != "application/vnd.github+json" || g.header.Get("User-Agent") != "PatchWire/1.2.0" || g.header.Get("Authorization") != "" {
		t.Errorf("headers = %v", g.header)
	}
	// The cache holds the tag, notes, asset URL, size and time, and nothing else about the machine.
	var raw map[string]any
	data, _ := os.ReadFile(s.Path)
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	rel := raw["release"].(map[string]any)
	if raw["checked_at"] == nil || rel["tag"] != "v1.3.0" || rel["asset_url"] == nil || rel["asset_size"] == nil || rel["notes"] == nil {
		t.Errorf("cache = %s", data)
	}
	// Status reads the cache without a request, and survives a new Service.
	hits := g.hitCount()
	if got := s.Status(); !got.Available || got.Version != "1.3.0" {
		t.Errorf("status = %+v", got)
	}
	if g.hitCount() != hits {
		t.Error("Status made a request")
	}
	if !strings.Contains(logText(t, s), "PatchWire 1.3.0 is available") {
		t.Errorf("log = %q", logText(t, s))
	}
}

func TestSameAndOlderReleasesAreNotOffered(t *testing.T) {
	for _, c := range []struct{ current, tag string }{{"1.3.0", "v1.3.0"}, {"1.4.0", "v1.3.0"}, {"2.0.0", "v1.99.99"}} {
		g := newGH(t)
		g.body = releaseJSON(c.tag)
		s, _ := newService(t, g, c.current)
		st, err := s.Check(context.Background())
		if err != nil || st.Available || st.Version != "" {
			t.Errorf("%s vs %s: %+v %v", c.current, c.tag, st, err)
		}
	}
}

func TestVersionsCompareByNumberNotText(t *testing.T) {
	g := newGH(t)
	g.body = releaseJSON("v0.10.0")
	s, _ := newService(t, g, "0.9.0")
	if st, _ := s.Check(context.Background()); !st.Available {
		t.Fatalf("0.10.0 must be newer than 0.9.0: %+v", st)
	}
}

func TestNotFoundIsQuietAndLoggedOncePerDay(t *testing.T) {
	g := newGH(t)
	g.status, g.body = 404, `{"message":"Not Found"}`
	s, now := newService(t, g, "1.0.0")
	st, err := s.Check(context.Background())
	if err != nil {
		t.Fatalf("a 404 is not an error: %v", err)
	}
	if st.Available || !st.NoInfo || st.Checked == "" {
		t.Fatalf("%+v", st)
	}
	if s.Due(true) {
		t.Error("a 404 counts as a check")
	}
	if n := strings.Count(logText(t, s), "no release information"); n != 1 {
		t.Fatalf("log lines = %d", n)
	}
	// A forced check an hour later does not add a line. One the next day does.
	*now = now.Add(time.Hour)
	_, _ = s.Check(context.Background())
	if n := strings.Count(logText(t, s), "no release information"); n != 1 {
		t.Fatalf("after an hour: %d lines", n)
	}
	*now = now.Add(24 * time.Hour)
	_, _ = s.Check(context.Background())
	if n := strings.Count(logText(t, s), "no release information"); n != 2 {
		t.Fatalf("next day: %d lines", n)
	}
}

func TestNotFoundForgetsAnOldRelease(t *testing.T) {
	g := newGH(t)
	g.body = releaseJSON("v1.3.0")
	s, _ := newService(t, g, "1.2.0")
	_, _ = s.Check(context.Background())
	g.status, g.body = 404, "{}"
	st, _ := s.Check(context.Background())
	if st.Available {
		t.Errorf("%+v", st)
	}
}

func TestReleasesNotToOfferAreIgnored(t *testing.T) {
	cases := map[string]string{
		"a pre-release tag string": releaseJSON("v1.3.0-rc1"),
		"a pre-release flag":       releaseJSON("v1.3.0", func(m map[string]any) { m["prerelease"] = true }),
		"a draft":                  releaseJSON("v1.3.0", func(m map[string]any) { m["draft"] = true }),
		"no v":                     releaseJSON("1.3.0"),
		"a word":                   releaseJSON("latest"),
		"four numbers":             releaseJSON("v1.3.0.1"),
		"a build suffix":           releaseJSON("v1.3.0+5"),
	}
	for name, body := range cases {
		g := newGH(t)
		g.body = body
		s, _ := newService(t, g, "1.2.0")
		st, err := s.Check(context.Background())
		if err != nil || st.Available {
			t.Errorf("%s: %+v %v", name, st, err)
		}
		if s.Due(true) {
			t.Errorf("%s: a read answer is still a check", name)
		}
	}
}

func TestBadAnswersAreErrorsAndDoNotCountAsChecks(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"bad JSON":    {200, `{"tag_name": `, "could not read"},
		"not JSON":    {200, `<html>hi</html>`, "could not read"},
		"a 500":       {500, `oops`, "(500)"},
		"rate limit":  {403, `{"message":"API rate limit exceeded"}`, "limiting"},
		"a 429":       {429, ``, "limiting"},
		"huge answer": {200, `{"body":"` + strings.Repeat("a", 2<<20) + `"}`, "larger than expected"},
	}
	for name, c := range cases {
		g := newGH(t)
		g.status, g.body = c.status, c.body
		s, _ := newService(t, g, "1.2.0")
		_, err := s.Check(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v", name, err)
		}
		if !s.Due(true) {
			t.Errorf("%s: a failed check must not start the one-day wait", name)
		}
		if _, statErr := os.Stat(s.Path); statErr == nil {
			t.Errorf("%s: the cache was written", name)
		}
	}
}

func TestFailureKeepsTheLastGoodAnswer(t *testing.T) {
	g := newGH(t)
	g.body = releaseJSON("v1.3.0")
	s, _ := newService(t, g, "1.2.0")
	_, _ = s.Check(context.Background())
	g.status, g.body = 500, "no"
	if _, err := s.Check(context.Background()); err == nil {
		t.Fatal("want an error")
	}
	if !s.Status().Available {
		t.Error("the pill went away on a failed check")
	}
}

func TestMissingAssetStillShowsTheUpdateButNotTheInstall(t *testing.T) {
	g := newGH(t)
	g.body = releaseJSON("v1.3.0", func(m map[string]any) {
		m["assets"] = []map[string]any{{"name": "PatchWire-v1.3.0-macos-x86_64.zip", "browser_download_url": "https://x.invalid/a.zip", "size": 1}}
	})
	s, _ := newService(t, g, "1.2.0")
	st, err := s.Check(context.Background())
	if err != nil || !st.Available || st.AssetFound {
		t.Fatalf("%+v %v", st, err)
	}
	if r := s.CachedRelease(); r == nil || r.AssetURL != "" {
		t.Errorf("%+v", r)
	}
}

func TestAssetOverPlainHTTPIsNotUsed(t *testing.T) {
	g := newGH(t)
	g.body = releaseJSON("v1.3.0", func(m map[string]any) {
		m["assets"] = []map[string]any{{"name": AssetName("v1.3.0"), "browser_download_url": "http://github.com/a.zip", "size": 1}}
	})
	s, _ := newService(t, g, "1.2.0")
	s.Insecure = false
	s.Base = g.srv.URL // the API itself is local; only the asset URL is judged
	st, _ := s.Check(context.Background())
	if !st.Available || st.AssetFound {
		t.Fatalf("%+v", st)
	}
}

func TestDevBuildsNeverAskAndNeverOffer(t *testing.T) {
	for _, cur := range []string{"dev", "", "v1.2.0-3-gabc-dirty", "abc1234"} {
		g := newGH(t)
		g.body = releaseJSON("v9.9.9")
		s, _ := newService(t, g, cur)
		if s.Due(true) {
			t.Errorf("%q: Due", cur)
		}
		st, err := s.Check(context.Background())
		if err != nil || st.Available || !st.Dev {
			t.Errorf("%q: %+v %v", cur, st, err)
		}
		if g.hitCount() != 0 {
			t.Errorf("%q: made a request", cur)
		}
	}
}

func TestThrottle(t *testing.T) {
	g := newGH(t)
	g.body = releaseJSON("v1.3.0")
	s, now := newService(t, g, "1.2.0")
	if !s.Due(true) {
		t.Fatal("never checked: due")
	}
	if s.Due(false) {
		t.Fatal("switch off: never due")
	}
	_, _ = s.Check(context.Background())
	for _, d := range []time.Duration{0, time.Hour, 23*time.Hour + 59*time.Minute} {
		*now = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC).Add(d)
		if s.Due(true) {
			t.Errorf("due after %v", d)
		}
	}
	*now = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC).Add(24 * time.Hour)
	if !s.Due(true) {
		t.Error("not due after 24 hours")
	}
}

func TestCheckTimesOutAfterFiveSeconds(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(slow.Close)
	g := &gh{srv: slow}
	s, _ := newService(t, g, "1.2.0")
	start := time.Now()
	_, err := s.Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "5 seconds") {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 7*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestCheckCanBeCancelled(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(slow.Close)
	s, _ := newService(t, &gh{srv: slow}, "1.2.0")
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if _, err := s.Check(ctx); err == nil {
		t.Fatal("want an error")
	}
}

func TestStatusNeverWaitsForACheck(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { <-release; w.WriteHeader(404) }))
	t.Cleanup(slow.Close)
	t.Cleanup(func() { close(release) })
	s, _ := newService(t, &gh{srv: slow}, "1.2.0")
	go func() { _, _ = s.Check(context.Background()) }()
	time.Sleep(100 * time.Millisecond)
	done := make(chan struct{})
	go func() { _ = s.Status(); _ = s.Due(true); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Status waited for the request")
	}
}

func TestDamagedCacheIsEmpty(t *testing.T) {
	g := newGH(t)
	s, _ := newService(t, g, "1.2.0")
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path, []byte("{not json"), 0o644); err != nil { //nolint:gosec // temp dir
		t.Fatal(err)
	}
	if st := s.Status(); st.Available || st.Checked != "" || !s.Due(true) {
		t.Errorf("%+v", st)
	}
}

func TestNotesAreCleanedAndCapped(t *testing.T) {
	if got := cleanNotes("a\r\nb\x00c\x1b[31m\td"); got != "a\nbc[31m\td" {
		t.Errorf("%q", got)
	}
	long := cleanNotes(strings.Repeat("é", 20000))
	if len(long) > maxNotes+8 || !strings.HasSuffix(long, "…") {
		t.Errorf("len %d", len(long))
	}
}
