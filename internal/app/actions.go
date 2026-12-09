package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

// ErrNoModsFolder is what ScanDownloads returns while no mods folder is chosen.
var ErrNoModsFolder = tui.ErrNoModsFolder

// ActionResult is the outcome of a Setup or Doctor action. A failure is a
// returned error, with its text written for the person, not a result.
type ActionResult struct {
	OK bool `json:"ok"`
	// Line is the one sentence to show.
	Line string `json:"line"`
	// Output is what the code reported while it ran, one line each.
	Output []string `json:"output"`
	// Kept lists what was left alone, in plain words.
	Kept []string `json:"kept,omitempty"`
}

// GameCandidate is one game folder FindGames found.
type GameCandidate struct {
	Path    string `json:"path"`
	Source  string `json:"source"`
	Version string `json:"version"`
}

// FindGames lists the game folders found in Steam, Applications and GOG.
func (a *App) FindGames() []GameCandidate {
	found := a.be.FindGames()
	out := make([]GameCandidate, 0, len(found))
	for _, c := range found {
		out = append(out, GameCandidate{Path: c.Path, Source: c.Source, Version: c.Version})
	}
	return out
}

// SetGameDir checks dir with the same rule the terminal app uses and saves it
// as the game folder. The error says what is missing from a bad folder.
func (a *App) SetGameDir(dir string) (ActionResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ActionResult{}, ErrUninstalled
	}
	if strings.TrimSpace(dir) == "" {
		return ActionResult{}, userError("No folder was given.")
	}
	if err := a.be.SetGameDir(dir); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{OK: true, Line: "Game folder saved: " + strings.TrimSpace(dir), Output: []string{}}, nil
}

// PickGameDir opens the system folder chooser and saves the folder chosen.
// Cancelling the chooser is not an error: OK is false and Line is empty.
func (a *App) PickGameDir() (ActionResult, error) {
	if a.PickDir == nil {
		return ActionResult{}, userError("The folder chooser is not available here.")
	}
	dir, err := a.PickDir()
	if err != nil {
		return ActionResult{}, err
	}
	if dir == "" {
		return ActionResult{Output: []string{}}, nil
	}
	return a.SetGameDir(dir)
}

// ModsFolder returns the folder mod downloads are kept in, or "" when none is
// chosen yet.
func (a *App) ModsFolder() (string, error) {
	return a.be.ModsFolder(), nil
}

// PickModsFolder opens the system folder chooser, starting in the mods folder
// or ~/Downloads, and saves the folder chosen. Cancelling returns "" and saves
// nothing.
func (a *App) PickModsFolder() (string, error) {
	if a.PickModsDir == nil {
		return "", userError("The folder chooser is not available here.")
	}
	start := a.be.ModsFolder()
	if start == "" {
		start = importer.DefaultDownloads()
	}
	dir, err := a.PickModsDir(start)
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", nil
	}
	if err := a.saveModsFolder(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// UseDownloadsFolder saves the user's Downloads folder as the mods folder,
// for screens with no folder chooser (the controller interface).
func (a *App) UseDownloadsFolder() (string, error) {
	dir := importer.DefaultDownloads()
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "", userError("There is no Downloads folder at " + dir + ".")
	}
	if err := a.saveModsFolder(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// CreateModsFolder makes ~/Downloads/Cyberpunk Mods, saves it as the mods
// folder and returns it.
func (a *App) CreateModsFolder() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Downloads", "Cyberpunk Mods")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := a.saveModsFolder(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func (a *App) saveModsFolder(dir string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	return a.be.SetModsFolder(dir)
}

// InstallRedscriptPreview says what InstallRedscript will download, for the
// question before it, as the terminal app asks it.
func (a *App) InstallRedscriptPreview() string {
	r := setup.PinnedRelease()
	return fmt.Sprintf("This downloads redscript %s (%.1f MB) from github.com/jac3km4/redscript and unzips it into the game folder.",
		r.Version, float64(r.Size)/1e6)
}

// InstallRedscript downloads and installs the pinned redscript release, the
// same call as the terminal app's setup screen.
func (a *App) InstallRedscript() (ActionResult, error) {
	sess, err := a.begin()
	if err != nil {
		return ActionResult{}, err
	}
	defer a.end()
	if err := a.be.InstallRedscript(sess); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{
		OK:     true,
		Line:   "Redscript " + setup.PinnedRelease().Version + " is installed.",
		Output: sess.lines(),
	}, nil
}

// onceSession answers the first question yes and every later one no. The
// confirmation happened on the page before the call, which is the terminal
// app's red panel; any further question (deleting the compiler files) is
// answered no, so the app never deletes what it did not announce.
type onceSession struct {
	*session
	asked bool
}

func (s *onceSession) Confirm(string) bool {
	if s.asked {
		return false
	}
	s.asked = true
	return true
}

var _ tui.Session = (*onceSession)(nil)

// ResetPreview lists what Reset to stock will do, before it is confirmed. The
// terminal app's list says it will ask about the compiler files; this app
// does not ask, it keeps them, so that line is reworded to say so.
func (a *App) ResetPreview() []string {
	lines := a.be.ResetPreview()
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if rest, ok := strings.CutPrefix(l, "Ask before deleting "); ok {
			l = "Keep " + rest
		}
		out = append(out, l)
	}
	return out
}

// UninstallPreview lists what Uninstall will do, before it is confirmed.
func (a *App) UninstallPreview() []string { return a.be.UninstallPreview() }

// Reset restores the stock cache and removes the mod scripts, the same call
// as the terminal app's reset. The compiler files in the game folder are left
// alone, because the terminal app asks about them and this app does not.
func (a *App) Reset() (ActionResult, error) {
	sess, err := a.begin()
	if err != nil {
		return ActionResult{}, err
	}
	defer a.end()
	if err := a.be.Reset(&onceSession{session: sess}); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{
		OK:     true,
		Line:   "The game's original scripts are back and the mod scripts are removed.",
		Output: sess.lines(),
		Kept: []string{
			"Your mods and settings in the PatchWire folder.",
			"The compiler files (scc) in the game folder. Run patchwire reset in a terminal to be asked about them.",
		},
	}, nil
}

// Uninstall is `patchwire reset --uninstall --yes`: the page has already made
// the person type the word. When it succeeds the app is finished until it is
// relaunched, and every later write is refused.
func (a *App) Uninstall() (ActionResult, error) {
	sess, err := a.begin()
	if err != nil {
		return ActionResult{}, err
	}
	defer a.end()
	if err := a.be.Uninstall(&onceSession{session: sess}); err != nil {
		return ActionResult{}, err
	}
	a.mu.Lock()
	a.gone = true
	a.mu.Unlock()
	return ActionResult{
		OK:     true,
		Line:   "Uninstalled. The game is back to stock.",
		Output: sess.lines(),
		Kept:   []string{"Your mods and settings in the PatchWire folder."},
	}, nil
}

// Uninstalled reports whether Uninstall has run in this launch.
func (a *App) Uninstalled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.gone
}

// userError is an error whose text is a sentence shown to the person, so it
// keeps its capital and full stop.
func userError(msg string) error { return errors.New(msg) }
