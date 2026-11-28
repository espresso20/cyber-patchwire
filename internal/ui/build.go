package ui

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/espresso20/cyber-patchwire/internal/build"
)

// BuildPanel shows the outcome of a build: green on success, cyan when the
// build was skipped as unchanged, red when it failed.
func (t Theme) BuildPanel(res build.Result) string {
	switch res.Status {
	case "ok":
		return t.Panel("Build", []string{
			fmt.Sprintf("%s %d mods slotted, %s warnings", buildLead(res.Warnings), len(res.Enabled), countText(res.Warnings)),
			fmt.Sprintf("Duration %.1fs", res.Duration.Seconds()),
		}, OK)
	case "skipped":
		return t.Panel("Build", []string{"Up to date. Your chrome is already slotted."}, Accent)
	case "failed":
		lines := []string{"Errors: " + countText(res.Errors)}
		names := make([]string, 0, len(res.Attributed))
		for name := range res.Attributed {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			lines = append(lines, "Mod: "+name)
		}
		if res.LogPath != "" {
			lines = append(lines, "Log: "+res.LogPath)
		}
		return t.Panel("Build failed", lines, Fail)
	}
	return t.Panel("Build", []string{"Status: " + res.Status}, Accent)
}

func countText(v *int) string {
	if v == nil {
		return "?"
	}
	return strconv.Itoa(*v)
}

// buildLead is "Build preem." only for a clean build; any warning (or an
// unknown count) gets the plain lead.
func buildLead(warnings *int) string {
	if warnings != nil && *warnings == 0 {
		return "Build preem."
	}
	return "Build done."
}
