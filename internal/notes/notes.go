// Package notes keeps the player's note and tags for each mod. They live in
// the state folder, keyed by mod name, never in the mod folder, so a build or
// an update cannot wipe them.
package notes

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits. A note is at most MaxNote characters, a mod has at most MaxTags
// tags, and a tag is at most MaxTag characters.
const (
	MaxNote = 500
	MaxTags = 8
	MaxTag  = 24
)

// Entry is what the player wrote about one mod.
type Entry struct {
	Note string   `json:"note,omitempty"`
	Tags []string `json:"tags,omitempty"`
}

// Store maps a mod name to its entry. A mod with no note and no tags has no
// entry.
type Store map[string]Entry

// Load reads the store at path. A missing file is an empty store.
func Load(path string) (Store, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Store{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mod notes: %w", err)
	}
	s := Store{}
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("mod notes file %s is not valid JSON: %w", path, err)
	}
	if s == nil {
		s = Store{}
	}
	return s, nil
}

// Save writes the store to path, replacing the file in one step. An empty
// store is written as an empty object.
func (s Store) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".mod-notes-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(append(data, '\n'))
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

// Get returns the entry for mod, zero when there is none.
func (s Store) Get(mod string) Entry { return s[mod] }

// put stores e for mod, or removes the mod when e has nothing in it.
func (s Store) put(mod string, e Entry) {
	if e.Note == "" && len(e.Tags) == 0 {
		delete(s, mod)
		return
	}
	s[mod] = e
}

// SetNote replaces the note for mod. text is trimmed and checked; an empty
// text clears the note.
func (s Store) SetNote(mod, text string) (string, error) {
	note, err := CleanNote(text)
	if err != nil {
		return "", err
	}
	e := s.Get(mod)
	e.Note = note
	s.put(mod, e)
	return note, nil
}

// AddTag adds tag to mod and returns the mod's tags. The tag is cleaned first.
// Adding a tag the mod already has changes nothing.
func (s Store) AddTag(mod, tag string) ([]string, error) {
	clean, err := CleanTag(tag)
	if err != nil {
		return nil, err
	}
	e := s.Get(mod)
	if contains(e.Tags, clean) {
		return e.Tags, nil
	}
	if len(e.Tags) >= MaxTags {
		return nil, fmt.Errorf("a mod can have at most %d tags", MaxTags)
	}
	e.Tags = append(append([]string(nil), e.Tags...), clean)
	s.put(mod, e)
	return e.Tags, nil
}

// RemoveTag removes tag from mod and returns the mod's tags. A tag the mod
// does not have is not an error.
func (s Store) RemoveTag(mod, tag string) ([]string, error) {
	clean, err := CleanTag(tag)
	if err != nil {
		return nil, err
	}
	e := s.Get(mod)
	var kept []string
	for _, t := range e.Tags {
		if t != clean {
			kept = append(kept, t)
		}
	}
	e.Tags = kept
	s.put(mod, e)
	return kept, nil
}

// CleanNote trims text and checks its length. Line breaks are allowed; other
// control characters are not.
func CleanNote(text string) (string, error) {
	text = strings.TrimSpace(text)
	if n := utf8.RuneCountInString(text); n > MaxNote {
		return "", fmt.Errorf("a note is at most %d characters; this one has %d", MaxNote, n)
	}
	for _, r := range text {
		if r != '\n' && unicode.IsControl(r) {
			return "", errors.New("a note cannot contain control characters")
		}
	}
	return text, nil
}

// CleanTag trims and lower-cases tag and checks it. A tag is letters, digits,
// spaces and hyphens, at least one character and at most MaxTag.
func CleanTag(tag string) (string, error) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" {
		return "", errors.New("a tag cannot be empty")
	}
	if n := utf8.RuneCountInString(tag); n > MaxTag {
		return "", fmt.Errorf("a tag is at most %d characters; this one has %d", MaxTag, n)
	}
	for _, r := range tag {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-') {
			return "", fmt.Errorf("the tag %q has a character a tag cannot have; use letters, digits, spaces and hyphens", tag)
		}
	}
	return tag, nil
}

func contains(list []string, s string) bool {
	for _, t := range list {
		if t == s {
			return true
		}
	}
	return false
}
