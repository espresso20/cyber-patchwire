package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// CreateScriptMod makes a new player-made mod and returns it as the list shows
// it. The name rules and the already-exists check are the ones the terminal
// app uses; their error text is returned as it is.
func (a *App) CreateScriptMod(name, description string) (ModInfo, error) {
	if strings.ContainsAny(description, "\r\n") {
		return ModInfo{}, userErrorf("The description must be one line.")
	}
	name = strings.TrimSpace(name)
	if err := a.be.NewMod(name, strings.TrimSpace(description)); err != nil {
		return ModInfo{}, err
	}
	list, err := a.ListMods()
	if err != nil {
		return ModInfo{}, err
	}
	for _, m := range list {
		if m.ID == name {
			return m, nil
		}
	}
	return ModInfo{}, fmt.Errorf("mods/%s was made but is not in the list", name)
}

// OpenScript opens file, a path inside the player-made mod modID, at line
// (0 for none) in the editor chosen in Settings.
func (a *App) OpenScript(modID, file string, line int) error {
	path, err := a.playerFile(modID, file)
	if err != nil {
		return err
	}
	return a.be.OpenInEditor(path, line)
}

// RevealMod shows a player-made mod's folder in Finder.
func (a *App) RevealMod(modID string) error {
	m, err := a.playerMod(modID)
	if err != nil {
		return err
	}
	return a.be.RevealPath(m.Path)
}

// ScriptEditor returns the editor choice: auto, vscode or default.
func (a *App) ScriptEditor() string { return a.be.ScriptEditor() }

// SetScriptEditor saves the editor choice.
func (a *App) SetScriptEditor(choice string) error { return a.be.SetScriptEditor(choice) }

// playerMod finds a player-made mod by id. Bundled and downloaded mods are
// refused: their folders are PatchWire's, and a build or update rewrites them.
func (a *App) playerMod(id string) (mods.Mod, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return mods.Mod{}, err
	}
	for _, m := range cat.Mods {
		if m.Name == id {
			if !m.PlayerMade() {
				return mods.Mod{}, userErrorf("That mod is not one you made.")
			}
			return m, nil
		}
	}
	return mods.Mod{}, userErrorf("There is no mod called %s.", id)
}

// playerFile is file inside the player-made mod modID. It refuses a path that
// leaves the mod folder.
func (a *App) playerFile(modID, file string) (string, error) {
	m, err := a.playerMod(modID)
	if err != nil {
		return "", err
	}
	if !filepath.IsLocal(file) {
		return "", userErrorf("%q is not a file inside %s.", file, modID)
	}
	return filepath.Join(m.Path, filepath.FromSlash(file)), nil
}

// userErrorf makes an error whose text is shown to the player as it is.
func userErrorf(format string, a ...any) error { return fmt.Errorf(format, a...) }
