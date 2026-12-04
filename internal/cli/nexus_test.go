package cli

import (
	"bufio"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/keychain"
)

const cliKey = "CLI-TESTKEY-not-real-98765"

// nexusHarness has a memory keychain and a local fake of the Nexus API.
// Nothing here reaches api.nexusmods.com or the real Keychain.
func nexusHarness(t *testing.T) (*harness, *keychain.Memory) {
	t.Helper()
	h := newHarness(t, "")
	keys := &keychain.Memory{}
	h.app.Keys = keys
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != cliKey {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if strings.HasSuffix(r.URL.Path, "validate.json") {
			_, _ = fmt.Fprint(w, `{"name":"Panam","is_premium":false}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"version":"v2.0","updated_timestamp":1}`)
	}))
	t.Cleanup(srv.Close)
	h.app.NexusBase = srv.URL
	return h, keys
}

// pipeIn gives the app a standard input that is a pipe holding text.
func pipeIn(t *testing.T, h *harness, text string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(text); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	t.Cleanup(func() { _ = r.Close() })
	h.app.Stdin = r
	h.app.In = bufio.NewReader(r)
}

func TestNexusRefusesWithoutKeychain(t *testing.T) {
	h := newHarness(t, "")
	if code, _, errText := h.run("nexus", "status"); code == 0 || !strings.Contains(errText, "Keychain") {
		t.Fatalf("exit %d, %s", code, errText)
	}
}

func TestKeySetFromPipeStoresAfterValidation(t *testing.T) {
	h, keys := nexusHarness(t)
	pipeIn(t, h, "bad-key\n")
	code, out, errText := h.run("nexus", "key", "set")
	if code == 0 || strings.Contains(out+errText, "bad-key") {
		t.Fatalf("bad key: exit %d, %s %s", code, out, errText)
	}
	if ok, _ := keys.Exists(); ok {
		t.Fatal("a rejected key was stored")
	}
	pipeIn(t, h, cliKey+"\n")
	code, out, errText = h.run("nexus", "key", "set")
	if code != 0 || !strings.Contains(out, "Signed in as Panam · Free") || strings.Contains(out+errText, cliKey) {
		t.Fatalf("exit %d, %s %s", code, out, errText)
	}
	if got, _ := keys.Get(); got != cliKey {
		t.Fatal("key not stored")
	}
	_, out, _ = h.run("nexus", "status")
	if !strings.Contains(out, "Key: stored. Signed in as Panam") || !strings.Contains(out, "Last checked: never") || strings.Contains(out, cliKey) {
		t.Fatalf("status: %s", out)
	}
	if code, out, _ = h.run("nexus", "key", "remove"); code != 0 || !strings.Contains(out, "removed") {
		t.Fatalf("remove: %d %s", code, out)
	}
	if ok, _ := keys.Exists(); ok {
		t.Fatal("key survived remove")
	}
}

func TestKeySetWithEmptyStdinFails(t *testing.T) {
	h, _ := nexusHarness(t)
	pipeIn(t, h, "")
	if code, _, errText := h.run("nexus", "key", "set"); code == 0 || !strings.Contains(errText, "no key") {
		t.Fatalf("exit %d, %s", code, errText)
	}
}

func TestModsUpdatesCheckAndStorage(t *testing.T) {
	h, _ := nexusHarness(t)
	file := h.goodZip("Pretty Mod-31-1-0-1700000000.zip")
	h.app.In = bufio.NewReader(strings.NewReader("y\n"))
	if code, out, _ := h.run("add", file); code != 0 {
		t.Fatalf("add: %s", out)
	}
	code, out, _ := h.run("mods", "updates")
	if code != 0 || !strings.Contains(out, "No Nexus key is stored") {
		t.Fatalf("no key: %d %s", code, out)
	}
	if code, _, errText := h.run("mods", "updates", "--check"); code == 0 || !strings.Contains(errText, "no Nexus key") {
		t.Fatalf("check without a key: %d %s", code, errText)
	}
	pipeIn(t, h, cliKey+"\n")
	if code, _, e := h.run("nexus", "key", "set"); code != 0 {
		t.Fatalf("set: %s", e)
	}
	code, out, _ = h.run("mods", "updates", "--check")
	if code != 0 || !strings.Contains(out, "Checked 1 of 1 mods.") || !strings.Contains(out, "Pretty Mod: installed 1.0, Nexus has 2.0") || !strings.Contains(out, "mods/31?tab=files") {
		t.Fatalf("check: %d %s", code, out)
	}
	_, out, _ = h.run("mods", "updates")
	if !strings.Contains(out, "Nexus has 2.0") {
		t.Fatalf("cached: %s", out)
	}

	// storage
	old := time.Now().Add(-90 * 24 * time.Hour)
	for _, n := range []string{"build-20260101-000000.log", "build-20260102-000000.log"} {
		p := filepath.Join(h.p.LogsDir, n)
		write(t, p, "abcde")
		_ = os.Chtimes(p, old, old)
	}
	code, out, _ = h.run("storage")
	if code != 0 || !strings.Contains(out, "Downloaded mods") || !strings.Contains(out, "Stock backups") || !strings.Contains(out, "1 build logs older than 30 days") {
		t.Fatalf("storage: %d %s", code, out)
	}
}

func TestNexusCheckPrintsOneLinePerFile(t *testing.T) {
	h := newHarness(t, "")
	keys := &keychain.Memory{}
	h.app.Keys = keys
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/p/ok":
			_, _ = fmt.Fprint(w, `{"files":[{"file_path":"archive/pc/mod/a.archive"}]}`)
		case r.URL.Path == "/p/xl":
			_, _ = fmt.Fprint(w, `{"files":[{"file_path":"a.xl"}]}`)
		case r.Header.Get("apikey") != cliKey:
			http.Error(w, "no", http.StatusUnauthorized)
		case strings.HasSuffix(r.URL.Path, "/files.json"):
			_, _ = fmt.Fprintf(w, `{"files":[
			 {"file_id":1,"name":"Good","version":"1.0","category_name":"MAIN","uploaded_timestamp":3,"content_preview_link":%q},
			 {"file_id":2,"name":"Xl","version":"2.0","category_name":"OPTIONAL","uploaded_timestamp":2,"content_preview_link":%q},
			 {"file_id":3,"name":"Lost","version":"","category_name":"OPTIONAL","uploaded_timestamp":1,"content_preview_link":%q}]}`,
				srv.URL+"/p/ok", srv.URL+"/p/xl", srv.URL+"/p/gone")
		default:
			_, _ = fmt.Fprint(w, `{"name":"Cool Mod","version":"1"}`)
		}
	}))
	t.Cleanup(srv.Close)
	h.app.NexusBase = srv.URL

	if code, _, e := h.run("nexus", "check", "77"); code == 0 || !strings.Contains(e, "Add your Nexus API key in Settings") {
		t.Fatalf("no key: %d %s", code, e)
	}
	_ = keys.Set(cliKey)
	code, out, e := h.run("nexus", "check", "https://www.nexusmods.com/cyberpunk2077/mods/77?tab=files")
	if code != 0 {
		t.Fatalf("check: %d %s", code, e)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 4 || lines[0] != "Cool Mod" || lines[1] != "Good 1.0: works" ||
		!strings.HasPrefix(lines[2], "Xl 2.0: blocked: Needs ArchiveXL (.xl files)") ||
		!strings.HasPrefix(lines[3], "Lost: unknown: Couldn't read this file's contents") {
		t.Fatalf("output:\n%s", out)
	}
	if strings.Contains(out+e, cliKey) {
		t.Fatal("output holds the key")
	}
	if code, _, e := h.run("nexus", "check", "https://www.nexusmods.com/skyrim/mods/1"); code == 0 || !strings.Contains(e, "another game") {
		t.Fatalf("other game: %d %s", code, e)
	}
}
