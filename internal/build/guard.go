package build

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// Values of state.GameUpdate.Stock.
const (
	StockNew  = "new"  // the backup was taken from the updated game files
	StockKept = "kept" // the old backup is still right
)

// GameUpdatedError is what Build and Launch return while a game update has
// not been dealt with.
type GameUpdatedError struct {
	Old, New string
}

func (e *GameUpdatedError) Error() string {
	return fmt.Sprintf("Cyberpunk updated to %s (was %s). Open Setup to update PatchWire for it.",
		unknownIfEmpty(e.New), unknownIfEmpty(e.Old))
}

// PendingGameUpdate says whether a game update is waiting for a rebuild. It
// only reads. The update is waiting when the game version differs from the
// version the stock backup was taken at, or when a recorded update has not
// been cleared by a successful build. Stock is "" until the stock backup has
// been settled; Build and Launch refuse until then.
func PendingGameUpdate(p config.Paths, st *state.State) *state.GameUpdate {
	cur := GameVersion(p)
	if cur == "" {
		return nil
	}
	rec := st.GameUpdate()
	if rec != nil && rec.New != cur {
		rec = nil // the game changed again, or went back: the record is stale
	}
	if old := st.StockGameVersion(); old != "" && old != cur {
		if rec != nil {
			return rec
		}
		return &state.GameUpdate{Old: old, New: cur}
	}
	return rec
}

// RecordGameUpdate backs up the saves with the game-update reason and records
// the update in state, once for each new version. It does nothing when the
// update is already recorded or there is no update. A failed backup is
// reported to notify and nothing is recorded, so the next call tries again.
func RecordGameUpdate(p config.Paths, st *state.State, notify func(string)) error {
	if notify == nil {
		notify = func(string) {}
	}
	pend := PendingGameUpdate(p, st)
	if pend == nil || pend.Detected != "" {
		return nil
	}
	rec := *pend
	rec.Detected = actionlog.Now()
	b, err := saves.ForPaths(p).Create(saves.ReasonGameUpdate, "")
	switch {
	case errors.Is(err, saves.ErrNoSaves):
		notify("There were no saves to back up.")
	case err != nil:
		notify("Could not back up your saves: " + err.Error())
		return err
	default:
		rec.SavesBackup = b.ID
		notify(fmt.Sprintf("Backed up %s after the game update.", plural(b.SaveCount, "save")))
	}
	st.SetGameUpdate(&rec)
	if err := st.Save(p.StateFile); err != nil {
		return err
	}
	return actionlog.Record(p.ToolLog, "game update detected", "ok", []string{p.StateFile})
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// guardGameUpdate runs first in every build. It records a new update, and
// refuses while the stock backup has not been settled. The bool is true when
// an update is waiting for this build to finish it.
func guardGameUpdate(p config.Paths, st *state.State, notify func(string)) (bool, error) {
	pend := PendingGameUpdate(p, st)
	if pend == nil {
		return false, nil
	}
	_ = RecordGameUpdate(p, st, notify) // a failed backup does not hide the refusal
	if pend.Stock == "" {
		return false, &GameUpdatedError{Old: pend.Old, New: pend.New}
	}
	return true, nil
}

// clearGameUpdate removes the game_update record. The caller saves state.
func clearGameUpdate(p config.Paths) error {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return err
	}
	if st.GameUpdate() == nil {
		return nil
	}
	st.SetGameUpdate(nil)
	if err := st.Save(p.StateFile); err != nil {
		return err
	}
	return actionlog.Record(p.ToolLog, "game update cleared", "ok", []string{p.StateFile})
}

// RefreshResult is what RefreshStock did.
type RefreshResult struct {
	Stock    string // StockNew, StockKept, or "" when there was no update
	Archived string // file name the old backup was kept under, for StockNew
	Message  string
}

// RefreshStock settles the stock backup after a game update, so that an old
// backup is never restored over a newer game. The live cache decides:
//   - it holds PatchWire's last build, or still equals the old stock: the
//     update did not touch it, the old backup is still right (StockKept);
//   - it matches neither: the update replaced the scripts. The old backup is
//     archived as final.redscripts.stock.<oldversion> and the live cache
//     becomes the stock (StockNew);
//   - anything else is a StockError and nothing is changed.
//
// It saves state.
func RefreshStock(p config.Paths, st *state.State, notify func(string)) (RefreshResult, error) {
	if notify == nil {
		notify = func(string) {}
	}
	pend := PendingGameUpdate(p, st)
	if pend == nil {
		return RefreshResult{Message: "The game version matches the stock backup. Nothing to refresh."}, nil
	}
	if pend.Stock != "" {
		return RefreshResult{Stock: pend.Stock, Message: "The stock backup is already settled for this game version."}, nil
	}
	stockSHA := st.StockSHA256()
	if !isFile(p.ScriptCache) {
		return RefreshResult{}, stockErrorf("The script cache is missing: %s. Verify the game files in Steam, then try again.", p.ScriptCache)
	}
	if !isFile(p.StockBackup) || stockSHA == "" {
		return RefreshResult{}, stockErrorf("There is no recorded stock backup to compare the game files with. Verify the game files in Steam, then build.")
	}
	if backupSHA, err := Sha256File(p.StockBackup); err != nil {
		return RefreshResult{}, err
	} else if backupSHA != stockSHA {
		return RefreshResult{}, stockErrorf("The stock backup %s does not match its record. Nothing was changed. Verify the game files in Steam, then build.", p.StockBackup)
	}
	current, err := Sha256File(p.ScriptCache)
	if err != nil {
		return RefreshResult{}, err
	}
	built := ""
	if last, err := st.LastBuild(); err != nil {
		return RefreshResult{}, err
	} else if last != nil && last.CacheSHA256 != nil {
		built = *last.CacheSHA256
	}

	var res RefreshResult
	switch {
	case current == stockSHA || (built != "" && current == built):
		st.SetStock(stockSHA, pend.New)
		res = RefreshResult{Stock: StockKept, Message: fmt.Sprintf(
			"The update left the script cache alone, so the stock backup from %s is still right. It is now recorded for %s.",
			unknownIfEmpty(pend.Old), pend.New)}
	default:
		suspected, err := redscriptBuildSuspected(p, current, built)
		if err != nil {
			return RefreshResult{}, err
		}
		if suspected {
			return RefreshResult{}, stockErrorf("The script cache looks like a redscript build that PatchWire did not make, not the game's own file. Nothing was changed. Verify the game files in Steam, then try again.")
		}
		oldCopy, err := moveAside(p, st)
		if err != nil {
			return RefreshResult{}, err
		}
		if err := writeStock(p, st, current, pend.New); err != nil {
			return RefreshResult{}, err
		}
		res = RefreshResult{Stock: StockNew, Archived: filepath.Base(oldCopy), Message: fmt.Sprintf(
			"The update replaced the game's scripts. The new ones are backed up as the stock, and the old backup is kept as %s.",
			filepath.Base(oldCopy))}
		if err := parkStaleBK(p, current, pend.Old, notify); err != nil {
			return RefreshResult{}, err
		}
	}
	rec := st.GameUpdate()
	if rec == nil || rec.New != pend.New {
		cp := *pend
		rec = &cp
	}
	rec.Stock = res.Stock
	st.SetGameUpdate(rec)
	if err := st.Save(p.StateFile); err != nil {
		return RefreshResult{}, err
	}
	notify(res.Message)
	return res, actionlog.Record(p.ToolLog, "game update stock "+res.Stock, "ok", []string{p.StockBackup, p.StockSHAFile, p.StateFile})
}

// parkStaleBK moves final.redscripts.bk out of the way when it is not the new
// stock. It is the copy scc made of the old game's scripts, and must not be
// left where it could pass for the new ones.
func parkStaleBK(p config.Paths, newStock, oldVersion string, notify func(string)) error {
	if !isFile(p.ScriptCacheBK) {
		return nil
	}
	if sha, err := Sha256File(p.ScriptCacheBK); err == nil && sha == newStock {
		return nil
	}
	if oldVersion == "" {
		oldVersion = "unknown"
	}
	dst := filepath.Join(p.BackupsDir, "final.redscripts.bk."+oldVersion)
	if _, err := os.Stat(dst); err == nil {
		return stockErrorf("cannot move the old .bk file: %s already exists", dst)
	}
	if err := os.MkdirAll(p.BackupsDir, 0o755); err != nil {
		return err
	}
	if err := os.Rename(p.ScriptCacheBK, dst); err != nil {
		return err
	}
	notify("Moved the old " + filepath.Base(p.ScriptCacheBK) + " to " + dst + ".")
	return nil
}
