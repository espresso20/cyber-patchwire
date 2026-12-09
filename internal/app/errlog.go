package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/logview"
)

// LogError appends a problem the page met to errors.log (ErrorLogPath):
// failed builds, failed actions and script errors. It is the file to read
// when something went wrong and the message is gone from the screen. where
// says what the user was doing; message may span lines.
func (a *App) LogError(where, message string) error {
	if a.ErrorLogPath == "" {
		return errors.New("no error log: PatchWire's data folder was not found")
	}
	return logview.AppendError(a.ErrorLogPath, where, message)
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
