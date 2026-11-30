package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/version"
)

func withVersion(t *testing.T, v string) {
	t.Helper()
	old := version.Version
	version.Version = v
	t.Cleanup(func() { version.Version = old })
}

func fakeGitHub(t *testing.T, status int, body string) (*httptest.Server, *int32) {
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

func TestVersionPrintsWithoutAskingGitHub(t *testing.T) {
	withVersion(t, "1.2.3")
	h := newHarness(t, "")
	srv, hits := fakeGitHub(t, 200, `{}`)
	h.app.SelfUpdateBase = srv.URL
	code, out, errText := h.run("version")
	if code != 0 || strings.TrimSpace(out) != "PatchWire 1.2.3" || errText != "" {
		t.Fatalf("exit %d, %q %q", code, out, errText)
	}
	if atomic.LoadInt32(hits) != 0 {
		t.Error("version without --check made a request")
	}
}

func TestVersionOfADevBuild(t *testing.T) {
	withVersion(t, "v0.1.0-3-gabc1234-dirty")
	h := newHarness(t, "")
	srv, hits := fakeGitHub(t, 200, `{}`)
	h.app.SelfUpdateBase = srv.URL
	code, out, _ := h.run("version", "--check")
	if code != 0 || !strings.Contains(out, "PatchWire v0.1.0-3-gabc1234-dirty (development build)") || !strings.Contains(out, "updates are off") {
		t.Fatalf("exit %d, %q", code, out)
	}
	if atomic.LoadInt32(hits) != 0 {
		t.Error("a development build asked GitHub")
	}
}

func TestVersionCheckNewer(t *testing.T) {
	withVersion(t, "1.2.3")
	h := newHarness(t, "")
	srv, _ := fakeGitHub(t, 200, `{"tag_name":"v1.3.0","published_at":"2026-12-01T10:00:00Z","assets":[]}`)
	h.app.SelfUpdateBase = srv.URL
	code, out, _ := h.run("version", "--check")
	if code != 0 || !strings.Contains(out, "Latest: 1.3.0 (released 2026-12-01)") || !strings.Contains(out, "https://github.com/espresso20/cyber-patchwire/releases/tag/v1.3.0") || !strings.Contains(out, "does not update PatchWire") {
		t.Fatalf("exit %d, %q", code, out)
	}
}

func TestVersionCheckCurrentNotFoundAndFailure(t *testing.T) {
	withVersion(t, "1.2.3")
	for _, c := range []struct {
		status int
		body   string
		code   int
		want   string
	}{
		{200, `{"tag_name":"v1.2.3"}`, 0, "You have the latest version."},
		{404, `{}`, 0, "no release information"},
		{200, `nonsense`, 1, ""},
		{500, ``, 1, ""},
	} {
		h := newHarness(t, "")
		srv, _ := fakeGitHub(t, c.status, c.body)
		h.app.SelfUpdateBase = srv.URL
		code, out, errText := h.run("version", "--check")
		if code != c.code || !strings.Contains(out, c.want) {
			t.Errorf("%d %q: exit %d, %q", c.status, c.body, code, out)
		}
		if c.code != 0 && !strings.Contains(errText, "could not check for a new version") {
			t.Errorf("%d: err = %q", c.status, errText)
		}
	}
}
