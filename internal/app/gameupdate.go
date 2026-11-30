package app

import (
	"fmt"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// GameUpdateInfo is the Game update step of Setup. Pending is false when the
// game version matches what PatchWire was last built for.
type GameUpdateInfo struct {
	Pending bool   `json:"pending"`
	Old     string `json:"old"`
	New     string `json:"new"`
	// Message is the sentence Build and Launch refuse with.
	Message string `json:"message"`
	// SavesBackup is the id of the backup made when the update was seen, ""
	// when there were no saves.
	SavesBackup string `json:"savesBackup"`
	// Stock is "" until the stock backup is settled, then "new" or "kept".
	Stock string `json:"stock"`
	// Untested is true when PatchWire has not been tried on the new version.
	Untested bool   `json:"untested"`
	Note     string `json:"note,omitempty"`
}

// GameUpdate reports whether the game was updated. The first time a new
// version is seen it also backs up the saves (reason game-update) and records
// the update, so call it once at start-up. A failed save backup is returned as
// the error and the info is still filled in.
func (a *App) GameUpdate() (GameUpdateInfo, error) {
	pend, err := a.be.DetectGameUpdate()
	return gameUpdateInfo(pend), err
}

func gameUpdateInfo(pend *state.GameUpdate) GameUpdateInfo {
	if pend == nil {
		return GameUpdateInfo{}
	}
	info := GameUpdateInfo{
		Pending: true, Old: pend.Old, New: pend.New, SavesBackup: pend.SavesBackup, Stock: pend.Stock,
		Message: (&build.GameUpdatedError{Old: pend.Old, New: pend.New}).Error(),
	}
	if _, ok := setup.KnownRedscript[pend.New]; !ok {
		info.Untested = true
		info.Note = fmt.Sprintf("Only %s is tested. The mods may still work. If the game crashes, use Doctor > Crash.", setup.TestedVersions[0])
	}
	return info
}

// RedscriptInfo is the answer to the Check redscript button.
type RedscriptInfo struct {
	Installed string `json:"installed"`
	Known     string `json:"known"`
	Latest    string `json:"latest"`
	Level     string `json:"level"` // ok, warn or info
	Message   string `json:"message"`
	// Release is the page of a newer release, "" when there is none.
	Release string `json:"release"`
	// CanInstall is true when Install redscript puts on the version the
	// message names.
	CanInstall bool `json:"canInstall"`
}

// CheckRedscript compares the installed redscript with the table of known
// pairs and, when online, with the newest GitHub release. It writes nothing.
func (a *App) CheckRedscript() RedscriptInfo {
	c := a.be.CheckRedscript()
	return RedscriptInfo(c)
}

// RefreshStock settles the stock backup after a game update. See
// build.RefreshStock for how it decides. A case it cannot decide is a
// returned error whose text says what to do.
func (a *App) RefreshStock() (ActionResult, error) {
	sess, err := a.begin()
	if err != nil {
		return ActionResult{}, err
	}
	defer a.end()
	res, err := a.be.RefreshStock(sess)
	if err != nil {
		return ActionResult{}, err
	}
	return ActionResult{OK: true, Line: res.Message, Output: sess.lines()}, nil
}

// LaunchWithoutMods puts the game back to stock and starts it, with no
// build. The page has asked first, the same as for Reset.
func (a *App) LaunchWithoutMods() (ActionResult, error) {
	sess, err := a.begin()
	if err != nil {
		return ActionResult{}, err
	}
	defer a.end()
	ok, err := a.be.LaunchWithoutMods(&onceSession{session: sess})
	if err != nil {
		return ActionResult{}, err
	}
	if !ok {
		return ActionResult{Line: "Nothing was changed.", Output: sess.lines()}, nil
	}
	return ActionResult{
		OK:     true,
		Line:   "The game's original scripts are back. Starting the game through Steam.",
		Output: sess.lines(),
	}, nil
}
