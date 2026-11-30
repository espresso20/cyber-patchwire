package compat

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/selfupdate"
)

// IssueTemplate is the file name of the issue form in .github/ISSUE_TEMPLATE.
const IssueTemplate = "compat-report.yml"

// NewIssueURL is the page that opens a new issue in the PatchWire repository.
const NewIssueURL = "https://github.com/" + selfupdate.Repo + "/issues/new"

// The ids of the form's fields. They are the query parameters that prefill it,
// and a test checks them against .github/ISSUE_TEMPLATE/compat-report.yml.
const (
	FieldModName          = "mod_name"
	FieldNexusID          = "nexus_id"
	FieldModVersion       = "mod_version"
	FieldStatus           = "status"
	FieldGameVersion      = "game_version"
	FieldPatchwireVersion = "patchwire_version"
	FieldModKind          = "mod_kind"
)

// Report is what a player's report carries: facts about the mod and the
// versions, and nothing about the computer or the person.
type Report struct {
	Name             string
	NexusID          int
	ModVersion       string
	Status           string // works, partly or broken
	GameVersion      string
	PatchwireVersion string
	Kind             string // redscript, archive or mixed
}

// StatusLabel is the text of the form's Result option for a status.
func StatusLabel(status string) string {
	switch status {
	case Works:
		return "It works"
	case Partly:
		return "Partly works"
	case Broken:
		return "Doesn't work"
	}
	return ""
}

// clean makes a value safe for the form: no control characters, trimmed, at
// most max runes.
func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > limit {
		s = string([]rune(s)[:limit])
	}
	return s
}

// ReportURL is the address of a new issue on GitHub with the form open and its
// fields filled in. Only the player's click on GitHub sends anything.
func ReportURL(r Report) (string, error) {
	label := StatusLabel(r.Status)
	if label == "" {
		return "", errors.New("the result must be works, partly or broken")
	}
	if r.NexusID <= 0 {
		return "", errors.New("only a mod with a Nexus id can be reported")
	}
	name := clean(r.Name, 120)
	if name == "" {
		return "", errors.New("the mod has no name")
	}
	game := clean(r.GameVersion, 40)
	if game == "" {
		game = "unknown"
	}
	q := url.Values{}
	q.Set("template", IssueTemplate)
	q.Set("title", "Compat report: "+name+" ("+label+")")
	q.Set(FieldModName, name)
	q.Set(FieldNexusID, strconv.Itoa(r.NexusID))
	q.Set(FieldModVersion, clean(r.ModVersion, 40))
	q.Set(FieldStatus, label)
	q.Set(FieldGameVersion, game)
	q.Set(FieldPatchwireVersion, clean(r.PatchwireVersion, 40))
	q.Set(FieldModKind, clean(r.Kind, 20))
	return NewIssueURL + "?" + q.Encode(), nil
}

// ForMod is the Report for a downloaded mod. It takes the mod's name and
// manifest facts, and nothing from the computer. A mod with no Nexus id cannot
// be reported, because the list is matched by Nexus id.
func ForMod(m mods.Mod, status, gameVersion, patchwireVersion string) (Report, error) {
	if !m.Downloaded || m.Download == nil {
		return Report{}, errors.New("only a downloaded mod can be reported")
	}
	if m.Download.NexusID <= 0 {
		return Report{}, errors.New("this mod has no Nexus id, so it can't be listed")
	}
	return Report{
		Name: m.Title, NexusID: m.Download.NexusID, ModVersion: m.Download.Version, Status: status,
		GameVersion: gameVersion, PatchwireVersion: patchwireVersion, Kind: m.Download.Kind,
	}, nil
}

// OpenedNote is what the app and the command line say after they open a report.
const OpenedNote = "Your browser opened a prefilled report on GitHub. Nothing was sent until you submit it there."
