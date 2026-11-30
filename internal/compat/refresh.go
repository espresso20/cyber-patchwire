package compat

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
	"sync"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/selfupdate"
)

// DefaultURL is the list in the repository.
const DefaultURL = "https://raw.githubusercontent.com/" + selfupdate.Repo + "/main/compat/mods.json"

// CheckInterval is the least time between two refreshes, and RequestTimeout
// bounds the one request a refresh makes.
const (
	CheckInterval  = 24 * time.Hour
	RequestTimeout = 5 * time.Second
)

// Cache is state/compat.json.
type Cache struct {
	// CheckedAt is when GitHub last answered, with a list or with a 404.
	CheckedAt time.Time `json:"checked_at"`
	// List is the last good download, nil when there is none.
	List *List `json:"list,omitempty"`
}

// LoadCache reads the cache. A missing or damaged file, or a list that fails
// the checks, gives an empty cache.
func LoadCache(path string) Cache {
	data, err := os.ReadFile(path) //nolint:gosec // the tool's own state file
	if err != nil {
		return Cache{}
	}
	var c Cache
	if err := json.Unmarshal(data, &c); err != nil {
		return Cache{}
	}
	if c.List != nil && Validate(*c.List) != nil {
		c.List = nil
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
	tmp, err := os.CreateTemp(filepath.Dir(path), ".compat-*.tmp")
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

// Service reads the list and refreshes it.
type Service struct {
	// Path is state/compat.json.
	Path string
	// Log is the activity log. Empty means none.
	Log string
	// URL replaces DefaultURL. Only tests set it.
	URL string
	// Insecure lets tests talk to a plain HTTP server.
	Insecure bool
	HTTP     *http.Client
	Now      func() time.Time
	// Embedded replaces the list built into the program. Only tests set it.
	Embedded *List
	// Offline makes the service read only: Due is always false and Refresh
	// makes no request. A program that never set up the network is offline.
	Offline bool

	mu  sync.Mutex // the cache file
	chk sync.Mutex // one refresh at a time
}

// NewService is the Service for p's state folder and activity log.
func NewService(p config.Paths) *Service {
	return &Service{Path: filepath.Join(p.StateDir, "compat.json"), Log: p.ToolLog}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) record(action, result string) {
	if s.Log != "" {
		_ = actionlog.Record(s.Log, action, result, nil)
	}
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

func (s *Service) embedded() List {
	if s.Embedded != nil {
		return *s.Embedded
	}
	return Embedded()
}

// List is the list in force: the downloaded copy when its updated date is
// newer than the one built in, otherwise the built-in one. It makes no request.
func (s *Service) List() List { return Newest(s.embedded(), s.load().List) }

// Checked is when GitHub last answered, the zero time when never.
func (s *Service) Checked() time.Time { return s.load().CheckedAt }

// Due says whether a start-up refresh should run: the switch is on and the
// last answer from GitHub is a day old or missing.
func (s *Service) Due(enabled bool) bool {
	if !enabled || s.Offline {
		return false
	}
	c := s.load()
	return c.CheckedAt.IsZero() || s.now().Sub(c.CheckedAt) >= CheckInterval
}

type userError string

func (e userError) Error() string { return string(e) }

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

// Refresh downloads the list from the repository and keeps it in the cache.
// It makes one request, waits at most 5 seconds, and reads at most 1 MB. A 404
// is not an error: the repository may be private, and it counts as an answer so
// it is not asked again for a day. A list that fails the checks is thrown away.
// Any other failure returns a sentence and leaves the cache as it was. It does
// not look at the 24-hour limit; Due does.
func (s *Service) Refresh(ctx context.Context) (List, error) {
	if s.Offline {
		return s.List(), userError("downloading the list is not available here")
	}
	s.chk.Lock()
	defer s.chk.Unlock()
	cache := s.load()
	target := s.URL
	if target == "" {
		target = DefaultURL
	}
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return s.List(), userError("could not build the request to GitHub")
	}
	req.Header.Set("User-Agent", "PatchWire")
	resp, err := s.client().Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return s.List(), context.Canceled
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return s.List(), userError("GitHub did not answer within 5 seconds")
		}
		return s.List(), userError("could not reach GitHub")
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		cache.CheckedAt = s.now()
		if err := s.save(cache); err != nil {
			return s.List(), err
		}
		return s.List(), nil
	case resp.StatusCode != http.StatusOK:
		return s.List(), userError(fmt.Sprintf("GitHub answered with an error (%d)", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return s.List(), userError("the answer from GitHub was cut off")
	}
	if len(body) > MaxBytes {
		return s.List(), userError("the list from GitHub was larger than expected")
	}
	list, err := Parse(body, false)
	if err != nil {
		return s.List(), userError("GitHub sent a list PatchWire could not read")
	}
	before := Newest(s.embedded(), cache.List)
	cache.CheckedAt, cache.List = s.now(), &list
	if err := s.save(cache); err != nil {
		return s.List(), err
	}
	now := s.List()
	if now.Updated != before.Updated {
		s.record("compat-refresh", "works-on-Mac list updated to "+now.Updated)
	}
	return now, nil
}
