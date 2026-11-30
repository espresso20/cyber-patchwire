package app

import (
	"errors"
	"fmt"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
)

// BisectMod is a mod in the search, with the name the page shows.
type BisectMod struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// BisectInfo is the Find the broken mod wizard. State says which screen to
// draw: "start" (no search), "round" or "result".
type BisectInfo struct {
	State string `json:"state"`

	// Start screen. Enabled is how many mods are on, Rounds the most rounds
	// the search takes before its last check. Blocked is the reason a search
	// cannot start, "" when it can.
	Enabled int    `json:"enabled"`
	Rounds  int    `json:"rounds"`
	Blocked string `json:"blocked"`

	// Round screen. On lists the mods switched on for this round. AllOff is
	// true for the last check, when none is.
	Round  int         `json:"round"`
	Total  int         `json:"total"`
	On     []BisectMod `json:"on"`
	AllOff bool        `json:"allOff"`
	// Error is why the round's build failed. The round stays set up, so
	// Continue tries the build again.
	Error  string   `json:"error,omitempty"`
	Output []string `json:"output,omitempty"`

	// Result screen. Culprit is the mod the problem follows. NotAMod is true
	// when the problem stayed with every mod off.
	Culprit BisectMod `json:"culprit"`
	NotAMod bool      `json:"notAMod"`

	// Notice is a sentence about what just happened, shown once.
	Notice string `json:"notice,omitempty"`
}

func (a *App) bisectTitles() map[string]string {
	out := map[string]string{}
	if cat, err := a.be.Catalog(); err == nil {
		for _, m := range cat.Mods {
			out[m.Name] = m.Title
		}
	}
	return out
}

func bisectMod(titles map[string]string, id string) BisectMod {
	t := titles[id]
	if t == "" {
		t = id
	}
	return BisectMod{ID: id, Title: t}
}

func (a *App) bisectInfo(v *doctor.BisectView) (BisectInfo, error) {
	info := BisectInfo{State: "start", On: []BisectMod{}}
	if v == nil {
		cat, err := a.be.Catalog()
		if err != nil {
			return info, err
		}
		info.Enabled = len(cat.Enabled())
		info.Rounds = doctor.BisectRounds(info.Enabled)
		switch pend := a.be.PendingGameUpdate(); {
		case pend != nil:
			info.Blocked = (&build.GameUpdatedError{Old: pend.Old, New: pend.New}).Error()
		case info.Enabled < 2:
			info.Blocked = fmt.Sprintf("You need at least 2 mods switched on to search. You have %d on.", info.Enabled)
		}
		return info, nil
	}
	titles := a.bisectTitles()
	info.Enabled = len(v.Original)
	info.Rounds = doctor.BisectRounds(len(v.Original))
	info.Round, info.Total = v.Round, v.Total
	if v.Done {
		info.State = "result"
		info.NotAMod = v.NotAMod
		if v.Culprit != "" {
			info.Culprit = bisectMod(titles, v.Culprit)
		}
		return info, nil
	}
	info.State = "round"
	info.AllOff = v.Check
	for _, id := range v.On {
		info.On = append(info.On, bisectMod(titles, id))
	}
	return info, nil
}

// BisectStatus says where the search is. With none in progress it describes
// the start screen. It writes nothing.
func (a *App) BisectStatus() (BisectInfo, error) {
	v, err := a.be.BisectStatus()
	if err != nil {
		return BisectInfo{}, err
	}
	return a.bisectInfo(v)
}

// BisectStart saves the current setup, switches off half the mods and builds.
func (a *App) BisectStart() (BisectInfo, error) {
	sess, err := a.begin()
	if err != nil {
		return BisectInfo{}, err
	}
	defer a.end()
	if _, err := a.be.BisectStart(); err != nil {
		return BisectInfo{}, err
	}
	return a.bisectRound(sess)
}

// BisectContinue sets up the current round again and builds it. The page calls
// it after a failed build and when the player reopens a search.
func (a *App) BisectContinue() (BisectInfo, error) {
	sess, err := a.begin()
	if err != nil {
		return BisectInfo{}, err
	}
	defer a.end()
	return a.bisectRound(sess)
}

// bisectRound applies the current round and builds it. A round that is
// already answered, or a search that is done, only reports.
func (a *App) bisectRound(sess *session) (BisectInfo, error) {
	v, err := a.be.BisectStatus()
	if err != nil {
		return BisectInfo{}, err
	}
	if v == nil {
		return BisectInfo{}, doctor.ErrBisectNone
	}
	if !v.Done {
		nv, err := a.be.BisectSetup()
		if err != nil {
			return BisectInfo{}, err
		}
		v = &nv
	}
	info, err := a.bisectInfo(v)
	if err != nil || v.Done {
		return info, err
	}
	res, err := a.be.Build(sess)
	if refused, ok := gameUpdateRefusal(err, sess); ok {
		info.Error, info.Output = refused.Error, refused.Output
		return info, nil
	}
	if err != nil {
		return BisectInfo{}, err
	}
	if out := a.describe(res, sess); out.Error != "" {
		info.Error, info.Output = out.Error, out.Output
	}
	return info, nil
}

// BisectAnswer takes the player's answer for the round: "broken" when the
// problem is still there, "works" when it is gone, "skip" when they cannot
// tell. Skip ends the search without a guess. Otherwise the next round is set
// up and built, or the result is returned.
func (a *App) BisectAnswer(verdict string) (BisectInfo, error) {
	sess, err := a.begin()
	if err != nil {
		return BisectInfo{}, err
	}
	defer a.end()
	if verdict == "skip" {
		if err := a.be.BisectCancel(); err != nil {
			return BisectInfo{}, err
		}
		info, err := a.bisectInfo(nil)
		info.Notice = "You could not tell, so PatchWire stopped without naming a mod. Your mods are back as they were. Build to apply."
		return info, err
	}
	v, err := a.be.BisectStatus()
	if err != nil {
		return BisectInfo{}, err
	}
	if v == nil {
		return BisectInfo{}, doctor.ErrBisectNone
	}
	if !v.Testing {
		return BisectInfo{}, errors.New("this round is not set up yet. Try Continue")
	}
	if _, err := a.be.BisectAnswer(verdict); err != nil {
		return BisectInfo{}, err
	}
	return a.bisectRound(sess)
}

// BisectRestore ends a finished search. With disableCulprit it switches off the
// mod the search named after putting the rest back. The build is left pending.
func (a *App) BisectRestore(disableCulprit bool) (BisectInfo, error) {
	sess, err := a.begin()
	if err != nil {
		return BisectInfo{}, err
	}
	defer a.end()
	_ = sess
	v, err := a.be.BisectStatus()
	if err != nil {
		return BisectInfo{}, err
	}
	if v == nil || !v.Done {
		return BisectInfo{}, errors.New("the search has no answer yet")
	}
	titles := a.bisectTitles()
	name := bisectMod(titles, v.Culprit).Title
	if err := a.be.BisectRestore(disableCulprit); err != nil {
		return BisectInfo{}, err
	}
	info, err := a.bisectInfo(nil)
	switch {
	case disableCulprit:
		info.Notice = name + " is switched off and your other mods are back as they were. Build to apply."
	default:
		info.Notice = "Your mods are back as they were. Build to apply."
	}
	return info, err
}

// BisectCancel stops the search at any point and puts the mods back as they
// were. The build is left pending.
func (a *App) BisectCancel() (BisectInfo, error) {
	if _, err := a.begin(); err != nil {
		return BisectInfo{}, err
	}
	defer a.end()
	v, err := a.be.BisectStatus()
	if err != nil {
		return BisectInfo{}, err
	}
	if v == nil {
		return a.bisectInfo(nil)
	}
	if err := a.be.BisectCancel(); err != nil {
		return BisectInfo{}, err
	}
	info, err := a.bisectInfo(nil)
	info.Notice = "The search is cancelled and your mods are back as they were. Build to apply."
	return info, err
}
