package nexus

import (
	"bytes"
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

// GameID is Nexus's number for Cyberpunk 2077, which the GraphQL API uses
// where the v1 API uses the Game domain name. Other games set
// Client.GameDomain and Client.GameNumber.
const GameID = 3333

// MaxSearchResults is the most mods one search or list returns.
const MaxSearchResults = 50

// ListSize is how many mods one list asks Nexus for.
const ListSize = 40

// ListSpec is one mod list: the mods sorted by Sort (a Sorts value), only
// those added in the last Days days when Days is above 0.
type ListSpec struct {
	Sort string
	Days int
}

// Lists are the mod lists Browse can read, by the name the CLI uses. The v1
// trending and latest lists hold only ten mods, so these use the search API.
var Lists = map[string]ListSpec{
	"trending": {Sort: "endorsements", Days: 30},
	"popular":  {Sort: "endorsements"},
	"latest":   {Sort: "createdAt"},
	"updated":  {Sort: "updatedAt"},
}

// ListNames is every Lists name, in the order to offer them.
var ListNames = []string{"trending", "popular", "latest", "updated"}

// Sorts are the orders Search accepts, by the name the CLI uses.
var Sorts = map[string]string{
	"relevance":    "relevance",
	"endorsements": "endorsements",
	"downloads":    "downloads",
	"updated":      "updatedAt",
	"new":          "createdAt",
}

// Frameworks maps the Nexus mod id of each framework PatchWire installs from
// GitHub to its framework name (see internal/frameworks).
var Frameworks = map[int]string{
	107:  "cet",
	2380: "red4ext",
	1511: "redscript",
	4198: "archivexl",
	4197: "tweakxl",
	7780: "codeware",
	4885: "mod_settings",
}

// ModSummary is one mod in a list or search result.
type ModSummary struct {
	ID           int       `json:"id"`
	Name         string    `json:"name"`
	Summary      string    `json:"summary"`
	Author       string    `json:"author"`
	Version      string    `json:"version"`
	Category     string    `json:"category,omitempty"`
	PictureURL   string    `json:"pictureUrl,omitempty"`
	Endorsements int       `json:"endorsements"`
	Downloads    int       `json:"downloads"`
	Updated      time.Time `json:"updated"`
	Adult        bool      `json:"adult"`
	// Framework is set when the mod is one PatchWire installs itself.
	Framework string `json:"framework,omitempty"`
}

// Requirement is one Nexus mod that a mod lists as needed.
type Requirement struct {
	ModID int    `json:"modId"` // 0 for a requirement outside Nexus
	Name  string `json:"name"`
	Notes string `json:"notes,omitempty"`
	URL   string `json:"url,omitempty"` // set for a requirement outside Nexus
	// Framework is set when PatchWire installs this requirement itself.
	Framework string `json:"framework,omitempty"`
	// OtherGame is set when the requirement is a mod for another game.
	OtherGame bool `json:"otherGame,omitempty"`
}

// List reads the list called name (a Lists key): count mods at most, at most
// MaxSearchResults. It needs no key.
func (c *Client) List(ctx context.Context, name string, count int) ([]ModSummary, error) {
	spec, ok := Lists[name]
	if !ok {
		return nil, fmt.Errorf("no list called %q. Use %s", name, strings.Join(ListNames, ", "))
	}
	filter := map[string]any{"gameDomainName": []map[string]string{{"value": c.game(), "op": "EQUALS"}}}
	if spec.Days > 0 {
		since := c.now().Add(-time.Duration(spec.Days) * 24 * time.Hour).Unix()
		filter["createdAt"] = []map[string]string{{"value": strconv.FormatInt(since, 10), "op": "GTE"}}
	}
	mods, _, err := c.mods(ctx, filter, spec.Sort, count)
	return mods, err
}

const searchQuery = `query($filter: ModsFilter, $sort: [ModsSort!], $count: Int) {
  mods(filter: $filter, sort: $sort, count: $count) {
    totalCount
    nodes { modId name summary author version endorsements downloads updatedAt pictureUrl adultContent modCategory { name } }
  }
}`

// Search finds mods of the client's game whose name holds every word of query
// (word stems, so "filter" also finds "Filters"). sort is a Sorts value. It
// returns at most count mods and the total number that matched.
func (c *Client) Search(ctx context.Context, query, sort string, count int) ([]ModSummary, int, error) {
	words := strings.Fields(query)
	if len(words) == 0 {
		return nil, 0, userError("Type something to search for")
	}
	type value struct {
		Value string `json:"value"`
		Op    string `json:"op"`
	}
	names := make([]value, len(words))
	for i, w := range words {
		names[i] = value{Value: w, Op: "EQUALS"}
	}
	filter := map[string]any{
		"gameDomainName": []value{{Value: c.game(), Op: "EQUALS"}},
		"nameStemmed":    names,
		"op":             "AND",
	}
	return c.mods(ctx, filter, sort, count)
}

// mods runs the mods query: the matches of filter sorted by sort (descending),
// count at most, and the total number that matched.
func (c *Client) mods(ctx context.Context, filter map[string]any, sort string, count int) ([]ModSummary, int, error) {
	if count <= 0 || count > MaxSearchResults {
		count = MaxSearchResults
	}
	vars := map[string]any{
		"filter": filter,
		"sort":   []map[string]any{{sort: map[string]string{"direction": "DESC"}}},
		"count":  count,
	}
	var v struct {
		Mods struct {
			TotalCount int `json:"totalCount"`
			Nodes      []struct {
				ModID        int    `json:"modId"`
				Name         string `json:"name"`
				Summary      string `json:"summary"`
				Author       string `json:"author"`
				Version      string `json:"version"`
				Endorsements int    `json:"endorsements"`
				Downloads    int    `json:"downloads"`
				UpdatedAt    string `json:"updatedAt"`
				PictureURL   string `json:"pictureUrl"`
				Adult        bool   `json:"adultContent"`
				Category     *struct {
					Name string `json:"name"`
				} `json:"modCategory"`
			} `json:"nodes"`
		} `json:"mods"`
	}
	if err := c.graphql(ctx, searchQuery, vars, &v); err != nil {
		return nil, 0, err
	}
	out := []ModSummary{}
	for _, m := range v.Mods.Nodes {
		s := ModSummary{
			ID: m.ModID, Name: m.Name, Summary: plain(m.Summary), Author: m.Author, Version: m.Version,
			Endorsements: m.Endorsements, Downloads: m.Downloads, PictureURL: m.PictureURL,
			Adult: m.Adult, Framework: c.framework(m.ModID),
		}
		if m.Category != nil {
			s.Category = m.Category.Name
		}
		if t, err := time.Parse(time.RFC3339, m.UpdatedAt); err == nil {
			s.Updated = t.UTC()
		}
		out = append(out, s)
	}
	return out, v.Mods.TotalCount, nil
}

const requirementsQuery = `query($ids: [CompositeIdInput!]!) {
  legacyMods(ids: $ids) {
    nodes { modRequirements { nexusRequirements { nodes { modId modName gameId url notes externalRequirement } } } }
  }
}`

// Requirements lists the mods that mod id says it needs on its Nexus page.
func (c *Client) Requirements(ctx context.Context, id int) ([]Requirement, error) {
	vars := map[string]any{"ids": []map[string]int{{"gameId": c.gameNumber(), "modId": id}}}
	var v struct {
		LegacyMods struct {
			Nodes []struct {
				ModRequirements struct {
					NexusRequirements struct {
						Nodes []struct {
							ModID    string `json:"modId"`
							ModName  string `json:"modName"`
							GameID   string `json:"gameId"`
							URL      string `json:"url"`
							Notes    string `json:"notes"`
							External bool   `json:"externalRequirement"`
						} `json:"nodes"`
					} `json:"nexusRequirements"`
				} `json:"modRequirements"`
			} `json:"nodes"`
		} `json:"legacyMods"`
	}
	if err := c.graphql(ctx, requirementsQuery, vars, &v); err != nil {
		return nil, err
	}
	out := []Requirement{}
	for _, n := range v.LegacyMods.Nodes {
		for _, r := range n.ModRequirements.NexusRequirements.Nodes {
			req := Requirement{Name: r.ModName, Notes: strings.TrimSpace(r.Notes)}
			if r.External {
				req.URL = r.URL
			} else {
				req.ModID, _ = strconv.Atoi(r.ModID)
				req.OtherGame = r.GameID != "" && r.GameID != strconv.Itoa(c.gameNumber())
				if !req.OtherGame && c.game() == Game {
					req.Framework = Frameworks[req.ModID]
				}
			}
			out = append(out, req)
		}
	}
	return out, nil
}

// graphql posts one query to the v2 API and decodes its data into out. It
// sends no key: search and requirements are public.
func (c *Client) graphql(ctx context.Context, query string, vars map[string]any, out any) error {
	payload, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return errors.New("could not build the request to Nexus Mods")
	}
	ctx, cancel := context.WithTimeout(ctx, c.requestTimeout())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/v2/graphql", bytes.NewReader(payload))
	if err != nil {
		return errors.New("could not build the request to Nexus Mods")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Application-Name", "PatchWire")
	req.Header.Set("Application-Version", c.AppVersion)
	resp, err := c.http().Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return userError("Nexus Mods did not answer within 10 seconds")
		}
		if errors.Is(err, context.Canceled) {
			return context.Canceled
		}
		return errors.New("could not reach Nexus Mods. Check your connection")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return userError("Nexus Mods search is not answering right now. Try again later")
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Data) == 0 || string(env.Data) == "null" {
		if len(env.Errors) > 0 {
			return userError("Nexus Mods refused the search: " + env.Errors[0].Message)
		}
		return userError("Nexus Mods sent an answer PatchWire did not understand")
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return userError("Nexus Mods sent an answer PatchWire did not understand")
	}
	return nil
}

// framework names the PatchWire framework behind a Nexus mod id, for
// Cyberpunk 2077 only.
func (c *Client) framework(id int) string {
	if c.game() != Game {
		return ""
	}
	return Frameworks[id]
}

// plain turns a Nexus summary into one line of text: Nexus summaries can hold
// <br /> tags and HTML entities.
func plain(s string) string {
	r := strings.NewReplacer("<br />", " ", "<br/>", " ", "<br>", " ", "&amp;", "&", "&quot;", `"`, "&#39;", "'", "&lt;", "<", "&gt;", ">", "\r", " ", "\n", " ")
	return strings.Join(strings.Fields(r.Replace(s)), " ")
}
