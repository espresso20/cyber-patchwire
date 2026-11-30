package app

import (
	"os"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/selfupdate"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

// UpdateHooks replace what PatchWire reads from its own build and from the
// network. Only tests set Real.Update; nil means the real values.
type UpdateHooks struct {
	// Version is the running version and TeamID the signing Team ID. They are
	// taken as given, so a test can have an empty TeamID.
	Version string
	TeamID  string
	// Base replaces the GitHub API address. Insecure allows plain HTTP to it.
	Base     string
	Insecure bool
	Run      selfupdate.Runner
	MaxBytes int64
	// Swap replaces the swapper. Its Exe and Pid are used as set.
	Swap *selfupdate.Swapper
}

func (r *Real) hooks() UpdateHooks {
	if r.Update != nil {
		return *r.Update
	}
	return UpdateHooks{Version: version.Version, TeamID: version.TeamID}
}

// SelfUpdate implements Backend.
func (r *Real) SelfUpdate() *selfupdate.Service {
	h := r.hooks()
	svc := selfupdate.NewService(r.P, h.Version)
	svc.Base, svc.Insecure = h.Base, h.Insecure
	return svc
}

// SelfUpdateInstaller implements Backend.
func (r *Real) SelfUpdateInstaller() *selfupdate.Installer {
	h := r.hooks()
	return &selfupdate.Installer{
		Root: r.P.Repo, TeamID: h.TeamID, Run: h.Run, Insecure: h.Insecure, MaxBytes: h.MaxBytes, Log: r.P.ToolLog,
	}
}

// SelfUpdateSwapper implements Backend.
func (r *Real) SelfUpdateSwapper() selfupdate.Swapper {
	if h := r.hooks(); h.Swap != nil {
		return *h.Swap
	}
	exe, _ := os.Executable()
	return selfupdate.Swapper{Exe: exe, Pid: os.Getpid()}
}

// SelfUpdateCheck implements Backend.
func (r *Real) SelfUpdateCheck() bool { return r.P.SelfUpdateCheck }

// SetSelfUpdateCheck implements Backend.
func (r *Real) SetSelfUpdateCheck(on bool) error {
	if err := config.SaveSelfUpdateCheck(r.P, on); err != nil {
		return err
	}
	r.P.SelfUpdateCheck = on
	return nil
}

func (unavailable) SelfUpdate() *selfupdate.Service            { return nil }
func (unavailable) SelfUpdateInstaller() *selfupdate.Installer { return nil }
func (unavailable) SelfUpdateSwapper() selfupdate.Swapper      { return selfupdate.Swapper{} }
func (unavailable) SelfUpdateCheck() bool                      { return false }
func (u unavailable) SetSelfUpdateCheck(bool) error            { return u.err }
