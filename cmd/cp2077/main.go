// Command cp2077 builds private redscript mods into Cyberpunk 2077 (macOS).
package main

import (
	"bufio"
	"fmt"
	"os"

	"github.com/espresso20/cp2077/internal/build"
	"github.com/espresso20/cp2077/internal/cli"
	"github.com/espresso20/cp2077/internal/config"
	"github.com/espresso20/cp2077/internal/game"
	"github.com/espresso20/cp2077/internal/tui"
	"github.com/espresso20/cp2077/internal/ui"
	"golang.org/x/term"
)

func main() {
	os.Exit(run())
}

func run() int {
	args := os.Args[1:]
	noColor := false
	rest := args[:0:0]
	for _, a := range args {
		if a == "--no-color" {
			noColor = true
			continue
		}
		rest = append(rest, a)
	}
	repo, err := findRepo()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error: "+err.Error())
		return 1
	}
	paths, err := config.Load(repo, config.OSEnv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error: "+err.Error())
		return 1
	}
	app := &cli.App{
		Paths:    paths,
		In:       bufio.NewReader(os.Stdin),
		Out:      os.Stdout,
		Err:      os.Stderr,
		Compiler: build.ExecCompiler{},
		Opener:   game.OpenCommand{},
	}
	if len(rest) == 0 {
		// No command: the app in a terminal, the help text otherwise.
		if isTerminal(os.Stdin) && isTerminal(os.Stdout) {
			be := &tui.Real{P: paths, Opener: game.OpenCommand{}}
			if err := tui.Run(be, ui.Detect(os.Stdout, noColor)); err != nil {
				fmt.Fprintln(os.Stderr, "Error: "+err.Error())
				return 1
			}
			return 0
		}
		return app.Run([]string{"--help"})
	}
	return app.Run(append(rest, flagsFor(noColor)...))
}

// flagsFor passes --no-color on to cobra when it was given.
func flagsFor(noColor bool) []string {
	if noColor {
		return []string{"--no-color"}
	}
	return nil
}

func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

// findRepo picks the repo: CP2077_REPO, then the executable's repo, then the
// working directory's repo. See config.ResolveRepo.
func findRepo() (string, error) {
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	return config.ResolveRepo(config.OSEnv, exe, cwd)
}
