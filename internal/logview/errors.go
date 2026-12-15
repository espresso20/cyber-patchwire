package logview

import (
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

// AppendError adds a dated entry to an errors.log: where says what was being
// done; message may span lines.
func AppendError(path, where, message string) error {
	errLogMu.Lock()
	defer errLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if st, err := os.Stat(path); err == nil && st.Size() > errLogMax {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644) //nolint:gosec // PatchWire's own log
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	body := strings.TrimRight(strings.ReplaceAll(message, "\r\n", "\n"), "\n")
	body = strings.ReplaceAll(body, "\n", "\n    ")
	_, err = fmt.Fprintf(f, "%s | %s\n    %s\n", time.Now().Format(time.RFC3339), strings.TrimSpace(where), body)
	return err
}
