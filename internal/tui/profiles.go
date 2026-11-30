package tui

import "github.com/espresso20/cyber-patchwire/internal/profiles"

// Profiles returns the profile manager for the current paths. It changes mods
// and settings through Real itself, so a profile does what the Mods screen does.
func (r *Real) Profiles() *profiles.Manager {
	return &profiles.Manager{P: r.P, T: r}
}
