package tui

import (
	"errors"
	"fmt"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
)

// The search for a broken mod. The steps are the doctor package's, the same
// ones `patchwire doctor bisect` runs, so a search started in the terminal can
// be continued in the app and the other way round. None of these builds: the
// caller does that after BisectSetup, because it owns the build output.

// BisectStart saves the current setup and begins a search over the enabled
// mods. It ends with a round that has every mod off.
func (r *Real) BisectStart() (doctor.BisectView, error) { return doctor.BisectBegin(r.P, true) }

// BisectStatus returns the search in progress, or nil.
func (r *Real) BisectStatus() (*doctor.BisectView, error) { return doctor.BisectStatus(r.P) }

// BisectSetup switches the mods for the current round. Build next.
func (r *Real) BisectSetup() (doctor.BisectView, error) { return doctor.BisectSetup(r.P) }

// BisectAnswer records the player's answer for the current round: "broken"
// (the problem is still there) or "works". "bad" and "good", which the
// terminal uses, mean the same.
func (r *Real) BisectAnswer(verdict string) (doctor.BisectView, error) {
	switch verdict {
	case "broken", "bad":
		verdict = "bad"
	case "works", "good":
		verdict = "good"
	default:
		return doctor.BisectView{}, fmt.Errorf("the answer must be broken or works, not %q", verdict)
	}
	return doctor.BisectVerdict(r.P, verdict)
}

// BisectRestore puts the setup from before the search back, mods and settings,
// and ends the search. With disableCulprit it then switches off the mod the
// search named. The build is left pending; nothing builds here.
func (r *Real) BisectRestore(disableCulprit bool) error {
	view, err := doctor.BisectStatus(r.P)
	if err != nil {
		return err
	}
	if view == nil {
		return doctor.ErrBisectNone
	}
	if disableCulprit && (!view.Done || view.Culprit == "") {
		return errors.New("the search has not named a mod yet")
	}
	_, ok, err := r.Profiles().ApplyBisectOriginal()
	if err != nil {
		return err
	}
	if !ok {
		// A search from before the setup was saved: put back which mods were on.
		if err := doctor.BisectRestoreNames(r.P, view.Original); err != nil {
			return err
		}
	}
	if disableCulprit {
		if err := r.SetEnabled(view.Culprit, false); err != nil {
			return err
		}
	}
	if err := doctor.BisectClear(r.P); err != nil {
		return err
	}
	result := "restored"
	if disableCulprit {
		result = "restored, switched off " + view.Culprit
	}
	return actionlog.Record(r.P.ToolLog, "find broken mod", result, []string{r.P.ModsDir})
}

// BisectCancel ends the search and restores the setup from before it.
func (r *Real) BisectCancel() error { return r.BisectRestore(false) }
