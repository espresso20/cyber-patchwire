package build

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// CompileOutput is what one scc run produced.
type CompileOutput struct {
	Output   string // stdout followed by stderr
	ExitCode int
	TimedOut bool
}

// Compiler runs scc -compile on the scripts root. The real implementation
// runs the game tool; tests use a fake.
type Compiler interface {
	Compile(scc, scriptsRoot string, timeout time.Duration) (CompileOutput, error)
}

// ExecCompiler runs the real scc binary.
type ExecCompiler struct{}

// Compile runs scc with a timeout. A timeout is not an error: it comes back
// with TimedOut set and an exit code of -1, as in the Python tool. On a
// timeout only the partial stdout is kept, plus a note.
func (ExecCompiler) Compile(scc, scriptsRoot string, timeout time.Duration) (CompileOutput, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, scc, "-compile", scriptsRoot)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		out := stdout.String() + fmt.Sprintf("\npatchwire: scc timed out after %d s\n", int(timeout.Seconds()))
		return CompileOutput{Output: out, ExitCode: -1, TimedOut: true}, nil
	}
	output := stdout.String() + stderr.String()
	if err == nil {
		return CompileOutput{Output: output, ExitCode: 0}, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return CompileOutput{Output: output, ExitCode: exitErr.ExitCode()}, nil
	}
	return CompileOutput{}, fmt.Errorf("run scc: %w", err)
}
