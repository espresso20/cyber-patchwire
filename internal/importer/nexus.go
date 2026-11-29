package importer

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// archiveExts are the archive formats the importer reads.
var archiveExts = map[string]bool{".zip": true, ".7z": true, ".rar": true}

// nexusRE matches Name-<modid>-<version parts>-<unixtime>, with an optional
// " (1)" the browser adds to a repeated download. The name is matched lazily,
// so the first plausible id wins: a name that itself contains "-123-" and more
// digits splits at the wrong place. That is the one shape this cannot tell
// apart, and the Nexus filename carries no marker that would.
var nexusRE = regexp.MustCompile(`^(.+?)-(\d{1,8})-(\d+[A-Za-z]*(?:-\d+[A-Za-z]*)*)-(\d{9,11})(?: \(\d+\))?$`)

// nexusNewRE matches the newer Nexus shape, Name <modid> <version> <stamp> <suffix>,
// with the same optional " (1)". The stamp is YYYY-MM-DDTHH-MMZ. The match is
// anchored at both ends, so the trailing fields fix where the name stops and
// the name may contain numbers. The version is any run of non-space characters.
var nexusNewRE = regexp.MustCompile(`^(.+) (\d+) (\S+) (\d{4}-\d{2}-\d{2}T\d{2}-\d{2}Z) [A-Za-z0-9]+(?: \(\d+\))?$`)

// NexusName is what a download's filename says about it.
type NexusName struct {
	Name     string
	ModID    int       // 0 when the filename is not in the Nexus shape
	Version  string    // "1.0" for 1-0, empty when unknown
	Uploaded time.Time // zero when unknown
	Matched  bool      // true when the Nexus pattern matched
}

// isArchiveName reports whether name has an archive extension.
func isArchiveName(name string) bool {
	return archiveExts[strings.ToLower(filepath.Ext(name))]
}

// ParseFilename reads a download's file name. Names that do not match the
// Nexus shape still work: the name is the file name without its extension.
func ParseFilename(filename string) NexusName {
	base := filepath.Base(filename)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if m := nexusRE.FindStringSubmatch(stem); m != nil {
		id, err1 := strconv.Atoi(m[2])
		ts, err2 := strconv.ParseInt(m[4], 10, 64)
		if err1 == nil && err2 == nil && id > 0 {
			return NexusName{
				Name:     strings.TrimSpace(m[1]),
				ModID:    id,
				Version:  strings.ReplaceAll(m[3], "-", "."),
				Uploaded: time.Unix(ts, 0).UTC(),
				Matched:  true,
			}
		}
	}
	if m := nexusNewRE.FindStringSubmatch(stem); m != nil {
		id, err1 := strconv.Atoi(m[2])
		up, err2 := time.Parse("2006-01-02T15-04Z", m[4])
		if err1 == nil && err2 == nil && id > 0 {
			return NexusName{
				Name:     strings.TrimSpace(m[1]),
				ModID:    id,
				Version:  m[3],
				Uploaded: up,
				Matched:  true,
			}
		}
	}
	name := strings.TrimSpace(stem)
	if name == "" {
		name = "mod"
	}
	return NexusName{Name: name}
}

var slugBad = regexp.MustCompile(`[^a-z0-9]+`)

// Slug turns a mod name into a folder name that satisfies mods.NameRE.
func Slug(name string) string {
	s := strings.Trim(slugBad.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 48 {
		s = strings.Trim(s[:48], "-")
	}
	if s == "" {
		s = "mod"
	}
	return s
}
