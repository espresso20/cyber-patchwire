package app

import (
	"context"
	"errors"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/nexus"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/storage"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

// EventNexusChecked tells the page a background update check finished.
const EventNexusChecked = "nexus:checked"

// NexusAccount is who a stored key belongs to. It never holds the key.
type NexusAccount struct {
	Name    string `json:"name"`
	Premium bool   `json:"premium"`
}

// UpdateInfo is a newer version on Nexus.
type UpdateInfo struct {
	Version string `json:"version"`
	NexusID int    `json:"nexusId"`
}

// SettingsInfo is everything the Settings screen reads except the sizes. It
// holds no key: only whether one is stored.
type SettingsInfo struct {
	ModsFolder        string `json:"modsFolder"` // home folder written as ~, "" when none
	BackupBeforeBuild bool   `json:"backupBeforeBuild"`
	Version           string `json:"version"`
	HasKey            bool   `json:"hasKey"`
	// KeyError is set when the Keychain could not be read.
	KeyError    string        `json:"keyError"`
	Account     *NexusAccount `json:"account"`
	AutoCheck   bool          `json:"autoCheck"`
	LastChecked string        `json:"lastChecked"` // RFC 3339, "" when never
	Updates     int           `json:"updates"`
	// ScriptEditor is the editor for player-made scripts: auto, vscode or default.
	ScriptEditor string `json:"scriptEditor"`
}

// CheckSummary is the outcome of Check now.
type CheckSummary struct {
	Checked     int    `json:"checked"`
	Updates     int    `json:"updates"`
	Failed      int    `json:"failed"`
	Stopped     string `json:"stopped"`
	LastChecked string `json:"lastChecked"`
}

// StorageRow is one folder on the Storage panel.
type StorageRow struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Dir    string `json:"dir"` // home folder written as ~
	Bytes  int64  `json:"bytes"`
	Exists bool   `json:"exists"`
}

// StorageInfo is the Storage panel: the rows, and what the old-log delete
// would remove.
type StorageInfo struct {
	Rows         []StorageRow `json:"rows"`
	OldLogCount  int          `json:"oldLogCount"`
	OldLogBytes  int64        `json:"oldLogBytes"`
	OldLogCutoff int          `json:"oldLogDays"`
}

// StorageFreed is what the old-log delete removed.
type StorageFreed struct {
	Count int   `json:"count"`
	Bytes int64 `json:"bytes"`
}

func (a *App) updates(cat mods.Catalog) map[string]nexus.Update {
	svc := a.be.Nexus()
	if svc == nil {
		return map[string]nexus.Update{}
	}
	return svc.Updates(nexus.InstalledFrom(cat))
}

var errNoNexus = errors.New("Nexus updates are not available here")

// SettingsInfo reads the Settings screen. It makes no request.
func (a *App) SettingsInfo() (SettingsInfo, error) {
	out := SettingsInfo{Version: version.Version, ModsFolder: saves.Tilde(a.be.ModsFolder())}
	if a.be.ModsFolder() == "" {
		out.ModsFolder = ""
	}
	if sv, err := a.be.SavesInfo(); err == nil {
		out.BackupBeforeBuild = sv.BackupBeforeBuild
	}
	out.AutoCheck = a.be.NexusAutoCheck()
	out.ScriptEditor = a.be.ScriptEditor()
	svc := a.be.Nexus()
	if svc == nil {
		return out, nil
	}
	st := svc.Status()
	out.HasKey, out.KeyError = st.HasKey, st.KeyError
	if st.Account != nil {
		out.Account = &NexusAccount{Name: st.Account.Name, Premium: st.Account.Premium}
	}
	if !st.LastChecked.IsZero() {
		out.LastChecked = st.LastChecked.Format(time.RFC3339)
	}
	if cat, err := a.be.Catalog(); err == nil {
		out.Updates = len(a.updates(cat))
	}
	return out, nil
}

// SaveNexusKey checks key with Nexus Mods and stores it in the Keychain when
// it is accepted. A rejected key is stored nowhere. The key is not returned.
func (a *App) SaveNexusKey(key string) (NexusAccount, error) {
	svc := a.be.Nexus()
	if svc == nil {
		return NexusAccount{}, errNoNexus
	}
	acct, err := svc.SaveKey(context.Background(), key)
	if err != nil {
		return NexusAccount{}, err
	}
	return NexusAccount{Name: acct.Name, Premium: acct.Premium}, nil
}

// RemoveNexusKey deletes the key from the Keychain.
func (a *App) RemoveNexusKey() error {
	svc := a.be.Nexus()
	if svc == nil {
		return errNoNexus
	}
	return svc.RemoveKey()
}

// SetNexusAutoCheck turns the once-a-day check on or off.
func (a *App) SetNexusAutoCheck(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	return a.be.SetNexusAutoCheck(on)
}

// CheckModUpdates asks Nexus Mods about each downloaded mod that has a Nexus
// id. It does nothing without a key.
func (a *App) CheckModUpdates() (CheckSummary, error) {
	svc := a.be.Nexus()
	if svc == nil {
		return CheckSummary{}, errNoNexus
	}
	cat, err := a.be.Catalog()
	if err != nil {
		return CheckSummary{}, err
	}
	res, err := svc.Check(context.Background(), nexus.InstalledFrom(cat))
	if err != nil {
		if errors.Is(err, nexus.ErrNoKey) {
			return CheckSummary{}, errors.New("add your Nexus key first")
		}
		return CheckSummary{}, err
	}
	out := CheckSummary{Checked: res.Checked, Updates: res.Updates, Failed: res.Failed, Stopped: res.Stopped}
	if t := svc.Status().LastChecked; !t.IsZero() {
		out.LastChecked = t.Format(time.RFC3339)
	}
	return out, nil
}

// StartBackgroundChecks runs the daily update checks without making the window
// wait: PatchWire's own, the works-on-Mac list, then Nexus. It sends
// "selfupdate:checked", "compat:refreshed" and "nexus:checked" when they ran. main calls it once at startup.
func (a *App) StartBackgroundChecks() {
	a.checkSelfUpdateInBackground()
	a.refreshCompatInBackground()
	svc := a.be.Nexus()
	if svc == nil || !svc.Due(a.be.NexusAutoCheck()) {
		return
	}
	go func() {
		if _, err := a.CheckModUpdates(); err == nil {
			a.emit(EventNexusChecked)
		}
	}()
}

// StorageInfo measures the folders PatchWire keeps data in. It writes nothing.
func (a *App) StorageInfo() StorageInfo {
	out := StorageInfo{Rows: []StorageRow{}, OldLogCutoff: int(storage.LogAge / (24 * time.Hour))}
	for _, it := range a.be.StorageReport() {
		out.Rows = append(out.Rows, StorageRow{ID: it.ID, Title: it.Title, Dir: saves.Tilde(it.Dir), Bytes: it.Bytes, Exists: it.Exists})
	}
	plan := a.be.OldBuildLogs()
	out.OldLogCount, out.OldLogBytes = len(plan.Paths), plan.Bytes
	return out
}

// DeleteOldBuildLogs removes build logs older than 30 days, keeping the
// newest build. It is refused while a build runs. Nothing else is deleted.
func (a *App) DeleteOldBuildLogs() (StorageFreed, error) {
	if _, err := a.begin(); err != nil {
		return StorageFreed{}, err
	}
	defer a.end()
	done, err := a.be.DeleteOldBuildLogs()
	return StorageFreed{Count: len(done.Paths), Bytes: done.Bytes}, err
}

// RevealStorage shows one of the storage folders in Finder.
func (a *App) RevealStorage(id string) error { return a.be.RevealStorage(id) }

func (u unavailable) Nexus() *nexus.Service                     { return nil }
func (unavailable) NexusAutoCheck() bool                        { return false }
func (u unavailable) SetNexusAutoCheck(bool) error              { return u.err }
func (unavailable) StorageReport() []storage.Item               { return nil }
func (unavailable) OldBuildLogs() storage.Plan                  { return storage.Plan{} }
func (u unavailable) DeleteOldBuildLogs() (storage.Plan, error) { return storage.Plan{}, u.err }
func (u unavailable) RevealStorage(string) error                { return u.err }
