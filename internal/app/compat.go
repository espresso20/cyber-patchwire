package app

import (
	"context"
	"errors"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/compat"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

// EventCompatRefreshed tells the page a new works-on-Mac list was downloaded.
const EventCompatRefreshed = "compat:refreshed"

// CompatEntry is one listed result, with the badge text worked out.
type CompatEntry struct {
	NexusID     int    `json:"nexusId"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	GameVersion string `json:"gameVersion"`
	Notes       string `json:"notes"`
	Tested      string `json:"tested"`
	// Label, Tone and Hint are the badge: its text, its colour (ok, warn or
	// bad) and its hover text.
	Label string `json:"label"`
	Tone  string `json:"tone"`
	Hint  string `json:"hint"`
}

// CompatInfo is the works-on-Mac list in force, and the Settings switch for
// downloading it. It is read from files and makes no request.
type CompatInfo struct {
	Entries []CompatEntry `json:"entries"`
	Updated string        `json:"updated"`
	// Enabled is the "Download the works-on-Mac list" switch.
	Enabled bool `json:"enabled"`
	// Checked is when GitHub last answered, RFC 3339, "" when never.
	Checked string `json:"checked"`
}

// CompatReport is a prefilled report ready to open in the browser.
type CompatReport struct {
	URL string `json:"url"`
	// Message is what to tell the player once the browser has opened.
	Message string `json:"message"`
}

func compatEntries(l compat.List) []CompatEntry {
	out := make([]CompatEntry, 0, len(l.Mods))
	for _, e := range l.Mods {
		out = append(out, CompatEntry{
			NexusID: e.NexusID, Name: e.Name, Status: e.Status, GameVersion: e.GameVersion, Notes: e.Notes, Tested: e.Tested,
			Label: e.Label(), Tone: e.Tone(), Hint: e.Hint(),
		})
	}
	return out
}

// CompatList reads the works-on-Mac list in force: the newer of the built-in
// list and the last download.
func (a *App) CompatList() CompatInfo {
	out := CompatInfo{Entries: []CompatEntry{}, Enabled: a.be.CompatRefresh()}
	svc := a.be.Compat()
	if svc == nil {
		l := compat.Embedded()
		out.Entries, out.Updated = compatEntries(l), l.Updated
		return out
	}
	l := svc.List()
	out.Entries, out.Updated = compatEntries(l), l.Updated
	if t := svc.Checked(); !t.IsZero() {
		out.Checked = t.Format(time.RFC3339)
	}
	return out
}

// SetCompatRefresh turns the download of the list on or off.
func (a *App) SetCompatRefresh(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	return a.be.SetCompatRefresh(on)
}

// CompatReportURL builds the prefilled GitHub issue for a downloaded mod and a
// result: works, partly or broken. It opens nothing and sends nothing; the page
// opens the address in the browser, and the player submits the issue there.
func (a *App) CompatReportURL(id, status string) (CompatReport, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return CompatReport{}, err
	}
	for _, m := range cat.Mods {
		if m.Name != id {
			continue
		}
		rep, err := compat.ForMod(m, status, a.be.GameVersion(), version.Version)
		if err != nil {
			return CompatReport{}, err
		}
		u, err := compat.ReportURL(rep)
		if err != nil {
			return CompatReport{}, err
		}
		return CompatReport{URL: u, Message: compat.OpenedNote}, nil
	}
	return CompatReport{}, errors.New("that mod is not in PatchWire")
}

// refreshCompatInBackground is the start-up download. It does nothing when the
// switch is off or when GitHub answered in the last day.
func (a *App) refreshCompatInBackground() {
	svc := a.be.Compat()
	if svc == nil || !svc.Due(a.be.CompatRefresh()) {
		return
	}
	go func() {
		before := svc.List().Updated
		if l, err := svc.Refresh(context.Background()); err == nil && l.Updated != before {
			a.emit(EventCompatRefreshed)
		}
	}()
}
