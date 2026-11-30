package build

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// Problem is one compiler error turned into a sentence that names the mod.
type Problem struct {
	Mod      string `json:"mod"`      // the mod's id
	Title    string `json:"title"`    // the mod's player-facing name
	File     string `json:"file"`     // the script, relative to the mod
	Line     int    `json:"line"`     // 0 when the compiler gave none
	Kind     string `json:"kind"`     // unresolved, type, duplicate, syntax or other
	Sentence string `json:"sentence"` // what the player reads
	Raw      string `json:"raw"`      // the compiler's own lines, joined with newlines
}

var (
	levelRE   = regexp.MustCompile(`^\s*\[(ERROR|WARN|WARNING|INFO|DEBUG)\b[^\]]*\]\s*`)
	quotedRE  = regexp.MustCompile("['`\"]([^'`\"]+)['`\"]")
	expFoundE = regexp.MustCompile("(?i)expected\\s+(?:type\\s+)?['`\"]?([^,'`\"]+?)['`\"]?\\s*,?\\s+(?:but\\s+)?(?:found|got)\\s+['`\"]?([^'`\".]+?)['`\"]?\\s*$")
	// pathTailRE is the folder part of a script path that comes before the
	// owned folder: "r6/scripts/" or an absolute path that ends in it.
	pathTailRE = regexp.MustCompile(`(?:(?:/|[A-Za-z]:[/\\])[^:\[\]]*|(?:[\w.~-]+[/\\])+)$`)
	snippetRE  = regexp.MustCompile(`^\s*(\d+\s*)?[|│╭╰├─┬┴]`)
)

// Explain turns the failing lines of scc output into one Problem per error.
//
// The format it reads is an assumption, not a specification: redscript's
// source and docs are not available offline, and every build log on this Mac
// is clean. It looks for a line that names a deployed script,
// "<owned folder>/<mod>/<file>.reds", with an optional ":line" and ":column",
// that is an error line (it has an [ERROR ...] prefix, or follows one). The
// message is the text on that line after the location, or else the next line
// that is not a source snippet, or else the line before it when that line is
// an error with no location. An error that names no mod script is left out.
func Explain(output, ownedPath string, enabled []mods.Mod) []Problem {
	owned := regexp.QuoteMeta(filepath.Base(ownedPath))
	pathRE := regexp.MustCompile(owned + `[/\\]([a-z0-9][a-z0-9_-]*)[/\\]([^\s:\]\)"'` + "`" + `]+?\.reds)(?::(\d+))?(?::(\d+))?`)
	titles := map[string]string{}
	for _, m := range enabled {
		if m.Title != "" {
			titles[m.Name] = m.Title
		} else {
			titles[m.Name] = m.Name
		}
	}
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	var out []Problem
	seen, seenLoc := map[string]bool{}, map[string]bool{}
	for i, line := range lines {
		loc := pathRE.FindStringSubmatchIndex(line)
		if loc == nil {
			continue
		}
		slug := line[loc[2]:loc[3]]
		title, ok := titles[slug]
		if !ok || !isErrorLine(lines, i) {
			continue
		}
		file := line[loc[4]:loc[5]]
		num := 0
		if loc[6] >= 0 {
			num, _ = strconv.Atoi(line[loc[6]:loc[7]])
		}
		raw := []string{strings.TrimSpace(line)}
		before := line[:loc[0]]
		if at := pathTailRE.FindStringIndex(before); at != nil {
			before = before[:at[0]]
		}
		msg := cleanMessage(before + " " + line[loc[1]:])
		if msg == "" {
			for j := i + 1; j < len(lines) && j <= i+3; j++ {
				next := strings.TrimSpace(lines[j])
				if next == "" || snippetRE.MatchString(lines[j]) || pathRE.MatchString(next) {
					continue
				}
				if levelRE.MatchString(next) && !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(next)), "[ERROR") {
					break
				}
				if m := cleanMessage(next); m != "" {
					msg = m
					raw = append(raw, next)
				}
				break
			}
		}
		if msg == "" && i > 0 {
			prev := strings.TrimSpace(lines[i-1])
			if strings.HasPrefix(prev, "[ERROR") && !pathRE.MatchString(prev) {
				if m := cleanMessage(prev); m != "" {
					msg = m
					raw = append([]string{prev}, raw...)
				}
			}
		}
		loc2 := fmt.Sprintf("%s|%s|%d", slug, file, num)
		if msg == "" {
			// A location with no message of its own: the pointer line of a
			// snippet, or a repeat of an error already listed.
			if snippetRE.MatchString(line) || seenLoc[loc2] {
				continue
			}
			msg = "the compiler reported an error"
		}
		seenLoc[loc2] = true
		key := fmt.Sprintf("%s|%s|%d|%s", slug, file, num, msg)
		if seen[key] {
			continue
		}
		seen[key] = true
		kind, sentence := describe(title, file, num, msg)
		out = append(out, Problem{
			Mod: slug, Title: title, File: file, Line: num, Kind: kind,
			Sentence: sentence, Raw: strings.Join(raw, "\n"),
		})
	}
	return out
}

// isErrorLine reports whether line i belongs to an error: it has an [ERROR]
// prefix, or it has no level prefix and one of the two lines before it does.
func isErrorLine(lines []string, i int) bool {
	if m := levelRE.FindStringSubmatch(lines[i]); m != nil {
		return m[1] == "ERROR"
	}
	for back := 1; back <= 2 && i-back >= 0; back++ {
		prev := lines[i-back]
		if m := levelRE.FindStringSubmatch(prev); m != nil {
			return m[1] == "ERROR"
		}
		if strings.TrimSpace(prev) == "" {
			return false
		}
	}
	return false
}

// cleanMessage strips the level prefix and the "At" or "in" that points at a
// location, and returns "" when no real message is left.
func cleanMessage(s string) string {
	s = levelRE.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	for {
		trimmed := strings.TrimSpace(strings.Trim(s, ":-,;[]() \t"))
		for _, w := range []string{"At ", "at ", "In ", "in ", "While compiling ", "while compiling "} {
			trimmed = strings.TrimPrefix(trimmed, w)
		}
		for _, w := range []string{" at", " in"} {
			trimmed = strings.TrimSuffix(trimmed, w)
		}
		trimmed = strings.TrimSpace(trimmed)
		if trimmed == s {
			break
		}
		s = trimmed
	}
	letters := 0
	for _, r := range s {
		if r >= 'A' && r <= 'z' {
			letters++
		}
	}
	if letters < 3 || strings.EqualFold(s, "error") || strings.EqualFold(s, "at") {
		return ""
	}
	return s
}

// where is the ", in file, line N" part of a sentence.
func where(file string, line int) string {
	if line > 0 {
		return fmt.Sprintf(" in %s, line %d", file, line)
	}
	return " in " + file
}

// describe classifies one message and writes the sentence for it.
func describe(title, file string, line int, msg string) (kind, sentence string) {
	low := strings.ToLower(msg)
	sym := ""
	if q := quotedRE.FindStringSubmatch(msg); q != nil {
		sym = q[1]
	}
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	paren := func() string {
		if sym == "" {
			return ""
		}
		return " (" + sym + ")"
	}
	switch {
	case has("already defined", "already exists", "already declared", "duplicate", "defined more than once", "redefin", "multiple definitions"):
		return "duplicate", fmt.Sprintf("%s: the script defines something that is already defined%s%s. Another mod or file may define it too.",
			title, paren(), where(file, line))
	case has("unresolved", "cannot find", "can't find", "could not find", "not found", "unknown function", "unknown method",
		"unknown type", "unknown class", "unknown variable", "unknown identifier", "unknown reference", "undefined", "does not exist", "no such"):
		what := "a name"
		switch {
		case has("function", "method"):
			what = "a function"
		case has("type", "class", "struct", "enum"):
			what = "a type"
		case has("variable", "field", "member", "property", "identifier"):
			what = "a variable"
		}
		verb := "uses"
		if what == "a function" {
			verb = "calls"
		}
		return "unresolved", fmt.Sprintf("%s: the script %s %s that doesn't exist%s%s.", title, verb, what, paren(), where(file, line))
	case has("syntax", "unexpected", "unterminated", "unclosed", "unmatched", "parse error", "invalid token", "expected one of", "expected a", "expected an"):
		return "syntax", fmt.Sprintf("%s: the script has a syntax error%s: %s.", title, where(file, line), trimDot(msg))
	case has("mismatch", "incompatible", "cannot convert", "can't convert", "cannot assign", "can't assign"):
		return "type", typeSentence(title, file, line, msg)
	}
	if m := expFoundE.FindStringSubmatch(msg); m != nil {
		if isWord(m[1]) && isWord(m[2]) {
			return "type", typeSentence(title, file, line, msg)
		}
		return "syntax", fmt.Sprintf("%s: the script has a syntax error%s: %s.", title, where(file, line), trimDot(msg))
	}
	return "other", fmt.Sprintf("%s: %s", title, msg)
}

func typeSentence(title, file string, line int, msg string) string {
	detail := ""
	if m := expFoundE.FindStringSubmatch(msg); m != nil && isWord(m[1]) && isWord(m[2]) {
		detail = fmt.Sprintf(" (expected %s, found %s)", strings.TrimSpace(m[1]), strings.TrimSpace(m[2]))
	}
	return fmt.Sprintf("%s: a value has the wrong type%s%s.", title, where(file, line), detail)
}

func isWord(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	r := s[0]
	return r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
}

func trimDot(s string) string { return strings.TrimRight(strings.TrimSpace(s), ".") }

// ExplainLastBuild explains the errors in the newest build log. It returns nil
// when there is no log or the log holds no mod error.
func ExplainLastBuild(p config.Paths) []Problem {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil
	}
	path, err := LastBuildLog(p, st)
	if err != nil || path == "" {
		return nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // a build log the tool wrote
	if err != nil {
		return nil
	}
	cat, err := importer.Discover(p)
	if err != nil {
		return nil
	}
	return Explain(string(data), p.OwnedScripts, cat.Mods)
}
