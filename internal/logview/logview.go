// Package logview lists and reads the logs that matter when something goes
// wrong: PatchWire's own activity log, the build logs, the game's redscript log
// and the game's crash reports. It reads only files inside those four folders.
package logview

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// The four sources, as the page and the CLI name them.
const (
	Activity = "activity"
	// ErrorLog is the app's record of failed actions (app.LogError), kept
	// beside the activity log and listed with it.
	ErrorLog  = "errors.log"
	Builds    = "builds"
	Redscript = "redscript"
	Crashes   = "crashes"
)

// IDs lists the sources in the order the screen shows them.
var IDs = []string{Activity, Builds, Redscript, Crashes}

const (
	// DefaultLines is how many lines a log view shows before "Load all".
	DefaultLines = 2000
	// CrashLines is how many lines of a crash report are shown first.
	CrashLines = 200
	// maxBytes bounds how much of one file is read, so a runaway log cannot
	// fill memory. A file bigger than this is read from the end (from the
	// start for crash reports) and counts as cut.
	maxBytes = 32 << 20
)

// ErrUnknown is returned for a source or file that is not in the lists.
var ErrUnknown = errors.New("that is not one of PatchWire's logs")

// File is one log file.
type File struct {
	Name     string
	Size     int64
	Modified time.Time
}

// Source is one place logs live.
type Source struct {
	ID     string
	Title  string
	Dir    string
	Exists bool
	// Files is newest first. It is empty when the folder is missing or holds none.
	Files []File
}

// Line is one line of a log. Level is info, warn, error or "".
type Line struct {
	Level string
	Text  string
}

// Fact is one labelled value read from a crash report's header.
type Fact struct {
	Label string
	Value string
}

// Reading is the visible part of one log.
type Reading struct {
	Path  string
	Name  string
	Lines []Line
	// Cut says the log has more lines than Lines holds.
	Cut bool
	// Total is how many lines the file has (the part that was read).
	Total int
	Facts []Fact
}

func title(id string) string {
	switch id {
	case Activity:
		return "Activity"
	case Builds:
		return "Builds"
	case Redscript:
		return "redscript"
	case Crashes:
		return "Crashes"
	}
	return id
}

func dirOf(p config.Paths, id string) (string, bool) {
	switch id {
	case Activity:
		return filepath.Dir(p.ToolLog), true
	case Builds:
		return p.LogsDir, true
	case Redscript:
		return filepath.Join(p.GameDir, "r6", "logs"), true
	case Crashes:
		return p.CrashReports, true
	}
	return "", false
}

func matches(p config.Paths, id, name string) bool {
	switch id {
	case Activity:
		return name == filepath.Base(p.ToolLog) || name == ErrorLog
	case Builds:
		return strings.HasPrefix(name, "build-") && strings.HasSuffix(name, ".log")
	case Redscript:
		return strings.HasPrefix(name, "redscript") && strings.HasSuffix(name, ".log")
	case Crashes:
		ext := filepath.Ext(name)
		return strings.HasPrefix(name, "Cyberpunk2077") && (ext == ".ips" || ext == ".crash")
	}
	return false
}

// Sources lists every source with its folder and files. It writes nothing.
func Sources(p config.Paths) []Source {
	out := make([]Source, 0, len(IDs))
	for _, id := range IDs {
		out = append(out, source(p, id))
	}
	return out
}

func source(p config.Paths, id string) Source {
	dir, _ := dirOf(p, id)
	s := Source{ID: id, Title: title(id), Dir: dir}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return s
	}
	s.Exists = true
	entries, err := os.ReadDir(dir)
	if err != nil {
		return s
	}
	for _, e := range entries {
		if !matches(p, id, e.Name()) {
			continue
		}
		fi, err := e.Info()
		// A link is not listed: it could point anywhere.
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		s.Files = append(s.Files, File{Name: e.Name(), Size: fi.Size(), Modified: fi.ModTime()})
	}
	sort.Slice(s.Files, func(i, j int) bool {
		a, b := s.Files[i], s.Files[j]
		// Build log names carry their start time, which is what "newest"
		// means for them, as in build.LastBuildLog.
		if id == Builds {
			return a.Name > b.Name
		}
		if !a.Modified.Equal(b.Modified) {
			return a.Modified.After(b.Modified)
		}
		return a.Name > b.Name
	})
	return s
}

// Path resolves source and file to a path inside the source's folder. An empty
// file means the newest one. A name that is not in the source's list is
// refused, which rules out "..", separators and any file that is not a log.
func Path(p config.Paths, id, file string) (string, error) {
	if _, ok := dirOf(p, id); !ok {
		return "", fmt.Errorf("%w: unknown source %q", ErrUnknown, id)
	}
	s := source(p, id)
	if file == "" {
		if len(s.Files) == 0 {
			return "", nil
		}
		file = s.Files[0].Name
	}
	for _, f := range s.Files {
		if f.Name == file {
			return filepath.Join(s.Dir, f.Name), nil
		}
	}
	return "", fmt.Errorf("%w: %q", ErrUnknown, file)
}

// Level says how a line is tinted, by the same prefixes the Doctor build log uses.
func Level(line string) string {
	switch {
	case strings.HasPrefix(line, "[INFO"):
		return "info"
	case strings.HasPrefix(line, "[WARN"):
		return "warn"
	case strings.HasPrefix(line, "[ERROR"):
		return "error"
	}
	return ""
}

// Read returns the log's lines. Logs show their last maxLines lines, crash
// reports their first. A maxLines of 0 or less returns every line. An empty
// file name reads the newest file; with no files the reading is empty.
func Read(p config.Paths, id, file string, maxLines int) (Reading, error) {
	path, err := Path(p, id, file)
	if err != nil || path == "" {
		return Reading{}, err
	}
	fromStart := id == Crashes
	text, bytesCut, err := readText(path, fromStart)
	if err != nil {
		return Reading{}, err
	}
	if id == Crashes && filepath.Ext(path) == ".ips" && !bytesCut {
		text = prettyIPS(text)
	}
	all := splitLines(text)
	r := Reading{Path: path, Name: filepath.Base(path), Total: len(all), Cut: bytesCut}
	if maxLines > 0 && len(all) > maxLines {
		if fromStart {
			all = all[:maxLines]
		} else {
			all = all[len(all)-maxLines:]
		}
		r.Cut = true
	}
	r.Lines = make([]Line, 0, len(all))
	for _, l := range all {
		r.Lines = append(r.Lines, Line{Level: Level(l), Text: l})
	}
	if id == Crashes && filepath.Ext(path) == ".ips" {
		r.Facts = ipsFacts(path)
	}
	if id == Builds {
		r.Facts = buildFacts(p, path)
	}
	return r, nil
}

// buildFacts gives the build log of the last successful build what changed
// since the build before it. Other build logs get none.
func buildFacts(p config.Paths, path string) []Fact {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil
	}
	sum := st.LastSummary()
	if sum == nil || sum.LogPath == "" || filepath.Clean(sum.LogPath) != filepath.Clean(path) {
		return nil
	}
	return []Fact{{Label: "What changed", Value: strings.Join(build.ChangeLines(sum), " ")}}
}

// prettyIPS spreads the body of an .ips report over several lines, since the
// game's reports keep it on one. Text that is not an .ips stays as it is.
func prettyIPS(text string) string {
	header, body, found := strings.Cut(text, "\n")
	if !found {
		return text
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(strings.TrimSpace(body)), "", "  "); err != nil {
		return text
	}
	return header + "\n" + buf.String() + "\n"
}

func ipsFacts(path string) []Fact {
	info, err := doctor.ParseIPS(path)
	if err != nil {
		return nil
	}
	var out []Fact
	add := func(label, v string) {
		if v != "" && v != "unknown" {
			out = append(out, Fact{label, v})
		}
	}
	add("App version", info.AppVersion)
	add("Time", info.Timestamp)
	exc := info.ExceptionType
	if info.Signal != "" {
		exc = strings.TrimSpace(exc + " (" + info.Signal + ")")
	}
	add("Exception", exc)
	return out
}

// readText reads a file, or its first or last maxBytes when it is bigger.
func readText(path string, fromStart bool) (string, bool, error) {
	f, err := os.Open(path) //nolint:gosec // path comes from Path, which only returns listed log files
	if err != nil {
		return "", false, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	size := fi.Size()
	cut := false
	if size > maxBytes {
		cut = true
		if !fromStart {
			if _, err := f.Seek(size-maxBytes, io.SeekStart); err != nil {
				return "", false, err
			}
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return "", false, err
	}
	text := string(data)
	if cut {
		// Drop the half line at the edge that was cut.
		if fromStart {
			if i := strings.LastIndexByte(text, '\n'); i >= 0 {
				text = text[:i+1]
			}
		} else if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		}
	}
	return text, cut, nil
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	return strings.Split(text, "\n")
}
