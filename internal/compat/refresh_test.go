package compat

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fixture struct {
	svc  *Service
	srv  *httptest.Server
	hits *int32
	now  *time.Time
	log  string
}

func newFixture(t *testing.T, status int, body string) *fixture {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	emb := list("2026-11-29", good())
	log := filepath.Join(dir, "patchwire.log")
	svc := &Service{
		Path: filepath.Join(dir, "state", "compat.json"), Log: log, URL: srv.URL, Insecure: true,
		Now: func() time.Time { return now }, Embedded: &emb,
	}
	return &fixture{svc: svc, srv: srv, hits: &hits, now: &now, log: log}
}

const newerList = `{"schema":1,"updated":"2026-12-02","mods":[
 {"nexus_id":12507,"name":"Test of Loyalty Main Menu Music","status":"works","game_version":"2.5.0","tested":"2026-11-29"},
 {"nexus_id":777,"name":"Seven","status":"broken","game_version":"2.5.0","notes":"Crashes on load.","tested":"2026-12-01"}]}`

func TestRefreshStoresANewerList(t *testing.T) {
	f := newFixture(t, 200, newerList)
	if f.svc.List().Updated != "2026-11-29" || !f.svc.Due(true) {
		t.Fatal("start state")
	}
	got, err := f.svc.Refresh(context.Background())
	if err != nil || got.Updated != "2026-12-02" || len(got.Mods) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	if f.svc.List().Find(777) == nil {
		t.Error("the new entry is not in force")
	}
	if !f.svc.Checked().Equal(*f.now) {
		t.Errorf("checked %v", f.svc.Checked())
	}
	// A second service over the same file sees it, and the cache is a valid list.
	again := &Service{Path: f.svc.Path, Embedded: f.svc.Embedded}
	if again.List().Find(777) == nil {
		t.Error("the cache did not survive")
	}
	if data, _ := os.ReadFile(f.log); !strings.Contains(string(data), "works-on-Mac list updated to 2026-12-02") {
		t.Errorf("log: %q", data)
	}
}

func TestRefreshKeepsTheBuiltInListWhenTheDownloadIsOlder(t *testing.T) {
	f := newFixture(t, 200, `{"schema":1,"updated":"2026-10-01","mods":[]}`)
	got, err := f.svc.Refresh(context.Background())
	if err != nil || got.Updated != "2026-11-29" || len(got.Mods) != 1 {
		t.Fatalf("%v %+v", err, got)
	}
	if f.svc.Due(true) {
		t.Error("an answer still counts as a check")
	}
}

func TestRefreshNotFoundIsQuiet(t *testing.T) {
	f := newFixture(t, 404, `{"message":"Not Found"}`)
	got, err := f.svc.Refresh(context.Background())
	if err != nil || got.Updated != "2026-11-29" {
		t.Fatalf("%v %+v", err, got)
	}
	if f.svc.Due(true) {
		t.Error("a 404 must count as a check so it is not repeated for a day")
	}
	if data, _ := os.ReadFile(f.log); len(data) != 0 {
		t.Errorf("a 404 wrote to the log: %q", data)
	}
}

func TestRefreshFailuresLeaveTheCacheAlone(t *testing.T) {
	big := `{"schema":1,"updated":"2026-12-02","mods":[],"pad":"` + strings.Repeat("x", MaxBytes) + `"}`
	for name, c := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"oversized":  {200, big, "larger than expected"},
		"bad json":   {200, `{"schema":`, "could not read"},
		"bad schema": {200, `{"schema":9,"updated":"2026-12-02","mods":[]}`, "could not read"},
		"bad entry":  {200, `{"schema":1,"updated":"2026-12-02","mods":[{"nexus_id":1,"name":"A","status":"great","game_version":"2.5.0","tested":"2026-12-01"}]}`, "could not read"},
		"server":     {500, ``, "error (500)"},
		"limited":    {403, ``, "error (403)"},
	} {
		f := newFixture(t, c.status, c.body)
		_, err := f.svc.Refresh(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if _, statErr := os.Stat(f.svc.Path); statErr == nil {
			t.Errorf("%s: wrote a cache", name)
		}
		if !f.svc.Due(true) {
			t.Errorf("%s: a failure must not count as a check", name)
		}
		if f.svc.List().Updated != "2026-11-29" {
			t.Errorf("%s: the list changed", name)
		}
	}
}

func TestRefreshStopsAtOneMegabyteWithoutReadingTheRest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := []byte(strings.Repeat("a", 64<<10))
		for i := 0; i < 64; i++ { // 4 MB offered
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	svc := &Service{Path: filepath.Join(t.TempDir(), "compat.json"), URL: srv.URL, Insecure: true}
	if _, err := svc.Refresh(context.Background()); err == nil || !strings.Contains(err.Error(), "larger than expected") {
		t.Fatalf("%v", err)
	}
}

func TestRefreshTimesOutAndCanBeCancelled(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	svc := &Service{Path: filepath.Join(t.TempDir(), "compat.json"), URL: srv.URL, Insecure: true}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.Refresh(ctx); err == nil {
		t.Error("a cancelled refresh succeeded")
	}
	if _, err := os.Stat(svc.Path); err == nil {
		t.Error("a cancelled refresh wrote a cache")
	}
	start := time.Now()
	short := &Service{Path: svc.Path, URL: srv.URL, Insecure: true, HTTP: &http.Client{Timeout: 50 * time.Millisecond}}
	if _, err := short.Refresh(context.Background()); err == nil {
		t.Error("a slow server did not fail")
	}
	if time.Since(start) > 3*time.Second {
		t.Error("took too long")
	}
}

func TestThrottle(t *testing.T) {
	f := newFixture(t, 200, newerList)
	if !f.svc.Due(true) {
		t.Fatal("never checked must be due")
	}
	if f.svc.Due(false) {
		t.Error("the switch is off")
	}
	if _, err := f.svc.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.svc.Due(true) {
		t.Error("due right after a refresh")
	}
	*f.now = f.now.Add(23*time.Hour + 59*time.Minute)
	if f.svc.Due(true) {
		t.Error("due after 23h59m")
	}
	*f.now = f.now.Add(2 * time.Minute)
	if !f.svc.Due(true) {
		t.Error("not due after 24h")
	}
	if atomic.LoadInt32(f.hits) != 1 {
		t.Errorf("%d requests", *f.hits)
	}
}

func TestDamagedCacheIsIgnored(t *testing.T) {
	f := newFixture(t, 200, newerList)
	if err := os.MkdirAll(filepath.Dir(f.svc.Path), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`not json`, `{"checked_at":"2026-11-30T00:00:00Z","list":{"schema":1,"updated":"2027-01-01","mods":[{"nexus_id":1,"name":"","status":"works","game_version":"2.5.0","tested":"2026-12-01"}]}}`} {
		if err := os.WriteFile(f.svc.Path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := f.svc.List(); got.Updated != "2026-11-29" {
			t.Errorf("a bad cache won: %+v", got)
		}
	}
}

func TestRedirectsMustBeHTTPS(t *testing.T) {
	s := &Service{}
	req, _ := http.NewRequest(http.MethodGet, "http://example.invalid/x", http.NoBody)
	if err := s.redirects(req, nil); err == nil {
		t.Error("followed a redirect to HTTP")
	}
	req, _ = http.NewRequest(http.MethodGet, "https://example.invalid/x", http.NoBody)
	if err := s.redirects(req, nil); err != nil {
		t.Error(err)
	}
	if err := s.redirects(req, make([]*http.Request, 5)); err == nil {
		t.Error("followed six redirects")
	}
}

func TestDefaultURL(t *testing.T) {
	if DefaultURL != "https://raw.githubusercontent.com/espresso20/cyber-patchwire/main/compat/mods.json" {
		t.Error(DefaultURL)
	}
}
