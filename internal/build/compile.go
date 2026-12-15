package build

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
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
	args := []string{"-compile", scriptsRoot}
	for _, dir := range PluginScriptDirs(filepath.Dir(filepath.Dir(scriptsRoot))) {
		args = append(args, "-compile", dir)
	}
	cmd := exec.CommandContext(ctx, scc, args...) //nolint:gosec // scc from the game folder, our own arguments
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

// PluginScriptDirs lists the RED4ext plugin folders under gameDir that hold
// redscript files, such as red4ext/plugins/Codeware. RED4ext hands these to
// the game's own compiler at launch; PatchWire's build passes them to scc as
// well, so mods that use Codeware or Mod Settings compile. The macOS game has
// no red4ext folder, so there it is empty.
func PluginScriptDirs(gameDir string) []string {
	plugins := filepath.Join(gameDir, "red4ext", "plugins")
	entries, err := os.ReadDir(plugins)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(plugins, e.Name())
		found := false
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".reds") {
				found = true
				return filepath.SkipAll
			}
			return nil
		})
		if found {
			out = append(out, dir)
		}
	}
	sort.Strings(out)
	return out
}
