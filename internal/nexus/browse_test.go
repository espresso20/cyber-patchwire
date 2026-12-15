package nexus

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/keychain"
)

// apiFake serves fixed answers by path. graphql gets the decoded request body.
type apiFake struct {
	srv     *httptest.Server
	routes  map[string]func(w http.ResponseWriter, r *http.Request)
	graphql func(query string, vars map[string]any) string
	keyed   []string // paths that arrived with the apikey header
}

func newAPIFake(t *testing.T) *apiFake {
	f := &apiFake{routes: map[string]func(http.ResponseWriter, *http.Request){}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != "" {
			f.keyed = append(f.keyed, r.URL.Path)
		}
		if r.URL.Path == "/v2/graphql" && f.graphql != nil {
			var body struct {
				Query     string         `json:"query"`
				Variables map[string]any `json:"variables"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "bad", http.StatusBadRequest)
				return
			}
			_, _ = io.WriteString(w, f.graphql(body.Query, body.Variables))
			return
		}
		if h, ok := f.routes[r.URL.Path]; ok {
			h(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *apiFake) client() *Client { return &Client{Base: f.srv.URL, AppVersion: "9.9.9"} }

func (f *apiFake) service(t *testing.T) *Service {
	keys := &keychain.Memory{}
	if err := keys.Set(goodKey); err != nil {
		t.Fatal(err)
	}
	return &Service{Keys: keys, Client: f.client(), CachePath: filepath.Join(t.TempDir(), "c.json")}
}

func TestSearchSendsOneStemPerWordAndReadsMods(t *testing.T) {
	f := newAPIFake(t)
	var gotVars map[string]any
	f.graphql = func(_ string, vars map[string]any) string {
		gotVars = vars
		return `{"data":{"mods":{"totalCount":42,"nodes":[
			{"modId":5298,"name":"Stash Filters","summary":"Adds filters<br />to the stash &amp; more","author":"a","version":"1.0",
			 "endorsements":8323,"downloads":10,"updatedAt":"2026-03-22T08:49:57Z","pictureUrl":"p","adultContent":false,"modCategory":{"name":"User Interface"}},
			{"modId":7780,"name":"Codeware","summary":"","author":"psiberx","version":"1.22","endorsements":1,"downloads":1,"updatedAt":"bad","adultContent":false,"modCategory":null}]}}}`
	}
	mods, total, err := f.client().Search(context.Background(), "  stash   filter ", "endorsements", 500)
	if err != nil {
		t.Fatal(err)
	}
	filter := gotVars["filter"].(map[string]any)
	stems := filter["nameStemmed"].([]any)
	if len(stems) != 2 || stems[0].(map[string]any)["value"] != "stash" || stems[1].(map[string]any)["value"] != "filter" || filter["op"] != "AND" {
		t.Fatalf("filter %v", filter)
	}
	if game := filter["gameDomainName"].([]any)[0].(map[string]any)["value"]; game != Game {
		t.Fatalf("game %v", game)
	}
	if gotVars["count"].(float64) != MaxSearchResults {
		t.Fatalf("count %v, want the cap", gotVars["count"])
	}
	if _, ok := gotVars["sort"].([]any)[0].(map[string]any)["endorsements"]; !ok {
		t.Fatalf("sort %v", gotVars["sort"])
	}
	if total != 42 || len(mods) != 2 {
		t.Fatalf("total %d, %d mods", total, len(mods))
	}
	m := mods[0]
	if m.ID != 5298 || m.Summary != "Adds filters to the stash & more" || m.Category != "User Interface" || m.Updated.Year() != 2026 || m.Framework != "" {
		t.Fatalf("%+v", m)
	}
	if mods[1].Framework != "codeware" || !mods[1].Updated.IsZero() {
		t.Fatalf("%+v", mods[1])
	}
	if len(f.keyed) != 0 {
		t.Fatal("search sent the key")
	}
}

func TestSearchRefusesEmptyAndReportsGraphQLErrors(t *testing.T) {
	f := newAPIFake(t)
	f.graphql = func(string, map[string]any) string { return `{"errors":[{"message":"nope"}],"data":null}` }
	if _, _, err := f.client().Search(context.Background(), "   ", "relevance", 5); err == nil {
		t.Fatal("empty query accepted")
	}
	if _, _, err := f.client().Search(context.Background(), "x", "relevance", 5); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err %v", err)
	}
}

func TestSearchUsesTheClientsGame(t *testing.T) {
	f := newAPIFake(t)
	var game any
	f.graphql = func(_ string, vars map[string]any) string {
		game = vars["filter"].(map[string]any)["gameDomainName"].([]any)[0].(map[string]any)["value"]
		return `{"data":{"mods":{"totalCount":1,"nodes":[{"modId":7780,"name":"Not Codeware"}]}}}`
	}
	c := f.client()
	c.GameDomain, c.GameNumber = "skyrimspecialedition", 1704
	mods, _, err := c.Search(context.Background(), "x", "relevance", 5)
	if err != nil || game != "skyrimspecialedition" || mods[0].Framework != "" {
		t.Fatalf("game %v, %+v, %v", game, mods, err)
	}
}

func TestTrendingIsTheMostEndorsedOfTheLastMonth(t *testing.T) {
	f := newAPIFake(t)
	var vars map[string]any
	f.graphql = func(_ string, v map[string]any) string {
		vars = v
		return `{"data":{"mods":{"totalCount":2,"nodes":[
			{"modId":2380,"name":"RED4ext"},
			{"modId":6945,"name":"Equipment-EX","summary":"Outfits","adultContent":true,"endorsements":59500}]}}}`
	}
	c := f.client()
	c.Now = func() time.Time { return time.Unix(1_800_000_000, 0) }
	mods, err := c.List(context.Background(), "trending", ListSize)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 2 || mods[0].Framework != "red4ext" || mods[1].ID != 6945 || !mods[1].Adult || mods[1].Endorsements != 59500 {
		t.Fatalf("%+v", mods)
	}
	since := 1_800_000_000 - 30*24*3600
	if got := fmt.Sprint(vars["filter"].(map[string]any)["createdAt"]); got != fmt.Sprintf("[map[op:GTE value:%d]]", since) {
		t.Fatalf("createdAt filter %s", got)
	}
	if fmt.Sprint(vars["sort"]) != "[map[endorsements:map[direction:DESC]]]" || vars["count"] != float64(ListSize) {
		t.Fatalf("sort %v count %v", vars["sort"], vars["count"])
	}
	if _, err := c.List(context.Background(), "latest", 0); err != nil || vars["filter"].(map[string]any)["createdAt"] != nil {
		t.Fatalf("latest filtered by date: %v", vars["filter"])
	}
}

func TestBrowseRefusesUnknownList(t *testing.T) {
	f := newAPIFake(t)
	if _, err := f.service(t).Browse(context.Background(), "nonsense"); err == nil {
		t.Fatal("unknown list accepted")
	}
}

func TestRequirementsMapsFrameworksOtherGamesAndExternal(t *testing.T) {
	f := newAPIFake(t)
	var ids any
	f.graphql = func(_ string, vars map[string]any) string {
		ids = vars["ids"]
		return `{"data":{"legacyMods":{"nodes":[{"modRequirements":{"nexusRequirements":{"nodes":[
			{"modId":"7780","modName":"Codeware","gameId":"3333","url":"","notes":"","externalRequirement":false},
			{"modId":"3518","modName":"Native Settings UI","gameId":"3333","url":"","notes":" optional menu ","externalRequirement":false},
			{"modId":"12","modName":"Some Skyrim thing","gameId":"1704","url":"","notes":"","externalRequirement":false},
			{"modId":"","modName":"Off-site tool","gameId":"","url":"https://example.com/tool","notes":"","externalRequirement":true}]}}}]}}}`
	}
	reqs, err := f.client().Requirements(context.Background(), 5298)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(ids) != "[map[gameId:3333 modId:5298]]" {
		t.Fatalf("ids %v", ids)
	}
	if len(reqs) != 4 {
		t.Fatalf("%+v", reqs)
	}
	if reqs[0].Framework != "codeware" || reqs[1].Framework != "" || reqs[1].ModID != 3518 || reqs[1].Notes != "optional menu" {
		t.Fatalf("%+v %+v", reqs[0], reqs[1])
	}
	if !reqs[2].OtherGame || reqs[2].Framework != "" {
		t.Fatalf("%+v", reqs[2])
	}
	if reqs[3].ModID != 0 || reqs[3].URL != "https://example.com/tool" {
		t.Fatalf("%+v", reqs[3])
	}
}

func TestPickFile(t *testing.T) {
	main1 := File{ID: 1, Name: "Main", Category: "MAIN", Uploaded: 10}
	main2 := File{ID: 2, Name: "Main alt", Category: "MAIN", Uploaded: 20}
	opt := File{ID: 3, Name: "Optional", Category: "OPTIONAL"}
	old := File{ID: 4, Name: "Old", Category: "OLD_VERSION"}
	primary := File{ID: 5, Name: "Primary", Category: "OPTIONAL", Primary: true}
	cases := []struct {
		name   string
		files  []File
		fileID int
		want   int
		choice bool
	}{
		{"the one main file", []File{old, main1, opt}, 0, 1, false},
		{"primary wins", []File{main1, main2, primary}, 0, 5, false},
		{"one current file of any kind", []File{old, opt}, 0, 3, false},
		{"two mains need a choice", []File{main1, main2, opt}, 0, 0, true},
		{"an id picks any file, even an old one", []File{main1, old}, 4, 4, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := PickFile(c.files, c.fileID)
			var ce *ChoiceError
			if c.choice {
				if !errors.As(err, &ce) || len(ce.Files) != 3 || ce.Files[0].Category != "MAIN" {
					t.Fatalf("got %+v, %v", got, err)
				}
				return
			}
			if err != nil || got.ID != c.want {
				t.Fatalf("got %+v, %v; want %d", got, err, c.want)
			}
		})
	}
	if _, err := PickFile([]File{main1}, 99); err == nil {
		t.Fatal("a missing id was accepted")
	}
	if _, err := PickFile([]File{old}, 0); err == nil {
		t.Fatal("only old files, but a file was picked")
	}
}

func TestScanDigestAndSafeFileName(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	if got := scanDigest("https://www.virustotal.com/gui/file/" + strings.ToUpper(sum)); got != sum {
		t.Fatalf("got %q", got)
	}
	for _, bad := range []string{"", "https://evil.example/gui/file/" + sum, "https://www.virustotal.com/gui/file/abc", "::"} {
		if got := scanDigest(bad); got != "" {
			t.Fatalf("%q gave %q", bad, got)
		}
	}
	if got := SafeFileName(`..\..\evil.zip`, 1, 2); got != "evil.zip" {
		t.Fatalf("got %q", got)
	}
	for _, bad := range []string{"", "..", ".hidden.zip", "a/.."} {
		if got := SafeFileName(bad, 1, 2); got != "nexus-1-2.zip" {
			t.Fatalf("%q gave %q", bad, got)
		}
	}
}

// downloadFake serves one file through the download-link flow.
func downloadFake(t *testing.T, body []byte, linkStatus int) (*apiFake, *Service) {
	f := newAPIFake(t)
	f.routes["/v1/games/cyberpunk2077/mods/77/files/9/download_link.json"] = func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != goodKey {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if linkStatus != http.StatusOK {
			http.Error(w, `{"message":"premium only"}`, linkStatus)
			return
		}
		_, _ = fmt.Fprintf(w, `[{"name":"CDN","short_name":"cdn","URI":%q}]`, f.srv.URL+"/cdn/file.zip?md5=x&expires=1")
	}
	f.routes["/cdn/file.zip"] = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}
	return f, f.service(t)
}

func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestDownloadChecksSizeAndDigestAndSendsNoKeyToTheCDN(t *testing.T) {
	body := []byte("PK fake zip bytes")
	f, svc := downloadFake(t, body, http.StatusOK)
	dir := t.TempDir()
	file := File{ID: 9, Name: "Thing", FileName: "Thing 77 1.0 2026-12-10T23-36Z abc.zip", SizeBytes: int64(len(body)), SHA256: digest(body)}
	path, err := svc.Download(context.Background(), 77, file, dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != file.FileName {
		t.Fatalf("path %s", path)
	}
	if got, _ := os.ReadFile(path); string(got) != string(body) {
		t.Fatal("wrong bytes")
	}
	for _, p := range f.keyed {
		if strings.HasPrefix(p, "/cdn/") {
			t.Fatal("the key was sent to the download server")
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("left behind %v", entries)
	}
}

func TestDownloadRejectsBadBytesAndLeavesNothing(t *testing.T) {
	body := []byte("PK fake zip bytes")
	for name, file := range map[string]File{
		"wrong digest": {ID: 9, FileName: "a.zip", SHA256: digest([]byte("other"))},
		"wrong size":   {ID: 9, FileName: "a.zip", SizeBytes: 3},
	} {
		t.Run(name, func(t *testing.T) {
			_, svc := downloadFake(t, body, http.StatusOK)
			dir := t.TempDir()
			if _, err := svc.Download(context.Background(), 77, file, dir); err == nil {
				t.Fatal("bad download accepted")
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Fatalf("left behind %v", entries)
			}
		})
	}
}

func TestDownloadNeedsPremium(t *testing.T) {
	_, svc := downloadFake(t, nil, http.StatusForbidden)
	_, err := svc.Download(context.Background(), 77, File{ID: 9, FileName: "a.zip"}, t.TempDir())
	if !errors.Is(err, ErrNeedsPremium) {
		t.Fatalf("err %v", err)
	}
}

func TestFetchRefusesUntrustedHosts(t *testing.T) {
	c := &Client{}
	for _, link := range []string{
		"http://cdn.nexus-cdn.com/x.zip",       // not https
		"https://nexus-cdn.com.evil.example/x", // look-alike
		"https://user@la.nexus-cdn.com/x",      // credentials in the link
		"file:///etc/passwd",
	} {
		if _, err := c.fetch(context.Background(), link, io.Discard, 10); err == nil {
			t.Fatalf("%s was fetched", link)
		}
	}
}

func TestFilesReadsNameSizeDigestAndPrimary(t *testing.T) {
	f := newAPIFake(t)
	sum := strings.Repeat("0f", 32)
	f.routes["/v1/games/cyberpunk2077/mods/77/files.json"] = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"files":[{"file_id":9,"name":"Thing","category_name":"MAIN","file_name":"Thing 77 1.0 2026-12-10T23-36Z abc.zip",
			"size_in_bytes":1234,"is_primary":true,"external_virus_scan_url":"https://www.virustotal.com/gui/file/%s"}]}`, sum)
	}
	files, err := f.client().Files(context.Background(), goodKey, 77)
	if err != nil {
		t.Fatal(err)
	}
	got := files[0]
	if got.FileName != "Thing 77 1.0 2026-12-10T23-36Z abc.zip" || got.SizeBytes != 1234 || got.SHA256 != sum || !got.Primary {
		t.Fatalf("%+v", got)
	}
}
