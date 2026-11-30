package app

import (
	"fmt"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

// SavesInfo is the header of the Saves screen.
type SavesInfo struct {
	// Dir is the save folder with the home folder written as ~.
	Dir         string `json:"dir"`
	Exists      bool   `json:"exists"`
	Count       int    `json:"count"`
	SizeBytes   int64  `json:"sizeBytes"`
	BackupCount int    `json:"backupCount"`
	// LastBackup is RFC 3339, "" when there are no backups.
	LastBackup        string `json:"lastBackup"`
	BackupBeforeBuild bool   `json:"backupBeforeBuild"`
}

// BackupInfo is one backup card.
type BackupInfo struct {
	ID        string `json:"id"`
	Created   string `json:"created"` // RFC 3339
	Reason    string `json:"reason"`  // manual, pre-build or pre-restore
	Label     string `json:"label"`
	SaveCount int    `json:"saveCount"`
	SizeBytes int64  `json:"sizeBytes"`
	ZipBytes  int64  `json:"zipBytes"`
}

func backupInfo(b saves.Backup) BackupInfo {
	return BackupInfo{
		ID: b.ID, Created: b.Created.Format(time.RFC3339), Reason: b.Reason, Label: b.Label,
		SaveCount: b.SaveCount, SizeBytes: b.SizeBytes, ZipBytes: b.ZipBytes,
	}
}

// SavesInfo reports on the save folder and the backups. It writes nothing.
func (a *App) SavesInfo() (SavesInfo, error) {
	in, err := a.be.SavesInfo()
	if err != nil {
		return SavesInfo{}, err
	}
	out := SavesInfo{
		Dir: saves.Tilde(in.Dir), Exists: in.Exists, Count: in.Count, SizeBytes: in.SizeBytes,
		BackupCount: in.BackupCount, BackupBeforeBuild: in.BackupBeforeBuild,
	}
	if in.Newest != nil {
		out.LastBackup = in.Newest.Format(time.RFC3339)
	}
	return out, nil
}

// ListBackups lists the save backups, newest first.
func (a *App) ListBackups() ([]BackupInfo, error) {
	list, err := a.be.ListBackups()
	if err != nil {
		return nil, err
	}
	out := make([]BackupInfo, 0, len(list))
	for _, b := range list {
		out = append(out, backupInfo(b))
	}
	return out, nil
}

// BackupNow makes a manual backup with an optional label.
func (a *App) BackupNow(label string) (BackupInfo, error) {
	if _, err := a.begin(); err != nil {
		return BackupInfo{}, err
	}
	defer a.end()
	b, err := a.be.BackupNow(label)
	if err != nil {
		return BackupInfo{}, err
	}
	return backupInfo(b), nil
}

// RestoreBackup replaces the saves with backup id. A backup of the current
// saves is made first. It is refused while the game runs or a build is running.
func (a *App) RestoreBackup(id string) error {
	if _, err := a.begin(); err != nil {
		return err
	}
	defer a.end()
	return a.be.RestoreBackup(id)
}

// DeleteBackup removes backup id.
func (a *App) DeleteBackup(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	return a.be.DeleteBackup(id)
}

// SetBackupBeforeBuild turns the backup before every build on or off.
func (a *App) SetBackupBeforeBuild(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	return a.be.SetBackupBeforeBuild(on)
}

// RevealBackup shows the backup's zip in Finder.
func (a *App) RevealBackup(id string) error { return a.be.RevealBackup(id) }

// ListSaves lists the saves in the save folder, newest first.
func (a *App) ListSaves() ([]saves.SaveInfo, error) { return a.be.ListSaves() }

// SaveThumbnail returns save name's screenshot as a PNG data URL. The name must
// be a save in the save folder.
func (a *App) SaveThumbnail(name string) (string, error) {
	list, err := a.be.ListSaves()
	if err != nil {
		return "", err
	}
	for _, s := range list {
		if s.Name == name {
			return a.be.SaveThumbnail(name)
		}
	}
	return "", userError(fmt.Sprintf("No save called %s.", name))
}

// ListBackupSaves lists the saves inside backup backupID, newest first.
func (a *App) ListBackupSaves(backupID string) ([]saves.SaveInfo, error) {
	return a.be.ListBackupSaves(backupID)
}

// RestoreOneSave replaces one save folder with its copy in backup backupID. A
// backup of the current copy is made first. It is refused while the game runs
// or a build is running.
func (a *App) RestoreOneSave(backupID, saveName string) (saves.Backup, error) {
	if _, err := a.begin(); err != nil {
		return saves.Backup{}, err
	}
	defer a.end()
	return a.be.RestoreOneSave(backupID, saveName)
}

func (u unavailable) SavesInfo() (tui.SavesInfo, error)                { return tui.SavesInfo{}, u.err }
func (u unavailable) ListBackups() ([]saves.Backup, error)             { return nil, u.err }
func (u unavailable) BackupNow(string) (saves.Backup, error)           { return saves.Backup{}, u.err }
func (u unavailable) RestoreBackup(string) error                       { return u.err }
func (u unavailable) DeleteBackup(string) error                        { return u.err }
func (u unavailable) SetBackupBeforeBuild(bool) error                  { return u.err }
func (u unavailable) RevealBackup(string) error                        { return u.err }
func (u unavailable) ListSaves() ([]saves.SaveInfo, error)             { return nil, u.err }
func (u unavailable) SaveThumbnail(string) (string, error)             { return "", u.err }
func (u unavailable) ListBackupSaves(string) ([]saves.SaveInfo, error) { return nil, u.err }
func (u unavailable) RestoreOneSave(string, string) (saves.Backup, error) {
	return saves.Backup{}, u.err
}
