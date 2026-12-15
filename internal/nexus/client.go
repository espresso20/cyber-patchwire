// Package nexus talks to the Nexus Mods API: it checks downloaded mods for new
// versions, searches and lists mods, reads a mod's files and requirements, and
// downloads a file for a Premium account. v1 requests carry the personal API
// key in the apikey header; searches (v2 GraphQL) and downloads from the CDN
// carry no key. The key is read from a keychain.Store for each run, never put
// in an error or a log.
package nexus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultBase is the Nexus Mods API.
const DefaultBase = "https://api.nexusmods.com"

// Game is the Nexus game domain for Cyberpunk 2077.
const Game = "cyberpunk2077"

// RequestTimeout bounds one request.
const RequestTimeout = 10 * time.Second

// MinDailyRemaining is the daily request count below which a run stops.
const MinDailyRemaining = 100

// Errors the page and the CLI show as plain sentences.
var (
	ErrBadKey      = userError("Nexus Mods did not accept that key. Copy it again from your API keys page and try again")
	ErrRateLimited = userError("Nexus Mods says PatchWire has made too many requests. Try again later")
	ErrNoKey       = errors.New("no Nexus key is stored")
	ErrNotFound    = userError("Nexus Mods has no mod with that id")
	// ErrNoPreview means Nexus has no content list for a file.
	ErrNoPreview = userError("Nexus Mods has no content list for this file")
)

// userError is an error whose text is a sentence for the player, so it keeps
// its capital and full stop style.
func userError(msg string) error { return errors.New(msg) }

// Client talks to the Nexus Mods API. Base and HTTP may be replaced in tests.
type Client struct {
	Base       string
	HTTP       *http.Client
	AppVersion string
	// Timeout bounds one request. Zero means RequestTimeout.
	Timeout time.Duration
	// GameDomain and GameNumber pick the game on Nexus: its domain name
	// (v1 API, links) and its number (v2 API). Empty and zero mean Cyberpunk 2077.
	GameDomain string
	GameNumber int
	// Now is the clock for lists of recent mods. Nil means time.Now.
	Now func() time.Time
}

func (c *Client) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

func (c *Client) game() string {
	if c.GameDomain == "" {
		return Game
	}
	return c.GameDomain
}

func (c *Client) gameNumber() int {
	if c.GameNumber == 0 {
		return GameID
	}
	return c.GameNumber
}

// Account is what the key check reports. The key is not part of it.
type Account struct {
	Name    string `json:"name"`
	Premium bool   `json:"premium"`
}

// ModInfo is the part of a mod's record that update checks use.
type ModInfo struct {
	// Name is the mod's title on Nexus.
	Name    string
	Version string
	// Updated is updated_timestamp, Unix seconds.
	Updated int64
	// DailyRemaining is X-RL-Daily-Remaining, -1 when the header is absent.
	DailyRemaining int
}

func (c *Client) base() string {
	if c.Base == "" {
		return DefaultBase
	}
	return strings.TrimRight(c.Base, "/")
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{
		// A redirect would carry the apikey header to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (c *Client) requestTimeout() time.Duration {
	if c.Timeout == 0 {
		return RequestTimeout
	}
	return c.Timeout
}

func (c *Client) get(ctx context.Context, path, key string) (*http.Response, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.requestTimeout())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+path, nil)
	if err != nil {
		return nil, nil, errors.New("could not build the request to Nexus Mods")
	}
	req.Header.Set("apikey", key)
	req.Header.Set("Application-Name", "PatchWire")
	req.Header.Set("Application-Version", c.AppVersion)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		// err can quote the URL but never the header; say it in our own words.
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, nil, userError("Nexus Mods did not answer within 10 seconds")
		}
		if errors.Is(err, context.Canceled) {
			return nil, nil, context.Canceled
		}
		return nil, nil, errors.New("could not reach Nexus Mods. Check your connection")
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, nil, userError("Nexus Mods sent an answer PatchWire could not read")
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp, body, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return resp, nil, ErrBadKey
	case http.StatusNotFound:
		return resp, nil, ErrNotFound
	case http.StatusTooManyRequests:
		return resp, nil, ErrRateLimited
	}
	return resp, nil, userError(fmt.Sprintf("Nexus Mods answered with status %d", resp.StatusCode))
}

// Validate checks key and returns the account it belongs to.
func (c *Client) Validate(ctx context.Context, key string) (Account, error) {
	_, body, err := c.get(ctx, "/v1/users/validate.json", key)
	if err != nil {
		return Account{}, err
	}
	// The answer also holds the key and an email. Only these two fields are read.
	var v struct {
		Name      string `json:"name"`
		IsPremium bool   `json:"is_premium"`
	}
	if err := json.Unmarshal(body, &v); err != nil || v.Name == "" {
		return Account{}, userError("Nexus Mods sent an answer PatchWire did not understand")
	}
	return Account{Name: v.Name, Premium: v.IsPremium}, nil
}

// Mod reads one mod's current version.
func (c *Client) Mod(ctx context.Context, key string, id int) (ModInfo, error) {
	resp, body, err := c.get(ctx, "/v1/games/"+c.game()+"/mods/"+strconv.Itoa(id)+".json", key)
	if err != nil {
		return ModInfo{DailyRemaining: remaining(resp)}, err
	}
	var v struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Updated int64  `json:"updated_timestamp"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return ModInfo{}, userError("Nexus Mods sent an answer PatchWire did not understand")
	}
	return ModInfo{Name: v.Name, Version: v.Version, Updated: v.Updated, DailyRemaining: remaining(resp)}, nil
}

func remaining(resp *http.Response) int {
	if resp == nil {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("X-RL-Daily-Remaining")))
	if err != nil {
		return -1
	}
	return n
}
