package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/selfupdate"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

// Events the page listens for during an update.
const (
	// EventSelfUpdateChecked says a background check finished.
	EventSelfUpdateChecked = "selfupdate:checked"
	// EventSelfUpdateProgress carries a selfupdate.Progress.
	EventSelfUpdateProgress = "selfupdate:progress"
)

// SelfUpdateInfo is what Settings shows about PatchWire's own updates. It is
// read from the cache and makes no request.
type SelfUpdateInfo struct {
	selfupdate.Status
	// Enabled is the "Check for PatchWire updates" switch.
	Enabled bool `json:"enabled"`
	// CanInstall is true when this build can check a download itself. When it
	// is false the button says Download and the zip is shown in Finder.
	CanInstall bool `json:"canInstall"`
	// Busy is true while an update downloads.
	Busy bool `json:"busy"`
}

// InstallResult is what Update now did.
type InstallResult struct {
	// Restarting is true when PatchWire is about to close and reopen.
	Restarting bool `json:"restarting"`
	// Revealed is the path shown in Finder, "" when none was.
	Revealed string `json:"revealed"`
	Message  string `json:"message"`
}

// selfUpdateVersion is the version the strip's pill names, "" for none. The
// pill stays for as long as that version is newer, whether or not the player
// installs it. The check switch only stops PatchWire asking GitHub; it does not
// hide what an earlier check found.
func (a *App) selfUpdateVersion() string {
	svc := a.be.SelfUpdate()
	if svc == nil {
		return ""
	}
	if st := svc.Status(); st.Available {
		return st.Version
	}
	return ""
}

// SelfUpdateInfo reads the PatchWire update state for Settings. It makes no request.
func (a *App) SelfUpdateInfo() SelfUpdateInfo {
	out := SelfUpdateInfo{Status: selfupdate.Status{Current: version.Version, Dev: version.IsDev()}}
	svc := a.be.SelfUpdate()
	if svc == nil {
		return out
	}
	out.Status = svc.Status()
	out.Enabled = a.be.SelfUpdateCheck()
	if in := a.be.SelfUpdateInstaller(); in != nil {
		out.CanInstall = in.TeamID != ""
	}
	a.upMu.Lock()
	out.Busy = a.updating
	a.upMu.Unlock()
	return out
}

// SetSelfUpdateCheck turns the once-a-day PatchWire update check on or off.
func (a *App) SetSelfUpdateCheck(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	return a.be.SetSelfUpdateCheck(on)
}

// CheckSelfUpdate asks GitHub now, whatever the switch says and however
// recently it last asked. It sends one request to GitHub.
func (a *App) CheckSelfUpdate() (SelfUpdateInfo, error) {
	svc := a.be.SelfUpdate()
	if svc == nil {
		return a.SelfUpdateInfo(), errors.New("update checks are not available here")
	}
	if _, err := svc.Check(context.Background()); err != nil {
		return a.SelfUpdateInfo(), err
	}
	a.emit(EventSelfUpdateChecked)
	return a.SelfUpdateInfo(), nil
}

// checkSelfUpdateInBackground is the start-up check. It does nothing when the
// switch is off, on a development build, or when GitHub answered in the last day.
func (a *App) checkSelfUpdateInBackground() {
	svc := a.be.SelfUpdate()
	if svc == nil || !svc.Due(a.be.SelfUpdateCheck()) {
		return
	}
	go func() {
		if _, err := svc.Check(context.Background()); err == nil {
			a.emit(EventSelfUpdateChecked)
		}
	}()
}

// CancelUpdate stops a download that is running.
func (a *App) CancelUpdate() {
	a.upMu.Lock()
	defer a.upMu.Unlock()
	if a.upCancel != nil {
		a.upCancel()
	}
}

// busyForUpdate says why an update cannot start now: a build or a search for
// the broken mod is running. It returns nil when nothing is.
func busyForUpdate(a *App) error {
	a.mu.Lock()
	running, gone := a.running, a.gone
	a.mu.Unlock()
	if gone {
		return ErrUninstalled
	}
	if running {
		return errors.New("a build is running. Wait for it to finish, then update")
	}
	v, err := a.be.BisectStatus()
	if err != nil {
		return errors.New("PatchWire could not tell whether a search for the broken mod is running: " + err.Error())
	}
	if v != nil {
		return errors.New("a search for the broken mod is in progress. Finish or cancel it, then update")
	}
	return nil
}

// InstallUpdate downloads the newest release, checks it, and replaces the
// running app with it. Progress goes to the page as "selfupdate:progress"
// events. When PatchWire is about to close it returns Restarting first.
func (a *App) InstallUpdate() (InstallResult, error) {
	svc := a.be.SelfUpdate()
	if svc == nil {
		return InstallResult{}, errors.New("updates are not available here")
	}
	st := svc.Status()
	switch {
	case st.Dev:
		return InstallResult{}, errors.New("this is a development build, so updates are off")
	case !st.Available:
		return InstallResult{}, selfupdate.ErrNoUpdate
	}
	rel := svc.CachedRelease()
	if rel == nil || rel.AssetURL == "" {
		return InstallResult{}, fmt.Errorf("release %s has no %s for this Mac. Open the release page on GitHub", st.Tag, selfupdate.AssetName(st.Tag))
	}
	in := a.be.SelfUpdateInstaller()
	if in == nil {
		return InstallResult{}, errors.New("updates are not available here")
	}
	if err := busyForUpdate(a); err != nil {
		return InstallResult{}, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.upMu.Lock()
	if a.updating {
		a.upMu.Unlock()
		cancel()
		return InstallResult{}, errors.New("an update is already downloading")
	}
	a.updating, a.upCancel = true, cancel
	a.upMu.Unlock()
	defer func() {
		cancel()
		a.upMu.Lock()
		a.updating, a.upCancel = false, nil
		a.upMu.Unlock()
	}()

	run := *in // a copy, so the progress hook belongs to this install only
	run.Progress = func(p selfupdate.Progress) { a.emit(EventSelfUpdateProgress, p) }
	sw := a.be.SelfUpdateSwapper()

	if run.TeamID == "" {
		// This build cannot check a download, so it fetches the zip and shows it.
		path, err := run.Download(ctx, *rel)
		if err != nil {
			return InstallResult{}, err
		}
		if err := sw.RevealPath(path); err != nil {
			return InstallResult{}, errors.New("downloaded the update but could not show it in Finder: " + err.Error())
		}
		return InstallResult{
			Revealed: path,
			Message:  "Downloaded " + selfupdate.AssetName(st.Tag) + " and showed it in Finder. This copy of PatchWire cannot check a download itself, so it did not install it. Open the zip, then drag PatchWire into Applications, replacing the old one.",
		}, nil
	}

	p, err := run.Prepare(ctx, *rel)
	if err != nil {
		return InstallResult{}, err
	}
	// From here nothing else may start: a build begun now would be cut off.
	if _, err := a.begin(); err != nil {
		p.Discard()
		return InstallResult{}, errors.New("a build started while the update downloaded. Wait for it to finish, then update again")
	}
	if v, err := a.be.BisectStatus(); err != nil || v != nil {
		a.end()
		p.Discard()
		return InstallResult{}, errors.New("a search for the broken mod is in progress. Finish or cancel it, then update")
	}
	out, err := sw.Swap(p)
	if err != nil {
		a.end()
		p.Discard()
		return InstallResult{}, err
	}
	res := InstallResult{Restarting: out.Restarting, Revealed: out.Revealed, Message: out.Message}
	if !out.Restarting {
		a.end() // the verified app stays in its folder for the player to drag
		return res, nil
	}
	// The app stays marked as busy until it quits, so no build can start.
	if a.Quit != nil {
		time.AfterFunc(600*time.Millisecond, a.Quit)
	}
	return res, nil
}
