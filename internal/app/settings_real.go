package app

import (
	"errors"
	"os/exec"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/nexus"
	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/storage"
)

// Nexus implements Backend. It is nil until Keys is set.
func (r *Real) Nexus() *nexus.Service {
	if r.Keys == nil {
		return nil
	}
	r.nxMu.Lock()
	defer r.nxMu.Unlock()
	if r.nx == nil {
		r.nx = nexus.NewService(r.P, r.Keys, profiles.AppVersion)
		r.nx.Client.Base = r.NexusBase
	}
	return r.nx
}

// NexusAutoCheck implements Backend.
func (r *Real) NexusAutoCheck() bool { return r.P.NexusAutoCheck }

// SetNexusAutoCheck implements Backend.
func (r *Real) SetNexusAutoCheck(on bool) error {
	if err := config.SaveNexusAutoCheck(r.P, on); err != nil {
		return err
	}
	r.P.NexusAutoCheck = on
	return nil
}

// StorageReport implements Backend.
func (r *Real) StorageReport() []storage.Item { return storage.Report(r.P) }

// OldBuildLogs implements Backend.
func (r *Real) OldBuildLogs() storage.Plan {
	return storage.OldBuildLogs(r.P, time.Now(), storage.LogAge)
}

// DeleteOldBuildLogs implements Backend.
func (r *Real) DeleteOldBuildLogs() (storage.Plan, error) {
	return storage.DeleteOldBuildLogs(r.P, time.Now(), storage.LogAge)
}

// RevealStorage implements Backend.
func (r *Real) RevealStorage(id string) error {
	dir := storage.Dir(r.P, id)
	if dir == "" {
		return errors.New("that is not one of PatchWire's folders")
	}
	if r.Reveal != nil {
		return r.Reveal(dir)
	}
	return exec.Command("open", "-R", dir).Run() //nolint:gosec // fixed command, folder from the storage list
}
