package doctor

import (
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
)

// These tests build macOS-shaped game folders (Cyberpunk2077.app,
// archive/Mac). Pin the layout so they test the same thing on any OS. The
// Linux layout has its own tests that set the platform themselves.
func init() { config.Host = config.Mac }

// Most tests here install a download and then build with it, as the player
// does after switching it on. Installs start off for real; importer tests
// check that default themselves.
func init() { importer.InstallEnabled = true }
