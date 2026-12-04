package nexus

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const filesJSON = `{"files":[
 {"file_id":11,"name":"Main file","version":"1.2","category_name":"MAIN","size_kb":2810,"uploaded_timestamp":1794571972,"content_preview_link":"LINK/manifest"},
 {"file_id":12,"name":"Old","version":"1.0","category_name":null,"size_kb":5,"uploaded_timestamp":1,"content_preview_link":""}
]}`

func TestFilesReadsFields(t *testing.T) {
	var gotKey, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath = r.Header.Get("apikey"), r.URL.Path
		_, _ = w.Write([]byte(strings.ReplaceAll(filesJSON, "LINK", "https://mod-file-manifests.nexusmods.com")))
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL}
	files, err := c.Files(context.Background(), goodKey, 12507)
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != goodKey || gotPath != "/v1/games/cyberpunk2077/mods/12507/files.json" {
		t.Fatalf("request: key ok=%v path=%q", gotKey == goodKey, gotPath)
	}
	want := File{
		ID: 11, Name: "Main file", Version: "1.2", Category: "MAIN", SizeKB: 2810, Uploaded: 1794571972,
		PreviewLink: "https://mod-file-manifests.nexusmods.com/manifest",
	}
	if len(files) != 2 || files[0] != want || files[1].Category != "" {
		t.Fatalf("files = %+v", files)
	}
}

func TestFilesMapsStatusErrors(t *testing.T) {
	for code, want := range map[int]error{404: ErrNotFound, 401: ErrBadKey, 403: ErrBadKey, 429: ErrRateLimited} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		_, err := (&Client{Base: srv.URL}).Files(context.Background(), goodKey, 1)
		srv.Close()
		if err != want {
			t.Errorf("status %d: err = %v", code, err)
		}
	}
}

func previewServer(t *testing.T, body string, code int, key *string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key != nil {
			*key = r.Header.Get("apikey")
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &Client{Base: srv.URL}
}

func TestContentPreviewManifestShape(t *testing.T) {
	var key string
	c := previewServer(t, `{"version":1,"files":[{"file_path":"archive/pc/mod/b.archive"},{"file_path":"archive\\pc\\mod\\a.archive"},{"file_path":"../../etc/x.reds"}]}`, 200, &key)
	got, err := c.ContentPreview(context.Background(), c.Base+"/m")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"archive/pc/mod/a.archive", "archive/pc/mod/b.archive", "etc/x.reds"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %v", got)
	}
	if key != "" {
		t.Fatal("the preview request must not carry the key")
	}
}

func TestContentPreviewTreeShape(t *testing.T) {
	c := previewServer(t, `{"children":[{"path":"r6","name":"r6","type":"directory","children":[
	  {"path":"r6/scripts","name":"scripts","type":"directory","children":[{"path":"r6/scripts/a.reds","name":"a.reds","type":"file"}]}]},
	  {"path":"readme.txt","name":"readme.txt","type":"file"},{"name":"empty","type":"directory","children":[]}]}`, 200, nil)
	got, err := c.ContentPreview(context.Background(), c.Base+"/t")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"r6/scripts/a.reds", "readme.txt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %v", got)
	}
}

func TestContentPreviewBadAnswers(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		code int
	}{
		"404":       {"<html>Not Found</html>", 404},
		"not json":  {"<html>", 200},
		"wrong obj": {`{"hello":1}`, 200},
		"too big":   {strings.Repeat(" ", maxPreviewBytes+10), 200},
	} {
		c := previewServer(t, tc.body, tc.code, nil)
		if _, err := c.ContentPreview(context.Background(), c.Base+"/x"); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestContentPreviewHostAllowlist(t *testing.T) {
	c := &Client{} // default client: the real allowlist, and no request is made for refused links
	for _, bad := range []string{
		"http://mod-file-manifests.nexusmods.com/x",
		"https://evil.example.com/x",
		"https://nexusmods.com.evil.example/x",
		"https://user@mod-file-manifests.nexusmods.com/x",
		"ftp://x.nexusmods.com/x",
		"::not a url",
	} {
		if _, err := c.ContentPreview(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "does not trust") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
	for _, ok := range []string{"https://a.nexusmods.com/x", "https://b.nexus-cdn.com/x"} {
		u := mustURL(t, ok)
		if !c.previewAllowed(u) {
			t.Errorf("%q should be allowed", ok)
		}
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
