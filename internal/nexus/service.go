package nexus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/keychain"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// CheckInterval is how often the automatic check runs.
const CheckInterval = 24 * time.Hour

// Installed is a downloaded mod that has a Nexus id.
type Installed struct {
	ID      string // PatchWire's id for the mod
	NexusID int
	Title   string
	Version string
}

// InstalledFrom lists the downloaded mods in cat that have a Nexus id.
func InstalledFrom(cat mods.Catalog) []Installed {
	var out []Installed
	for _, m := range cat.Mods {
		if m.Downloaded && m.Download != nil && m.Download.NexusID != 0 {
			out = append(out, Installed{ID: m.Name, NexusID: m.Download.NexusID, Title: m.Title, Version: m.Download.Version})
		}
	}
	return out
}

// Entry is what the last check learned about one mod.
type Entry struct {
	NexusID int       `json:"nexus_id"`
	Latest  string    `json:"latest"`
	Updated int64     `json:"updated_timestamp,omitempty"`
	Checked time.Time `json:"checked"`
}

// Cache is state/nexus-updates.json. It holds no key.
type Cache struct {
	CheckedAt time.Time        `json:"checked_at"`
	Account   *Account         `json:"account,omitempty"`
	Mods      map[string]Entry `json:"mods"`
}

// Update is a newer version on Nexus.
type Update struct {
	Version string `json:"version"`
	NexusID int    `json:"nexus_id"`
}

// Status is what the Settings screen and `nexus status` show.
type Status struct {
	HasKey      bool
	Account     *Account
	LastChecked time.Time
	// KeyError is set when the Keychain could not be read.
	KeyError string
}

// Result is the outcome of one check run.
type Result struct {
	Checked int
	Updates int
	// Failed counts mods whose request did not work.
	Failed int
	// Stopped is a plain sentence when the run ended early.
	Stopped string
}

// Service is the Nexus features over a keychain and a cache file.
type Service struct {
	Keys      keychain.Store
	Client    *Client
	CachePath string
	// Log is the activity log. Entries never hold the key or the account.
	Log string
	Now func() time.Time
	mu  sync.Mutex
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// NewService is the Service for p's state folder, over keys. appVersion goes in
// the Application-Version header.
func NewService(p config.Paths, keys keychain.Store, appVersion string) *Service {
	return &Service{
		Keys: keys, Client: &Client{AppVersion: appVersion},
		CachePath: filepath.Join(p.StateDir, "nexus-updates.json"), Log: p.ToolLog,
	}
}

func (s *Service) record(action, result string) {
	if s.Log != "" {
		_ = actionlog.Record(s.Log, action, result, nil)
	}
}

// LoadCache reads the cache file. A missing file gives an empty cache.
func LoadCache(path string) (Cache, error) {
	c := Cache{Mods: map[string]Entry{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return Cache{Mods: map[string]Entry{}}, nil // a damaged cache is just empty
	}
	if c.Mods == nil {
		c.Mods = map[string]Entry{}
	}
	return c, nil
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
	tmp, err := os.CreateTemp(filepath.Dir(path), ".nexus-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(buf.Bytes())
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(name, path)
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}

func (s *Service) key() (string, error) {
	k, err := s.Keys.Get()
	if errors.Is(err, keychain.ErrNotFound) {
		return "", ErrNoKey
	}
	if err != nil {
		return "", err
	}
	return k, nil
}

// Status reports whether a key is stored, who it belongs to and when mods
// were last checked. It makes no request.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	var st Status
	if ok, err := s.Keys.Exists(); err != nil {
		st.KeyError = err.Error()
	} else {
		st.HasKey = ok
	}
	if c, err := LoadCache(s.CachePath); err == nil && st.HasKey {
		st.Account, st.LastChecked = c.Account, c.CheckedAt
	}
	return st
}

// SaveKey checks key with Nexus Mods and stores it only when it is accepted.
func (s *Service) SaveKey(ctx context.Context, key string) (Account, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Account{}, errors.New("paste your Nexus key first")
	}
	acct, err := s.Client.Validate(ctx, key)
	if err != nil {
		return Account{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Keys.Set(key); err != nil {
		return Account{}, err
	}
	s.record("nexus key save", "ok")
	c, _ := LoadCache(s.CachePath)
	c.Account = &acct
	if err := saveCache(s.CachePath, c); err != nil {
		return acct, err
	}
	return acct, nil
}

// RemoveKey deletes the key from the Keychain and forgets the account and the
// results of earlier checks.
func (s *Service) RemoveKey() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Keys.Delete(); err != nil {
		return err
	}
	s.record("nexus key remove", "ok")
	if err := os.Remove(s.CachePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Due says whether the automatic check should run now.
func (s *Service) Due(autoCheck bool) bool {
	if !autoCheck {
		return false
	}
	st := s.Status()
	if !st.HasKey {
		return false
	}
	return st.LastChecked.IsZero() || s.now().Sub(st.LastChecked) >= CheckInterval
}

// Updates lists the mods whose cached Nexus version is newer than the
// installed one. It reads the cache and makes no request. Without a key it
// returns nothing.
func (s *Service) Updates(installed []Installed) map[string]Update {
	out := map[string]Update{}
	if !s.Status().HasKey {
		return out
	}
	c, err := LoadCache(s.CachePath)
	if err != nil {
		return out
	}
	for _, m := range installed {
		e, ok := c.Mods[m.ID]
		if ok && e.NexusID == m.NexusID && IsNewer(m.Version, e.Latest) {
			out[m.ID] = Update{Version: Normalize(e.Latest), NexusID: m.NexusID}
		}
	}
	return out
}

// Check asks Nexus Mods about each installed mod, one at a time, and caches
// the answers. With no key it does nothing and returns ErrNoKey.
func (s *Service) Check(ctx context.Context, installed []Installed) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var res Result
	key, err := s.key()
	if err != nil {
		return res, err
	}
	c, _ := LoadCache(s.CachePath)
	installed = append([]Installed(nil), installed...)
	sort.Slice(installed, func(i, j int) bool { return installed[i].ID < installed[j].ID })
	next := map[string]Entry{}
	for _, m := range installed { // keep what is known for mods not reached this time
		if e, ok := c.Mods[m.ID]; ok && e.NexusID == m.NexusID {
			next[m.ID] = e
		}
	}
	for _, m := range installed {
		if ctx.Err() != nil {
			res.Stopped = "The check was cancelled."
			break
		}
		info, err := s.Client.Mod(ctx, key, m.NexusID)
		switch {
		case errors.Is(err, ErrBadKey):
			return res, err
		case errors.Is(err, ErrRateLimited):
			res.Stopped = ErrRateLimited.Error() + "."
		case err != nil:
			res.Failed++
		default:
			res.Checked++
			next[m.ID] = Entry{NexusID: m.NexusID, Latest: Normalize(info.Version), Updated: info.Updated, Checked: s.now()}
			if IsNewer(m.Version, info.Version) {
				res.Updates++
			}
		}
		if res.Stopped != "" {
			break
		}
		if info.DailyRemaining >= 0 && info.DailyRemaining < MinDailyRemaining {
			res.Stopped = fmt.Sprintf("Nexus Mods has %d requests left for today, so PatchWire stopped. It tries again tomorrow.", info.DailyRemaining)
			break
		}
	}
	c.Mods = next
	if (res.Checked > 0 || res.Failed == 0) && ctx.Err() == nil {
		c.CheckedAt = s.now()
	}
	if err := saveCache(s.CachePath, c); err != nil {
		return res, err
	}
	s.record(fmt.Sprintf("nexus check %d mods, %d updates, %d failed", res.Checked, res.Updates, res.Failed), "ok")
	return res, nil
}
