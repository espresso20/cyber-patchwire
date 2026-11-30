package tui

import (
	"os/exec"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/saves"
)

// SavesInfo is what the Saves screen shows about the save folder.
type SavesInfo struct {
	Dir         string
	Exists      bool
	Count       int
	SizeBytes   int64
	BackupCount int
	// Newest is the newest backup's time, nil when there are none.
	Newest *time.Time
	// BackupBeforeBuild is the save_backup_before_build setting.
	BackupBeforeBuild bool
}

func (r *Real) savesStore() *saves.Store {
	s := saves.ForPaths(r.P)
	s.Running = r.SavesRunning
	return s
}

// SavesInfo reports on the save folder and the backups. It writes nothing.
func (r *Real) SavesInfo() (SavesInfo, error) {
	in, err := r.savesStore().Info()
	if err != nil {
		return SavesInfo{}, err
	}
	return SavesInfo{
		Dir: in.Dir, Exists: in.Exists, Count: in.Count, SizeBytes: in.SizeBytes,
		BackupCount: in.BackupCount, Newest: in.Newest, BackupBeforeBuild: r.P.BackupSavesBeforeBuild,
	}, nil
}

// ListBackups lists the save backups, newest first.
func (r *Real) ListBackups() ([]saves.Backup, error) { return r.savesStore().List() }

// BackupNow makes a manual backup with an optional label and records it.
func (r *Real) BackupNow(label string) (saves.Backup, error) {
	b, err := r.savesStore().Create(saves.ReasonManual, label)
	if err != nil {
		return saves.Backup{}, err
	}
	return b, actionlog.Record(r.P.ToolLog, "saves backup "+b.ID, "ok", nil)
}

// RestoreBackup replaces the saves with backup id and records it.
func (r *Real) RestoreBackup(id string) error {
	if _, err := r.savesStore().Restore(id); err != nil {
		return err
	}
	return actionlog.Record(r.P.ToolLog, "saves restore "+id, "ok", nil)
}

// DeleteBackup removes backup id and records it.
func (r *Real) DeleteBackup(id string) error {
	if err := r.savesStore().Delete(id); err != nil {
		return err
	}
	return actionlog.Record(r.P.ToolLog, "saves delete "+id, "ok", nil)
}

// SetBackupBeforeBuild saves the setting to config.local.json and applies it.
func (r *Real) SetBackupBeforeBuild(on bool) error {
	if err := config.SaveBackupBeforeBuild(r.P, on); err != nil {
		return err
	}
	r.P.BackupSavesBeforeBuild = on
	return nil
}

// RevealBackup shows the backup's zip in Finder.
func (r *Real) RevealBackup(id string) error {
	zip, err := r.savesStore().ZipPath(id)
	if err != nil {
		return err
	}
	if r.Reveal != nil {
		return r.Reveal(zip)
	}
	return exec.Command("open", "-R", zip).Run() //nolint:gosec // fixed command, path from the store
}

// ListSaves lists the saves in the save folder, newest first.
func (r *Real) ListSaves() ([]saves.SaveInfo, error) {
	return saves.ListSaves(r.savesStore().SavesDir)
}

// SaveThumbnail returns save name's screenshot as a PNG data URL.
func (r *Real) SaveThumbnail(name string) (string, error) {
	return saves.SaveThumbnail(r.savesStore().SavesDir, name)
}

// ListBackupSaves lists the saves inside backup backupID, newest first.
func (r *Real) ListBackupSaves(backupID string) ([]saves.SaveInfo, error) {
	return r.savesStore().ListBackupSaves(backupID)
}

// RestoreOneSave replaces one save folder with its copy in backup backupID and
// records it. The other saves are not touched.
func (r *Real) RestoreOneSave(backupID, saveName string) (saves.Backup, error) {
	b, err := r.savesStore().RestoreOne(backupID, saveName)
	if err != nil {
		return saves.Backup{}, err
	}
	return b, actionlog.Record(r.P.ToolLog, "saves restore-one "+backupID+" "+saveName, "ok", nil)
}
