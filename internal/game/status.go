package game

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/state"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// Snapshot is what status shows: the panel fields and the menu's status bar.
type Snapshot struct {
	Fields []ui.Field
	Bar    ui.Bar
}

var redscriptRE = regexp.MustCompile(`Running REDscript (\d+\.\d+\.\d+)`)

// ParseRedscriptVersion returns the version from the last "Running REDscript
// X.Y.Z" line of a build log, or "" when there is none.
func ParseRedscriptVersion(log string) string {
	m := redscriptRE.FindAllStringSubmatch(log, -1)
	if len(m) == 0 {
		return ""
	}
	return m[len(m)-1][1]
}

// InstalledRedscript returns the redscript version from the newest build
// log, or "" when there is none.
func InstalledRedscript(p config.Paths) string {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return ""
	}
	v, _ := redscriptFromLastLog(p, st)
	return v
}

// Status gathers the summary that "status" prints and the menu's status bar
// shows. It writes nothing except the action log line.
func Status(p config.Paths) (Snapshot, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return Snapshot{}, err
	}
	version := build.GameVersion(p)
	stockSHA, stockVersion, stockNote, err := EffectiveStock(p, st)
	if err != nil {
		return Snapshot{}, err
	}
	cacheKind, _, err := build.CacheKind(p, st)
	if err != nil {
		return Snapshot{}, err
	}
	cat, err := importer.Discover(p)
	if err != nil {
		return Snapshot{}, err
	}
	var enabled []string
	for _, m := range cat.Enabled() {
		enabled = append(enabled, m.Name)
	}
	last, err := st.LastBuild()
	if err != nil {
		return Snapshot{}, err
	}
	launch, err := st.LastLaunch()
	if err != nil {
		return Snapshot{}, err
	}
	redscript, err := redscriptFromLastLog(p, st)
	if err != nil {
		return Snapshot{}, err
	}

	buildText := "none recorded"
	buildLevel := ui.LInfo
	barBuild := "none"
	barBuildLevel := ui.LInfo
	if last != nil {
		buildText = fmt.Sprintf("%s at %s", orNone(last.Result), orNone(last.Time))
		if last.Errors != nil {
			buildText += fmt.Sprintf(" (warnings %s, errors %s)", intText(last.Warnings), intText(last.Errors))
		}
		buildLevel, barBuildLevel = resultLevel(last.Result)
		barBuild = strings.ToUpper(last.Result) + " " + clockText(last.Time)
	}

	sccText := "missing"
	sccLevel := ui.LFail
	if isFile(p.SCC) {
		sccText = "present"
		sccLevel = ui.LOK
		if info, err := os.Stat(p.SCC); err == nil && info.Mode().Perm()&0o111 == 0 {
			sccText += " (not executable)"
			sccLevel = ui.LWarn
		}
	}

	stockRecord := stockNote
	if stockSHA != "" {
		stockRecord += " (sha256 " + stockSHA[:12] + ")"
	}

	enabledText := fmt.Sprint(len(enabled))
	if len(enabled) > 0 {
		enabledText += " (" + strings.Join(enabled, ", ") + ")"
	}

	launchText := "none recorded"
	if launch != nil && launch.Time != "" {
		launchText = launch.Time
	}

	cacheLevel := ui.LOK
	cacheBar := map[string]string{"stock": "stock", "last build": "built"}[cacheKind]
	switch cacheKind {
	case "unknown":
		cacheLevel = ui.LWarn
	case "missing":
		cacheLevel = ui.LFail
	}
	if cacheBar == "" {
		cacheBar = cacheKind
	}

	fields := []ui.Field{
		{Level: levelIf(version != ""), Label: "Game version", Value: fmt.Sprintf("%s (stock recorded: %s)", orUnknown(version), orNone2(stockVersion))},
		{Level: levelIf(isDir(p.GameDir)), Label: "Game folder", Value: fmt.Sprintf("%s (%s)", p.GameDir, presentOrMissing(isDir(p.GameDir)))},
		{Level: sccLevel, Label: "scc", Value: sccText},
		{Level: levelIf(isFile(p.StockBackup)), Label: "Stock backup", Value: fmt.Sprintf("%s (%s)", presentOrMissing(isFile(p.StockBackup)), p.StockBackup)},
		{Level: levelIf(stockSHA != ""), Label: "Stock record", Value: stockRecord},
		{Level: cacheLevel, Label: "Cache state", Value: fmt.Sprintf("%s (%s)", cacheKind, filepath.Base(p.ScriptCache))},
		{Level: ui.LInfo, Label: "Cache .bk file", Value: fmt.Sprintf("%s (%s)", presentOrAbsent(isFile(p.ScriptCacheBK)), filepath.Base(p.ScriptCacheBK))},
		{Level: ui.LInfo, Label: "Enabled mods", Value: enabledText},
	}
	if pend := build.PendingGameUpdate(p, st); pend != nil {
		fields = append([]ui.Field{{
			Level: ui.LFail, Label: "Game update",
			Value: fmt.Sprintf("Cyberpunk updated to %s (was %s). Builds are paused. Run patchwire setup game-update.", pend.New, pend.Old),
		}}, fields...)
	}
	if len(cat.Invalid) > 0 {
		names := make([]string, 0, len(cat.Invalid))
		for _, i := range cat.Invalid {
			names = append(names, i.Name)
		}
		fields = append(fields, ui.Field{Level: ui.LWarn, Label: "Invalid mod folders", Value: fmt.Sprintf("%d (%s)", len(cat.Invalid), strings.Join(names, ", "))})
	}
	fields = append(fields,
		ui.Field{Level: buildLevel, Label: "Last build", Value: buildText},
		ui.Field{Level: ui.LInfo, Label: "Last launch", Value: launchText},
	)
	if cacheKind == "unknown" {
		fields = append(fields, ui.Field{Level: ui.LWarn, Label: "Note", Value: "the live cache matches neither the stock backup nor the last build."})
	}

	bar := ui.Bar{
		Game: orUnknown(version), GameLevel: levelIf(version != ""),
		Redscript: orUnknown(redscript), RedLevel: levelIf(redscript != ""),
		Mods: fmt.Sprintf("%d/%d", len(enabled), len(cat.Mods)), ModsLevel: ui.LInfo,
		Build: barBuild, BuildLevel: barBuildLevel,
		Cache: cacheBar, CacheLevel: cacheLevel,
	}
	if err := actionlog.Record(p.ToolLog, "status", "ok", []string{p.StateFile}); err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Fields: fields, Bar: bar}, nil
}

// StatusLines is the plain-text form of Status, one line per field.
func StatusLines(p config.Paths) ([]string, error) {
	snap, err := Status(p)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, f := range snap.Fields {
		if f.Label == "Note" {
			lines = append(lines, "Note: "+f.Value)
			continue
		}
		lines = append(lines, fmt.Sprintf("%-18s%s", f.Label+":", f.Value))
	}
	return lines, nil
}

func levelIf(ok bool) ui.Level {
	if ok {
		return ui.LOK
	}
	return ui.LWarn
}

// resultLevel maps a build result onto a field level and a bar level.
func resultLevel(result string) (ui.Level, ui.Level) {
	switch result {
	case "ok", "skipped":
		return ui.LOK, ui.LOK
	case "failed":
		return ui.LFail, ui.LFail
	}
	return ui.LInfo, ui.LInfo
}

// clockText shortens an RFC 3339 time to HH:MM, or returns it unchanged.
func clockText(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Format("15:04")
	}
	return s
}

// redscriptFromLastLog reads the newest build log and returns its REDscript
// version, or "" when there is no log or no version line.
func redscriptFromLastLog(p config.Paths, st *state.State) (string, error) {
	path, err := build.LastBuildLog(p, st)
	if err != nil || path == "" {
		return "", err
	}
	data, err := os.ReadFile(path) //nolint:gosec // a build log the tool wrote
	if err != nil {
		return "", nil
	}
	return ParseRedscriptVersion(string(data)), nil
}
