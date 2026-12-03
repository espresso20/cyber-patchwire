package app

import (
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/modwatch"
	"github.com/espresso20/cyber-patchwire/internal/notes"
)

// EventModsChanged tells the page that a player-made mod folder changed on
// disk. The page reloads the mod list and the strip. Nothing is built.
const EventModsChanged = "mods:changed"

// ChangedPlayerMods implements Backend.
func (r *Real) ChangedPlayerMods() ([]string, error) { return build.ChangedPlayerMods(r.P) }

// NewPlayerMods implements Backend.
func (r *Real) NewPlayerMods() ([]string, error) { return build.NewPlayerMods(r.P) }

// ModNotes implements Backend.
func (r *Real) ModNotes() (notes.Store, error) { return notes.Load(r.P.ModNotesFile) }

// SaveModNotes implements Backend.
func (r *Real) SaveModNotes(s notes.Store) error { return s.Save(r.P.ModNotesFile) }

// WatchMods implements Backend. The watch covers the mods folder, the
// downloaded-mods folder, the state files the mod list reads, and each
// player-made mod folder.
func (r *Real) WatchMods(onChange func()) (func(), error) {
	roots := func() []string {
		cat, err := r.Catalog()
		if err != nil {
			return nil
		}
		var out []string
		for _, m := range cat.Mods {
			if m.PlayerMade() {
				out = append(out, m.Path)
			}
		}
		return out
	}
	paths := modwatch.Paths{
		ModsDir:       r.P.ModsDir,
		DownloadedDir: r.P.DownloadedDir,
		StateFiles:    []string{r.P.StateFile, r.P.ModNotesFile},
	}
	return modwatch.Watch(paths, roots, onChange)
}

func (u unavailable) ChangedPlayerMods() ([]string, error) { return nil, u.err }
func (u unavailable) NewPlayerMods() ([]string, error)     { return nil, u.err }
func (u unavailable) ModNotes() (notes.Store, error)       { return nil, u.err }
func (u unavailable) SaveModNotes(notes.Store) error       { return u.err }
func (u unavailable) WatchMods(func()) (func(), error)     { return nil, u.err }

// StartModWatch watches the player's mod folders while the app runs, and emits
// EventModsChanged after each burst of changes. A watch that cannot start is
// left off; the page still works, it just does not notice edits on its own.
func (a *App) StartModWatch() {
	stop, err := a.be.WatchMods(func() { a.emit(EventModsChanged) })
	if err != nil || stop == nil {
		return
	}
	a.stopWatch = stop
}

// newSet is the set of player-made mods that no successful build has seen.
func (a *App) newSet() map[string]bool {
	names, err := a.be.NewPlayerMods()
	if err != nil {
		return nil
	}
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

// changedSet is the set of player-made mods that differ from the last build.
func (a *App) changedSet() map[string]bool {
	names, err := a.be.ChangedPlayerMods()
	if err != nil {
		return nil
	}
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}
