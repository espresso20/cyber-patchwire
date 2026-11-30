package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/keychain"
)

const nexusTestKey = "TESTKEY-not-real-1234567890"

// nexusHarness is an app over a temp repo, a memory keychain and a local fake
// of the Nexus API. Nothing here reaches api.nexusmods.com or the Keychain.
func nexusHarness(t *testing.T) (*App, repo, *keychain.Memory, *int32, *string) {
	t.Helper()
	a, r, f := newApp(t)
	keys := &keychain.Memory{}
	f.Real.Keys = keys
	var hits int32
	latest := "2.0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		atomic.AddInt32(&hits, 1)
		if req.Header.Get("apikey") != nexusTestKey {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-RL-Daily-Remaining", "5000")
		if strings.HasSuffix(req.URL.Path, "validate.json") {
			_, _ = fmt.Fprintf(w, `{"name":"Johnny","key":%q,"is_premium":true}`, nexusTestKey)
			return
		}
		_, _ = fmt.Fprintf(w, `{"version":%q,"updated_timestamp":1}`, latest)
	}))
	t.Cleanup(srv.Close)
	f.Real.NexusBase = srv.URL
	return a, r, keys, &hits, &latest
}

func installPretty(t *testing.T, a *App, r repo) {
	t.Helper()
	dl := filepath.Join(filepath.Dir(r.p.Repo), "dl")
	zip := downloadZip(t, dl, "Pretty Mod-31-1-0-1700000000.zip", map[string]string{"Pretty/r6/scripts/Pretty/p.reds": "public class Pretty {}\n"})
	if _, err := a.InstallDownload(zip); err != nil {
		t.Fatal(err)
	}
}

func TestNexusOffWithoutKeysSet(t *testing.T) {
	a, _, _ := newApp(t) // Keys is nil: the real Keychain is unreachable
	info, err := a.SettingsInfo()
	if err != nil || info.HasKey || info.Version == "" {
		t.Fatalf("%+v %v", info, err)
	}
	if _, err := a.SaveNexusKey("x"); err == nil {
		t.Fatal("saving a key without a keychain must fail")
	}
	a.StartBackgroundChecks() // must do nothing, and not panic
}

func TestSaveKeyShowsAccountAndNeverReturnsKey(t *testing.T) {
	a, _, keys, _, _ := nexusHarness(t)
	if _, err := a.SaveNexusKey("wrong"); err == nil || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("bad key: %v", err)
	}
	if ok, _ := keys.Exists(); ok {
		t.Fatal("a rejected key was stored")
	}
	acct, err := a.SaveNexusKey(nexusTestKey)
	if err != nil || acct.Name != "Johnny" || !acct.Premium {
		t.Fatalf("%+v %v", acct, err)
	}
	info, _ := a.SettingsInfo()
	raw, _ := json.Marshal(info)
	if !info.HasKey || info.Account == nil || info.Account.Name != "Johnny" || strings.Contains(string(raw), nexusTestKey) {
		t.Fatalf("settings %s", raw)
	}
	if err := a.RemoveNexusKey(); err != nil {
		t.Fatal(err)
	}
	if info, _ := a.SettingsInfo(); info.HasKey || info.Account != nil {
		t.Fatalf("after remove %+v", info)
	}
}

func TestUpdateTagAndStatusCount(t *testing.T) {
	a, r, _, hits, latest := nexusHarness(t)
	installPretty(t, a, r)
	if _, err := a.CheckModUpdates(); err == nil {
		t.Fatal("a check without a key must fail")
	}
	if atomic.LoadInt32(hits) != 0 {
		t.Fatal("a check without a key made a request")
	}
	if _, err := a.SaveNexusKey(nexusTestKey); err != nil {
		t.Fatal(err)
	}
	res, err := a.CheckModUpdates()
	if err != nil || res.Checked != 1 || res.Updates != 1 || res.LastChecked == "" {
		t.Fatalf("%+v %v", res, err)
	}
	var pretty ModInfo
	list, _ := a.ListMods()
	for _, m := range list {
		if m.ID == "pretty-mod" {
			pretty = m
		}
	}
	if pretty.Update == nil || pretty.Update.Version != "2.0" || pretty.Update.NexusID != 31 {
		t.Fatalf("mod %+v", pretty)
	}
	if st, _ := a.Status(); st.ModUpdates != 1 {
		t.Fatalf("status %+v", st)
	}
	*latest = "1.0"
	if _, err := a.CheckModUpdates(); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.Status(); st.ModUpdates != 0 {
		t.Fatalf("an equal version still counts: %+v", st)
	}
}

func TestBackgroundCheckRunsOnceADay(t *testing.T) {
	a, r, _, hits, _ := nexusHarness(t)
	installPretty(t, a, r)
	if _, err := a.SaveNexusKey(nexusTestKey); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{}, 4)
	a.Emit = func(event string, _ ...any) {
		if event == EventNexusChecked {
			done <- struct{}{}
		}
	}
	atomic.StoreInt32(hits, 0)
	a.StartBackgroundChecks()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("no background check")
	}
	if atomic.LoadInt32(hits) != 1 {
		t.Fatalf("hits %d", atomic.LoadInt32(hits))
	}
	a.StartBackgroundChecks() // checked a moment ago
	time.Sleep(100 * time.Millisecond)
	if atomic.LoadInt32(hits) != 1 {
		t.Fatal("a second check ran inside 24 h")
	}
	if err := a.SetNexusAutoCheck(false); err != nil {
		t.Fatal(err)
	}
	if info, _ := a.SettingsInfo(); info.AutoCheck {
		t.Fatal("switch did not turn off")
	}
}

func TestStorageInfoAndOldLogDelete(t *testing.T) {
	a, r, _ := newApp(t)
	old := time.Now().Add(-60 * 24 * time.Hour)
	for _, n := range []string{"build-20260101-000000.log", "build-20260102-000000.log"} {
		p := filepath.Join(r.p.LogsDir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, old, old)
	}
	info := a.StorageInfo()
	if len(info.Rows) != 6 || info.OldLogCount != 1 || info.OldLogBytes != 5 || info.OldLogCutoff != 30 {
		t.Fatalf("%+v", info)
	}
	freed, err := a.DeleteOldBuildLogs()
	if err != nil || freed.Count != 1 || freed.Bytes != 5 {
		t.Fatalf("%+v %v", freed, err)
	}
	if _, err := os.Stat(filepath.Join(r.p.LogsDir, "build-20260102-000000.log")); err != nil {
		t.Fatal("the newest build log was deleted")
	}
	if err := a.RevealStorage("nope"); err == nil {
		t.Fatal("revealing an unknown folder must fail")
	}
}
