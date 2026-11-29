// Package boot does the one-time start-up work both front ends share: it picks
// the mode and, in installed mode, makes the data root.
package boot

import (
	"fmt"
	"os"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	bundled "github.com/espresso20/cyber-patchwire/mods"
)

// Paths resolves the mode, loads the paths and, in installed mode, creates the
// data root and copies the bundled mods into <data>/mods.
func Paths(env config.Env, executable, cwd string) (config.Paths, error) {
	mode, root, err := config.Resolve(env, executable, cwd)
	if err != nil {
		return config.Paths{}, err
	}
	p, err := config.LoadMode(mode, root, env)
	if err != nil {
		return config.Paths{}, err
	}
	if mode == config.Installed {
		if err := os.MkdirAll(root, 0o755); err != nil {
			return config.Paths{}, fmt.Errorf("create %s: %w", root, err)
		}
		if err := mods.SyncBundled(bundled.FS, p.ModsDir); err != nil {
			return config.Paths{}, err
		}
	}
	return p, nil
}
