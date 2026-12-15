package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/keychain"
)

// nexusModFake serves one Nexus mod (id 77) with the given files list, its
// download, its requirements and a search answer. Nothing reaches Nexus.
func nexusModFake(t *testing.T, h *harness, filesJSON string, zipBytes []byte, reqsJSON string) {
	t.Helper()
	keys := &keychain.Memory{}
	if err := keys.Set(cliKey); err != nil {
		t.Fatal(err)
	}
	h.app.Keys = keys
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/graphql":
			body, _ := io.ReadAll(r.Body)
			if strings.Contains(string(body), "legacyMods") {
				_, _ = fmt.Fprintf(w, `{"data":{"legacyMods":{"nodes":[{"modRequirements":{"nexusRequirements":{"nodes":%s}}}]}}}`, reqsJSON)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"mods":{"totalCount":3,"nodes":[
				{"modId":77,"name":"Pretty Mod","summary":"Makes things <br />pretty","endorsements":12345,"updatedAt":"2026-12-10T00:00:00Z","adultContent":false,"modCategory":{"name":"Visuals"}},
				{"modId":78,"name":"Spicy Mod","summary":"","endorsements":5,"adultContent":true},
				{"modId":2380,"name":"RED4ext","summary":"","endorsements":5,"adultContent":false}]}}}`)
			return
		case "/cdn/pretty.zip":
			if r.Header.Get("apikey") != "" {
				http.Error(w, "the key went to the CDN", http.StatusTeapot)
				return
			}
			_, _ = w.Write(zipBytes)
			return
		}
		if r.Header.Get("apikey") != cliKey {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/games/cyberpunk2077/mods/77.json":
			_, _ = io.WriteString(w, `{"name":"Pretty Mod","version":"1.0","updated_timestamp":1}`)
		case "/v1/games/cyberpunk2077/mods/77/files.json":
			_, _ = io.WriteString(w, filesJSON)
		case "/v1/games/cyberpunk2077/mods/77/files/9/download_link.json":
			_, _ = fmt.Fprintf(w, `[{"URI":%q}]`, srv.URL+"/cdn/pretty.zip")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	h.app.NexusBase = srv.URL
}

func prettyZip(t *testing.T) []byte {
	t.Helper()
	p := zipAt(t, t.TempDir(), "p.zip", map[string]string{"r6/scripts/Pretty/p.reds": "module Pretty\n"})
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func oneFile(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf(`{"files":[{"file_id":9,"name":"Pretty Mod","version":"1.0","category_name":"MAIN","size_kb":1,
		"file_name":"Pretty Mod 77 1.0 2026-12-10T23-36Z abc.zip","size_in_bytes":%d,
		"external_virus_scan_url":"https://www.virustotal.com/gui/file/%s"}]}`, len(b), hex.EncodeToString(sum[:]))
}

func TestNexusInstallDownloadsChecksAndInstalls(t *testing.T) {
	h := newHarness(t, "y\n")
	zb := prettyZip(t)
	nexusModFake(t, h, oneFile(zb), zb, `[
		{"modId":"3518","modName":"Native Settings UI","gameId":"3333","url":"","notes":"","externalRequirement":false},
		{"modId":"12","modName":"A Skyrim mod","gameId":"1704","url":"","notes":"","externalRequirement":false}]`)
	code, out, errText := h.run("nexus", "install", "https://www.nexusmods.com/cyberpunk2077/mods/77")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errText)
	}
	for _, want := range []string{
		"Downloading Pretty Mod", "Checksum OK", "(Nexus mod 77)",
		"Native Settings UI (not installed: patchwire nexus install 3518)",
		"Install Pretty Mod? [y/N]", "Slotted in.",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Skyrim") {
		t.Fatalf("a requirement for another game was listed:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(h.p.DownloadedDir, "pretty-mod")); err != nil {
		t.Fatalf("not installed: %v\n%s", err, out)
	}
	if left, _ := os.ReadDir(filepath.Join(h.p.Repo, "staging", "nexus")); len(left) != 0 {
		t.Fatalf("the download was left behind: %v", left)
	}
}

func TestNexusInstallCancelInstallsNothing(t *testing.T) {
	h := newHarness(t, "n\n")
	zb := prettyZip(t)
	nexusModFake(t, h, oneFile(zb), zb, `[]`)
	code, out, _ := h.run("nexus", "install", "77")
	if code != 0 || !strings.Contains(out, "Cancelled. Nothing was installed.") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(h.p.DownloadedDir, "pretty-mod")); err == nil {
		t.Fatal("installed after a no")
	}
}

func TestNexusInstallRejectsATamperedDownload(t *testing.T) {
	h := newHarness(t, "y\n")
	zb := prettyZip(t)
	nexusModFake(t, h, oneFile(zb), append([]byte(nil), zb[:len(zb)-1]...), `[]`)
	code, out, errText := h.run("nexus", "install", "77")
	if code == 0 || strings.Contains(out, "Slotted in.") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errText)
	}
}

func TestNexusInstallListsFilesWhenThereIsNoObviousOne(t *testing.T) {
	h := newHarness(t, "")
	nexusModFake(t, h, `{"files":[
		{"file_id":9,"name":"Pretty Mod","version":"1.0","category_name":"MAIN","size_kb":1},
		{"file_id":10,"name":"Pretty Mod Lite","version":"1.0","category_name":"MAIN","size_kb":2}]}`, nil, `[]`)
	code, out, errText := h.run("nexus", "install", "77")
	if code == 0 || !strings.Contains(out, "--file 9  Pretty Mod 1.0") || !strings.Contains(out, "--file 10  Pretty Mod Lite") || !strings.Contains(errText, "--file <id>") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errText)
	}
}

func TestNexusInstallSendsFrameworksToTheFrameworksCommand(t *testing.T) {
	h := newHarness(t, "")
	nexusModFake(t, h, `{"files":[]}`, nil, `[]`)
	code, _, errText := h.run("nexus", "install", "2380")
	if code == 0 || !strings.Contains(errText, "patchwire frameworks install red4ext") {
		t.Fatalf("exit %d, %s", code, errText)
	}
}

func TestNexusSearchHidesAdultModsAndMarksFrameworks(t *testing.T) {
	h := newHarness(t, "")
	nexusModFake(t, h, `{"files":[]}`, nil, `[]`)
	code, out, errText := h.run("nexus", "search", "pretty")
	if code != 0 {
		t.Fatalf("exit %d, %s", code, errText)
	}
	if !strings.Contains(out, "     77  Pretty Mod  (12.3k endorsements · updated 2026-12-10 · Visuals)") || !strings.Contains(out, "Makes things pretty") {
		t.Fatalf("%s", out)
	}
	if strings.Contains(out, "Spicy") {
		t.Fatalf("adult mod shown without --adult:\n%s", out)
	}
	if !strings.Contains(out, "framework: install with patchwire frameworks install red4ext") {
		t.Fatalf("%s", out)
	}
	_, out, _ = h.run("nexus", "search", "pretty", "--adult")
	if !strings.Contains(out, "Spicy") {
		t.Fatalf("--adult did not show it:\n%s", out)
	}
	if code, _, _ := h.run("nexus", "search", "pretty", "--sort", "best"); code == 0 {
		t.Fatal("unknown sort accepted")
	}
}
