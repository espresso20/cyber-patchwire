package setup

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// KnownRedscript lists the redscript version known to work with a game
// version. To add a pair, add a line: the game version as the Info.plist
// writes it, then the redscript version that was tried with it. Add a pair
// only after a build on that game version has been checked in the game.
var KnownRedscript = map[string]string{
	"2.5.0": "1.0.2",
}

// LatestReleaseURL is the GitHub API address of the newest redscript release.
const LatestReleaseURL = "https://api.github.com/repos/jac3km4/redscript/releases/latest"

// releasePage is where a redscript release can be read about and downloaded.
const releasePage = "https://github.com/jac3km4/redscript/releases/tag/v"

// latestTimeout bounds the one request the check makes.
const latestTimeout = 5 * time.Second

// LatestFetcher returns the newest redscript version, without a leading v.
type LatestFetcher func() (string, error)

// GitHubLatest asks the GitHub API for the newest redscript release. It makes
// one unauthenticated request and gives up after five seconds.
func GitHubLatest(url string) LatestFetcher {
	return func() (string, error) {
		client := &http.Client{Timeout: latestTimeout}
		req, err := http.NewRequest(http.MethodGet, url, http.NoBody)
		if err != nil {
			return "", err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "PatchWire")
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
		}
		var body struct {
			TagName string `json:"tag_name"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return "", err
		}
		v := strings.TrimPrefix(strings.TrimSpace(body.TagName), "v")
		if _, ok := parseVersion(v); !ok {
			return "", fmt.Errorf("the release tag %q is not a version", body.TagName)
		}
		return v, nil
	}
}

// RedscriptCheck is the answer to "is my redscript right for this game?".
// Level is ok, warn or info. Release is the page of a newer release, "".
// CanInstall is true when the Install flow can put on the newer version,
// which is only the pinned release for this platform.
type RedscriptCheck struct {
	Installed  string
	Known      string // the version known to work with this game version, or ""
	Latest     string // the newest release when it could be read, or ""
	Level      string
	Message    string
	Release    string
	CanInstall bool
}

// CheckRedscript compares the installed redscript with the table and, when
// latest is not nil, with the newest release. A failed request is not an
// error: the table answers alone.
func CheckRedscript(gameVersion, installed string, latest LatestFetcher) RedscriptCheck {
	c := RedscriptCheck{Installed: installed, Known: KnownRedscript[gameVersion]}
	if latest != nil {
		if v, err := latest(); err == nil {
			c.Latest = v
		}
	}
	switch {
	case c.Latest != "" && installed != "" && newer(c.Latest, installed):
		c.Level = "warn"
		c.Message = fmt.Sprintf("redscript %s is available. You have %s.", c.Latest, installed)
		c.Release = releasePage + c.Latest
		c.CanInstall = c.Latest == PinnedRelease().Version
	case c.Latest != "" && installed == "":
		c.Level = "info"
		c.Message = fmt.Sprintf("PatchWire could not read your redscript version. The newest release is %s.", c.Latest)
		c.Release = releasePage + c.Latest
	case c.Known == "":
		c.Level = "info"
		c.Message = fmt.Sprintf("No redscript version is known for game %s yet. Build and try the game.", unknown(gameVersion))
	case installed == "":
		c.Level = "info"
		c.Message = fmt.Sprintf("Game %s is known to work with redscript %s. PatchWire has not seen your version yet. Build once to find out.", gameVersion, c.Known)
	case newer(c.Known, installed):
		c.Level = "warn"
		c.Message = fmt.Sprintf("Game %s is known to work with redscript %s. You have %s.", gameVersion, c.Known, installed)
		c.CanInstall = c.Known == PinnedRelease().Version
	default:
		c.Level = "ok"
		c.Message = "Your redscript is the newest known for this game version."
	}
	return c
}

func unknown(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}

// newer reports whether version a is higher than b. A version that does not
// parse is never newer.
func newer(a, b string) bool {
	x, okA := parseVersion(a)
	y, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
