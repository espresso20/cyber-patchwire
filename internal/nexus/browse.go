package nexus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

// Lists are the v1 mod lists Browse can read, by the name the CLI uses.
var Lists = map[string]string{
	"trending": "trending",
	"latest":   "latest_added",
	"updated":  "latest_updated",
}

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

// List reads one of the v1 mod lists (Lists values). Unpublished and hidden
// mods are left out.
func (c *Client) List(ctx context.Context, key, list string) ([]ModSummary, error) {
	_, body, err := c.get(ctx, "/v1/games/"+c.game()+"/mods/"+list+".json", key)
	if err != nil {
		return nil, err
	}
	var v []struct {
		ModID        int    `json:"mod_id"`
		Name         string `json:"name"`
		Summary      string `json:"summary"`
		Author       string `json:"author"`
		Version      string `json:"version"`
		Picture      string `json:"picture_url"`
		Endorsements int    `json:"endorsement_count"`
		Downloads    int    `json:"mod_downloads"`
		Updated      int64  `json:"updated_timestamp"`
		Adult        bool   `json:"contains_adult_content"`
		Available    bool   `json:"available"`
		Status       string `json:"status"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, userError("Nexus Mods sent an answer PatchWire did not understand")
	}
	out := []ModSummary{}
	for _, m := range v {
		if !m.Available || m.Status != "published" || m.ModID <= 0 {
			continue
		}
		out = append(out, ModSummary{
			ID: m.ModID, Name: m.Name, Summary: plain(m.Summary), Author: m.Author, Version: m.Version,
			PictureURL: m.Picture, Endorsements: m.Endorsements, Downloads: m.Downloads,
			Updated: time.Unix(m.Updated, 0).UTC(), Adult: m.Adult, Framework: c.framework(m.ModID),
		})
	}
	return out, nil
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
	if count <= 0 || count > MaxSearchResults {
		count = MaxSearchResults
	}
	type value struct {
		Value string `json:"value"`
		Op    string `json:"op"`
	}
	names := make([]value, len(words))
	for i, w := range words {
		names[i] = value{Value: w, Op: "EQUALS"}
	}
	vars := map[string]any{
		"filter": map[string]any{
			"gameDomainName": []value{{Value: c.game(), Op: "EQUALS"}},
			"nameStemmed":    names,
			"op":             "AND",
		},
		"sort":  []map[string]any{{sort: map[string]string{"direction": "DESC"}}},
		"count": count,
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
