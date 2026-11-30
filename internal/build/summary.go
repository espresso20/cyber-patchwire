package build

import (
	"fmt"
	"sort"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// maxChangeLines caps the list. A build that changed more than this ends the
// list with a count of the rest.
const maxChangeLines = 10

// snapshotMods records the enabled mods as this build deploys them, with each
// setting's value as the player reads it.
func snapshotMods(enabled []mods.Mod) map[string]state.BuildMod {
	out := make(map[string]state.BuildMod, len(enabled))
	for _, m := range enabled {
		bm := state.BuildMod{Title: m.Title, Downloaded: m.Downloaded}
		if m.Download != nil {
			bm.Version = m.Download.Version
		}
		if len(m.Settings) > 0 {
			bm.Settings = make(map[string]state.BuildSetting, len(m.Settings))
			for _, s := range m.Settings {
				bm.Settings[s.Key] = state.BuildSetting{Label: s.Label, Shown: mods.FormatValue(s, m.Values[s.Key])}
			}
		}
		out[m.Name] = bm
	}
	return out
}

// noteSuccess works out what changed since the last successful build, and
// stores that summary and this build's mods in st. It must run before record
// replaces the player-made hashes, which it reads.
func noteSuccess(st *state.State, set modSet, last *state.Build, logPath string, result *Result) {
	sum := summarize(st, set, last, logPath)
	st.SetBuildMods(snapshotMods(set.enabled))
	st.SetLastSummary(&sum)
	result.Changes = &sum
}

func summarize(st *state.State, set modSet, last *state.Build, logPath string) state.BuildSummary {
	sum := state.BuildSummary{Time: actionlog.Now(), LogPath: logPath, Enabled: len(set.enabled), Lines: []string{}}
	prev := st.BuildMods()
	if prev == nil {
		sum.First = last == nil || last.Result != "ok"
		return sum
	}
	sum.Compared = true
	cur := snapshotMods(set.enabled)
	prevPlayer := st.PlayerHashes()

	var lines []string
	for _, n := range sortedNames(cur) {
		if _, ok := prev[n]; !ok {
			lines = append(lines, fmt.Sprintf("Added %s.", cur[n].Title))
		}
	}
	for _, n := range sortedNames(prev) {
		if _, ok := cur[n]; !ok {
			lines = append(lines, fmt.Sprintf("Removed %s.", prev[n].Title))
		}
	}
	touched := map[string]bool{}
	for _, n := range sortedNames(cur) {
		old, ok := prev[n]
		if !ok {
			continue
		}
		now := cur[n]
		if old.Downloaded && old.Version != "" && now.Version != "" && old.Version != now.Version {
			lines = append(lines, fmt.Sprintf("%s updated from v%s to v%s.", now.Title, old.Version, now.Version))
			touched[n] = true
		}
		keys := make([]string, 0, len(now.Settings))
		for k := range now.Settings {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ns := now.Settings[k]
			if was, ok := old.Settings[k]; ok && was.Shown != ns.Shown {
				lines = append(lines, fmt.Sprintf("%s: %s %s → %s.", now.Title, ns.Label, was.Shown, ns.Shown))
				touched[n] = true
			}
		}
	}
	for _, m := range set.enabled {
		if !m.PlayerMade() || touched[m.Name] {
			continue
		}
		if _, ok := prev[m.Name]; !ok {
			continue
		}
		if old, ok := prevPlayer[m.Name]; ok && old != m.SHA256 {
			lines = append(lines, fmt.Sprintf("You edited %s.", m.Title))
		}
	}
	if len(lines) > maxChangeLines {
		rest := len(lines) - (maxChangeLines - 1)
		lines = append(lines[:maxChangeLines-1], fmt.Sprintf("And %d more.", rest))
	}
	sum.Lines = append(sum.Lines, lines...)
	return sum
}

// ChangeLines is the text the build result card and patchwire build show for
// a successful build. It is nil for no summary.
func ChangeLines(s *state.BuildSummary) []string {
	switch {
	case s == nil:
		return nil
	case s.First:
		return []string{fmt.Sprintf("First build. %s enabled.", plural(s.Enabled, "mod"))}
	case !s.Compared:
		return []string{fmt.Sprintf("%s enabled.", plural(s.Enabled, "mod"))}
	case len(s.Lines) == 0:
		return []string{"No changes since the last build."}
	}
	return s.Lines
}

func sortedNames[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
