package doctor

import (
	"fmt"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// Env holds the side-effect boundaries. Tests replace each one.
type Env struct {
	Runner        Runner
	Compiler      build.Compiler // nil means the real scc
	Notify        func(string)
	Input         func(prompt string) (string, error)
	SteamUserdata string
	Now           func() time.Time
}

func (e Env) compiler() build.Compiler {
	if e.Compiler != nil {
		return e.Compiler
	}
	return build.ExecCompiler{}
}

func (e Env) runner() Runner {
	if e.Runner != nil {
		return e.Runner
	}
	return ExecRunner{}
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Safe builds with zero mods enabled. mod.json files are not changed. It
// refuses while a bisect session is open.
func Safe(p config.Paths, env Env) (int, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return 0, err
	}
	if session(st) != nil {
		env.Notify("A bisect session is in progress. Stop it first: patchwire doctor bisect --abort")
		return 1, nil
	}
	env.Notify("Safe mode: building with zero mods. mod.json files are not changed.")
	res, err := build.Run(p, build.Options{ZeroMods: true, Notify: env.Notify, Compiler: env.compiler()})
	if err != nil {
		return 0, err
	}
	if err := actionlog.Record(p.ToolLog, "doctor safe", res.Status, nil); err != nil {
		return 0, err
	}
	env.Notify("Run build to return to your enabled mods.")
	if res.Status == "ok" || res.Status == "skipped" {
		return 0, nil
	}
	return 1, nil
}

// Run dispatches one doctor subcommand and returns the exit code.
func Run(p config.Paths, name string, abort bool, env Env) (int, error) {
	switch name {
	case "check":
		return RunCheck(p, env.runner(), env.SteamUserdata, env.Notify)
	case "logs":
		return Logs(p, env.Notify)
	case "crash":
		return Crash(p, env.runner(), env.SteamUserdata, env.Notify, env.now())
	case "safe":
		return Safe(p, env)
	case "bisect":
		return Bisect(p, env, abort)
	}
	return 0, fmt.Errorf("unknown doctor subcommand: %s", strings.TrimSpace(name))
}
