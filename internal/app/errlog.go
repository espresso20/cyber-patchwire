package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// errLogMax is the size at which errors.log is moved to errors.log.1, so the
// file never grows without end.
const errLogMax = 1 << 20

var errLogMu sync.Mutex

// LogError appends a problem the page met to errors.log (ErrorLogPath):
// failed builds, failed actions and script errors. It is the file to read
// when something went wrong and the message is gone from the screen. where
// says what the user was doing; message may span lines.
func (a *App) LogError(where, message string) error {
	if a.ErrorLogPath == "" {
		return errors.New("no error log: PatchWire's data folder was not found")
	}
	errLogMu.Lock()
	defer errLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(a.ErrorLogPath), 0o755); err != nil {
		return err
	}
	if st, err := os.Stat(a.ErrorLogPath); err == nil && st.Size() > errLogMax {
		_ = os.Rename(a.ErrorLogPath, a.ErrorLogPath+".1")
	}
	f, err := os.OpenFile(a.ErrorLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	body := strings.TrimRight(strings.ReplaceAll(message, "\r\n", "\n"), "\n")
	body = strings.ReplaceAll(body, "\n", "\n    ")
	_, err = fmt.Fprintf(f, "%s | %s\n    %s\n", time.Now().Format(time.RFC3339), strings.TrimSpace(where), body)
	return err
}

// logFailure records a failed build or launch with its problems and the end
// of the compiler output. Without a log path it does nothing.
func (a *App) logFailure(where, msg string, r *BuildResult) {
	if a.ErrorLogPath == "" {
		return
	}
	lines := []string{msg}
	if r != nil {
		for _, p := range r.Problems {
			lines = append(lines, fmt.Sprintf("%s %s:%d %s", p.Mod, p.File, p.Line, firstNonEmpty(p.Sentence, p.Raw)))
		}
		out := r.Output
		if len(out) > 60 {
			out = out[len(out)-60:]
		}
		lines = append(lines, out...)
		if r.LogPath != "" {
			lines = append(lines, "full log: "+r.LogPath)
		}
	}
	_ = a.LogError(where, strings.Join(lines, "\n"))
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
