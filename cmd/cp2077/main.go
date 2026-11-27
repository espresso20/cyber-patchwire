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
)

func main() {
	os.Exit(run())
}

func run() int {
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
	return app.Run(os.Args[1:])
}

// findRepo picks the repo: CP2077_REPO, then the executable's repo, then the
// working directory's repo. See config.ResolveRepo.
func findRepo() (string, error) {
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	return config.ResolveRepo(config.OSEnv, exe, cwd)
}
