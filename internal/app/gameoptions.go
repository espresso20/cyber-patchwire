package app

// GameOptions is the Game options card on the Settings screen: the options of
// the game's own settings file that PatchWire can change.
type GameOptions struct {
	// CensorNudity is true when the game censors nudity. Unavailable is
	// set when the file or the option could not be read; the switch is then off.
	CensorNudity bool   `json:"censorNudity"`
	Unavailable  string `json:"unavailable"` // a sentence, "" when readable
}

// GameOptions reads the game's UserSettings.json.
func (a *App) GameOptions() GameOptions {
	censored, err := a.be.CensorNudity()
	if err != nil {
		return GameOptions{Unavailable: err.Error()}
	}
	return GameOptions{CensorNudity: censored}
}

// SetCensorNudity changes the game's censor nudity option. The error text is
// a sentence for the person, for example when the game is running.
func (a *App) SetCensorNudity(censored bool) error { return a.be.SetCensorNudity(censored) }

var errNoGameOptions = userError("The game's settings are not available here.")
