package nexus

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/keychain"
)

func TestParseModRef(t *testing.T) {
	good := map[string]int{
		"12507": 12507,
		"https://www.nexusmods.com/cyberpunk2077/mods/12345?tab=files": 12345,
		"https://nexusmods.com/cyberpunk2077/mods/7/":                  7,
		"www.nexusmods.com/Cyberpunk2077/mods/99#x":                    99,
	}
	if n, err := ParseModRef(" 12507\n"); err != nil || n != 12507 {
		t.Errorf("whitespace: %d, %v", n, err)
	}
	for in, want := range good {
		if got, err := ParseModRef(in); err != nil || got != want {
			t.Errorf("ParseModRef(%q) = %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "0", "-4", "abc", "https://example.com/cyberpunk2077/mods/1", "https://www.nexusmods.com/cyberpunk2077/mods/x", "https://www.nexusmods.com/cyberpunk2077", "https://www.nexusmods.com/skyrim/mods/1"} {
		if _, err := ParseModRef(in); err == nil {
			t.Errorf("ParseModRef(%q) should fail", in)
		}
	}
	_, err := ParseModRef("https://www.nexusmods.com/skyrim/mods/1")
	if err == nil || !strings.Contains(err.Error(), "another game") {
		t.Errorf("other game error = %v", err)
	}
}

// checkFake serves mod 5 with several files and their previews.
type checkFake struct {
	srv      *httptest.Server
	mu       sync.Mutex
	previews map[string]string // path -> body
	keyOnPrv string
	name     string
	extra    int
}

func newCheckFake(t *testing.T) *checkFake {
	f := &checkFake{previews: map[string]string{}, name: "Fine Mod"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *checkFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.HasPrefix(r.URL.Path, "/prev/"):
		f.keyOnPrv += r.Header.Get("apikey")
		body, ok := f.previews[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	case r.Header.Get("apikey") != goodKey:
		http.Error(w, "no", http.StatusUnauthorized)
	case r.URL.Path == "/v1/games/cyberpunk2077/mods/5.json":
		_, _ = fmt.Fprintf(w, `{"name":%q,"version":"1","updated_timestamp":1}`, f.name)
	case r.URL.Path == "/v1/games/cyberpunk2077/mods/6.json":
		_, _ = fmt.Fprint(w, `{"version":"1"}`)
	case r.URL.Path == "/v1/games/cyberpunk2077/mods/5/files.json" || r.URL.Path == "/v1/games/cyberpunk2077/mods/6/files.json":
		files := []string{
			f.file(1, "Plain", "MAIN", 300, "/prev/plain"),
			f.file(2, "NeedsXL", "OPTIONAL", 200, "/prev/xl"),
			f.file(3, "Gone", "OPTIONAL", 100, "/prev/missing"),
			f.file(4, "NoLink", "MISCELLANEOUS", 50, ""),
			f.file(5, "Old", "OLD_VERSION", 400, "/prev/plain"),
			f.file(6, "Archived", "ARCHIVED", 400, "/prev/plain"),
		}
		for i := 0; i < f.extra; i++ {
			files = append(files, f.file(100+i, fmt.Sprintf("Extra %d", i), "OPTIONAL", int64(10+i), "/prev/plain"))
		}
		_, _ = fmt.Fprintf(w, `{"files":[%s]}`, strings.Join(files, ","))
	default:
		http.NotFound(w, r)
	}
}

func (f *checkFake) file(id int, name, cat string, ts int64, link string) string {
	if link != "" {
		link = f.srv.URL + link
	}
	return fmt.Sprintf(`{"file_id":%d,"name":%q,"version":"1.0","category_name":%q,"size_kb":%d,"uploaded_timestamp":%d,"content_preview_link":%q}`, id, name, cat, id*10, ts*1000000, link)
}

func (f *checkFake) service(t *testing.T, withKey bool) (*Service, string) {
	t.Helper()
	keys := &keychain.Memory{}
	if withKey {
		_ = keys.Set(goodKey)
	}
	log := filepath.Join(t.TempDir(), "log.txt")
	return &Service{Keys: keys, Client: &Client{Base: f.srv.URL}, CachePath: filepath.Join(t.TempDir(), "c.json"), Log: log}, log
}

func TestCheckModStates(t *testing.T) {
	f := newCheckFake(t)
	f.previews["/prev/plain"] = `{"files":[{"file_path":"archive/pc/mod/a.archive"}]}`
	f.previews["/prev/xl"] = `{"files":[{"file_path":"archive/pc/mod/a.archive"},{"file_path":"x.xl"}]}`
	svc, log := f.service(t, true)
	got, err := svc.CheckMod(context.Background(), "https://www.nexusmods.com/cyberpunk2077/mods/5?tab=files")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Fine Mod" || got.ModID != 5 || got.Hidden != 0 || !strings.Contains(got.URL, "/cyberpunk2077/mods/5") {
		t.Fatalf("header = %+v", got)
	}
	var names, states []string
	for _, fc := range got.Files {
		names, states = append(names, fc.Name), append(states, fc.State)
	}
	if strings.Join(names, ",") != "Plain,NeedsXL,Gone,NoLink" {
		t.Fatalf("files (old and archived skipped, main first) = %v", names)
	}
	if strings.Join(states, ",") != "works,blocked,unknown,unknown" {
		t.Fatalf("states = %v", states)
	}
	if got.Files[0].Kind != "archive" || got.Files[0].Uploaded == "" || got.Files[0].Version != "1.0" {
		t.Fatalf("works file = %+v", got.Files[0])
	}
	if r := got.Files[1].Reasons; len(r) != 1 || !strings.HasPrefix(r[0], "Needs ArchiveXL") {
		t.Fatalf("blocked reasons = %v", r)
	}
	for _, i := range []int{2, 3} {
		if r := got.Files[i].Reasons; len(r) != 1 || !strings.HasPrefix(r[0], "Couldn't read this file's contents") {
			t.Fatalf("unknown reasons = %v", r)
		}
	}
	if f.keyOnPrv != "" {
		t.Fatal("the key was sent to a preview host")
	}
	data, _ := os.ReadFile(log)
	if !strings.Contains(string(data), "nexus check mod") || strings.Contains(string(data), goodKey) {
		t.Fatalf("log = %q", data)
	}
}

func TestCheckModLimitsFilesAndFallsBackOnName(t *testing.T) {
	f := newCheckFake(t)
	f.previews["/prev/plain"] = `{"files":[{"file_path":"archive/pc/mod/a.archive"}]}`
	f.extra = 12
	svc, _ := f.service(t, true)
	got, err := svc.CheckMod(context.Background(), "6")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Mod 6" || len(got.Files) != MaxCheckFiles || got.Hidden != 16-MaxCheckFiles {
		t.Fatalf("name=%q files=%d hidden=%d", got.Name, len(got.Files), got.Hidden)
	}
}

func TestCheckModErrors(t *testing.T) {
	f := newCheckFake(t)
	svc, _ := f.service(t, false)
	if _, err := svc.CheckMod(context.Background(), "5"); err != ErrNoKeyToCheck ||
		err.Error() != "Add your Nexus API key in Settings to check a mod's files." {
		t.Fatalf("no key: %v", err)
	}
	svc, _ = f.service(t, true)
	if _, err := svc.CheckMod(context.Background(), "https://www.nexusmods.com/skyrim/mods/5"); err == nil {
		t.Fatal("other game should fail")
	}
	if _, err := svc.CheckMod(context.Background(), "99"); err != ErrNotFound {
		t.Fatalf("missing mod: %v", err)
	}
}
