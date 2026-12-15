package nexus

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// maxPreviewBytes caps a content preview answer.
const maxPreviewBytes = 8 << 20

// File is one downloadable file of a mod, as the files list reports it.
type File struct {
	ID       int
	Name     string
	Version  string
	Category string // MAIN, OPTIONAL, MISCELLANEOUS, OLD_VERSION, ARCHIVED; may be empty
	SizeKB   int64
	// Uploaded is uploaded_timestamp, Unix seconds.
	Uploaded int64
	// PreviewLink is the URL of the file's content list, empty when Nexus has none.
	PreviewLink string
	// FileName is the archive's name on Nexus, in the shape importer.ParseFilename reads.
	FileName string
	// SizeBytes is the exact archive size, 0 when Nexus does not say.
	SizeBytes int64
	// SHA256 is the archive's digest, read from its virus scan link; empty when unknown.
	SHA256 string
	// Primary is set on the file Nexus offers first.
	Primary bool
}

// Files lists the files of mod id. It is one request with the key.
func (c *Client) Files(ctx context.Context, key string, id int) ([]File, error) {
	_, body, err := c.get(ctx, "/v1/games/"+c.game()+"/mods/"+strconv.Itoa(id)+"/files.json", key)
	if err != nil {
		return nil, err
	}
	var v struct {
		Files []struct {
			FileID      int    `json:"file_id"`
			Name        string `json:"name"`
			Version     string `json:"version"`
			Category    string `json:"category_name"`
			SizeKB      int64  `json:"size_kb"`
			Uploaded    int64  `json:"uploaded_timestamp"`
			PreviewLink string `json:"content_preview_link"`
			FileName    string `json:"file_name"`
			SizeBytes   int64  `json:"size_in_bytes"`
			ScanURL     string `json:"external_virus_scan_url"`
			Primary     bool   `json:"is_primary"`
		} `json:"files"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, userError("Nexus Mods sent an answer PatchWire did not understand")
	}
	out := make([]File, 0, len(v.Files))
	for _, f := range v.Files {
		out = append(out, File{
			ID: f.FileID, Name: f.Name, Version: f.Version, Category: f.Category,
			SizeKB: f.SizeKB, Uploaded: f.Uploaded, PreviewLink: f.PreviewLink,
			FileName: f.FileName, SizeBytes: f.SizeBytes, SHA256: scanDigest(f.ScanURL), Primary: f.Primary,
		})
	}
	return out, nil
}

// previewAllowed says whether link may be fetched: https on a Nexus host. A
// client whose Base was replaced (tests) also accepts that base's own host.
func (c *Client) previewAllowed(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	if c.Base != "" {
		if b, err := url.Parse(c.Base); err == nil && b.Host == u.Host {
			return true
		}
	}
	if u.Scheme != "https" || u.User != nil {
		return false
	}
	return strings.HasSuffix(host, ".nexusmods.com") || strings.HasSuffix(host, ".nexus-cdn.com")
}

// ContentPreview reads the file list inside one Nexus file and returns the
// paths of its files (no folders), slash-separated from the archive root. It
// sends no key. Nexus serves two shapes: a manifest with files[].file_path,
// and an older tree of children with type "file" or "directory".
func (c *Client) ContentPreview(ctx context.Context, link string) ([]string, error) {
	u, err := url.Parse(link)
	if err != nil || !c.previewAllowed(u) {
		return nil, userError("Nexus Mods gave a content list address PatchWire does not trust")
	}
	ctx, cancel := context.WithTimeout(ctx, c.requestTimeout())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("could not build the request to Nexus Mods")
	}
	req.Header.Set("Application-Name", "PatchWire")
	req.Header.Set("Application-Version", c.AppVersion)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, userError("Nexus Mods did not answer within 10 seconds")
		}
		if errors.Is(err, context.Canceled) {
			return nil, context.Canceled
		}
		return nil, errors.New("could not reach Nexus Mods. Check your connection")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, ErrNoPreview
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPreviewBytes+1))
	if err != nil || len(body) > maxPreviewBytes {
		return nil, userError("Nexus Mods sent a content list PatchWire could not read")
	}
	var v struct {
		Files []struct {
			Path string `json:"file_path"`
		} `json:"files"`
		Children []previewNode `json:"children"`
	}
	if err := json.Unmarshal(body, &v); err != nil || (v.Files == nil && v.Children == nil) {
		return nil, userError("Nexus Mods sent a content list PatchWire did not understand")
	}
	var out []string
	for _, f := range v.Files {
		if p := cleanPreviewPath(f.Path); p != "" {
			out = append(out, p)
		}
	}
	for _, n := range v.Children {
		out = n.flatten("", out)
	}
	sort.Strings(out)
	return out, nil
}

type previewNode struct {
	Name     string        `json:"name"`
	Type     string        `json:"type"`
	Children []previewNode `json:"children"`
}

func (n previewNode) flatten(dir string, out []string) []string {
	p := cleanPreviewPath(path.Join(dir, n.Name))
	if n.Type == "directory" {
		for _, ch := range n.Children {
			out = ch.flatten(p, out)
		}
		return out
	}
	if p != "" {
		out = append(out, p)
	}
	return out
}

func cleanPreviewPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimLeft(path.Clean("/"+p), "/")
	return p
}

var sha256RE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// scanDigest reads the sha256 at the end of a VirusTotal file link, which is
// how the files list publishes each archive's digest.
func scanDigest(link string) string {
	u, err := url.Parse(link)
	if err != nil || !strings.HasSuffix(strings.ToLower(u.Hostname()), "virustotal.com") {
		return ""
	}
	last := strings.ToLower(path.Base(u.Path))
	if !sha256RE.MatchString(last) {
		return ""
	}
	return last
}
