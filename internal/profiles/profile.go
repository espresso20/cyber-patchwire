// Package profiles keeps named mod setups. A profile is the set of enabled
// mods plus every setting value; applying one flips the same switches and
// values the Mods screen flips, and never builds by itself. The last setup
// that built successfully is kept apart as the last working build, for Undo.
package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// Schema is the profile file format.
const Schema = 1

// Extension is the file name ending of an exported profile.
const Extension = ".patchwire-profile"

// Name and note limits, in characters.
const (
	MaxName = 40
	MaxNote = 200
)

// maxFile is the largest profile file that is read.
const maxFile = 1 << 20

// Profile is one saved setup.
type Profile struct {
	Schema  int                 `json:"schema"`
	Name    string              `json:"name"`
	Created string              `json:"created"`
	Updated string              `json:"updated"`
	Note    string              `json:"note,omitempty"`
	Mods    map[string]ModEntry `json:"mods"`
	// ExportedBy is set only in exported files.
	ExportedBy string `json:"exported_by,omitempty"`
}

// ModEntry is one mod inside a profile. A bundled mod carries its settings. A
// downloaded mod carries what is needed to find it again, never its files.
type ModEntry struct {
	Enabled    bool           `json:"enabled"`
	Settings   map[string]any `json:"settings,omitempty"`
	Downloaded bool           `json:"downloaded,omitempty"`
	Name       string         `json:"name,omitempty"`
	NexusID    int            `json:"nexus_id,omitempty"`
	NexusURL   string         `json:"nexus_url,omitempty"`
	Version    string         `json:"version,omitempty"`
	SHA256     string         `json:"sha256,omitempty"`
	// Note and Tags are the player's own words about the mod. They are written
	// to an exported file and never kept in a saved profile.
	Note string   `json:"note,omitempty"`
	Tags []string `json:"tags,omitempty"`
}

// NexusURL is the mod page for a Nexus id, "" for an id of 0 or less.
func NexusURL(id int) string {
	if id <= 0 {
		return ""
	}
	return "https://www.nexusmods.com/cyberpunk2077/mods/" + strconv.Itoa(id)
}

// CleanName trims name and checks it against the name rules.
func CleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	switch {
	case n == 0:
		return "", errors.New("give the profile a name")
	case n > MaxName:
		return "", fmt.Errorf("a profile name is at most %d characters; this one has %d", MaxName, n)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", errors.New("a profile name cannot contain line breaks or other control characters")
		}
	}
	return name, nil
}

// CleanNote trims note and checks its length. An empty note is fine.
func CleanNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if n := utf8.RuneCountInString(note); n > MaxNote {
		return "", fmt.Errorf("a note is at most %d characters; this one has %d", MaxNote, n)
	}
	return note, nil
}

// slug turns a name into a file name stem: lower-case letters and digits
// joined by single dashes. It never starts with an underscore, so it cannot
// collide with the reserved last-working files.
func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if b.Len() > 0 && !dash {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	s := strings.TrimRight(b.String(), "-")
	if s == "" {
		return "profile"
	}
	return s
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// Capture reads the current setup from the catalog.
func Capture(cat mods.Catalog) map[string]ModEntry {
	out := make(map[string]ModEntry, len(cat.Mods))
	for _, m := range cat.Mods {
		e := ModEntry{Enabled: m.Enabled}
		if m.Download != nil || m.Downloaded {
			e.Downloaded = true
			e.Name = m.Title
			e.SHA256 = m.SHA256
			if m.Download != nil {
				e.NexusID = m.Download.NexusID
				e.Version = m.Download.Version
				e.NexusURL = NexusURL(m.Download.NexusID)
			}
		} else if len(m.Settings) > 0 {
			e.Settings = make(map[string]any, len(m.Settings))
			for _, s := range m.Settings {
				e.Settings[s.Key] = m.Values[s.Key]
			}
		}
		out[m.Name] = e
	}
	return out
}

// encode is the stored form of a profile: indented JSON and a newline.
func encode(p Profile) ([]byte, error) {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// writeAtomic writes data to a temp file beside path, then renames it over path.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".profile-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(name, path)
	}
	if werr != nil {
		_ = os.Remove(name)
		return werr
	}
	return nil
}

// decode reads a profile from JSON and checks its schema and name.
func decode(data []byte) (Profile, error) {
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return Profile{}, errors.New("this is not a PatchWire profile: it is not valid JSON")
	}
	if p.Schema != Schema {
		if p.Schema == 0 {
			return Profile{}, errors.New("this is not a PatchWire profile: it has no schema number")
		}
		return Profile{}, fmt.Errorf("this profile uses schema %d, and this version of PatchWire reads schema %d", p.Schema, Schema)
	}
	if p.Mods == nil {
		p.Mods = map[string]ModEntry{}
	}
	return p, nil
}

// FileName is the suggested file name for exporting the named profile.
func FileName(name string) string { return slug(name) + Extension }
