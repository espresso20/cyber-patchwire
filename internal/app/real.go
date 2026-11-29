package app

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/state"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

// Real is the Backend over the real repo and game. Mods, settings, builds,
// launch, setup and doctor are tui.Real, so the two apps cannot drift apart.
type Real struct {
	*tui.Real
}

// NewReal returns the real backend for paths.
func NewReal(p config.Paths) *Real {
	return &Real{Real: &tui.Real{P: p, Opener: game.OpenCommand{}}}
}

// GameVersion implements Backend.
func (r *Real) GameVersion() string { return build.GameVersion(r.P) }

// LastBuild implements Backend.
func (r *Real) LastBuild() (*state.Build, error) {
	st, err := state.Load(r.P.StateFile)
	if err != nil {
		return nil, err
	}
	return st.LastBuild()
}

func (r *Real) lastLog() string {
	st, err := state.Load(r.P.StateFile)
	if err != nil {
		return ""
	}
	path, err := build.LastBuildLog(r.P, st)
	if err != nil {
		return ""
	}
	return path
}

// RedscriptVersion implements Backend.
func (r *Real) RedscriptVersion() string {
	path := r.lastLog()
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path) //nolint:gosec // a build log the tool wrote
	if err != nil {
		return ""
	}
	return game.ParseRedscriptVersion(string(data))
}

// LogLines implements Backend.
func (r *Real) LogLines(maxLines int) []string {
	path := r.lastLog()
	if path == "" {
		return nil
	}
	f, err := os.Open(path) //nolint:gosec // a build log the tool wrote
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
		if len(lines) > maxLines {
			lines = lines[1:]
		}
	}
	return lines
}

// ResolveRepo finds the PatchWire folder. It tries what the command line
// tries (PATCHWIRE_REPO, then the repo holding the executable, then the
// working directory) and then builtRepo, the folder the app was built from.
// An app started from Finder has no useful working directory, and once it is
// copied out of the repo the executable's own folder no longer leads home,
// so the built-in path is what keeps it working.
func ResolveRepo(env config.Env, executable, cwd, builtRepo string) (string, error) {
	repo, err := config.ResolveRepo(env, executable, cwd)
	if err == nil {
		return repo, nil
	}
	if builtRepo != "" {
		if found, ferr := config.FindRepo(builtRepo); ferr == nil {
			return found, nil
		}
		return "", errors.New("PatchWire folder not found. It was " + filepath.Clean(builtRepo) +
			" when this app was built. Set PATCHWIRE_REPO or rebuild the app with make app")
	}
	return "", err
}

// Unavailable is the Backend used when the PatchWire folder cannot be found.
// Every call that can fail returns the reason, so the window shows it instead
// of crashing.
func Unavailable(reason error) Backend { return unavailable{reason} }

type unavailable struct{ err error }

func (u unavailable) Catalog() (mods.Catalog, error)             { return mods.Catalog{}, u.err }
func (u unavailable) SetEnabled(string, bool) error              { return u.err }
func (u unavailable) SetSetting(_, _ string, _ mods.Value) error { return u.err }
func (u unavailable) ResetSetting(_, _ string) error             { return u.err }
func (u unavailable) Build(tui.Session) (build.Result, error) {
	return build.Result{}, u.err
}

func (u unavailable) Launch(tui.Session) (game.LaunchResult, error) {
	return game.LaunchResult{}, u.err
}
func (unavailable) Pending() bool                          { return false }
func (unavailable) Setup() []setup.Step                    { return nil }
func (unavailable) FindGames() []setup.Candidate            { return nil }
func (u unavailable) SetGameDir(string) error               { return u.err }
func (u unavailable) InstallRedscript(tui.Session) error    { return u.err }
func (u unavailable) Reset(tui.Session) error               { return u.err }
func (unavailable) ResetPreview() []string                  { return nil }
func (u unavailable) Uninstall(tui.Session) error           { return u.err }
func (unavailable) UninstallPreview() []string              { return nil }
func (u unavailable) Checks() ([]doctor.Check, int, error) { return nil, 0, u.err }
func (unavailable) GameVersion() string                    { return "" }
func (unavailable) RedscriptVersion() string               { return "" }
func (u unavailable) LastBuild() (*state.Build, error)     { return nil, u.err }
func (unavailable) LogLines(int) []string                  { return nil }
