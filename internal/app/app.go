// Package app is the back end of the desktop app. Its methods are bound to the
// window by Wails, so every exported method on App is callable from the page.
// It holds no logic of its own for mods, builds or the game: it calls the same
// code the terminal app calls, through the same Backend.
package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/compat"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/logview"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/nexus"
	"github.com/espresso20/cyber-patchwire/internal/notes"
	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/scriptscan"
	"github.com/espresso20/cyber-patchwire/internal/selfupdate"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/state"
	"github.com/espresso20/cyber-patchwire/internal/storage"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

// Backend is the part of the terminal app's backend this app uses, plus three
// small reads for the status strip and the log. tui.Real is the real one (see
// NewReal); tests use a fake.
type Backend interface {
	Catalog() (mods.Catalog, error)
	SetEnabled(name string, on bool) error
	// InspectDownload reads a downloaded archive and says whether it can be
	// installed. ScanDownloads does that for each candidate in a folder.
	InspectDownload(path string) (importer.Report, error)
	InstallDownload(path string) (importer.Manifest, error)
	ScanDownloads(dir string) ([]importer.Report, error)
	RemoveDownload(slug string) error
	SetSetting(mod, key string, v mods.Value) error
	ResetSetting(mod, key string) error
	Build(s tui.Session) (build.Result, error)
	Launch(s tui.Session) (game.LaunchResult, error)
	// Pending reports whether the next build would rebuild.
	Pending() bool
	Setup() []setup.Step
	// FindGames lists the game folders found in Steam, Applications and GOG.
	FindGames() []setup.Candidate
	// SetGameDir checks dir, saves it as game_dir and reloads the paths.
	SetGameDir(dir string) error
	// ModsFolder is the folder mod downloads are kept in, or "" when none is chosen.
	ModsFolder() string
	// SetModsFolder saves dir as the mods folder and reloads the paths.
	SetModsFolder(dir string) error
	// InstallRedscript downloads and installs the pinned redscript release.
	InstallRedscript(s tui.Session) error
	Reset(s tui.Session) error
	ResetPreview() []string
	Uninstall(s tui.Session) error
	UninstallPreview() []string
	Checks() ([]doctor.Check, int, error)
	GameVersion() string
	// RedscriptVersion is the compiler version from the newest build log.
	RedscriptVersion() string
	LastBuild() (*state.Build, error)
	// LogLines is the tail of the newest build log.
	LogLines(limit int) []string
	// LastProblems explains the errors in the newest build log, one sentence each.
	LastProblems() []build.Problem
	// ArchiveOverlaps lists archive mods that change the same game files.
	ArchiveOverlaps() (modarchive.OverlapReport, error)
	SavesInfo() (tui.SavesInfo, error)
	ListBackups() ([]saves.Backup, error)
	BackupNow(label string) (saves.Backup, error)
	RestoreBackup(id string) error
	DeleteBackup(id string) error
	SetBackupBeforeBuild(on bool) error
	RevealBackup(id string) error
	// ListSaves lists the saves in the save folder, newest first.
	ListSaves() ([]saves.SaveInfo, error)
	// SaveThumbnail returns save name's screenshot as a PNG data URL.
	SaveThumbnail(name string) (string, error)
	// ListBackupSaves lists the saves inside backup backupID.
	ListBackupSaves(backupID string) ([]saves.SaveInfo, error)
	// RestoreOneSave replaces one save folder with its copy in backup backupID.
	RestoreOneSave(backupID, saveName string) (saves.Backup, error)
	// PendingGameUpdate is a game update that has not been dealt with, or nil.
	// It only reads.
	PendingGameUpdate() *state.GameUpdate
	// DetectGameUpdate is PendingGameUpdate, and it backs up the saves and
	// records the update the first time a new version is seen.
	DetectGameUpdate() (*state.GameUpdate, error)
	// RefreshStock settles the stock backup after a game update.
	RefreshStock(s tui.Session) (build.RefreshResult, error)
	// CheckRedscript compares the installed redscript with the known pairs.
	CheckRedscript() setup.RedscriptCheck
	// LaunchWithoutMods resets to stock and starts the game with no build.
	LaunchWithoutMods(s tui.Session) (bool, error)
	// LogSources lists the four log sources and their files.
	LogSources() []logview.Source
	ReadLog(source, file string, maxLines int) (logview.Reading, error)
	RevealLog(source, file string) error
	// SaveSupportBundle writes a support bundle, shows it in Finder and returns its path.
	SaveSupportBundle() (string, error)
	// Profiles is the profile manager over the current paths.
	Profiles() (*profiles.Manager, error)
	// The search for a broken mod. None of these builds.
	BisectStart() (doctor.BisectView, error)
	BisectStatus() (*doctor.BisectView, error)
	BisectSetup() (doctor.BisectView, error)
	BisectAnswer(verdict string) (doctor.BisectView, error)
	BisectRestore(disableCulprit bool) error
	BisectCancel() error
	// Nexus is the Nexus update service, nil when none is set up.
	Nexus() *nexus.Service
	// NexusAutoCheck is the once-a-day check switch.
	NexusAutoCheck() bool
	SetNexusAutoCheck(on bool) error
	// StorageReport measures PatchWire's folders. OldBuildLogs says what
	// DeleteOldBuildLogs would remove, and that is all it removes.
	StorageReport() []storage.Item
	OldBuildLogs() storage.Plan
	DeleteOldBuildLogs() (storage.Plan, error)
	RevealStorage(id string) error
	// SelfUpdate is the PatchWire update service, nil when none is set up.
	SelfUpdate() *selfupdate.Service
	// SelfUpdateInstaller and SelfUpdateSwapper do the install. They are nil or
	// zero where an install cannot happen.
	SelfUpdateInstaller() *selfupdate.Installer
	SelfUpdateSwapper() selfupdate.Swapper
	// SelfUpdateCheck is the switch for the once-a-day PatchWire update check.
	SelfUpdateCheck() bool
	SetSelfUpdateCheck(on bool) error
	// Compat is the works-on-Mac list service, nil when none is set up.
	Compat() *compat.Service
	// CompatRefresh is the switch for downloading the list.
	CompatRefresh() bool
	SetCompatRefresh(on bool) error
	// ChangedPlayerMods names the player-made mods that differ from the last
	// successful build. It only reads.
	ChangedPlayerMods() ([]string, error)
	// NewPlayerMods names the player-made mods that no successful build has
	// recorded yet, enabled or not. It only reads.
	NewPlayerMods() ([]string, error)
	// ModNotes is the note and tags kept for each mod. SaveModNotes writes them.
	ModNotes() (notes.Store, error)
	SaveModNotes(s notes.Store) error
	// NewMod makes a player-made mod folder: mod.json and a script.
	NewMod(name, description string) error
	// ScriptEditor is the editor choice for player-made scripts, one of the
	// config.Editor constants. SetScriptEditor saves it.
	ScriptEditor() string
	SetScriptEditor(choice string) error
	// CensorNudity reads the game's censor nudity option, true when censored.
	// SetCensorNudity changes it and refuses while the game runs.
	CensorNudity() (bool, error)
	SetCensorNudity(censored bool) error
	// OpenInEditor opens path at line in the chosen editor. Line 0 means no line.
	OpenInEditor(path string, line int) error
	// RevealPath shows a file or folder in Finder.
	RevealPath(path string) error
	// WatchMods calls onChange after the player's mod folders change. It
	// returns a stop function. Nil and no error means no watch.
	WatchMods(onChange func()) (func(), error)
	// FrameworkEnv is what the frameworks calls work on: the paths, the
	// release source, the game-running check and Steam's userdata folder.
	FrameworkEnv() (FrameworkEnv, error)
}

// App is what the window talks to.
type App struct {
	be Backend

	// Emit sends an event to the page. Wails sets it at startup. It may be nil.
	Emit func(event string, data ...any)

	// ErrorLogPath is errors.log in the logs folder, where LogError writes.
	// Empty when the data folder is unknown.
	ErrorLogPath string

	// mu serialises everything that writes, so a slider tick cannot land in
	// the middle of a build.
	mu      sync.Mutex
	running bool
	// gone is set once Uninstall has succeeded. Nothing that writes runs
	// after that, so a stale window cannot rebuild what was just removed.
	gone bool

	// Quit closes the window and the app. main sets it. The update helper
	// waits for the app to quit, so it must really quit. It may be nil.
	Quit func()

	// upMu guards the fields below. Only one install runs at a time.
	upMu     sync.Mutex
	updating bool
	upCancel context.CancelFunc

	// PickDir opens the system folder chooser and returns the folder, or ""
	// when the person cancels. main sets it. It may be nil.
	PickDir func() (string, error)
	// PickModsDir opens the system folder chooser at start and returns the
	// folder chosen, or "" when the person cancels. main sets it. It may be nil.
	PickModsDir func(start string) (string, error)
	// PickSaveProfile opens the system save dialog with name suggested and
	// returns the file chosen, or "" when the person cancels. main sets it.
	PickSaveProfile func(name string) (string, error)
	// PickOpenProfile opens the system open dialog for .patchwire-profile
	// files and returns the file chosen, or "". main sets it.
	PickOpenProfile func() (string, error)

	// stopWatch ends the mod folder watch. Nil until StartModWatch runs.
	stopWatch func()
}

// New returns an App over be.
func New(be Backend) *App { return &App{be: be} }

// ErrBusy is returned while a build is running.
var ErrBusy = errors.New("a build is already running")

// ErrUninstalled is returned by everything that writes once Uninstall has run.
var ErrUninstalled = errors.New("PatchWire has been uninstalled. Close and reopen the app to start again")

// EventBuildLine carries one line of build output, as a string.
const EventBuildLine = "build:line"

func (a *App) emit(event string, data ...any) {
	if a.Emit != nil {
		a.Emit(event, data...)
	}
}

// RangeInfo is one tier of a setting's note.
type RangeInfo struct {
	UpTo *float64 `json:"up_to,omitempty"`
	Tone string   `json:"tone"`
	Text string   `json:"text"`
}

// SettingInfo is one setting, in the shape the page draws.
type SettingInfo struct {
	Key     string      `json:"key"`
	Type    string      `json:"type"`
	Default any         `json:"default"`
	Min     *float64    `json:"min,omitempty"`
	Max     *float64    `json:"max,omitempty"`
	Step    float64     `json:"step"`
	Unit    string      `json:"unit,omitempty"`
	Label   string      `json:"label"`
	Help    string      `json:"help"`
	Details []string    `json:"details,omitempty"`
	Preview []string    `json:"preview,omitempty"`
	Ranges  []RangeInfo `json:"ranges,omitempty"`
}

// ModInfo is one mod with its current values.
type ModInfo struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Summary  string         `json:"summary"` // template, {value} still in it
	About    []string       `json:"about"`
	Enabled  bool           `json:"enabled"`
	Settings []SettingInfo  `json:"settings"`
	Values   map[string]any `json:"values"`
	Warnings []string       `json:"warnings,omitempty"`
	// Downloaded is true for a mod installed from a download. It has no
	// settings, and RemoveDownload deletes it.
	Downloaded bool `json:"downloaded"`
	// PlayerMade is true for a mod folder the player wrote, not a bundled or
	// downloaded one. The page marks these YOUR MOD.
	PlayerMade bool `json:"player_made"`
	// Changed is true for a player-made mod whose files differ from the last
	// successful build. The row shows CHANGED.
	Changed bool `json:"changed"`
	// New is true for a player-made mod that no successful build has seen
	// yet. The row shows NEW.
	New bool `json:"new"`
	// Note and Tags are what the player wrote about the mod. They are kept in
	// the state folder, never in the mod folder.
	Note string   `json:"note,omitempty"`
	Tags []string `json:"tags,omitempty"`
	// Download is the manifest summary of a downloaded mod: version, Nexus id,
	// kind, source file, install date and files. Absent for bundled mods.
	Download *mods.DownloadMeta `json:"download,omitempty"`
	// Update is set when Nexus has a newer version than the installed one.
	Update *UpdateInfo `json:"update,omitempty"`
	// Needs are the frameworks the mod needs, with whether the game has them.
	// Empty off Linux.
	Needs []ModNeed `json:"needs"`
}

// ModNeed is one framework a mod needs. State is "installed", "missing"
// (Turn on can install it) or "not ready" (its newest release did not
// compile here; Version says which).
type ModNeed struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
}

func modInfo(m mods.Mod) ModInfo {
	info := ModInfo{
		ID: m.Name, Title: m.Title, Summary: m.SummaryTemplate, About: m.About,
		Enabled: m.Enabled, Values: m.Values, Warnings: m.Warnings, Downloaded: m.Downloaded, PlayerMade: m.PlayerMade(), Download: m.Download,
		Settings: make([]SettingInfo, 0, len(m.Settings)),
	}
	if info.About == nil {
		info.About = []string{}
	}
	for _, s := range m.Settings {
		si := SettingInfo{
			Key: s.Key, Type: string(s.Kind), Default: s.Default, Min: s.Min, Max: s.Max,
			Step: s.Step, Unit: s.Unit, Label: s.Label, Help: s.Help,
			Details: s.Details, Preview: s.Preview,
		}
		for _, r := range s.Ranges {
			si.Ranges = append(si.Ranges, RangeInfo{UpTo: r.UpTo, Tone: r.Tone, Text: r.Text})
		}
		info.Settings = append(info.Settings, si)
	}
	return info
}

// ListMods returns every valid mod with its settings and current values.
func (a *App) ListMods() ([]ModInfo, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return nil, err
	}
	ups := a.updates(cat)
	changed := a.changedSet()
	fresh := a.newSet()
	kept, err := a.be.ModNotes()
	if err != nil {
		return nil, err
	}
	present := a.presentFrameworks()
	faults := a.frameworkFaults()
	out := make([]ModInfo, 0, len(cat.Mods))
	for _, m := range cat.Mods {
		info := modInfo(m)
		info.Needs = modNeeds(m, present, faults)
		info.Changed = changed[m.Name]
		info.New = fresh[m.Name]
		e := kept.Get(m.Name)
		info.Note, info.Tags = e.Note, e.Tags
		if u, ok := ups[m.Name]; ok {
			info.Update = &UpdateInfo{Version: u.Version, NexusID: u.NexusID}
		}
		out = append(out, info)
	}
	return out, nil
}

// ConflictPlace is where a mod declares the clashing code.
type ConflictPlace struct {
	Mod  string `json:"mod"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// ConflictInfo is one script conflict, in the shape the page draws. Level is
// info, warn or fail.
type ConflictInfo struct {
	Level   string          `json:"level"`
	Kind    string          `json:"kind"`
	Target  string          `json:"target"`
	Mods    []string        `json:"mods"`
	Titles  []string        `json:"titles"`
	Message string          `json:"message"`
	Places  []ConflictPlace `json:"places"`
}

func conflictInfos(list []scriptscan.Conflict) []ConflictInfo {
	out := make([]ConflictInfo, 0, len(list))
	for _, c := range list {
		info := ConflictInfo{
			Level: strings.ToLower(string(c.Level)), Kind: c.Kind, Target: c.Target,
			Mods: c.Mods, Titles: c.Titles, Message: c.Message, Places: []ConflictPlace{},
		}
		for _, pl := range c.Places {
			info.Places = append(info.Places, ConflictPlace{Mod: pl.Mod, File: pl.File, Line: pl.Line})
		}
		out = append(out, info)
	}
	return out
}

// ScriptConflicts compares the scripts of the enabled mods and lists the
// clashes, worst first. It reads the mods' files and writes nothing.
func (a *App) ScriptConflicts() ([]ConflictInfo, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return nil, err
	}
	return conflictInfos(scriptscan.Scan(cat.Scripted()).Conflicts), nil
}

// OverlapParty is one side of an archive overlap. ID is the mod's id, empty
// for a file the player put in the archive folder.
type OverlapParty struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Unmanaged bool   `json:"unmanaged"`
}

// OverlapInfo is a pair of archive sources that change the same game files.
// Winner is "a", "b" or "" when it is not known. Message says it in a sentence
// and says the winner is a prediction.
type OverlapInfo struct {
	A       OverlapParty `json:"a"`
	B       OverlapParty `json:"b"`
	Shared  int          `json:"shared"`
	Winner  string       `json:"winner"`
	Message string       `json:"message"`
}

// ArchiveOverlaps lists the pairs of archive mods, and of mods and the
// player's own files, that change the same game files. It reads archives and
// writes nothing but a cache.
func (a *App) ArchiveOverlaps() ([]OverlapInfo, error) {
	rep, err := a.be.ArchiveOverlaps()
	if err != nil {
		return nil, err
	}
	out := make([]OverlapInfo, 0, len(rep.Overlaps))
	for _, o := range rep.Overlaps {
		out = append(out, OverlapInfo{
			A: OverlapParty(o.A), B: OverlapParty(o.B), Shared: o.Shared, Winner: o.Winner, Message: o.Message,
		})
	}
	return out, nil
}

// ProblemInfo is one compiler error as a sentence, with the compiler's own
// lines in Raw for a Details disclosure.
type ProblemInfo struct {
	Mod      string `json:"mod"`
	Title    string `json:"title"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Kind     string `json:"kind"`
	Sentence string `json:"sentence"`
	Raw      string `json:"raw"`
}

func problemInfos(list []build.Problem) []ProblemInfo {
	out := make([]ProblemInfo, 0, len(list))
	for _, p := range list {
		out = append(out, ProblemInfo(p))
	}
	return out
}

// LastBuildProblems explains the errors in the newest build log, for the last-build area of Doctor.
func (a *App) LastBuildProblems() []ProblemInfo { return problemInfos(a.be.LastProblems()) }

// SetEnabled turns a mod on or off.
func (a *App) SetEnabled(id string, on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	return a.be.SetEnabled(id, on)
}

// InspectDownload reads the archive at path and reports what installing it
// would do: its name, version, kind, a verdict (ok, refused, installed or
// update) with plain-sentence reasons, and the files it would place. It writes
// nothing.
func (a *App) InspectDownload(path string) (importer.Report, error) {
	return a.be.InspectDownload(path)
}

// ScanDownloads lists the mod downloads in dir, newest first, each inspected.
// An empty dir means the mods folder, and ErrNoModsFolder when none is chosen.
// It reads only when called.
func (a *App) ScanDownloads(dir string) ([]importer.Report, error) {
	return a.be.ScanDownloads(dir)
}

// InstallDownload installs the archive at path. The mod reaches the game on
// the next build, so Status reports a pending build afterwards. A refused
// download comes back as an error whose text is the reasons.
func (a *App) InstallDownload(path string) (importer.Manifest, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return importer.Manifest{}, ErrUninstalled
	}
	return a.be.InstallDownload(path)
}

// RemoveDownload deletes a downloaded mod by its id. The game copy goes at the
// next build.
func (a *App) RemoveDownload(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	return a.be.RemoveDownload(id)
}

// ValueResult is what the page gets back after a value is saved: the value as
// stored (rounded and clamped) and the summary line redrawn for it.
type ValueResult struct {
	Value   any    `json:"value"`
	Summary string `json:"summary"`
}

func (a *App) find(id, key string) (mods.Mod, mods.Setting, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return mods.Mod{}, mods.Setting{}, err
	}
	for _, m := range cat.Mods {
		if m.Name != id {
			continue
		}
		for _, s := range m.Settings {
			if s.Key == key {
				return m, s, nil
			}
		}
		return mods.Mod{}, mods.Setting{}, fmt.Errorf("%s has no setting %q", id, key)
	}
	return mods.Mod{}, mods.Setting{}, fmt.Errorf("no mod named %q", id)
}

// SetValue saves a value for a setting. A number is rounded to the setting's
// step and clamped to its range, the way the terminal app's slider does it, so
// the page can send whatever the slider holds. A bool setting takes true or
// false and nothing else.
func (a *App) SetValue(id, key string, v any) (ValueResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ValueResult{}, ErrUninstalled
	}
	_, s, err := a.find(id, key)
	if err != nil {
		return ValueResult{}, err
	}
	var stored mods.Value
	switch x := v.(type) {
	case bool:
		if s.Kind != mods.KindBool {
			return ValueResult{}, fmt.Errorf("%s.%s is a number, not on or off", id, key)
		}
		stored = x
	case float64:
		if s.Kind == mods.KindBool {
			return ValueResult{}, fmt.Errorf("%s.%s is on or off, not a number", id, key)
		}
		stored = s.Normalize(x)
	default:
		return ValueResult{}, fmt.Errorf("%s.%s needs a number or true or false", id, key)
	}
	if err := a.be.SetSetting(id, key, stored); err != nil {
		return ValueResult{}, err
	}
	return a.result(id, s)
}

// ResetValue puts a setting back to its default and returns that default.
func (a *App) ResetValue(id, key string) (ValueResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ValueResult{}, ErrUninstalled
	}
	_, s, err := a.find(id, key)
	if err != nil {
		return ValueResult{}, err
	}
	if err := a.be.ResetSetting(id, key); err != nil {
		return ValueResult{}, err
	}
	return a.result(id, s)
}

// result re-reads the mod, so the page shows what was stored, not what it sent.
func (a *App) result(id string, s mods.Setting) (ValueResult, error) {
	m, _, err := a.find(id, s.Key)
	if err != nil {
		return ValueResult{}, err
	}
	return ValueResult{Value: m.Values[s.Key], Summary: m.Summary}, nil
}

// Build states, as the page reads them.
const (
	BuildOK      = "ok"
	BuildPending = "pending"
	BuildFailed  = "failed"
	BuildNever   = "never"
)

// StatusInfo feeds the strip along the top of the window.
type StatusInfo struct {
	Game       string `json:"game"`
	Redscript  string `json:"redscript"`
	ModsOn     int    `json:"modsOn"`
	ModsTotal  int    `json:"modsTotal"`
	BuildState string `json:"buildState"` // ok, pending, failed or never
	BuildOK    bool   `json:"buildOk"`    // true only when BuildState is ok
	LastBuild  string `json:"lastBuild"`  // RFC 3339, "" when never built
	// GameUpdated is true while a game update waits for a rebuild. The strip
	// shows the GAME UPDATED pill.
	GameUpdated bool `json:"gameUpdated"`
	// ModUpdates counts downloaded mods with a newer version on Nexus.
	ModUpdates int `json:"modUpdates"`
	// ModsChanged counts player-made mods that differ from the last build. The
	// strip asks for a build while it is not zero.
	ModsChanged int `json:"modsChanged"`
	// UpdateVersion is a newer PatchWire release, "" when there is none. The
	// strip shows the UPDATE AVAILABLE pill while it is set.
	UpdateVersion string `json:"updateVersion"`
}

// Status reads the strip. Pending comes from build.WouldRebuild, the same
// test the terminal app uses: the mods or their values differ from the last
// successful build, or the live cache is not the one that build wrote.
func (a *App) Status() (StatusInfo, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return StatusInfo{}, err
	}
	last, err := a.be.LastBuild()
	if err != nil {
		return StatusInfo{}, err
	}
	st := StatusInfo{
		Game:      orDash(a.be.GameVersion()),
		Redscript: orDash(a.be.RedscriptVersion()),
		ModsOn:    len(cat.Enabled()),
		ModsTotal: len(cat.Mods),
	}
	switch {
	case last == nil:
		st.BuildState = BuildNever
	case last.Result == "failed":
		st.BuildState = BuildFailed
		st.LastBuild = last.Time
	case a.be.Pending():
		st.BuildState = BuildPending
		st.LastBuild = last.Time
	default:
		st.BuildState = BuildOK
		st.LastBuild = last.Time
	}
	st.BuildOK = st.BuildState == BuildOK
	st.GameUpdated = a.be.PendingGameUpdate() != nil
	st.ModUpdates = len(a.updates(cat))
	st.ModsChanged = len(a.changedSet())
	// A new mod counts toward the strip prompt only while it is enabled. A
	// disabled one shows NEW and nothing else.
	fresh := a.newSet()
	for _, m := range cat.Mods {
		if m.Enabled && fresh[m.Name] {
			st.ModsChanged++
		}
	}
	st.UpdateVersion = a.selfUpdateVersion()
	return st, nil
}

func orDash(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

// BuildResult is the outcome of Build or Launch.
type BuildResult struct {
	OK       bool     `json:"ok"`
	Skipped  bool     `json:"skipped"` // nothing had changed, so nothing was compiled
	Launched bool     `json:"launched"`
	Mods     int      `json:"mods"`
	Warnings int      `json:"warnings"`
	Line     string   `json:"line"`  // the one line to show on success
	Error    string   `json:"error"` // plain text, "" on success
	Output   []string `json:"output"`
	LogPath  string   `json:"logPath,omitempty"`
	// Problems are the compiler errors that name a mod, one sentence each,
	// with the compiler's own lines in Raw.
	Problems []ProblemInfo `json:"problems"`
	// Conflicts are the script conflicts found before the compile.
	Conflicts []ConflictInfo `json:"conflicts"`
	// Changes is what changed since the last successful build, one sentence
	// each. Set only when the build succeeded.
	Changes []string `json:"changes"`
}

// session answers the build code's questions. The desktop app never confirms
// anything on its own, so every question is a no.
type session struct {
	emit func(string, ...any)
	mu   sync.Mutex
	out  []string
}

func (s *session) Say(line string) {
	s.mu.Lock()
	s.out = append(s.out, line)
	s.mu.Unlock()
	s.emit(EventBuildLine, line)
}

func (*session) Confirm(string) bool { return false }

func (*session) Input(string) (string, error) { return "", errors.New("no input in this view") }

func (s *session) lines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.out...)
}

func (a *App) begin() (*session, error) {
	a.mu.Lock()
	if a.gone {
		a.mu.Unlock()
		return nil, ErrUninstalled
	}
	if a.running {
		a.mu.Unlock()
		return nil, ErrBusy
	}
	a.running = true
	a.mu.Unlock()
	return &session{emit: a.emit}, nil
}

func (a *App) end() {
	a.mu.Lock()
	a.running = false
	a.mu.Unlock()
}

// Build runs the real build. Output lines go to the page as "build:line"
// events while it runs. A failed build is a result with OK false and the
// text in Error, not a returned error; an error means it could not start.
func (a *App) Build() (BuildResult, error) {
	sess, err := a.begin()
	if err != nil {
		return BuildResult{}, err
	}
	defer a.end()
	res, err := a.be.Build(sess)
	if refused, ok := gameUpdateRefusal(err, sess); ok {
		return refused, nil
	}
	if err != nil {
		a.logFailure("build", err.Error(), nil)
		return BuildResult{}, err
	}
	out := a.describe(res, sess)
	if !out.OK {
		a.logFailure("build", out.Error, &out)
	}
	return out, nil
}

// Launch builds when something changed, then starts the game through Steam.
func (a *App) Launch() (BuildResult, error) {
	sess, err := a.begin()
	if err != nil {
		return BuildResult{}, err
	}
	defer a.end()
	lr, err := a.be.Launch(sess)
	if refused, ok := gameUpdateRefusal(err, sess); ok {
		return refused, nil
	}
	if err != nil {
		a.logFailure("launch", err.Error(), nil)
		return BuildResult{}, err
	}
	out := a.describe(lr.Build, sess)
	if lr.Failed {
		out.OK = false
		return out, nil
	}
	out.Launched = lr.Built
	if out.Launched {
		out.Line += " Starting the game through Steam."
	}
	return out, nil
}

// gameUpdateRefusal turns the refusal a game update causes into a result the
// page shows as an error line, with the output so far.
func gameUpdateRefusal(err error, sess *session) (BuildResult, bool) {
	var ge *build.GameUpdatedError
	if !errors.As(err, &ge) {
		return BuildResult{}, false
	}
	return BuildResult{Error: ge.Error(), Output: sess.lines(), Problems: []ProblemInfo{}, Conflicts: []ConflictInfo{}}, true
}

func (a *App) describe(res build.Result, sess *session) BuildResult {
	out := BuildResult{
		Output: sess.lines(), LogPath: res.LogPath, Mods: len(res.Enabled),
		Problems: problemInfos(res.Problems), Conflicts: conflictInfos(res.Conflicts),
	}
	if res.Warnings != nil {
		out.Warnings = *res.Warnings
	}
	switch res.Status {
	case "ok":
		out.OK = true
		out.Line = build.SlottedLine(out.Mods, res.Warnings)
		out.Changes = build.ChangeLines(res.Changes)
	case "skipped":
		out.OK, out.Skipped = true, true
		out.Line = fmt.Sprintf("Nothing changed. %s already slotted.", plural(out.Mods, "mod"))
	case "cancelled":
		out.Error = "The build was cancelled. Nothing was changed."
	default:
		out.Error = failureText(res, out.Output)
	}
	return out
}

func failureText(res build.Result, output []string) string {
	text := "The build failed."
	if res.Errors != nil && *res.Errors > 0 {
		text = fmt.Sprintf("The build failed with %s.", plural(*res.Errors, "error"))
	}
	var detail []string
	for _, f := range res.FrameworkFaults {
		detail = append(detail, f.Sentence)
	}
	for _, pr := range res.Problems {
		detail = append(detail, pr.Sentence)
	}
	for _, l := range output {
		if len(res.Problems) > 0 || len(res.FrameworkFaults) > 0 {
			break
		}
		if strings.Contains(l, "ERROR") || strings.Contains(strings.ToLower(l), "error") {
			detail = append(detail, l)
		}
	}
	if len(detail) > 0 {
		text += " " + strings.Join(detail[:min(len(detail), 3)], " ")
	}
	if res.LogPath != "" {
		text += " Log: " + res.LogPath
	}
	return text
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// StepInfo is one Setup step.
type StepInfo struct {
	Key    string   `json:"key"`
	Title  string   `json:"title"`
	State  string   `json:"state"` // done, needed, blocked or unknown
	Detail string   `json:"detail"`
	What   string   `json:"what,omitempty"`
	Todo   []string `json:"todo,omitempty"`
	Action string   `json:"action,omitempty"`
	Copy   string   `json:"copy,omitempty"`
}

// SetupSteps runs the read-only setup checks.
func (a *App) SetupSteps() []StepInfo {
	steps := a.be.Setup()
	out := make([]StepInfo, 0, len(steps))
	for _, s := range steps {
		si := StepInfo{
			Key: s.Key, Title: s.Title, Detail: s.Detail, What: s.What, Todo: s.Todo, Action: s.Action,
			State: map[setup.State]string{setup.Done: "done", setup.Needed: "needed", setup.Blocked: "blocked"}[s.State],
		}
		if si.State == "" {
			si.State = "unknown"
		}
		if s.Action == "copy_launch_option" {
			si.Copy = setup.LaunchOption
		}
		out = append(out, si)
	}
	return out
}

// CheckInfo is one Doctor check. Files is set for a check whose items are
// files or folders the player can show in Finder.
type CheckInfo struct {
	Title  string      `json:"title"`
	State  string      `json:"state"` // ok, warn, fail or info
	Detail string      `json:"detail"`
	Extra  []string    `json:"extra,omitempty"`
	Files  []CheckFile `json:"files,omitempty"`
}

// CheckFile is one item of a Doctor check that has a file behind it.
type CheckFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// DoctorChecks runs the read-only health checks.
func (a *App) DoctorChecks() ([]CheckInfo, error) {
	checks, _, err := a.be.Checks()
	if err != nil {
		return nil, err
	}
	out := make([]CheckInfo, 0, len(checks))
	for _, c := range checks {
		state := map[string]string{"PASS": "ok", "WARN": "warn", "FAIL": "fail"}[c.Status]
		if state == "" {
			state = "info"
		}
		info := CheckInfo{Title: c.Label, State: state, Detail: c.Detail, Extra: c.Extra}
		if len(c.Paths) == len(c.Extra) {
			for i, name := range c.Extra {
				info.Files = append(info.Files, CheckFile{Name: name, Path: c.Paths[i]})
			}
		}
		out = append(out, info)
	}
	return out, nil
}

// RevealUnplaced shows a file or folder that the "Files PatchWire did not
// place" check lists. Any other path is refused.
func (a *App) RevealUnplaced(path string) error {
	checks, _, err := a.be.Checks()
	if err != nil {
		return err
	}
	for _, c := range checks {
		if c.Label != doctor.UnplacedLabel {
			continue
		}
		for _, p := range c.Paths {
			if p == path {
				return a.be.RevealPath(path)
			}
		}
	}
	return userErrorf("PatchWire does not list that file any more. Run the checks again.")
}

// LogLine is one line of the log panel. Level is info, warn, error or "".
type LogLine struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

// LogLines is the tail of the newest build log.
func (a *App) LogLines() []LogLine {
	var out []LogLine
	for _, l := range a.be.LogLines(60) {
		level := ""
		switch {
		case strings.HasPrefix(l, "[INFO"):
			level = "info"
		case strings.HasPrefix(l, "[WARN"):
			level = "warn"
		case strings.HasPrefix(l, "[ERROR"):
			level = "error"
		}
		out = append(out, LogLine{Level: level, Text: l})
	}
	return out
}
