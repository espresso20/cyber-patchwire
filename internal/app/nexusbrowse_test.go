package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// nexusShop is a local fake of the Nexus API with mods to browse and
// download. Mod 31 is Pretty Mod (version from latest), 40 is a new mod that
// needs mod 31, RED4ext and a mod the player lacks. Nothing reaches Nexus.
type nexusShop struct {
	srv    *httptest.Server
	latest string
	zips   map[int][]byte // mod id -> the zip its main file serves
	names  map[int]string // mod id -> the file name Nexus gives it
	needs  map[int]string // mod id -> its requirement nodes, as JSON
}

// needsOf40 is what mod 40 needs in the details test.
const needsOf40 = `{"modId":"31","modName":"Pretty Mod","gameId":"3333","url":"","notes":"","externalRequirement":false},
	{"modId":"2380","modName":"RED4ext","gameId":"3333","url":"","notes":"","externalRequirement":false},
	{"modId":"98","modName":"Extras","gameId":"3333","url":"","notes":"Optional: more outfits","externalRequirement":false},
	{"modId":"99","modName":"Missing Mod","gameId":"3333","url":"","notes":"for the menu","externalRequirement":false}`

func need(id int, name string) string {
	return fmt.Sprintf(`{"modId":"%d","modName":%q,"gameId":"3333","url":"","notes":"","externalRequirement":false}`, id, name)
}

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, body := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newShop(t *testing.T) (*App, repo, *nexusShop) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir()) // downloads wait in the user cache
	a, r, f := newApp(t)
	keys := &keychain.Memory{}
	f.Keys = keys
	s := &nexusShop{latest: "1.0", zips: map[int][]byte{}, names: map[int]string{}, needs: map[int]string{}}
	s.zips[40] = zipBytes(t, map[string]string{"r6/scripts/Shiny/shiny.reds": "public class Shiny {}\n"})
	s.names[40] = "Shiny 40 1.0 2026-12-10T23-36Z abc.zip"
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	f.NexusBase = s.srv.URL
	if _, err := a.SaveNexusKey(nexusTestKey); err != nil {
		t.Fatal(err)
	}
	return a, r, s
}

func (s *nexusShop) setPretty(t *testing.T, version string) {
	s.latest = version
	s.zips[31] = zipBytes(t, map[string]string{"Pretty/r6/scripts/Pretty/p.reds": "public class Pretty {} // " + version + "\n"})
	s.names[31] = "Pretty Mod 31 " + version + " 2026-12-11T10-00Z def.zip"
}

func (s *nexusShop) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/v2/graphql":
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "legacyMods") {
			var q struct {
				Variables struct {
					IDs []struct {
						ModID int `json:"modId"`
					} `json:"ids"`
				} `json:"variables"`
			}
			_ = json.Unmarshal(body, &q)
			_, _ = fmt.Fprintf(w, `{"data":{"legacyMods":{"nodes":[{"modRequirements":{"nexusRequirements":{"nodes":[%s]}}}]}}}`, s.needs[q.Variables.IDs[0].ModID])
			return
		}
		if !strings.Contains(string(body), "nameStemmed") {
			_, _ = io.WriteString(w, `{"data":{"mods":{"totalCount":4,"nodes":[
				{"modId":2380,"name":"RED4ext"},
				{"modId":31,"name":"Pretty Mod"},
				{"modId":41,"name":"Spicy","adultContent":true},
				{"modId":40,"name":"Shiny"}]}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"mods":{"totalCount":70,"nodes":[
			{"modId":31,"name":"Pretty Mod","summary":"pretty","endorsements":10,"adultContent":false},
			{"modId":41,"name":"Spicy","summary":"","endorsements":1,"adultContent":true}]}}}`)
		return
	case strings.HasPrefix(r.URL.Path, "/cdn/"):
		var id int
		_, _ = fmt.Sscanf(r.URL.Path, "/cdn/%d.zip", &id)
		_, _ = w.Write(s.zips[id])
		return
	}
	if r.Header.Get("apikey") != nexusTestKey {
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	w.Header().Set("X-RL-Daily-Remaining", "5000")
	var id, fileID int
	switch {
	case strings.HasSuffix(r.URL.Path, "validate.json"):
		_, _ = fmt.Fprintf(w, `{"name":"Johnny","is_premium":true}`)
	case scan(r.URL.Path, "/v1/games/cyberpunk2077/mods/%d/files/%d/download_link.json", &id, &fileID):
		_, _ = fmt.Fprintf(w, `[{"URI":%q}]`, s.srv.URL+fmt.Sprintf("/cdn/%d.zip", id))
	case scan(r.URL.Path, "/v1/games/cyberpunk2077/mods/%d/files.json", &id):
		b := s.zips[id]
		sum := sha256.Sum256(b)
		_, _ = fmt.Fprintf(w, `{"files":[{"file_id":%d,"name":"Main","version":%q,"category_name":"MAIN","size_kb":1,"file_name":%q,"size_in_bytes":%d,
			"external_virus_scan_url":"https://www.virustotal.com/gui/file/%s"},{"file_id":1,"name":"Old","category_name":"OLD_VERSION"}]}`,
			id*10, s.latest, s.names[id], len(b), hex.EncodeToString(sum[:]))
	case scan(r.URL.Path, "/v1/games/cyberpunk2077/mods/%d.json", &id):
		_, _ = fmt.Fprintf(w, `{"name":"Mod %d","version":%q,"updated_timestamp":1797000000}`, id, s.latest)
	default:
		http.NotFound(w, r)
	}
}

// scan reports whether path has the shape of format, filling the numbers.
func scan(path, format string, ids ...*int) bool {
	args := make([]any, len(ids))
	for i := range ids {
		args[i] = ids[i]
	}
	n, err := fmt.Sscanf(path, format, args...)
	return err == nil && n == len(ids) && fmt.Sprintf(format, deref(ids)...) == path
}

func deref(ids []*int) []any {
	out := make([]any, len(ids))
	for i, p := range ids {
		out[i] = *p
	}
	return out
}

func TestNexusBrowseHidesFrameworksAndAdultAndMarksInstalled(t *testing.T) {
	a, r, _ := newShop(t)
	installPretty(t, a, r)
	list, err := a.NexusBrowse("trending")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != 31 || !list[0].Installed || list[1].ID != 40 || list[1].Installed {
		t.Fatalf("%+v", list)
	}
	if _, err := a.NexusBrowse("nonsense"); err == nil {
		t.Fatal("unknown list accepted")
	}
}

func TestNexusSearchKeepsFrameworksDropsAdult(t *testing.T) {
	a, _, _ := newShop(t)
	res, err := a.NexusSearch("pretty", "nonsense-sort")
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 70 || len(res.Mods) != 1 || res.Mods[0].Name != "Pretty Mod" {
		t.Fatalf("%+v", res)
	}
}

func TestNexusDetailsSaysWhatInstallWouldDo(t *testing.T) {
	a, r, s := newShop(t)
	s.needs[40] = needsOf40
	installPretty(t, a, r)
	d, err := a.NexusDetails(40)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Mod 40" || !d.Premium || d.FileID != 400 || len(d.Files) != 1 || d.Files[0].Size == 0 || d.Updated == "" {
		t.Fatalf("%+v", d)
	}
	states := map[string]string{}
	for _, n := range d.Needs {
		states[n.Name] = n.State
	}
	// This test runs with the Mac layout, where no framework is ever present.
	if states["Missing Mod"] != "missing" || states["RED4ext"] != "will install" || states["Pretty Mod"] != "installed" || states["Extras"] != "optional" {
		t.Fatalf("%v", states)
	}
	if d.Needs[len(d.Needs)-1].State != "installed" {
		t.Fatalf("installed needs should come last: %+v", d.Needs)
	}
	pretty, err := a.NexusDetails(31)
	if err != nil || pretty.Installed == "" || pretty.InstalledVersion != "1.0" {
		t.Fatalf("%+v %v", pretty, err)
	}
}

func TestNexusInstallInstallsAndRefusesFrameworks(t *testing.T) {
	a, r, _ := newShop(t)
	res, err := a.NexusInstall(40, 0)
	if err != nil || !res.OK || res.Mod == "" || res.Update {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(r.p.DownloadedDir, res.Mod)); err != nil {
		t.Fatalf("not installed: %v", err)
	}
	again, err := a.NexusInstall(40, 0)
	if err != nil || !again.OK || !strings.Contains(again.Line, "already installed") {
		t.Fatalf("%+v %v", again, err)
	}
	if _, err := a.NexusInstall(2380, 0); err == nil || !strings.Contains(err.Error(), "Frameworks screen") {
		t.Fatalf("framework install: %v", err)
	}
	dir, _ := nexusDownloadDir()
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("download left behind: %v", left)
	}
}

func TestNexusInstallReportsARefusedArchive(t *testing.T) {
	a, _, s := newShop(t)
	s.zips[40] = zipBytes(t, map[string]string{"bin/x64/evil.exe": "MZ"})
	res, err := a.NexusInstall(40, 0)
	if err != nil || res.OK || len(res.Output) == 0 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestNexusUpdateAllUpdatesInPlace(t *testing.T) {
	a, r, s := newShop(t)
	s.setPretty(t, "1.0")
	if res, err := a.NexusInstall(31, 0); err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if err := a.SetEnabled(slugOf(t, a, 31), true); err != nil {
		t.Fatal(err)
	}
	none, err := a.NexusUpdateAll()
	if err != nil || !none.OK || none.Line != "Every mod is up to date." {
		t.Fatalf("%+v %v", none, err)
	}
	s.setPretty(t, "2.0")
	if _, err := a.CheckModUpdates(); err != nil {
		t.Fatal(err)
	}
	list, _ := a.NexusBrowse("trending")
	if list[0].ID != 31 || list[0].Update != "2.0" {
		t.Fatalf("update not shown: %+v", list[0])
	}
	res, err := a.NexusUpdateAll()
	if err != nil || !res.OK || !strings.Contains(res.Line, "Updated 1 mods") {
		t.Fatalf("%+v %v", res, err)
	}
	mods, _ := a.ListMods()
	for _, m := range mods {
		if m.ID == slugOf(t, a, 31) {
			if !m.Enabled || m.Download == nil || m.Download.Version != "2.0" || m.Update != nil {
				t.Fatalf("after update: %+v", m)
			}
			return
		}
	}
	t.Fatalf("mod gone after update; repo %s", r.p.Repo)
}

func slugOf(t *testing.T, a *App, nexusID int) string {
	t.Helper()
	mods, err := a.ListMods()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mods {
		if m.Download != nil && m.Download.NexusID == nexusID {
			return m.ID
		}
	}
	t.Fatalf("no mod from Nexus %d", nexusID)
	return ""
}

func TestNexusInstallInstallsWhatItNeedsFirst(t *testing.T) {
	a, _, s := newShop(t)
	s.setPretty(t, "1.0")
	s.needs[40] = need(31, "Pretty Mod") + "," + strings.Replace(need(98, "Extras"), `"notes":""`, `"notes":"optional"`, 1)
	s.needs[31] = need(40, "Shiny") // the two need each other: no loop
	res, err := a.NexusInstall(40, 0)
	if err != nil || !res.OK || res.Mod == "" {
		t.Fatalf("%+v %v", res, err)
	}
	pretty := slugOf(t, a, 31)
	if len(res.Also) != 1 || res.Also[0] != pretty || !strings.Contains(strings.Join(res.Output, " "), "Installed Pretty Mod, which it needs.") {
		t.Fatalf("also %v, output %v", res.Also, res.Output)
	}
	// Installed before: named in Also again, not installed twice.
	again, err := a.NexusInstall(40, 0)
	if err != nil || !again.OK || !strings.Contains(again.Line, "already installed") {
		t.Fatalf("%+v %v", again, err)
	}
}

func TestNexusInstallRefusesWhenANeedCannotBeInstalled(t *testing.T) {
	a, r, s := newShop(t)
	s.needs[40] = need(99, "Missing Mod") // Nexus has no file for it here
	res, err := a.NexusInstall(40, 0)
	if err != nil || res.OK || !strings.Contains(strings.Join(res.Output, " "), "Shiny needs Missing Mod") {
		t.Fatalf("%+v %v", res, err)
	}
	if entries, _ := os.ReadDir(r.p.DownloadedDir); len(entries) != 0 {
		t.Fatalf("installed anyway: %v", entries)
	}
}
