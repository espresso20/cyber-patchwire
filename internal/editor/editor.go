// Package editor opens a player-made mod's script in an editor. The command is
// an argument list run with exec, never through a shell, so a file name with
// spaces or quotes is passed as one argument.
package editor

import (
	"fmt"
	"os/exec"
	"strconv"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
)

// Command is one program and its arguments.
type Command struct {
	Name string
	Args []string
}

// Plan returns the command that opens file at line (0 for no line) for the
// editor choice. Auto and an unknown choice behave as auto. has reports
// whether a program is on PATH.
func Plan(choice, file string, line int, has func(name string) bool) (Command, error) {
	target := file
	if line > 0 {
		target = file + ":" + strconv.Itoa(line)
	}
	code := func() Command {
		if line > 0 {
			return Command{Name: "code", Args: []string{"-g", target}}
		}
		return Command{Name: "code", Args: []string{"-g", file}}
	}
	switch choice {
	case config.EditorVSCode:
		if !has("code") {
			return Command{}, userErrorf("Visual Studio Code is not installed, or its code command is not on PATH. Choose another editor in Settings.")
		}
		return code(), nil
	case config.EditorDefault:
		return textCommand(file), nil
	default:
		if has("code") {
			return code(), nil
		}
		return textCommand(file), nil
	}
}

// Opener runs an editor command. LookPath and Run are replaceable so a test
// can use a fake PATH and record the command instead of starting an editor.
type Opener struct {
	LookPath func(name string) (string, error)
	Run      func(c Command) error
}

// Default is the Opener the app uses: the real PATH and exec.
func Default() Opener {
	return Opener{
		LookPath: exec.LookPath,
		Run: func(c Command) error {
			return exec.Command(c.Name, c.Args...).Run() //nolint:gosec // fixed programs, arguments passed as a list
		},
	}
}

// Open plans and runs the command for file at line in the chosen editor.
func (o Opener) Open(choice, file string, line int) error {
	has := func(name string) bool {
		_, err := o.LookPath(name)
		return err == nil
	}
	c, err := Plan(choice, file, line, has)
	if err != nil {
		return err
	}
	if err := o.Run(c); err != nil {
		return userErrorf("Could not open %s: %w", file, err)
	}
	return nil
}

// userErrorf makes an error whose text is shown to the player as it is.
func userErrorf(format string, a ...any) error { return fmt.Errorf(format, a...) }

// textCommand opens file in the platform's text editor: open -t on macOS.
func textCommand(file string) Command {
	argv := hostos.TextArgv(file)
	return Command{Name: argv[0], Args: argv[1:]}
}
