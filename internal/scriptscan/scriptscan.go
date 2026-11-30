// Package scriptscan finds redscript mods that fight over the same code. It
// reads the .reds files of the enabled mods, without comments and string
// literals, and compares what each mod declares. It does not run the compiler,
// so it only knows the cases it has a rule for.
package scriptscan

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// Level says how bad a conflict is.
type Level string

// The three levels. Info does not stop anything, Warn means one mod's change
// is lost, Fail means the compiler will probably refuse the build.
const (
	Info Level = "INFO"
	Warn Level = "WARN"
	Fail Level = "FAIL"
)

// Place is where a mod declares something.
type Place struct {
	Mod  string `json:"mod"` // the mod's id
	File string `json:"file"`
	Line int    `json:"line"`
}

// Conflict is one clash between two or more mods.
type Conflict struct {
	Level  Level    `json:"level"`
	Kind   string   `json:"kind"`   // replace, replace-wrap, add, field or def
	Target string   `json:"target"` // Class.Name, or the qualified name of a definition
	Mods   []string `json:"mods"`   // ids, sorted
	Titles []string `json:"titles"` // player-facing names, in the same order
	// Message is the sentence the player reads.
	Message string  `json:"message"`
	Places  []Place `json:"places"`
}

// Report is the result of one scan.
type Report struct {
	Conflicts []Conflict
	// Wraps lists the methods that two or more mods wrap, with the mods.
	// Wraps chain, so this is for information only.
	Wraps map[string][]string
}

// Worst returns the highest level in the report, or "" when there is no conflict.
func (r Report) Worst() Level {
	worst := Level("")
	for _, c := range r.Conflicts {
		if c.Level == Fail || (c.Level == Warn && worst != Fail) || (c.Level == Info && worst == "") {
			worst = c.Level
		}
	}
	return worst
}

// Has reports whether the report holds a conflict at level.
func (r Report) Has(level Level) bool {
	for _, c := range r.Conflicts {
		if c.Level == level {
			return true
		}
	}
	return false
}

// For returns the conflicts that involve the mod with this id.
func (r Report) For(mod string) []Conflict {
	var out []Conflict
	for _, c := range r.Conflicts {
		for _, m := range c.Mods {
			if m == mod {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// Line formats the conflict as one output line: the level, then the sentence.
func (c Conflict) Line() string { return fmt.Sprintf("%-4s  %s", c.Level, c.Message) }

type site struct {
	mod  string
	file string
	line int
}

// Scan compares the given mods. It reads each mod's .reds files and the
// settings file the build generates for it. A file that cannot be read is
// skipped: the compiler reports it better.
func Scan(list []mods.Mod) Report {
	titles := map[string]string{}
	by := map[declKind]map[string][]site{}
	for _, k := range []declKind{kindReplace, kindWrap, kindAdd, kindField, kindDef} {
		by[k] = map[string][]site{}
	}
	add := func(m mods.Mod, file, src string) {
		for _, d := range parse(src).decls {
			if d.conditional {
				continue
			}
			by[d.kind][d.target] = append(by[d.kind][d.target], site{m.Name, file, d.line})
		}
	}
	for _, m := range list {
		titles[m.Name] = m.Title
		if titles[m.Name] == "" {
			titles[m.Name] = m.Name
		}
		for _, rel := range m.RedsFiles {
			data, err := os.ReadFile(filepath.Join(m.Path, filepath.FromSlash(rel))) //nolint:gosec // the mod's own script
			if err != nil {
				continue
			}
			add(m, rel, string(data))
		}
		if len(m.Settings) > 0 {
			add(m, mods.GeneratedFile, m.SettingsReds())
		}
	}

	var rep Report
	mk := func(level Level, kind, target string, sites []site, message func(names string) string) {
		ids := distinct(sites)
		c := Conflict{Level: level, Kind: kind, Target: target, Mods: ids}
		for _, id := range ids {
			c.Titles = append(c.Titles, titles[id])
		}
		c.Message = message(strings.Join(c.Titles, ", "))
		for _, s := range sites {
			c.Places = append(c.Places, Place{Mod: s.mod, File: s.file, Line: s.line})
		}
		rep.Conflicts = append(rep.Conflicts, c)
	}
	for _, target := range sortedKeys(by[kindReplace]) {
		repl := by[kindReplace][target]
		if len(distinct(repl)) >= 2 {
			mk(Warn, "replace", target, repl, func(names string) string {
				return fmt.Sprintf("Only one of these mods' changes to %s takes effect: %s.", target, names)
			})
		}
		wraps := by[kindWrap][target]
		if len(wraps) == 0 {
			continue
		}
		// Info when a wrapping mod differs from at least one replacing mod.
		if differs(repl, wraps) {
			all := append(append([]site(nil), repl...), wraps...)
			replacers, wrappers := titleList(distinct(repl), titles), titleList(distinct(wraps), titles)
			mk(Info, "replace-wrap", target, all, func(string) string {
				return fmt.Sprintf("%s replaces %s and %s wraps it, so the result depends on the order the mods load in.",
					replacers, target, wrappers)
			})
		}
	}
	for _, spec := range []struct {
		kind declKind
		name string
	}{{kindAdd, "add"}, {kindField, "field"}, {kindDef, "def"}} {
		for _, target := range sortedKeys(by[spec.kind]) {
			sites := by[spec.kind][target]
			if len(distinct(sites)) < 2 {
				continue
			}
			mk(Fail, spec.name, target, sites, func(names string) string {
				return fmt.Sprintf("These mods both define %s. The build will probably fail: %s.", target, names)
			})
		}
	}
	rep.Wraps = map[string][]string{}
	for target, sites := range by[kindWrap] {
		if ids := distinct(sites); len(ids) >= 2 {
			rep.Wraps[target] = ids
		}
	}
	sort.SliceStable(rep.Conflicts, func(i, j int) bool {
		return rank(rep.Conflicts[i].Level) > rank(rep.Conflicts[j].Level)
	})
	return rep
}

func rank(l Level) int {
	switch l {
	case Fail:
		return 3
	case Warn:
		return 2
	}
	return 1
}

// differs reports whether some wrapping mod is not the only replacing mod.
func differs(repl, wraps []site) bool {
	for _, r := range repl {
		for _, w := range wraps {
			if r.mod != w.mod {
				return true
			}
		}
	}
	return false
}

func titleList(ids []string, titles map[string]string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = titles[id]
	}
	return strings.Join(out, ", ")
}

func distinct(sites []site) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range sites {
		if !seen[s.mod] {
			seen[s.mod] = true
			out = append(out, s.mod)
		}
	}
	sort.Strings(out)
	return out
}

func sortedKeys(m map[string][]site) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
