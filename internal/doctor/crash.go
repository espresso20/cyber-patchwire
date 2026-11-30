package doctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

const (
	// TopFrames is how many frames of the faulting thread are kept.
	TopFrames = 15
	// UnifiedLogLines is how many lines of log show output are kept.
	UnifiedLogLines = 2000
	// LogShowTimeout bounds the log show run, in seconds.
	LogShowTimeout = 60 * time.Second
	crashWindow    = 24 * time.Hour
)

var crashPatterns = []string{"Cyberpunk2077*.ips", "Cyberpunk2077*.crash"}

// Frame is one stack frame of a crash report.
type Frame struct {
	Image  string
	Offset *big.Int // nil when the offset is not an integer
	Symbol string
}

// CrashInfo is one parsed .ips report.
type CrashInfo struct {
	File           string
	AppVersion     string
	Timestamp      string
	ExceptionType  string
	Signal         string
	Termination    any
	FaultingThread any
	Frames         []Frame
}

func frameText(f Frame) string {
	offset := "+?"
	if f.Offset != nil {
		offset = hexOffset(f.Offset)
	}
	symbol := f.Symbol
	if symbol == "" {
		symbol = "(no symbol)"
	}
	return f.Image + " " + offset + " " + symbol
}

// ParseIPS parses an .ips file: line 1 is a JSON header, the rest is a JSON body.
func ParseIPS(path string) (CrashInfo, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path is a crash report from the reports folder
	if err != nil {
		return CrashInfo{}, err
	}
	text := string(data)
	headerText, body, found := strings.Cut(text, "\n")
	if !found {
		return CrashInfo{}, errors.New("no body after the header line")
	}
	hv, err := decodeJSON(headerText)
	if err != nil {
		return CrashInfo{}, err
	}
	bv, err := decodeJSON(body)
	if err != nil {
		return CrashInfo{}, err
	}
	header, ok := hv.(map[string]any)
	if !ok {
		return CrashInfo{}, errors.New("header is not a JSON object")
	}
	bodyMap, ok := bv.(map[string]any)
	if !ok {
		return CrashInfo{}, errors.New("body is not a JSON object")
	}
	exc, _ := bodyMap["exception"].(map[string]any)
	if !truthy(bodyMap["exception"]) {
		exc = map[string]any{}
	}
	images, _ := bodyMap["usedImages"].([]any)
	threads, _ := bodyMap["threads"].([]any)
	var index any = json.Number("0")
	if v, ok := bodyMap["faultingThread"]; ok {
		index = v
	}
	var thread map[string]any
	if n, ok := asInt(index); ok && n.Sign() >= 0 && n.IsInt64() && n.Int64() < int64(len(threads)) {
		thread, _ = threads[n.Int64()].(map[string]any)
	}
	var frames []Frame
	rawFrames, _ := thread["frames"].([]any)
	for i, raw := range rawFrames {
		if i >= TopFrames {
			break
		}
		rf, _ := raw.(map[string]any)
		var image string
		idx := rf["imageIndex"]
		if n, ok := asInt(idx); ok && n.Sign() >= 0 && n.IsInt64() && n.Int64() < int64(len(images)) {
			im, _ := images[n.Int64()].(map[string]any)
			image = "image " + pyStr(idx)
			if truthy(im["name"]) {
				image = pyStr(im["name"])
			}
		} else {
			image = "unknown image (index " + pyStr(idx) + ")"
		}
		offset, _ := asInt(rf["imageOffset"])
		frames = append(frames, Frame{Image: image, Offset: offset, Symbol: pyStr(orDefault(rf["symbol"], ""))})
	}
	return CrashInfo{
		File:           filepath.Base(path),
		AppVersion:     pyStr(orDefault(header["app_version"], "unknown")),
		Timestamp:      pyStr(orDefault(header["timestamp"], "unknown")),
		ExceptionType:  pyStr(orDefault(exc["type"], "")),
		Signal:         pyStr(orDefault(exc["signal"], "")),
		Termination:    orDefault(bodyMap["termination"], map[string]any{}),
		FaultingThread: index,
		Frames:         frames,
	}, nil
}

// window returns the crash search start and the text that describes it.
func window(st *state.State, now time.Time) (time.Time, string, error) {
	launch, err := st.LastLaunch()
	if err != nil {
		return time.Time{}, "", err
	}
	if launch != nil && launch.Time != "" {
		if t, ok := parseISO(launch.Time); ok {
			return t, fmt.Sprintf("the last launch (%s)", launch.Time), nil
		}
	}
	return now.Add(-crashWindow), "the last 24 hours (no launch recorded)", nil
}

// parseISO reads the ISO 8601 times the tool writes, with or without an offset.
func parseISO(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05"} {
		var t time.Time
		var err error
		if layout == time.RFC3339Nano {
			t, err = time.Parse(layout, s)
		} else {
			t, err = time.ParseInLocation(layout, s, time.Local)
		}
		if err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func findCrashFiles(dir string, since time.Time) ([]string, error) {
	if !isDir(dir) {
		return nil, nil
	}
	var found []string
	for _, pattern := range crashPatterns {
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return nil, err
		}
		for _, path := range matches {
			info, ok := statOK(path)
			if ok && !info.ModTime().Before(since) {
				found = append(found, path)
			}
		}
	}
	sort.Strings(found)
	return found, nil
}

// copyFile copies data and keeps the modification time, as shutil.copy2 does.
func copyFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src) //nolint:gosec // path comes from the caller
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

type logRoot struct {
	label string
	root  string
	// skip is a folder under root that is never copied. The user-data root
	// holds the saves, and a bundle must never carry a player's saves.
	skip string
}

func copyLogsSince(roots []logRoot, since time.Time, dest string) (int, error) {
	copied := 0
	for _, r := range roots {
		if !isDir(r.root) {
			continue
		}
		err := filepath.WalkDir(r.root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if r.skip != "" && filepath.Clean(path) == filepath.Clean(r.skip) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".log") {
				return nil
			}
			info, ok := statOK(path)
			if !ok || info.ModTime().Before(since) {
				return nil
			}
			rel, err := filepath.Rel(r.root, path)
			if err != nil {
				return err
			}
			if err := copyFile(path, filepath.Join(dest, r.label, rel)); err != nil {
				return err
			}
			copied++
			return nil
		})
		if err != nil {
			return copied, err
		}
	}
	return copied, nil
}

func unifiedLog(since time.Time, bundle string, r Runner) (string, error) {
	start := since.Local().Format("2006-01-02 15:04:05")
	rc, out, errText := r.Run([]string{
		"log", "show", "--style", "compact", "--predicate", `process == "Cyberpunk2077"`, "--start", start,
	}, LogShowTimeout)
	if rc != 0 {
		note := strings.TrimSpace(errText)
		if note == "" {
			note = "no output"
		}
		return fmt.Sprintf("skipped: log show exited %d (%s)", rc, note), nil
	}
	lines := pyLines(out)
	if len(lines) > UnifiedLogLines {
		lines = lines[len(lines)-UnifiedLogLines:]
	}
	text := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(bundle, "unified.log"), []byte(text), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("saved, last %d line(s)", len(lines)), nil
}

func paragraph(infos []CrashInfo, unparsed []string, win string, bundle string) string {
	if len(infos) == 0 && len(unparsed) == 0 {
		return fmt.Sprintf("Crashed: no. No crash report for the game since %s. Bundle: %s.", win, bundle)
	}
	count := len(infos) + len(unparsed)
	parts := []string{fmt.Sprintf("Crashed: yes. %d crash report(s) since %s.", count, win)}
	if len(infos) > 0 {
		first := infos[0]
		top := "no frames"
		if len(first.Frames) > 0 {
			top = frameText(first.Frames[0])
		}
		exc := first.ExceptionType
		if exc == "" {
			exc = "unknown exception"
		}
		sig := first.Signal
		if sig == "" {
			sig = "no signal"
		}
		parts = append(parts, fmt.Sprintf("%s: %s (%s). Top frame: %s.", first.File, exc, sig, top))
	}
	if len(unparsed) > 0 {
		parts = append(parts, fmt.Sprintf("Not parsed: %s.", strings.Join(unparsed, ", ")))
	}
	parts = append(parts, fmt.Sprintf("Bundle: %s.", bundle))
	return strings.Join(parts, " ")
}

func summaryMD(in summaryInput) string {
	out := []string{
		"# patchwire crash report",
		"",
		"- Created: " + isoSeconds(in.Now),
		fmt.Sprintf("- Game version: %s (stock recorded: %s)", orWord(in.Version, "unknown"), orWord(in.StockVersion, "none")),
		fmt.Sprintf("- Window: %s (since %s)", in.Window, isoSeconds(in.Since)),
		fmt.Sprintf("- Crash files found: %d", in.CrashCount),
		"- Unified log: " + in.UnifiedNote,
		"",
		"## Summary",
		"",
		in.Paragraph,
		"",
		"## Crash reports",
		"",
	}
	if len(in.Infos) == 0 {
		out = append(out, "None.", "")
	}
	for _, info := range in.Infos {
		out = append(out,
			"### "+info.File,
			"",
			"- App version: "+info.AppVersion,
			"- Timestamp: "+info.Timestamp,
			fmt.Sprintf("- Exception: %s (%s)", orWord(info.ExceptionType, "unknown"), orWord(info.Signal, "no signal")),
			"- Termination: "+pyJSON(info.Termination),
			"- Faulting thread: "+pyStr(info.FaultingThread),
			"- Top frames:",
		)
		if len(info.Frames) == 0 {
			out = append(out, "  - none")
		}
		for i, f := range info.Frames {
			out = append(out, fmt.Sprintf("  %d. %s", i+1, frameText(f)))
		}
		out = append(out, "")
	}
	if len(in.Errors) > 0 {
		out = append(out, "## Parse errors", "")
		for _, e := range in.Errors {
			out = append(out, "- "+e)
		}
		out = append(out, "")
	}
	out = append(out, "## Enabled mods", "")
	if len(in.ModLines) == 0 {
		out = append(out, "none")
	} else {
		out = append(out, in.ModLines...)
	}
	out = append(out, "")
	return strings.Join(out, "\n") + "\n"
}

type summaryInput struct {
	Now          time.Time
	Version      string
	StockVersion string
	Window       string
	Since        time.Time
	CrashCount   int
	UnifiedNote  string
	Infos        []CrashInfo
	Errors       []string
	ModLines     []string
	Paragraph    string
}

func orWord(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func isoSeconds(t time.Time) string {
	return t.Format("2006-01-02T15:04:05-07:00")
}

// newBundleDir creates reports/<timestamp>, adding -2, -3 and so on when the
// name is taken.
func newBundleDir(reports string, now time.Time) (string, error) {
	base := filepath.Join(reports, now.Format("20060102-150405"))
	bundle := base
	for n := 2; ; n++ {
		if _, err := os.Stat(bundle); errors.Is(err, fs.ErrNotExist) {
			break
		}
		bundle = fmt.Sprintf("%s-%d", base, n)
	}
	if err := os.MkdirAll(bundle, 0o755); err != nil {
		return "", err
	}
	return bundle, nil
}

// Crash writes a diagnostic bundle under reports/ and prints where it is.
func Crash(p config.Paths, r Runner, steamUserdata string, notify func(string), now time.Time) (int, error) {
	_, err := writeBundle(p, r, steamUserdata, notify, now)
	return 0, err
}

// SupportBundle writes the same bundle as Crash and returns its folder.
func SupportBundle(p config.Paths, r Runner, steamUserdata string, now time.Time) (string, error) {
	return writeBundle(p, r, steamUserdata, func(string) {}, now)
}

func writeBundle(p config.Paths, r Runner, steamUserdata string, notify func(string), now time.Time) (string, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return "", err
	}
	since, win, err := window(st, now)
	if err != nil {
		return "", err
	}
	bundle, err := newBundleDir(p.ReportsDir, now)
	if err != nil {
		return "", err
	}

	crashFiles, err := findCrashFiles(p.CrashReports, since)
	if err != nil {
		return "", err
	}
	crashCopy := filepath.Join(bundle, "crash-reports")
	if err := os.Mkdir(crashCopy, 0o755); err != nil {
		return "", err
	}
	var infos []CrashInfo
	var unparsed, errs []string
	for _, path := range crashFiles {
		name := filepath.Base(path)
		if err := copyFile(path, filepath.Join(crashCopy, name)); err != nil {
			return "", err
		}
		if filepath.Ext(path) == ".ips" {
			info, err := ParseIPS(path)
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", name, err))
				continue
			}
			infos = append(infos, info)
		} else {
			unparsed = append(unparsed, name)
		}
	}

	note, err := unifiedLog(since, bundle, r)
	if err != nil {
		return "", err
	}

	log, err := LastBuildLog(p, st)
	if err != nil {
		return "", err
	}
	if log != "" {
		if err := copyFile(log, filepath.Join(bundle, "last-build.log")); err != nil {
			return "", err
		}
	}
	if isFile(p.StateFile) {
		if err := copyFile(p.StateFile, filepath.Join(bundle, "state.json")); err != nil {
			return "", err
		}
	}

	checks, err := Checks(p, r, steamUserdata)
	if err != nil {
		return "", err
	}
	var checkLines []string
	for _, c := range checks {
		checkLines = append(checkLines, c.Lines()...)
	}
	if err := os.WriteFile(filepath.Join(bundle, "doctor-check.txt"), []byte(strings.Join(checkLines, "\n")+"\n"), 0o644); err != nil {
		return "", err
	}

	cat, err := importer.Discover(p)
	if err != nil {
		return "", err
	}
	var modLines []string
	for _, m := range cat.Mods {
		flag := "disabled"
		if m.Enabled {
			flag = "enabled "
		}
		modLines = append(modLines, fmt.Sprintf("%s  %s  %s", flag, m.Name, m.SHA256))
	}
	if err := os.WriteFile(filepath.Join(bundle, "mods.txt"), []byte(strings.Join(modLines, "\n")+"\n"), 0o644); err != nil {
		return "", err
	}

	copiedLogs, err := copyLogsSince([]logRoot{
		{label: "r6-logs", root: filepath.Join(p.GameDir, "r6", "logs")},
		{label: "user-data", root: p.UserData, skip: p.SavesDir},
	}, since, filepath.Join(bundle, "game-logs"))
	if err != nil {
		return "", err
	}

	version := build.GameVersion(p)
	_, stockVersion, _, err := game.EffectiveStock(p, st)
	if err != nil {
		return "", err
	}
	para := paragraph(infos, unparsed, win, bundle)
	summary := summaryMD(summaryInput{
		Now: now, Version: version, StockVersion: stockVersion, Window: win, Since: since,
		CrashCount: len(crashFiles), UnifiedNote: note, Infos: infos, Errors: errs,
		ModLines: modLines, Paragraph: para,
	})
	if err := os.WriteFile(filepath.Join(bundle, "summary.md"), []byte(summary), 0o644); err != nil {
		return "", err
	}
	if err := actionlog.Record(p.ToolLog, "doctor crash", "ok", []string{bundle}); err != nil {
		return "", err
	}
	notify("Crash report bundle: " + bundle)
	notify(fmt.Sprintf("Copied %d game log file(s). Unified log: %s.", copiedLogs, note))
	notify(para)
	return bundle, nil
}
