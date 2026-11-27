package doctor

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/espresso20/cp2077/internal/actionlog"
	"github.com/espresso20/cp2077/internal/config"
	"github.com/espresso20/cp2077/internal/state"
)

// LogTailLines is how many lines of the last build log doctor logs prints.
const LogTailLines = 80

// LastBuildLog returns the last build's log: the path in state when it
// exists, else the newest logs/build-*.log. It returns "" when there is none.
func LastBuildLog(p config.Paths, st *state.State) (string, error) {
	last, err := st.LastBuild()
	if err != nil {
		return "", err
	}
	if last != nil && last.LogPath != nil && *last.LogPath != "" && isFile(*last.LogPath) {
		return *last.LogPath, nil
	}
	if isDir(p.LogsDir) {
		logs, err := filepath.Glob(filepath.Join(p.LogsDir, "build-*.log"))
		if err != nil {
			return "", err
		}
		if len(logs) > 0 {
			sort.Strings(logs)
			return logs[len(logs)-1], nil
		}
	}
	return "", nil
}

// Logs prints the last build log's final lines. It returns 1 when there is no
// build log, else 0.
func Logs(p config.Paths, notify func(string)) (int, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return 0, err
	}
	log, err := LastBuildLog(p, st)
	if err != nil {
		return 0, err
	}
	if log == "" {
		notify("No build log found. Run build first.")
		return 1, nil
	}
	notify("Last build log: " + log)
	data, err := os.ReadFile(log)
	if err != nil {
		return 0, err
	}
	lines := pyLines(string(data))
	if len(lines) > LogTailLines {
		lines = lines[len(lines)-LogTailLines:]
	}
	for _, line := range lines {
		notify(line)
	}
	if err := actionlog.Record(p.ToolLog, "doctor logs", "ok", []string{log}); err != nil {
		return 0, err
	}
	return 0, nil
}

// statOK reports whether path is an existing regular file (following links).
func statOK(path string) (fs.FileInfo, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	return info, true
}
