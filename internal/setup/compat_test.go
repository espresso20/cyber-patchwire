package setup

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/state"
)

func fixed(v string) LatestFetcher { return func() (string, error) { return v, nil } }

func TestCheckRedscriptKnownPair(t *testing.T) {
	c := CheckRedscript("2.5.0", "1.0.2", nil)
	if c.Level != "ok" || c.Message != "Your redscript is the newest known for this game version." || c.Known != "1.0.2" {
		t.Fatalf("%+v", c)
	}
}

func TestCheckRedscriptOlderThanKnown(t *testing.T) {
	c := CheckRedscript("2.5.0", "1.0.1", nil)
	if c.Level != "warn" || !c.CanInstall || !strings.Contains(c.Message, "known to work with redscript 1.0.2") {
		t.Fatalf("%+v", c)
	}
}

func TestCheckRedscriptUnknownGameVersion(t *testing.T) {
	c := CheckRedscript("2.6.0", "1.0.2", nil)
	if c.Level != "info" || !strings.Contains(c.Message, "No redscript version is known for game 2.6.0") {
		t.Fatalf("%+v", c)
	}
}

func TestCheckRedscriptNewerReleaseOnline(t *testing.T) {
	c := CheckRedscript("2.5.0", "1.0.2", fixed("1.0.3"))
	if c.Level != "warn" || c.Message != "redscript 1.0.3 is available. You have 1.0.2." || c.Latest != "1.0.3" {
		t.Fatalf("%+v", c)
	}
	if c.CanInstall {
		t.Error("the Install flow only installs the pinned release")
	}
	if c.Release != "https://github.com/jac3km4/redscript/releases/tag/v1.0.3" {
		t.Errorf("release = %q", c.Release)
	}
}

func TestCheckRedscriptLatestIsInstalled(t *testing.T) {
	c := CheckRedscript("2.5.0", "1.0.2", fixed("1.0.2"))
	if c.Level != "ok" {
		t.Fatalf("%+v", c)
	}
}

func TestCheckRedscriptOfflineFallsBackToTheTable(t *testing.T) {
	c := CheckRedscript("2.5.0", "1.0.2", func() (string, error) { return "", errors.New("offline") })
	if c.Level != "ok" || c.Latest != "" {
		t.Fatalf("%+v", c)
	}
}

func TestGitHubLatest(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("Authorization") != "" {
			t.Error("the request carried credentials")
		}
		_, _ = w.Write([]byte(`{"tag_name":"v1.0.3"}`))
	}))
	defer srv.Close()
	v, err := GitHubLatest(srv.URL)()
	if err != nil || v != "1.0.3" || hits != 1 {
		t.Fatalf("v %q err %v hits %d", v, err, hits)
	}
}

func TestGitHubLatestFailures(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"not found": func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) },
		"rate":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
		"bad json":  func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) },
		"bad tag":   func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"tag_name":"nightly"}`)) },
	} {
		srv := httptest.NewServer(handler)
		if v, err := GitHubLatest(srv.URL)(); err == nil {
			t.Errorf("%s: got %q, want an error", name, v)
		}
		srv.Close()
	}
	if _, err := GitHubLatest("http://127.0.0.1:1/none")(); err == nil {
		t.Error("a closed port gave no error")
	}
}

func TestGameUpdateStepOpensOnAVersionChange(t *testing.T) {
	p, ud := fixtureGame(t)
	st, _ := state.Load(p.StateFile)
	st.SetStock("abc", "2.5.0")
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	for _, s := range Steps(p, nil, ud) {
		if s.Key == GameUpdateKey {
			t.Fatal("the step is open without an update")
		}
	}

	write(t, p.InfoPlist, `<plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>2.5.1</string></dict></plist>`)
	steps := Steps(p, nil, ud)
	if steps[0].Key != GameUpdateKey || steps[0].State != Blocked {
		t.Fatalf("first step: %+v", steps[0])
	}
	if !strings.Contains(steps[0].Detail, "Cyberpunk updated to 2.5.1 (was 2.5.0)") {
		t.Errorf("detail = %q", steps[0].Detail)
	}
	// With the stock settled, only the build is left.
	st.SetGameUpdate(&state.GameUpdate{Old: "2.5.0", New: "2.5.1", Detected: "t", Stock: "new"})
	if err := st.Save(p.StateFile); err != nil {
		t.Fatal(err)
	}
	if todo := Steps(p, nil, ud)[0].Todo; len(todo) < 1 || todo[0] != "Build." {
		t.Errorf("todo = %v", todo)
	}
}
