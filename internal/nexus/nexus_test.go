package nexus

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/keychain"
)

const goodKey = "KEY-for-tests-0123456789"

// fakeNexus is a local stand-in for api.nexusmods.com. Nothing in these tests
// reaches the real service.
type fakeNexus struct {
	t         *testing.T
	srv       *httptest.Server
	mu        sync.Mutex
	hits      []string
	versions  map[int]string
	remaining string // X-RL-Daily-Remaining, "" for no header
	hang      time.Duration
	premium   bool
	headers   http.Header
}

func newFake(t *testing.T) *fakeNexus {
	f := &fakeNexus{t: t, versions: map[int]string{}, remaining: "5000"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeNexus) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.hits = append(f.hits, r.URL.Path)
	f.headers = r.Header.Clone()
	hang, rem := f.hang, f.remaining
	f.mu.Unlock()
	if hang > 0 {
		select {
		case <-time.After(hang):
		case <-r.Context().Done():
			return
		}
	}
	if r.Header.Get("apikey") != goodKey {
		http.Error(w, `{"message":"Please provide a valid API Key"}`, http.StatusUnauthorized)
		return
	}
	if rem != "" {
		w.Header().Set("X-RL-Daily-Remaining", rem)
	}
	if r.URL.Path == "/v1/users/validate.json" {
		_, _ = fmt.Fprintf(w, `{"user_id":1,"key":%q,"name":"V","email":"v@example.com","is_premium":%t,"is_supporter":false}`, goodKey, f.premium)
		return
	}
	var id int
	if _, err := fmt.Sscanf(r.URL.Path, "/v1/games/cyberpunk2077/mods/%d.json", &id); err != nil {
		http.NotFound(w, r)
		return
	}
	v, ok := f.versions[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = fmt.Fprintf(w, `{"mod_id":%d,"version":%q,"updated_timestamp":1700000000}`, id, v)
}

func (f *fakeNexus) service(t *testing.T) (*Service, *keychain.Memory, string) {
	t.Helper()
	keys := &keychain.Memory{}
	path := filepath.Join(t.TempDir(), "state", "nexus-updates.json")
	return &Service{Keys: keys, Client: &Client{Base: f.srv.URL, AppVersion: "9.9.9"}, CachePath: path}, keys, path
}

func TestVersionTable(t *testing.T) {
	cases := []struct {
		installed, latest string
		want              bool
	}{
		{"1.0", "1.1", true},
		{"1.1", "1.0", false},
		{"1.0", "1.0.0", false},
		{"v1.2.3", "1.2.3", false},
		{" V1.2 ", "1.10", true},
		{"1.9", "1.10", true},
		{"2.0", "1.99", false},
		{"1.0", "", false},
		{"", "1.0", false},
		{"1.0", "1.0-beta", true},
		{"1.0-beta", "1.0", true},
		{"alpha", "alpha", false},
		{"alpha", "beta", true},
		{"1.2.3.4", "1.2.3.5", true},
		{"1.0.0", "1", false},
	}
	for _, c := range cases {
		if got := IsNewer(c.installed, c.latest); got != c.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", c.installed, c.latest, got, c.want)
		}
	}
}

func TestValidateSendsHeadersAndReadsAccount(t *testing.T) {
	f := newFake(t)
	f.premium = true
	svc, keys, path := f.service(t)
	acct, err := svc.SaveKey(context.Background(), "  "+goodKey+"\n")
	if err != nil || acct.Name != "V" || !acct.Premium {
		t.Fatalf("got %+v, %v", acct, err)
	}
	if f.headers.Get("Application-Name") != "PatchWire" || f.headers.Get("Application-Version") != "9.9.9" || f.headers.Get("apikey") != goodKey {
		t.Fatalf("headers %v", f.headers)
	}
	if got, _ := keys.Get(); got != goodKey {
		t.Fatal("key not stored")
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), goodKey) || strings.Contains(string(data), "example.com") {
		t.Fatalf("cache holds a secret: %s", data)
	}
	st := svc.Status()
	if !st.HasKey || st.Account == nil || st.Account.Name != "V" {
		t.Fatalf("status %+v", st)
	}
}

func TestBadKeyStoresNothingAndErrorHasNoKey(t *testing.T) {
	f := newFake(t)
	svc, keys, path := f.service(t)
	_, err := svc.SaveKey(context.Background(), "wrong-key-value")
	if !errors.Is(err, ErrBadKey) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "wrong-key-value") {
		t.Fatal("error quotes the key")
	}
	if _, kerr := keys.Get(); !errors.Is(kerr, keychain.ErrNotFound) {
		t.Fatal("a rejected key was stored")
	}
	if _, serr := os.Stat(path); serr == nil {
		t.Fatal("a rejected key wrote a cache")
	}
	if _, err := svc.SaveKey(context.Background(), "  "); err == nil {
		t.Fatal("empty key accepted")
	}
}

func TestRemoveKeyClearsKeychainAndCache(t *testing.T) {
	f := newFake(t)
	svc, keys, path := f.service(t)
	if _, err := svc.SaveKey(context.Background(), goodKey); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveKey(); err != nil {
		t.Fatal(err)
	}
	if _, err := keys.Get(); !errors.Is(err, keychain.ErrNotFound) {
		t.Fatal("key still stored")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("cache still there")
	}
	if svc.Status().HasKey {
		t.Fatal("status still says a key is stored")
	}
}

func TestCheckCachesAndFlagsUpdates(t *testing.T) {
	f := newFake(t)
	f.versions = map[int]string{10: "2.0", 20: "1.0", 30: "v3.1"}
	svc, _, path := f.service(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	svc.Now = func() time.Time { return now }
	inst := []Installed{{ID: "b", NexusID: 20, Version: "1.0"}, {ID: "a", NexusID: 10, Version: "1.5"}, {ID: "c", NexusID: 30, Version: "3.0"}, {ID: "gone", NexusID: 99, Version: "1"}}

	if _, err := svc.Check(context.Background(), inst); !errors.Is(err, ErrNoKey) {
		t.Fatalf("no key: %v", err)
	}
	if len(f.hits) != 0 {
		t.Fatal("a check without a key made a request")
	}
	if _, err := svc.SaveKey(context.Background(), goodKey); err != nil {
		t.Fatal(err)
	}
	f.hits = nil
	res, err := svc.Check(context.Background(), inst)
	if err != nil || res.Checked != 3 || res.Failed != 1 || res.Updates != 2 {
		t.Fatalf("%+v, %v", res, err)
	}
	if strings.Join(f.hits, " ") != "/v1/games/cyberpunk2077/mods/10.json /v1/games/cyberpunk2077/mods/20.json /v1/games/cyberpunk2077/mods/30.json /v1/games/cyberpunk2077/mods/99.json" {
		t.Fatalf("requests %v", f.hits)
	}
	up := svc.Updates(inst)
	if len(up) != 2 || up["a"].Version != "2.0" || up["c"].Version != "3.1" {
		t.Fatalf("updates %+v", up)
	}
	// Installing the new version clears the flag with no new request.
	inst[1].Version = "2.0"
	if len(svc.Updates(inst)) != 1 {
		t.Fatal("update stayed after the install")
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), goodKey) {
		t.Fatal("cache holds the key")
	}
	if !strings.Contains(string(data), `"latest": "2.0"`) {
		t.Fatalf("cache: %s", data)
	}
}

func TestThrottleEveryTwentyFourHours(t *testing.T) {
	f := newFake(t)
	f.versions = map[int]string{1: "1.0"}
	svc, _, _ := f.service(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	svc.Now = func() time.Time { return now }
	if svc.Due(true) {
		t.Fatal("due with no key")
	}
	if _, err := svc.SaveKey(context.Background(), goodKey); err != nil {
		t.Fatal(err)
	}
	if !svc.Due(true) || svc.Due(false) {
		t.Fatal("first check should be due, and only with the switch on")
	}
	if _, err := svc.Check(context.Background(), []Installed{{ID: "a", NexusID: 1, Version: "1.0"}}); err != nil {
		t.Fatal(err)
	}
	if svc.Due(true) {
		t.Fatal("due right after a check")
	}
	now = now.Add(23*time.Hour + 59*time.Minute)
	if svc.Due(true) {
		t.Fatal("due before 24 h")
	}
	now = now.Add(2 * time.Minute)
	if !svc.Due(true) {
		t.Fatal("not due after 24 h")
	}
}

func TestRateLimitHeaderStopsPolitely(t *testing.T) {
	f := newFake(t)
	f.versions = map[int]string{1: "2", 2: "2", 3: "2"}
	f.remaining = "99"
	svc, _, _ := f.service(t)
	if _, err := svc.SaveKey(context.Background(), goodKey); err != nil {
		t.Fatal(err)
	}
	f.hits = nil
	res, err := svc.Check(context.Background(), []Installed{{ID: "a", NexusID: 1, Version: "1"}, {ID: "b", NexusID: 2, Version: "1"}, {ID: "c", NexusID: 3, Version: "1"}})
	if err != nil || res.Checked != 1 || res.Stopped == "" || len(f.hits) != 1 {
		t.Fatalf("%+v, %v, hits %v", res, err, f.hits)
	}
}

func TestTimeoutCountsAsFailedAndDoesNotBlockLater(t *testing.T) {
	f := newFake(t)
	f.versions = map[int]string{1: "2"}
	svc, _, _ := f.service(t)
	svc.Client.Timeout = 50 * time.Millisecond
	if _, err := svc.SaveKey(context.Background(), goodKey); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.hang = 2 * time.Second
	f.mu.Unlock()
	res, err := svc.Check(context.Background(), []Installed{{ID: "a", NexusID: 1, Version: "1"}})
	if err != nil || res.Failed != 1 || res.Checked != 0 {
		t.Fatalf("%+v, %v", res, err)
	}
	if !svc.Due(true) {
		t.Fatal("a failed run must not count as checked")
	}
}

func TestRevokedKeyDuringCheckIsAnError(t *testing.T) {
	f := newFake(t)
	svc, keys, _ := f.service(t)
	_ = keys.Set("revoked-key")
	if _, err := svc.Check(context.Background(), []Installed{{ID: "a", NexusID: 1, Version: "1"}}); !errors.Is(err, ErrBadKey) {
		t.Fatalf("err = %v", err)
	}
}

func TestNoRedirectFollowed(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the redirect target was contacted")
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL}
	if _, err := c.Validate(context.Background(), goodKey); err == nil {
		t.Fatal("expected an error")
	}
}

func TestActivityLogHoldsNoKeyOrName(t *testing.T) {
	f := newFake(t)
	f.versions = map[int]string{1: "2"}
	svc, _, _ := f.service(t)
	svc.Log = filepath.Join(t.TempDir(), "patchwire.log")
	if _, err := svc.SaveKey(context.Background(), goodKey); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Check(context.Background(), []Installed{{ID: "a", NexusID: 1, Version: "1"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveKey(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(svc.Log)
	text := string(data)
	if !strings.Contains(text, "nexus key save") || !strings.Contains(text, "nexus check 1 mods, 1 updates") || !strings.Contains(text, "nexus key remove") {
		t.Fatalf("log: %s", text)
	}
	if strings.Contains(text, goodKey) || strings.Contains(text, "| V |") {
		t.Fatalf("log leaks: %s", text)
	}
}
