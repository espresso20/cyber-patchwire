package usersettings

import "github.com/espresso20/cyber-patchwire/internal/config"

// These tests build macOS-shaped game folders (Cyberpunk2077.app,
// archive/Mac). Pin the layout so they test the same thing on any OS. The
// Linux layout has its own tests that set the platform themselves.
func init() { config.Host = config.Mac }
