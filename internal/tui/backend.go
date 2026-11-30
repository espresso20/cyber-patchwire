package tui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// Session is what a long operation talks to. Say shows a line, Confirm asks
// a yes or no question and Input asks for one of a fixed set of keys (only
// the bisect verdict uses it).
type Session interface {
	Say(line string)
	Confirm(prompt string) bool
	Input(prompt string) (string, error)
}

// Backend is every side effect the app performs. The real one calls the
// packages; tests substitute a fake so no game files are touched.
type Backend interface {
	Status() (game.Snapshot, error)
	Catalog() (mods.Catalog, error)
	ModFiles(name string) ([]string, error)
	SetEnabled(name string, on bool) error
	SetSetting(mod, key string, v mods.Value) error
	ResetSetting(mod, key string) error
	NewMod(name, description string) error
	// RemoveDownload deletes a downloaded mod. The game copy goes at the next build.
	RemoveDownload(slug string) error
	Checks() ([]doctor.Check, int, error)
	Build(s Session) (build.Result, error)
	Launch(s Session) (game.LaunchResult, error)
	Doctor(s Session, name string, abort bool) (int, error)
	Reset(s Session) error
	ResetPreview() []string
	// Uninstall puts the game back to stock and removes the tool's setup.
	Uninstall(s Session) error
	UninstallPreview() []string
	SteamURL() string
	// Pending reports whether the next build would rebuild.
	Pending() bool
	// Setup runs the setup checklist. It writes nothing.
	Setup() []setup.Step
	// CopyText puts text on the clipboard.
	CopyText(text string) error
	// FindGames lists the game folders found in Steam, Applications and GOG.
	FindGames() []setup.Candidate
	// SetGameDir checks dir, saves it as game_dir and reloads the paths.
	SetGameDir(dir string) error
	// InstallRedscript downloads and installs the pinned redscript release.
	InstallRedscript(s Session) error
}

// Real is the Backend that works on the real repo and game. SetGameDir
// changes P, so Real is used through a pointer.
type Real struct {
	P             config.Paths
	Opener        game.Opener
	Runner        doctor.Runner
	SteamUserdata string
	Downloader    setup.Downloader
	// SavesRunning says whether the game runs. Nil means a real process check.
	SavesRunning func() (bool, error)
	// Reveal shows a file in Finder. Nil means open -R.
	Reveal func(path string) error
	// LatestRedscript reads the newest redscript release. Nil means GitHub.
	LatestRedscript setup.LatestFetcher
}

// Status implements Backend.
func (r *Real) Status() (game.Snapshot, error) { return game.Status(r.P) }

// Catalog implements Backend.
// The catalog holds the repo's mods first and the downloaded ones after them.
func (r *Real) Catalog() (mods.Catalog, error) {
	return importer.Discover(r.P)
}

// ModFiles implements Backend.
func (r *Real) ModFiles(name string) ([]string, error) {
	im := importer.New(r.P)
	if im.Has(name) {
		list, err := im.List()
		if err != nil {
			return nil, err
		}
		for _, m := range list {
			if m.Slug == name {
				files := make([]string, 0, len(m.Files))
				for _, f := range m.Files {
					files = append(files, f.Path)
				}
				return files, nil
			}
		}
	}
	return mods.Files(r.P.ModsDir, name)
}

// SetEnabled implements Backend and records the action.
func (r *Real) SetEnabled(name string, on bool) error {
	if im := importer.New(r.P); im.Has(name) {
		return im.SetEnabled(name, on)
	}
	path, err := mods.SetEnabled(r.P.ModsDir, name, on)
	if err != nil {
		return err
	}
	verb := "disable"
	if on {
		verb = "enable"
	}
	return actionlog.Record(r.P.ToolLog, "mods "+verb+" "+name, "ok", []string{path})
}

// RemoveDownload implements Backend. It deletes the mod's folder under
// downloaded/ and records the action.
func (r *Real) RemoveDownload(slug string) error { return importer.New(r.P).Remove(slug) }

// InspectDownload reads a downloaded archive and says whether it can be
// installed. It writes nothing.
func (r *Real) InspectDownload(path string) (importer.Report, error) {
	return importer.New(r.P).Inspect(path)
}

// InstallDownload installs a downloaded archive into downloaded/. The game
// folder is untouched until the next build.
func (r *Real) InstallDownload(path string) (importer.Manifest, error) {
	return importer.New(r.P).Install(path)
}

// ErrNoModsFolder is what ScanDownloads returns for an empty dir when the
// player has not chosen a mods folder yet.
var ErrNoModsFolder = userError("No mods folder chosen yet.")

// userError is an error whose text is a sentence for the person, so it keeps
// its capital and full stop.
func userError(msg string) error { return errors.New(msg) }

// ScanDownloads lists the candidate mod downloads in dir, each inspected. An
// empty dir means the mods folder, and ErrNoModsFolder when none is chosen.
func (r *Real) ScanDownloads(dir string) ([]importer.Report, error) {
	if dir == "" {
		if r.P.ModsFolder == "" {
			return nil, ErrNoModsFolder
		}
		dir = r.P.ModsFolder
	}
	return importer.New(r.P).Scan(dir)
}

// ModsFolder returns the folder the player keeps mod downloads in, or "".
func (r *Real) ModsFolder() string { return r.P.ModsFolder }

// SetModsFolder saves dir as the mods folder and reloads the paths.
func (r *Real) SetModsFolder(dir string) error {
	if err := config.SaveModsFolder(r.P, dir); err != nil {
		return err
	}
	p, err := config.LoadMode(r.P.Mode, r.P.Repo, config.OSEnv)
	if err != nil {
		return err
	}
	r.P = p
	return nil
}

// SetSetting implements Backend and records the action.
func (r *Real) SetSetting(mod, key string, v mods.Value) error {
	if err := mods.SetValue(r.P.SettingsFile, mod, key, v); err != nil {
		return err
	}
	return actionlog.Record(r.P.ToolLog, "mods set "+mod+" "+key, "ok", []string{r.P.SettingsFile})
}

// ResetSetting implements Backend and records the action.
func (r *Real) ResetSetting(mod, key string) error {
	if err := mods.ResetValue(r.P.SettingsFile, mod, key); err != nil {
		return err
	}
	return actionlog.Record(r.P.ToolLog, "mods reset "+mod+" "+key, "ok", []string{r.P.SettingsFile})
}

// NewMod implements Backend and records the action.
func (r *Real) NewMod(name, description string) error {
	dir, err := mods.New(r.P.ModsDir, name, description)
	if err != nil {
		return err
	}
	return actionlog.Record(r.P.ToolLog, "mods new "+name, "ok", []string{dir})
}

func (r *Real) env(s Session) doctor.Env {
	return doctor.Env{
		Runner:        r.Runner,
		Compiler:      build.ExecCompiler{},
		Notify:        s.Say,
		SteamUserdata: r.userdata(),
		Input:         s.Input,
	}
}

func (r *Real) userdata() string {
	if r.SteamUserdata != "" {
		return r.SteamUserdata
	}
	home, _ := userHome()
	return filepath.Join(home, "Library", "Application Support", "Steam", "userdata")
}

// Checks implements Backend.
func (r *Real) Checks() ([]doctor.Check, int, error) {
	runner := r.Runner
	if runner == nil {
		runner = doctor.ExecRunner{}
	}
	return doctor.CheckReport(r.P, runner, r.userdata())
}

// Build implements Backend.
func (r *Real) Build(s Session) (build.Result, error) {
	return build.Run(r.P, build.Options{Confirm: s.Confirm, Notify: s.Say, Compiler: build.ExecCompiler{}, BackupSaves: saves.BuildHook(r.P)})
}

// Launch implements Backend.
func (r *Real) Launch(s Session) (game.LaunchResult, error) {
	opener := r.Opener
	if opener == nil {
		opener = game.OpenCommand{}
	}
	return game.Launch(r.P, build.Options{Confirm: s.Confirm, Notify: s.Say, Compiler: build.ExecCompiler{}, BackupSaves: saves.BuildHook(r.P)}, opener)
}

// Doctor implements Backend for logs, crash, safe and bisect.
func (r *Real) Doctor(s Session, name string, abort bool) (int, error) {
	return doctor.Run(r.P, name, abort, r.env(s))
}

// Reset implements Backend.
func (r *Real) Reset(s Session) error {
	return game.Reset(r.P, game.ResetOptions{Confirm: s.Confirm, Notify: s.Say})
}

// ResetPreview lists what Reset will restore or delete, before it asks.
func (r *Real) ResetPreview() []string {
	p := r.P
	lines := []string{
		"Restore the stock cache at " + p.ScriptCache + ".",
		"Delete the patchwire folder " + p.OwnedScripts + ".",
	}
	if _, err := os.Stat(p.LegacyOwnedScripts); err == nil {
		lines = append(lines, "Delete the old cp2077 folder "+p.LegacyOwnedScripts+".")
	}
	if _, err := os.Stat(p.LegacyOverrideArchive); err == nil {
		lines = append(lines, "Delete the old override archive "+p.LegacyOverrideArchive+".")
	}
	return append(lines,
		"Delete "+p.ScriptCacheBK+" if it exists.",
		"Ask before deleting scc and libscc_lib.dylib in "+filepath.Dir(p.SCC)+".",
		"Repo mods and downloaded mods are not changed.",
	)
}

// Uninstall implements Backend. The typed word was the confirmation, so the
// session answers the first question itself.
func (r *Real) Uninstall(s Session) error {
	return game.Uninstall(r.P, game.UninstallOptions{Confirm: s.Confirm, Notify: s.Say, Runner: r.Runner})
}

// UninstallPreview lists what Uninstall will do, before the word is typed.
func (r *Real) UninstallPreview() []string { return game.UninstallPreview(r.P) }

// SteamURL implements Backend.
func (r *Real) SteamURL() string { return r.P.SteamLaunchURL }

// Pending implements Backend. It asks the build package whether the next
// build would rebuild, and answers true when that cannot be worked out.
func (r *Real) Pending() bool {
	st, err := state.Load(r.P.StateFile)
	if err != nil {
		return true
	}
	would, err := build.WouldRebuild(r.P, st)
	if err != nil {
		return true
	}
	return would
}

// Setup implements Backend. It runs the setup checks with the real runner.
func (r *Real) Setup() []setup.Step {
	runner := r.Runner
	if runner == nil {
		runner = doctor.ExecRunner{}
	}
	return setup.Steps(r.P, runner, r.userdata())
}

// FindGames implements Backend. The Steam libraries come from the default
// Steam folder; when they cannot be read, that folder alone is searched.
func (r *Real) FindGames() []setup.Candidate {
	home, _ := userHome()
	libs, err := setup.SteamLibraries(home)
	if err != nil {
		libs = []string{setup.DefaultSteamDir(home)}
	}
	return setup.FindGames(home, libs)
}

// SetGameDir implements Backend. A leading ~/ is expanded. The paths are
// reloaded so later calls use the new folder.
func (r *Real) SetGameDir(dir string) error {
	dir = config.ExpandHome(strings.TrimSpace(dir))
	if err := setup.ValidGameDir(dir); err != nil {
		return err
	}
	if err := setup.SaveGameDir(r.P.Repo, dir); err != nil {
		return err
	}
	p, err := config.LoadMode(r.P.Mode, r.P.Repo, config.OSEnv)
	if err != nil {
		return err
	}
	r.P = p
	return nil
}

// InstallRedscript implements Backend with the pinned release.
func (r *Real) InstallRedscript(s Session) error {
	dl := r.Downloader
	if dl == nil {
		dl = setup.HTTPDownloader{}
	}
	runner := r.Runner
	if runner == nil {
		runner = doctor.ExecRunner{}
	}
	return setup.InstallRedscript(r.P, setup.DefaultRelease, dl, runner, s.Say)
}

// CopyText implements Backend by piping text to pbcopy.
func (r *Real) CopyText(text string) error {
	cmd := exec.Command("pbcopy") //nolint:gosec // fixed command, text goes on stdin
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// PendingGameUpdate reports a game update that has not been dealt with, or
// nil. It only reads.
func (r *Real) PendingGameUpdate() *state.GameUpdate {
	st, err := state.Load(r.P.StateFile)
	if err != nil {
		return nil
	}
	return build.PendingGameUpdate(r.P, st)
}

// DetectGameUpdate is PendingGameUpdate, and on a new update it backs up the
// saves once and records the update.
func (r *Real) DetectGameUpdate() (*state.GameUpdate, error) {
	st, err := state.Load(r.P.StateFile)
	if err != nil {
		return nil, err
	}
	if build.PendingGameUpdate(r.P, st) == nil {
		return nil, nil
	}
	if err := build.RecordGameUpdate(r.P, st, func(string) {}); err != nil {
		return build.PendingGameUpdate(r.P, st), err
	}
	return build.PendingGameUpdate(r.P, st), nil
}

// RefreshStock settles the stock backup after a game update.
func (r *Real) RefreshStock(s Session) (build.RefreshResult, error) {
	st, err := state.Load(r.P.StateFile)
	if err != nil {
		return build.RefreshResult{}, err
	}
	if err := build.RecordGameUpdate(r.P, st, s.Say); err != nil {
		s.Say("Carrying on without a save backup: " + err.Error())
	}
	return build.RefreshStock(r.P, st, s.Say)
}

// CheckRedscript compares the installed redscript with the known pairs and,
// when online, with the newest release.
func (r *Real) CheckRedscript() setup.RedscriptCheck {
	latest := r.LatestRedscript
	if latest == nil {
		latest = setup.GitHubLatest(setup.LatestReleaseURL)
	}
	return setup.CheckRedscript(build.GameVersion(r.P), game.InstalledRedscript(r.P), latest)
}

// LaunchWithoutMods resets to stock and starts the game, with no build.
func (r *Real) LaunchWithoutMods(s Session) (bool, error) {
	opener := r.Opener
	if opener == nil {
		opener = game.OpenCommand{}
	}
	return game.LaunchWithoutMods(r.P, game.ResetOptions{Confirm: s.Confirm, Notify: s.Say}, opener)
}
