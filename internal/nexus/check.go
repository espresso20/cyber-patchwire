package nexus

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/importer"
)

// MaxCheckFiles is the most files one mod check reads previews for.
const MaxCheckFiles = 10

// ErrNoKeyToCheck is what CheckMod returns when no key is stored.
var ErrNoKeyToCheck = userError("Add your Nexus API key in Settings to check a mod's files.")

// Verdict states for one file.
const (
	StateWorks   = "works"
	StateBlocked = "blocked"
	StateUnknown = "unknown"
)

// FileCheck is one Nexus file and whether it would install on the Mac game.
type FileCheck struct {
	FileID   int    `json:"fileId"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Category string `json:"category"`
	SizeKB   int64  `json:"sizeKb"`
	// Uploaded is the upload date, YYYY-MM-DD, empty when unknown.
	Uploaded string `json:"uploaded"`
	// State is works, blocked or unknown.
	State string `json:"state"`
	// Kind is archive, redscript or mixed for a file that works.
	Kind    string   `json:"kind"`
	Reasons []string `json:"reasons"`
}

// ModCheck is the answer to "will this mod work on Mac".
type ModCheck struct {
	ModID int         `json:"modId"`
	Name  string      `json:"name"`
	URL   string      `json:"url"`
	Files []FileCheck `json:"files"`
	// Hidden counts current files left out because of the MaxCheckFiles limit.
	Hidden int `json:"hidden"`
}

// ParseModRef reads a mod id or a nexusmods.com Cyberpunk 2077 mod link.
func ParseModRef(s string) (int, error) {
	s = strings.TrimSpace(s)
	bad := userError("Paste a Nexus mod link or a mod id, like 12507.")
	if n, err := strconv.Atoi(s); err == nil {
		if n <= 0 {
			return 0, bad
		}
		return n, nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return 0, bad
	}
	host := strings.ToLower(u.Hostname())
	if host != "nexusmods.com" && host != "www.nexusmods.com" {
		return 0, bad
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 3 || parts[1] != "mods" {
		return 0, bad
	}
	if strings.ToLower(parts[0]) != Game {
		return 0, userError("That link is for another game. PatchWire checks Cyberpunk 2077 mods only.")
	}
	n, err := strconv.Atoi(parts[2])
	if err != nil || n <= 0 {
		return 0, bad
	}
	return n, nil
}

func categoryRank(c string) int {
	switch c {
	case "MAIN":
		return 0
	case "OPTIONAL":
		return 1
	case "MISCELLANEOUS":
		return 2
	}
	return 3
}

// pickFiles drops old versions and archived files, puts the main file first
// and newer uploads before older ones, and cuts the list at limit.
func pickFiles(files []File, limit int) (picked []File, hidden int) {
	for _, f := range files {
		if f.Category != "OLD_VERSION" && f.Category != "ARCHIVED" {
			picked = append(picked, f)
		}
	}
	sort.SliceStable(picked, func(i, j int) bool {
		a, b := picked[i], picked[j]
		if ra, rb := categoryRank(a.Category), categoryRank(b.Category); ra != rb {
			return ra < rb
		}
		return a.Uploaded > b.Uploaded
	})
	if len(picked) > limit {
		hidden = len(picked) - limit
		picked = picked[:limit]
	}
	return picked, hidden
}

// CheckMod lists the files of a Nexus mod and says, for each, whether it would
// install on the Mac game. It downloads no mod files: only the file list and
// each file's content list are read. idOrURL is a mod id or a mod link.
func (s *Service) CheckMod(ctx context.Context, idOrURL string) (ModCheck, error) {
	id, err := ParseModRef(idOrURL)
	if err != nil {
		return ModCheck{}, err
	}
	key, err := s.key()
	if errors.Is(err, ErrNoKey) {
		return ModCheck{}, ErrNoKeyToCheck
	}
	if err != nil {
		return ModCheck{}, err
	}
	info, err := s.Client.Mod(ctx, key, id)
	if err != nil {
		return ModCheck{}, err
	}
	files, err := s.Client.Files(ctx, key, id)
	if err != nil {
		return ModCheck{}, err
	}
	out := ModCheck{ModID: id, Name: info.Name, Files: []FileCheck{}, URL: fmt.Sprintf("https://www.nexusmods.com/%s/mods/%d?tab=files", Game, id)}
	if out.Name == "" {
		out.Name = "Mod " + strconv.Itoa(id)
	}
	picked, hidden := pickFiles(files, MaxCheckFiles)
	out.Hidden = hidden
	for _, f := range picked {
		fc := FileCheck{FileID: f.ID, Name: f.Name, Version: f.Version, Category: f.Category, SizeKB: f.SizeKB, Reasons: []string{}}
		if f.Uploaded > 0 {
			fc.Uploaded = time.Unix(f.Uploaded, 0).UTC().Format("2006-01-02")
		}
		var paths []string
		if f.PreviewLink == "" {
			err = ErrNoPreview
		} else {
			paths, err = s.Client.ContentPreview(ctx, f.PreviewLink)
		}
		switch {
		case errors.Is(err, context.Canceled):
			return ModCheck{}, err
		case err != nil:
			fc.State = StateUnknown
			fc.Reasons = []string{unreadable(err)}
		default:
			v := importer.ClassifyPaths(paths)
			if v.OK {
				fc.State, fc.Kind = StateWorks, string(v.Kind)
			} else {
				fc.State, fc.Reasons = StateBlocked, v.Reasons
			}
		}
		out.Files = append(out.Files, fc)
	}
	s.record("nexus check mod", fmt.Sprintf("%d: %d files", id, len(out.Files)))
	return out, nil
}

func unreadable(err error) string {
	if errors.Is(err, ErrNoPreview) {
		return "Couldn't read this file's contents. Nexus has no file list for it."
	}
	return "Couldn't read this file's contents."
}
