// Command patchwire builds private redscript mods into Cyberpunk 2077 (macOS).
package main

import (
	"bufio"
	"fmt"
	"os"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/cli"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/tui"
	"github.com/espresso20/cyber-patchwire/internal/ui"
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
	interactive := isTerminal(os.Stdin) && isTerminal(os.Stdout)
	if len(rest) == 0 {
		// No command: the app in a terminal, the help text otherwise.
		if interactive {
			return runApp(paths, noColor, false)
		}
		return app.Run([]string{"--help"})
	}
	// Bare setup in a terminal opens the wizard. With --check or a
	// subcommand, or without a terminal, the CLI answers as before.
	if interactive && len(rest) == 1 && rest[0] == "setup" {
		return runApp(paths, noColor, true)
	}
	return app.Run(append(rest, flagsFor(noColor)...))
}

// runApp starts the full screen app. onSetup opens it on the Setup screen.
func runApp(paths config.Paths, noColor, onSetup bool) int {
	be := &tui.Real{P: paths, Opener: game.OpenCommand{}}
	th := ui.Detect(os.Stdout, noColor)
	run := tui.Run
	if onSetup {
		run = tui.RunSetup
	}
	if err := run(be, th); err != nil {
		fmt.Fprintln(os.Stderr, "Error: "+err.Error())
		return 1
	}
	return 0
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

// findRepo picks the repo: PATCHWIRE_REPO, then the executable's repo, then the
// working directory's repo. See config.ResolveRepo.
func findRepo() (string, error) {
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	return config.ResolveRepo(config.OSEnv, exe, cwd)
}
