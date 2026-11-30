// Package compat is the works-on-Mac list: what players found when they ran
// a Nexus mod on the Mac game through PatchWire. The list is embedded in the
// build, can be refreshed from the repository, and is matched to mods by
// their Nexus id. A listed result is a report, not a guarantee.
package compat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	compatdata "github.com/espresso20/cyber-patchwire/compat"
)

// Schema is the file format this build reads.
const Schema = 1

// MaxEntries and MaxBytes bound a list, so a bad download cannot fill memory.
const (
	MaxEntries = 5000
	MaxBytes   = 1 << 20
)

// The three results an entry can carry.
const (
	Works  = "works"
	Partly = "partly"
	Broken = "broken"
)

const dateLayout = "2006-01-02"

// Entry is one mod's result.
type Entry struct {
	NexusID          int    `json:"nexus_id"`
	Name             string `json:"name"`
	Status           string `json:"status"`
	GameVersion      string `json:"game_version"`
	PatchwireVersion string `json:"patchwire_version"`
	Notes            string `json:"notes"`
	Tested           string `json:"tested"`
}

// List is compat/mods.json.
type List struct {
	Schema  int     `json:"schema"`
	Updated string  `json:"updated"`
	Mods    []Entry `json:"mods"`
}

var (
	gameVersionRE = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}$`)
	toolVersionRE = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,39}$`)
)

// ValidStatus says whether s is one of the three results.
func ValidStatus(s string) bool { return s == Works || s == Partly || s == Broken }

// plainText reports whether s has no control characters, no line breaks and
// no more than max runes.
func plainText(s string, limit int) bool {
	if utf8.RuneCountInString(s) > limit {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse(dateLayout, s)
	return t, err == nil
}

// Validate checks a list and returns every problem it finds, joined, or nil.
func Validate(l List) error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if l.Schema != Schema {
		bad("schema is %d, this version reads %d", l.Schema, Schema)
	}
	updated, ok := parseDate(l.Updated)
	if !ok {
		bad("updated %q is not a date written YYYY-MM-DD", l.Updated)
	}
	if len(l.Mods) > MaxEntries {
		bad("the list has %d entries, the limit is %d", len(l.Mods), MaxEntries)
		return errors.Join(errs...)
	}
	seen := map[int]bool{}
	for i, e := range l.Mods {
		at := fmt.Sprintf("entry %d", i+1)
		if e.NexusID > 0 {
			at = fmt.Sprintf("Nexus %d", e.NexusID)
		}
		switch {
		case e.NexusID <= 0:
			bad("entry %d: nexus_id must be a positive number", i+1)
		case seen[e.NexusID]:
			bad("%s: nexus_id appears more than once", at)
		}
		seen[e.NexusID] = true
		if strings.TrimSpace(e.Name) == "" || !plainText(e.Name, 120) {
			bad("%s: name must be 1 to 120 characters of plain text", at)
		}
		if !ValidStatus(e.Status) {
			bad("%s: status %q is not works, partly or broken", at, e.Status)
		}
		if !gameVersionRE.MatchString(e.GameVersion) {
			bad("%s: game_version %q is not a version such as 2.5.0", at, e.GameVersion)
		}
		if e.PatchwireVersion != "" && !toolVersionRE.MatchString(e.PatchwireVersion) {
			bad("%s: patchwire_version %q is not a version", at, e.PatchwireVersion)
		}
		if !plainText(e.Notes, 500) {
			bad("%s: notes must be plain text of at most 500 characters", at)
		}
		tested, ok := parseDate(e.Tested)
		switch {
		case !ok:
			bad("%s: tested %q is not a date written YYYY-MM-DD", at, e.Tested)
		case !updated.IsZero() && tested.After(updated):
			bad("%s: tested %s is later than updated %s", at, e.Tested, l.Updated)
		}
	}
	return errors.Join(errs...)
}

// Parse reads and validates a list. With strict, a field this version does not
// know is an error: the repository check uses it. A download is read without
// it, so a newer file with an extra field still loads.
func Parse(data []byte, strict bool) (List, error) {
	var l List
	dec := json.NewDecoder(bytes.NewReader(data))
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(&l); err != nil {
		return List{}, fmt.Errorf("not a works-on-Mac list: %w", err)
	}
	if dec.More() {
		return List{}, errors.New("not a works-on-Mac list: there is text after the list")
	}
	if err := Validate(l); err != nil {
		return List{}, err
	}
	return l, nil
}

// Embedded is the list the program was built with. The build's own file is
// checked by tests, so a damaged one gives an empty list.
func Embedded() List {
	l, err := Parse(compatdata.ModsJSON, false)
	if err != nil {
		return List{Schema: Schema}
	}
	return l
}

// Newest returns whichever list has the later updated date. On a tie, or when
// b is nil, it returns a.
func Newest(a List, b *List) List {
	if b == nil {
		return a
	}
	ta, okA := parseDate(a.Updated)
	tb, okB := parseDate(b.Updated)
	if okB && (!okA || tb.After(ta)) {
		return *b
	}
	return a
}

// Find returns the entry for a Nexus id, nil when the list has none.
func (l List) Find(nexusID int) *Entry {
	if nexusID <= 0 {
		return nil
	}
	for i := range l.Mods {
		if l.Mods[i].NexusID == nexusID {
			return &l.Mods[i]
		}
	}
	return nil
}

// Tones the page colours a badge with.
const (
	ToneOK   = "ok"
	ToneWarn = "warn"
	ToneBad  = "bad"
)

// Label is the badge text for an entry: WORKS ON MAC · 2.5.0, PARTLY WORKS or
// BROKEN ON MAC.
func (e Entry) Label() string {
	switch e.Status {
	case Works:
		if e.GameVersion != "" {
			return "WORKS ON MAC · " + e.GameVersion
		}
		return "WORKS ON MAC"
	case Partly:
		return "PARTLY WORKS"
	case Broken:
		return "BROKEN ON MAC"
	}
	return ""
}

// Tone is the colour of the badge: green, amber or red.
func (e Entry) Tone() string {
	switch e.Status {
	case Works:
		return ToneOK
	case Partly:
		return ToneWarn
	case Broken:
		return ToneBad
	}
	return ""
}

// Hint is the hover text of the badge: when and on what it was tried.
func (e Entry) Hint() string {
	s := "Reported by players"
	if e.GameVersion != "" {
		s += " on game " + e.GameVersion
	}
	if e.Tested != "" {
		s += ", tested " + e.Tested
	}
	return s + ". This is a report, not a guarantee."
}
