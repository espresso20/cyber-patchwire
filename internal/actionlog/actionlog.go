// Package actionlog appends one line per action to logs/patchwire.log.
package actionlog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Now returns the current time as an ISO 8601 string with the local offset,
// in the same form as Python's datetime.isoformat(timespec="seconds").
func Now() string {
	return time.Now().Format("2006-01-02T15:04:05-07:00")
}

// Record appends "<time> | <action> | <result> | <paths>" to the log. An empty
// path list is written as "-".
func Record(logFile, action, result string, touched []string) error {
	if err := os.MkdirAll(filepath.Dir(logFile), 0o755); err != nil {
		return err
	}
	if err := renameLegacyLog(logFile); err != nil {
		return err
	}
	text := "-"
	if len(touched) > 0 {
		text = strings.Join(touched, ", ")
	}
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, werr := fmt.Fprintf(f, "%s | %s | %s | %s\n", Now(), action, result, text)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

// renameLegacyLog moves logs/cp2077.log to logs/patchwire.log when only the
// old name exists, so the history written before the rename is kept.
func renameLegacyLog(logFile string) error {
	if filepath.Base(logFile) != "patchwire.log" {
		return nil
	}
	legacy := filepath.Join(filepath.Dir(logFile), "cp2077.log")
	if _, err := os.Stat(logFile); err == nil {
		return nil
	}
	if _, err := os.Stat(legacy); err != nil {
		return nil
	}
	return os.Rename(legacy, logFile)
}
