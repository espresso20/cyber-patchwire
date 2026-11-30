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
		lines := []string{build.SlottedLine(len(res.Enabled), res.Warnings)}
		lines = append(lines, build.ChangeLines(res.Changes)...)
		lines = append(lines, fmt.Sprintf("Duration %.1fs", res.Duration.Seconds()))
		return t.Panel("Build", lines, OK)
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
