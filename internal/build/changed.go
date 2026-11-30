package build

import (
	"sort"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// ChangedPlayerMods lists the player-made mods whose files differ from the
// last successful build, by name. A player-made mod with no recorded hash is
// not listed: no build has seen it yet, so there is nothing to differ from.
func ChangedPlayerMods(p config.Paths) ([]string, error) {
	recorded, found, err := playerMods(p)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range found {
		if old, ok := recorded[m.Name]; ok && old != m.SHA256 {
			out = append(out, m.Name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// NewPlayerMods lists the player-made mods that no successful build has
// recorded, by name, enabled or not. The page shows these as NEW.
func NewPlayerMods(p config.Paths) ([]string, error) {
	recorded, found, err := playerMods(p)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range found {
		if _, ok := recorded[m.Name]; !ok {
			out = append(out, m.Name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// playerMods returns the hashes recorded at the last successful build and the
// player-made mods on disk now.
func playerMods(p config.Paths) (map[string]string, []mods.Mod, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return nil, nil, err
	}
	cat, err := importer.Discover(p)
	if err != nil {
		return nil, nil, err
	}
	var found []mods.Mod
	for _, m := range cat.Mods {
		if m.PlayerMade() {
			found = append(found, m)
		}
	}
	return st.PlayerHashes(), found, nil
}
