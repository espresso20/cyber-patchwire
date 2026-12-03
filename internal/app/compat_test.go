package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const newerCompat = `{"schema":1,"updated":"2026-12-03","mods":[
 {"nexus_id":4321,"name":"Neon Rain Skybox","status":"works","game_version":"2.5.0","notes":"Skybox changes. Archive mod, installed through PatchWire.","tested":"2026-11-29"},
 {"nexus_id":31,"name":"Pretty Mod","status":"partly","game_version":"2.5.0","notes":"Menu is fine, the scene crashes.","tested":"2026-12-01"}]}`

func fakeCompatServer(t *testing.T, status int, body string) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestCompatListIsTheBuiltInListWithNoEntries(t *testing.T) {
	a, _, _ := newApp(t)
	info := a.CompatList()
	if !info.Enabled || info.Updated != "2026-12-02" || info.Checked != "" || len(info.Entries) != 0 {
		t.Fatalf("%+v", info)
	}
}

func TestCompatListUsesANewerDownloadedCopy(t *testing.T) {
	a, r, _ := newApp(t)
	cache := `{"checked_at":"2026-12-02T08:00:00Z","list":` + newerCompat + `}`
	if err := os.MkdirAll(r.p.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.p.StateDir, "compat.json"), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	info := a.CompatList()
	if info.Updated != "2026-12-03" || len(info.Entries) != 2 || info.Checked != "2026-12-02T08:00:00Z" {
		t.Fatalf("%+v", info)
	}
	if e := info.Entries[0]; e.NexusID != 4321 || e.Label != "WORKS ON MAC · 2.5.0" || e.Tone != "ok" || e.Notes == "" || e.Hint == "" {
		t.Fatalf("%+v", e)
	}
	if e := info.Entries[1]; e.Label != "PARTLY WORKS" || e.Tone != "warn" {
		t.Fatalf("%+v", e)
	}
}

func TestSetCompatRefreshPersists(t *testing.T) {
	a, r, _ := newApp(t)
	if err := a.SetCompatRefresh(false); err != nil {
		t.Fatal(err)
	}
	if a.CompatList().Enabled {
		t.Error("switch did not turn off")
	}
	data, _ := os.ReadFile(filepath.Join(r.p.Repo, "config.local.json"))
	if !strings.Contains(string(data), `"compat_refresh": false`) {
		t.Errorf("config: %s", data)
	}
	a.mu.Lock()
	a.gone = true
	a.mu.Unlock()
	if err := a.SetCompatRefresh(true); err != ErrUninstalled {
		t.Errorf("after uninstall: %v", err)
	}
}

func installNamed(t *testing.T, a *App, r repo, name string) string {
	t.Helper()
	dl := filepath.Join(filepath.Dir(r.p.Repo), "dl")
	zip := downloadZip(t, dl, name, map[string]string{"Pretty/r6/scripts/Pretty/p.reds": "public class Pretty {}\n"})
	m, err := a.InstallDownload(zip)
	if err != nil {
		t.Fatal(err)
	}
	return m.Slug
}

func TestCompatReportURLForADownloadedMod(t *testing.T) {
	a, r, _ := newApp(t)
	slug := installNamed(t, a, r, "Pretty Mod-31-1-0-1700000000.zip")
	for status, label := range map[string]string{"works": "It works", "partly": "Partly works", "broken": "Doesn't work"} {
		rep, err := a.CompatReportURL(slug, status)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Message != "Your browser opened a prefilled report on GitHub. Nothing was sent until you submit it there." {
			t.Errorf("message %q", rep.Message)
		}
		u, err := url.Parse(rep.URL)
		if err != nil || u.Host != "github.com" || u.Path != "/espresso20/cyber-patchwire/issues/new" {
			t.Fatalf("%v %s", err, rep.URL)
		}
		q := u.Query()
		want := map[string]string{
			"template": "compat-report.yml", "mod_name": "Pretty Mod", "nexus_id": "31", "mod_version": "1.0",
			"status": label, "game_version": "unknown", "mod_kind": "redscript",
		}
		for k, v := range want {
			if q.Get(k) != v {
				t.Errorf("%s: %s = %q, want %q", status, k, q.Get(k), v)
			}
		}
		if q.Get("patchwire_version") == "" || q.Get("title") == "" {
			t.Errorf("%s: %v", status, q)
		}
		home, _ := os.UserHomeDir()
		plain := rep.URL + " " + strings.Join(q["mod_name"], " ") + q.Encode()
		for _, bad := range []string{r.p.Repo, r.p.DownloadedDir, filepath.Dir(r.p.Repo), home, "/Users/", "/private/", "Pretty Mod-31-1-0", ".zip"} {
			if bad != "" && (strings.Contains(plain, bad) || strings.Contains(plain, url.QueryEscape(bad))) {
				t.Errorf("%s: the URL has %q", status, bad)
			}
		}
		if len(q) != 9 {
			t.Errorf("%s: %d parameters: %v", status, len(q), q)
		}
	}
}

func TestCompatReportURLRefusals(t *testing.T) {
	a, r, _ := newApp(t)
	slug := installNamed(t, a, r, "Pretty Mod-31-1-0-1700000000.zip")
	if _, err := a.CompatReportURL(slug, "great"); err == nil {
		t.Error("a made-up result was accepted")
	}
	if _, err := a.CompatReportURL("gig_money", "works"); err == nil || !strings.Contains(err.Error(), "downloaded") {
		t.Errorf("a built-in mod: %v", err)
	}
	if _, err := a.CompatReportURL("nope", "works"); err == nil {
		t.Error("an unknown mod was accepted")
	}
	dl := filepath.Join(filepath.Dir(r.p.Repo), "dl")
	zip := downloadZip(t, dl, "Handmade.zip", map[string]string{"Handmade/r6/scripts/H/h.reds": "public class Hand {}\n"})
	m, err := a.InstallDownload(zip)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.CompatReportURL(m.Slug, "works"); err == nil || !strings.Contains(err.Error(), "no Nexus id") {
		t.Errorf("a mod without a Nexus id: %v", err)
	}
}

func compatWorld(t *testing.T, status int, body string) (*App, *fake, *int32, chan string) {
	t.Helper()
	a, _, f := newApp(t)
	srv, hits := fakeCompatServer(t, status, body)
	f.CompatURL, f.CompatInsecure = srv.URL, true
	events := make(chan string, 8)
	a.Emit = func(event string, _ ...any) {
		if event == EventCompatRefreshed {
			events <- event
		}
	}
	return a, f, hits, events
}

func TestBackgroundRefreshDownloadsOnceADay(t *testing.T) {
	a, _, hits, events := compatWorld(t, 200, newerCompat)
	a.StartBackgroundChecks()
	select {
	case <-events:
	case <-time.After(5 * time.Second):
		t.Fatal("no refresh event")
	}
	if atomic.LoadInt32(hits) != 1 || a.CompatList().Updated != "2026-12-03" || a.CompatList().Checked == "" {
		t.Fatalf("hits %d, %+v", atomic.LoadInt32(hits), a.CompatList())
	}
	a.StartBackgroundChecks()
	time.Sleep(150 * time.Millisecond)
	if atomic.LoadInt32(hits) != 1 {
		t.Fatal("a second download ran inside 24 h")
	}
}

func TestBackgroundRefreshRespectsTheSwitchAndStaysQuietOn404(t *testing.T) {
	a, _, hits, events := compatWorld(t, 200, newerCompat)
	if err := a.SetCompatRefresh(false); err != nil {
		t.Fatal(err)
	}
	a.StartBackgroundChecks()
	time.Sleep(150 * time.Millisecond)
	if atomic.LoadInt32(hits) != 0 || len(events) != 0 {
		t.Fatalf("the switch is off but %d requests, %d events", atomic.LoadInt32(hits), len(events))
	}

	b, _, hits404, events404 := compatWorld(t, 404, `{"message":"Not Found"}`)
	b.StartBackgroundChecks()
	deadline := time.Now().Add(3 * time.Second)
	for atomic.LoadInt32(hits404) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if atomic.LoadInt32(hits404) != 1 || len(events404) != 0 || b.CompatList().Updated != "2026-12-02" {
		t.Fatalf("404: %d requests, %d events, %+v", atomic.LoadInt32(hits404), len(events404), b.CompatList())
	}
}

// A backend that was not told it may go online makes no request at all. Every
// other test in this package relies on that.
func TestBackendOfflineByDefault(t *testing.T) {
	a, _, f := newApp(t)
	svc := f.Compat()
	if !svc.Offline || svc.Due(true) {
		t.Fatalf("offline %v, due %v", svc.Offline, svc.Due(true))
	}
	if _, err := svc.Refresh(t.Context()); err == nil {
		t.Error("an offline service refreshed")
	}
	a.StartBackgroundChecks()
	f.CompatOnline = true
	if f.Compat().Offline {
		t.Error("CompatOnline did not turn the network on")
	}
}
