// Package selfupdate asks GitHub whether a newer PatchWire release exists, and
// installs it after checking that it is Adam's signed and notarised build.
//
// The check sends one unauthenticated request to api.github.com. The install is
// app-only and lives in install.go and swap.go.
package selfupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

// Repo is the GitHub repository releases are published in.
const Repo = "espresso20/cyber-patchwire"

// DefaultAPI is the GitHub API address.
const DefaultAPI = "https://api.github.com"

// CheckInterval is the least time between two automatic checks.
const CheckInterval = 24 * time.Hour

// RequestTimeout bounds the one request a check makes.
const RequestTimeout = 5 * time.Second

const (
	maxResponse = 1 << 20 // the release JSON, bytes
	maxNotes    = 16 << 10
)

// ReleaseURL is the page of the release with this tag on GitHub. It is built
// here, never taken from the response.
func ReleaseURL(tag string) string {
	return "https://github.com/" + Repo + "/releases/tag/" + tag
}

// AssetName is the app zip a release must carry for tag.
func AssetName(tag string) string { return "PatchWire-" + tag + "-macos-arm64.zip" }

// Release is what the last successful check learned about the newest release.
type Release struct {
	Tag       string `json:"tag"`     // v1.2.3
	Version   string `json:"version"` // 1.2.3
	Notes     string `json:"notes"`   // plain text, never rendered as HTML
	Published string `json:"published,omitempty"`
	AssetName string `json:"asset_name,omitempty"`
	AssetURL  string `json:"asset_url,omitempty"` // empty when the release has no app zip
	AssetSize int64  `json:"asset_size,omitempty"`
}

// Cache is state/selfupdate.json.
type Cache struct {
	CheckedAt time.Time `json:"checked_at"`
	// Release is the newest release, nil when there is none or none could be
	// read (a 404, a pre-release, a tag that is not vX.Y.Z).
	Release *Release `json:"release,omitempty"`
	// NotFoundLogged is when the last "GitHub has no release information"
	// line went to the activity log. It keeps that line to one a day.
	NotFoundLogged time.Time `json:"not_found_logged,omitempty"`
}

// Status is what the page shows. It is worked out from the cache and the
// running version, so it needs no request.
type Status struct {
	Current string `json:"current"`
	// Dev is true for a build that is not a clean release. It never offers updates.
	Dev     bool   `json:"dev"`
	Checked string `json:"checked"` // RFC 3339, "" when never
	// Available is true when the cached release is newer than Current.
	Available  bool   `json:"available"`
	Tag        string `json:"tag"`
	Version    string `json:"version"`
	Notes      string `json:"notes"`
	Published  string `json:"published"`
	ReleaseURL string `json:"releaseUrl"`
	// AssetFound is false when the release has no app zip for this Mac.
	AssetFound bool  `json:"assetFound"`
	AssetSize  int64 `json:"assetSize"`
	// NoInfo is true when GitHub had nothing to say at the last check.
	NoInfo bool `json:"noInfo"`
}

// Service checks for releases and keeps the cache.
type Service struct {
	// Path is state/selfupdate.json.
	Path string
	// Log is the activity log. Empty means none.
	Log string
	// Current is the version of the running build: version.Version.
	Current string
	// Base replaces the GitHub API address. Only tests set it.
	Base string
	// Insecure lets tests talk to a plain HTTP server.
	Insecure bool
	HTTP     *http.Client
	Now      func() time.Time

	// mu guards the cache file. chk keeps two checks from running at once. A
	// check holds only chk while it waits for GitHub, so reading the status
	// never waits for the network.
	mu  sync.Mutex
	chk sync.Mutex
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) dev() bool {
	_, ok := version.Parse(s.Current)
	return !ok
}

func (s *Service) record(action, result string) {
	if s.Log != "" {
		_ = actionlog.Record(s.Log, action, result, nil)
	}
}

// LoadCache reads the cache file. A missing or damaged file gives an empty cache.
func LoadCache(path string) Cache {
	var c Cache
	data, err := os.ReadFile(path) //nolint:gosec // the tool's own state file
	if err != nil {
		return Cache{}
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return Cache{}
	}
	return c
}

func saveCache(path string, c Cache) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".selfupdate-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil { //nolint:gosec // a state file, not a secret
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (s *Service) load() Cache {
	s.mu.Lock()
	defer s.mu.Unlock()
	return LoadCache(s.Path)
}

func (s *Service) save(c Cache) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return saveCache(s.Path, c)
}

// Due says whether a start-up check should run: the switch is on, this is a
// release build, and the last answer from GitHub is a day old or missing.
func (s *Service) Due(enabled bool) bool {
	if !enabled || s.dev() {
		return false
	}
	c := s.load()
	return c.CheckedAt.IsZero() || s.now().Sub(c.CheckedAt) >= CheckInterval
}

// Status reads the cache. It makes no request.
func (s *Service) Status() Status { return s.status(s.load()) }

func (s *Service) status(c Cache) Status {
	st := Status{Current: s.Current, Dev: s.dev()}
	if !c.CheckedAt.IsZero() {
		st.Checked = c.CheckedAt.Format(time.RFC3339)
	}
	if st.Dev {
		return st
	}
	r := c.Release
	if r == nil {
		st.NoInfo = !c.CheckedAt.IsZero()
		return st
	}
	cur, _ := version.Parse(s.Current)
	rel, ok := version.Parse(r.Version)
	if !ok || rel.Compare(cur) <= 0 {
		return st
	}
	st.Available = true
	st.Tag, st.Version, st.Notes, st.Published = r.Tag, r.Version, r.Notes, r.Published
	st.ReleaseURL = ReleaseURL(r.Tag)
	st.AssetFound = r.AssetURL != ""
	st.AssetSize = r.AssetSize
	return st
}

// CachedRelease is the newest cached release, nil when there is none.
func (s *Service) CachedRelease() *Release { return s.load().Release }

// userError is an error whose text is already a sentence for the player.
type userError string

func (e userError) Error() string { return string(e) }

type apiAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	State              string `json:"state"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type apiRelease struct {
	TagName     string     `json:"tag_name"`
	Body        string     `json:"body"`
	Draft       bool       `json:"draft"`
	Prerelease  bool       `json:"prerelease"`
	PublishedAt string     `json:"published_at"`
	Assets      []apiAsset `json:"assets"`
}

func (s *Service) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: RequestTimeout, CheckRedirect: s.redirects}
}

// redirects follows a redirect only to HTTPS.
func (s *Service) redirects(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "https" && !s.Insecure {
		return errors.New("a redirect to a page that is not HTTPS")
	}
	return nil
}

// Check asks GitHub for the latest release and updates the cache. Development
// builds make no request. A 404 is not an error: it means there is no release
// information, and it counts as a check so it is not asked again for a day.
// Any other failure returns a sentence and leaves the cache and its time as they were.
func (s *Service) Check(ctx context.Context) (Status, error) {
	s.chk.Lock()
	defer s.chk.Unlock()
	cache := s.load()
	if s.dev() {
		return s.status(cache), nil
	}
	base := DefaultAPI
	if s.Base != "" {
		base = strings.TrimRight(s.Base, "/")
	}
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/repos/"+Repo+"/releases/latest", http.NoBody)
	if err != nil {
		return s.status(cache), userError("could not build the request to GitHub")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "PatchWire/"+s.Current)
	resp, err := s.client().Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return s.status(cache), context.Canceled
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return s.status(cache), userError("GitHub did not answer within 5 seconds")
		}
		return s.status(cache), userError("could not reach GitHub. Check your connection")
	}
	defer func() { _ = resp.Body.Close() }()
	now := s.now()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		// A private repository, or no release yet.
		cache.CheckedAt, cache.Release = now, nil
		if cache.NotFoundLogged.IsZero() || now.Sub(cache.NotFoundLogged) >= CheckInterval {
			s.record("update-check", "GitHub has no release information for PatchWire")
			cache.NotFoundLogged = now
		}
		if err := s.save(cache); err != nil {
			return s.status(cache), err
		}
		return s.status(cache), nil
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return s.status(cache), userError("GitHub is limiting requests from this connection. Try again later")
	case resp.StatusCode != http.StatusOK:
		return s.status(cache), userError(fmt.Sprintf("GitHub answered with an error (%d)", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return s.status(cache), userError("the answer from GitHub was cut off")
	}
	if len(body) > maxResponse {
		return s.status(cache), userError("the answer from GitHub was larger than expected")
	}
	var rel apiRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return s.status(cache), userError("GitHub sent an answer PatchWire could not read")
	}
	prev := cache.Release
	cache.CheckedAt, cache.Release = now, s.pick(rel)
	if err := s.save(cache); err != nil {
		return s.status(cache), err
	}
	st := s.status(cache)
	if st.Available && (prev == nil || prev.Tag != st.Tag) {
		s.record("update-check", "PatchWire "+st.Version+" is available")
	}
	return st, nil
}

// pick turns the answer into a Release, or nil when it is not one to offer: a
// draft, a pre-release, or a tag that is not exactly vX.Y.Z.
func (s *Service) pick(rel apiRelease) *Release {
	if rel.Draft || rel.Prerelease {
		return nil
	}
	v, ok := version.ParseTag(rel.TagName)
	if !ok {
		return nil
	}
	r := &Release{Tag: rel.TagName, Version: v.String(), Notes: cleanNotes(rel.Body)}
	if t, err := time.Parse(time.RFC3339, rel.PublishedAt); err == nil {
		r.Published = t.UTC().Format(time.RFC3339)
	}
	want := AssetName(r.Tag)
	for _, a := range rel.Assets {
		if a.Name != want || (a.State != "" && a.State != "uploaded") {
			continue
		}
		url := a.BrowserDownloadURL
		if !strings.HasPrefix(url, "https://") && (!s.Insecure || !strings.HasPrefix(url, "http://")) {
			continue
		}
		r.AssetName, r.AssetURL, r.AssetSize = a.Name, a.BrowserDownloadURL, a.Size
		break
	}
	return r
}

// cleanNotes keeps the release notes as plain text: line breaks stay, other
// control characters go, and the text is cut at 16 KB.
func cleanNotes(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	var b strings.Builder
	for _, r := range s {
		if r == '\n' || r == '\t' || (r >= ' ' && r != 0x7f && r != utf8.RuneError) {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > maxNotes {
		out = out[:maxNotes]
		for !utf8.ValidString(out) {
			out = out[:len(out)-1]
		}
		out = strings.TrimSpace(out) + "\n…"
	}
	return out
}

// ErrNoUpdate is returned when an install is asked for and no newer release is cached.
var ErrNoUpdate = errors.New("there is no update to install")

// NewService is the Service for p's state folder and activity log, for the
// running build whose version is current.
func NewService(p config.Paths, current string) *Service {
	return &Service{Path: filepath.Join(p.StateDir, "selfupdate.json"), Log: p.ToolLog, Current: current}
}
