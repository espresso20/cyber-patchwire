package doctor

import (
	"errors"
	"fmt"
	"math/bits"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// The bisect session is the "bisect" record in the state file. The terminal
// command and the app both drive it through the functions below, so a search
// started in one can be continued in the other.

// BisectView is the session as the screens show it.
type BisectView struct {
	Active bool
	// Original is every mod that was on when the search began.
	Original []string
	// Candidates are the mods that might still be the culprit.
	Candidates []string
	// On is the mods switched on for the current test. It is empty for the
	// check with every mod off, and when no test is set up yet.
	On []string
	// Testing is true while a test setup is applied and waits for a verdict.
	Testing bool
	// Check is true when the current test has every mod off.
	Check bool
	// Verify says the search ends with a check that every mod off works.
	Verify bool
	// Round is the number of the current round, starting at 1. Total is the
	// most rounds this search can still take, counting this one.
	Round, Total int
	// Done is true once the search has an answer. Culprit names the mod, or is
	// empty when NotAMod is true: the problem stayed with every mod off.
	Done    bool
	Culprit string
	NotAMod bool
	Started string
}

// BisectTooFewError is returned when fewer than two mods are on.
type BisectTooFewError struct{ Enabled int }

func (e *BisectTooFewError) Error() string {
	return fmt.Sprintf("Bisect needs at least 2 enabled mods. Enabled now: %d.", e.Enabled)
}

// ErrBisectNone is returned when a step needs a session and there is none.
var ErrBisectNone = errors.New("no search for a broken mod is in progress")

// ErrBisectActive is returned when a search is already in progress.
var ErrBisectActive = errors.New("a search for a broken mod is already in progress")

// BisectRounds is how many rounds a search over n mods can take at most.
func BisectRounds(n int) int {
	if n <= 1 {
		return 0
	}
	return bits.Len(uint(n - 1))
}

func intOf(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case float64:
		return int(x)
	}
	return 0
}

func boolOf(v any) bool { b, _ := v.(bool); return b }

func strOf(v any) string { s, _ := v.(string); return s }

func viewOf(sess map[string]any) BisectView {
	v := BisectView{
		Active:     true,
		Original:   strList(sess["original"]),
		Candidates: strList(sess["candidates"]),
		Verify:     boolOf(sess["verify"]),
		Check:      boolOf(sess["check"]),
		Done:       boolOf(sess["done"]),
		Culprit:    strOf(sess["culprit"]),
		NotAMod:    boolOf(sess["not_a_mod"]),
		Started:    strOf(sess["started"]),
		Round:      intOf(sess["round"]) + 1,
	}
	if !v.Done && !v.Verify && len(v.Candidates) == 1 {
		// A session written before "done" existed.
		v.Done, v.Culprit = true, v.Candidates[0]
	}
	if sess["tested"] != nil {
		v.Testing = true
		v.On = strList(sess["tested"])
		if v.On == nil {
			v.On = []string{}
		}
	}
	rest := BisectRounds(len(v.Candidates))
	switch {
	case v.Check:
		rest = 1
	case v.Verify:
		rest++
	}
	v.Total = v.Round - 1 + rest
	if v.Done {
		v.Round = intOf(sess["round"])
		v.Total = v.Round
	}
	return v
}

// BisectStatus returns the session, or nil when there is none.
func BisectStatus(p config.Paths) (*BisectView, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil, err
	}
	sess := session(st)
	if sess == nil {
		return nil, nil
	}
	v := viewOf(sess)
	return &v, nil
}

func loadSession(p config.Paths) (map[string]any, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil, err
	}
	sess := session(st)
	if sess == nil {
		return nil, ErrBisectNone
	}
	return sess, nil
}

// BisectBegin starts a session over the enabled mods and saves the current
// setup so it can be put back. A game update that has not been dealt with
// blocks it. verify adds a last round with every mod off, which tells a mod
// problem from one that is not a mod.
func BisectBegin(p config.Paths, verify bool) (BisectView, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return BisectView{}, err
	}
	if session(st) != nil {
		return BisectView{}, ErrBisectActive
	}
	if pend := build.PendingGameUpdate(p, st); pend != nil {
		return BisectView{}, &build.GameUpdatedError{Old: pend.Old, New: pend.New}
	}
	cat, err := importer.Discover(p)
	if err != nil {
		return BisectView{}, err
	}
	var enabled []string
	for _, m := range cat.Enabled() {
		enabled = append(enabled, m.Name)
	}
	if len(enabled) < 2 {
		return BisectView{}, &BisectTooFewError{Enabled: len(enabled)}
	}
	if err := profiles.SaveBisectOriginal(p); err != nil {
		return BisectView{}, err
	}
	sess := map[string]any{
		"original":   enabled,
		"candidates": enabled,
		"tested":     nil,
		"round":      0,
		"verify":     verify,
		"started":    actionlog.Now(),
	}
	if err := saveSession(p, sess); err != nil {
		return BisectView{}, err
	}
	return viewOf(sess), nil
}

// BisectSetup switches the mods for the current round and returns it. The
// caller builds next. When the round is already set up it changes nothing.
func BisectSetup(p config.Paths) (BisectView, error) {
	sess, err := loadSession(p)
	if err != nil {
		return BisectView{}, err
	}
	if viewOf(sess).Done {
		return BisectView{}, errors.New("the search has its answer already")
	}
	if sess["tested"] != nil {
		return viewOf(sess), nil
	}
	candidates := strList(sess["candidates"])
	var tested []string
	if len(candidates) == 1 && boolOf(sess["verify"]) {
		tested = []string{}
		sess["check"] = true
	} else {
		tested = BisectSplit(candidates)
	}
	sess["tested"] = tested
	if err := saveSession(p, sess); err != nil {
		return BisectView{}, err
	}
	wanted := map[string]bool{}
	for _, name := range strList(sess["original"]) {
		wanted[name] = contains(tested, name)
	}
	if err := setEnabledFlags(p, wanted); err != nil {
		return BisectView{}, err
	}
	return viewOf(sess), nil
}

// BisectVerdict records what happened in the current round: "bad" when the
// problem was there, "good" when it was not.
func BisectVerdict(p config.Paths, verdict string) (BisectView, error) {
	sess, err := loadSession(p)
	if err != nil {
		return BisectView{}, err
	}
	if sess["tested"] == nil || viewOf(sess).Done {
		return BisectView{}, errors.New("there is no test waiting for an answer")
	}
	candidates := strList(sess["candidates"])
	round := intOf(sess["round"]) + 1
	if boolOf(sess["check"]) {
		if verdict != "good" && verdict != "bad" {
			return BisectView{}, fmt.Errorf("verdict must be good or bad, not %q", verdict)
		}
		sess["done"] = true
		if verdict == "bad" {
			sess["not_a_mod"] = true
		} else {
			sess["culprit"] = candidates[0]
		}
	} else {
		narrowed, err := BisectNarrow(candidates, strList(sess["tested"]), verdict)
		if err != nil {
			return BisectView{}, err
		}
		sess["candidates"] = narrowed
		if len(narrowed) == 1 && !boolOf(sess["verify"]) {
			sess["done"] = true
			sess["culprit"] = narrowed[0]
		}
	}
	sess["round"] = round
	sess["tested"] = nil
	if err := saveSession(p, sess); err != nil {
		return BisectView{}, err
	}
	return viewOf(sess), nil
}

// BisectClear drops the session and the saved setup. It does not touch mod
// flags: restoring is the caller's job.
func BisectClear(p config.Paths) error {
	if err := saveSession(p, nil); err != nil {
		return err
	}
	return profiles.RemoveBisectOriginal(p)
}
