package app

import (
	"bufio"
	"os"
	"sync"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/editor"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/keychain"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/nexus"
	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/state"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

// Real is the Backend over the real repo and game. Mods, settings, builds,
// launch, setup and doctor are tui.Real, so the two apps cannot drift apart.
type Real struct {
	*tui.Real
	// Keys keeps the Nexus key. main sets the real Keychain. Nil means Nexus
	// features are off, which is what every test gets.
	Keys keychain.Store
	// NexusBase replaces the Nexus API address. Only tests set it.
	NexusBase string

	// Update replaces the build's own version and the GitHub address. Only
	// tests set it.
	Update *UpdateHooks

	// CompatOnline lets the works-on-Mac list be downloaded from GitHub. main
	// sets it. Left false, as in every test, the list is read but never fetched.
	CompatOnline bool
	// CompatURL replaces the address of the list, and counts as online. Only
	// tests set it. CompatInsecure allows plain HTTP to it.
	CompatURL      string
	CompatInsecure bool

	// Frameworks finds and downloads framework releases. Nil means GitHub.
	Frameworks frameworks.Source
	// GameRunning says whether the game runs, before a framework install,
	// update or remove. Nil means a real process check.
	GameRunning func() bool

	// Editor opens player-made scripts. NewReal sets the real one. Tests
	// replace the PATH lookup and the runner.
	Editor editor.Opener

	nxMu sync.Mutex
	nx   *nexus.Service
}

// NewReal returns the real backend for paths.
func NewReal(p config.Paths) *Real {
	return &Real{Real: &tui.Real{P: p, Opener: game.OpenCommand{}}, Editor: editor.Default()}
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

// LastProblems implements Backend.
func (r *Real) LastProblems() []build.Problem { return build.ExplainLastBuild(r.P) }

// ArchiveOverlaps implements Backend.
func (r *Real) ArchiveOverlaps() (modarchive.OverlapReport, error) {
	cat, err := importer.Discover(r.P)
	if err != nil {
		return modarchive.OverlapReport{}, err
	}
	return modarchive.Overlaps(r.P, cat.Enabled())
}

// Unavailable is the Backend used when the PatchWire folder cannot be found.
// Every call that can fail returns the reason, so the window shows it instead
// of crashing.
func Unavailable(reason error) Backend { return unavailable{reason} }

type unavailable struct{ err error }

func (u unavailable) Catalog() (mods.Catalog, error) { return mods.Catalog{}, u.err }
func (u unavailable) SetEnabled(string, bool) error  { return u.err }
func (u unavailable) InspectDownload(string) (importer.Report, error) {
	return importer.Report{}, u.err
}

func (u unavailable) InstallDownload(string) (importer.Manifest, error) {
	return importer.Manifest{}, u.err
}

func (u unavailable) ScanDownloads(string) ([]importer.Report, error) { return nil, u.err }
func (unavailable) ModsFolder() string                                { return "" }
func (u unavailable) SetModsFolder(string) error                      { return u.err }
func (u unavailable) RemoveDownload(string) error                     { return u.err }
func (u unavailable) SetSetting(_, _ string, _ mods.Value) error      { return u.err }
func (u unavailable) ResetSetting(_, _ string) error                  { return u.err }
func (u unavailable) Build(tui.Session) (build.Result, error) {
	return build.Result{}, u.err
}

func (u unavailable) Launch(tui.Session) (game.LaunchResult, error) {
	return game.LaunchResult{}, u.err
}
func (unavailable) Pending() bool                          { return false }
func (unavailable) Setup() []setup.Step                    { return nil }
func (unavailable) FindGames() []setup.Candidate           { return nil }
func (u unavailable) SetGameDir(string) error              { return u.err }
func (u unavailable) InstallRedscript(tui.Session) error   { return u.err }
func (u unavailable) Reset(tui.Session) error              { return u.err }
func (unavailable) ResetPreview() []string                 { return nil }
func (u unavailable) Uninstall(tui.Session) error          { return u.err }
func (unavailable) UninstallPreview() []string             { return nil }
func (u unavailable) Checks() ([]doctor.Check, int, error) { return nil, 0, u.err }
func (unavailable) GameVersion() string                    { return "" }
func (unavailable) RedscriptVersion() string               { return "" }
func (u unavailable) LastBuild() (*state.Build, error)     { return nil, u.err }
func (unavailable) LogLines(int) []string                  { return nil }
func (unavailable) LastProblems() []build.Problem          { return nil }
func (u unavailable) ArchiveOverlaps() (modarchive.OverlapReport, error) {
	return modarchive.OverlapReport{}, u.err
}

func (unavailable) PendingGameUpdate() *state.GameUpdate { return nil }
func (u unavailable) DetectGameUpdate() (*state.GameUpdate, error) {
	return nil, u.err
}

func (u unavailable) RefreshStock(tui.Session) (build.RefreshResult, error) {
	return build.RefreshResult{}, u.err
}
func (unavailable) CheckRedscript() setup.RedscriptCheck { return setup.RedscriptCheck{} }
func (u unavailable) LaunchWithoutMods(tui.Session) (bool, error) {
	return false, u.err
}

// Profiles implements Backend over the real paths.
func (r *Real) Profiles() (*profiles.Manager, error) { return r.Real.Profiles(), nil }

func (u unavailable) Profiles() (*profiles.Manager, error) { return nil, u.err }

func (u unavailable) BisectStart() (doctor.BisectView, error)   { return doctor.BisectView{}, u.err }
func (u unavailable) BisectStatus() (*doctor.BisectView, error) { return nil, u.err }
func (u unavailable) BisectSetup() (doctor.BisectView, error)   { return doctor.BisectView{}, u.err }

func (u unavailable) BisectAnswer(string) (doctor.BisectView, error) {
	return doctor.BisectView{}, u.err
}
func (u unavailable) BisectRestore(bool) error { return u.err }
func (u unavailable) BisectCancel() error      { return u.err }
