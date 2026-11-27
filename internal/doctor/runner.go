// Package doctor holds the diagnostic commands: check, logs, crash, safe and
// bisect. It is a port of tool/cp2077/doctor.py. External commands (xattr,
// pgrep, log show) go through Runner so tests can replace them.
package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// Runner runs an external command and returns its exit code and output. A
// timeout of 0 means none. A timeout returns code 124 and no output; a
// missing program returns 127 and the error text.
type Runner interface {
	Run(argv []string, timeout time.Duration) (code int, stdout, stderr string)
}

// ExecRunner runs the real command.
type ExecRunner struct{}

// Run implements Runner with os/exec.
func (ExecRunner) Run(argv []string, timeout time.Duration) (int, string, string) {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // fixed argv from this package
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return 124, "", fmt.Sprintf("timed out after %d s", int(timeout.Seconds()))
	}
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	return 127, "", err.Error()
}
