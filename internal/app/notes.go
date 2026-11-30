package app

// SetModNote saves the note for mod id. Text is trimmed; an empty note clears
// it. It returns the note as saved.
func (a *App) SetModNote(id, text string) (string, error) {
	if err := a.checkMod(id); err != nil {
		return "", err
	}
	s, err := a.be.ModNotes()
	if err != nil {
		return "", err
	}
	note, err := s.SetNote(id, text)
	if err != nil {
		return "", userErrorf("%s", err.Error())
	}
	return note, a.be.SaveModNotes(s)
}

// AddModTag adds tag to mod id and returns the mod's tags.
func (a *App) AddModTag(id, tag string) ([]string, error) {
	if err := a.checkMod(id); err != nil {
		return nil, err
	}
	s, err := a.be.ModNotes()
	if err != nil {
		return nil, err
	}
	tags, err := s.AddTag(id, tag)
	if err != nil {
		return nil, userErrorf("%s", err.Error())
	}
	return tags, a.be.SaveModNotes(s)
}

// RemoveModTag removes tag from mod id and returns the mod's tags.
func (a *App) RemoveModTag(id, tag string) ([]string, error) {
	if err := a.checkMod(id); err != nil {
		return nil, err
	}
	s, err := a.be.ModNotes()
	if err != nil {
		return nil, err
	}
	tags, err := s.RemoveTag(id, tag)
	if err != nil {
		return nil, userErrorf("%s", err.Error())
	}
	return tags, a.be.SaveModNotes(s)
}

// checkMod is nil when id names a mod in the catalog. Any mod can carry a note
// or tags: bundled, downloaded or player-made.
func (a *App) checkMod(id string) error {
	cat, err := a.be.Catalog()
	if err != nil {
		return err
	}
	for _, m := range cat.Mods {
		if m.Name == id {
			return nil
		}
	}
	return userErrorf("There is no mod called %s.", id)
}
