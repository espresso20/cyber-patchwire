package mods

import (
	"io/fs"

	bundled "github.com/espresso20/cyber-patchwire/mods"
)

// PlayerMade reports whether the player wrote this mod: its folder is not one
// of the bundled mods and it is not a downloaded mod.
func (m Mod) PlayerMade() bool {
	return !m.Downloaded && !IsBundled(m.Name)
}

// IsBundled reports whether name is one of the mods embedded in the binary.
func IsBundled(name string) bool {
	info, err := fs.Stat(bundled.FS, name)
	return err == nil && info.IsDir()
}
