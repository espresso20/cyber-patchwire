package build

import (
	"sort"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// ChangedPlayerMods lists the player-made mods whose files differ from the
// last successful build, by name. A player-made mod with no recorded hash is
// not listed: no build has seen it yet, so there is nothing to differ from.
func ChangedPlayerMods(p config.Paths) ([]string, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil, err
	}
	recorded := st.PlayerHashes()
	cat, err := importer.Discover(p)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range cat.Mods {
		if !m.PlayerMade() {
			continue
		}
		if old, ok := recorded[m.Name]; ok && old != m.SHA256 {
			out = append(out, m.Name)
		}
	}
	sort.Strings(out)
	return out, nil
}
