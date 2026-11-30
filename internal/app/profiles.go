package app

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/saves"
)

// ProfileInfo is one profile in the manage panel.
type ProfileInfo struct {
	Name    string `json:"name"`
	Note    string `json:"note"`
	Created string `json:"created"`
	Updated string `json:"updated"`
	// Mods is how many mods the profile lists and On how many of those are on.
	Mods   int  `json:"mods"`
	On     int  `json:"on"`
	Active bool `json:"active"`
}

// ProfilesState feeds the picker above the mod list.
type ProfilesState struct {
	Active   string        `json:"active"`
	Edited   bool          `json:"edited"`
	CanUndo  bool          `json:"canUndo"`
	Profiles []ProfileInfo `json:"profiles"`
}

// ProfileChange is one line of an apply summary or an import preview.
type ProfileChange struct {
	Mod   string `json:"mod"`
	Title string `json:"title"`
	Kind  string `json:"kind"` // on, off or setting
	Key   string `json:"key,omitempty"`
	Label string `json:"label,omitempty"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Text  string `json:"text"`
}

// ProfileMissing is a downloaded mod the profile uses that is not installed.
type ProfileMissing struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	NexusID int    `json:"nexusId,omitempty"`
	URL     string `json:"url,omitempty"`
	Version string `json:"version,omitempty"`
}

// ProfilePlan is what applying a profile changes, or would change.
type ProfilePlan struct {
	Summary  string           `json:"summary"`
	Changes  []ProfileChange  `json:"changes"`
	Missing  []ProfileMissing `json:"missing"`
	Ignored  []string         `json:"ignored"`
	Adjusted []string         `json:"adjusted"`
}

// ProfileImportPreview is what a profile file holds, before it is saved.
type ProfileImportPreview struct {
	Path    string      `json:"path"`
	Name    string      `json:"name"`
	Renamed bool        `json:"renamed"`
	Note    string      `json:"note"`
	Plan    ProfilePlan `json:"plan"`
	// NotesAdded and TagsAdded say how many mod notes and tags importing the
	// file would add to the player's notes.
	NotesAdded int `json:"notes_added"`
	TagsAdded  int `json:"tags_added"`
}

func planInfo(p profiles.Plan) ProfilePlan {
	out := ProfilePlan{
		Summary: p.Summary(), Changes: []ProfileChange{}, Missing: []ProfileMissing{},
		Ignored: append([]string{}, p.Ignored...), Adjusted: append([]string{}, p.Adjusted...),
	}
	for _, c := range p.Changes {
		out.Changes = append(out.Changes, ProfileChange(c))
	}
	for _, m := range p.Missing {
		out.Missing = append(out.Missing, ProfileMissing(m))
	}
	return out
}

func profileInfo(p profiles.Profile, active string) ProfileInfo {
	on := 0
	for _, e := range p.Mods {
		if e.Enabled {
			on++
		}
	}
	return ProfileInfo{
		Name: p.Name, Note: p.Note, Created: p.Created, Updated: p.Updated,
		Mods: len(p.Mods), On: on, Active: strings.EqualFold(p.Name, active),
	}
}

func (a *App) profiles() (*profiles.Manager, error) { return a.be.Profiles() }

// ProfilesState reads the picker: the active profile, whether the setup has
// moved off it, whether Undo is available, and every profile.
func (a *App) ProfilesState() (ProfilesState, error) {
	m, err := a.profiles()
	if err != nil {
		return ProfilesState{}, err
	}
	st, err := m.Status()
	if err != nil {
		return ProfilesState{}, err
	}
	out := ProfilesState{Active: st.Active, Edited: st.Edited, CanUndo: st.CanUndo, Profiles: []ProfileInfo{}}
	for _, p := range st.Profiles {
		out.Profiles = append(out.Profiles, profileInfo(p, st.Active))
	}
	return out, nil
}

// write runs a profile change under the write lock.
func (a *App) write(fn func(m *profiles.Manager) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return ErrUninstalled
	}
	if a.running {
		return ErrBusy
	}
	m, err := a.profiles()
	if err != nil {
		return err
	}
	return fn(m)
}

// SaveProfile writes the current setup into the active profile.
func (a *App) SaveProfile() error {
	return a.write(func(m *profiles.Manager) error { _, err := m.SaveActive(); return err })
}

// SaveProfileAs writes the current setup as a new profile and makes it active.
func (a *App) SaveProfileAs(name, note string) (ProfileInfo, error) {
	var out ProfileInfo
	err := a.write(func(m *profiles.Manager) error {
		p, err := m.SaveAs(name, note)
		out = profileInfo(p, p.Name)
		return err
	})
	return out, err
}

// PreviewProfile says what applying the profile would change. It writes nothing.
func (a *App) PreviewProfile(name string) (ProfilePlan, error) {
	m, err := a.profiles()
	if err != nil {
		return ProfilePlan{}, err
	}
	plan, err := m.Preview(name)
	return planInfo(plan), err
}

// ApplyProfile makes the mods and settings match the profile. It marks the
// build pending and never builds.
func (a *App) ApplyProfile(name string) (ProfilePlan, error) {
	var out ProfilePlan
	err := a.write(func(m *profiles.Manager) error {
		plan, err := m.Apply(name)
		out = planInfo(plan)
		return err
	})
	return out, err
}

// PreviewUndo says what Undo would change. It writes nothing.
func (a *App) PreviewUndo() (ProfilePlan, error) {
	m, err := a.profiles()
	if err != nil {
		return ProfilePlan{}, err
	}
	plan, err := m.PreviewUndo()
	return planInfo(plan), err
}

// UndoToLastWorking applies the setup of the last successful build.
func (a *App) UndoToLastWorking() (ProfilePlan, error) {
	var out ProfilePlan
	err := a.write(func(m *profiles.Manager) error {
		plan, err := m.Undo()
		out = planInfo(plan)
		return err
	})
	return out, err
}

// RenameProfile renames a profile.
func (a *App) RenameProfile(old, name string) error {
	return a.write(func(m *profiles.Manager) error { _, err := m.Rename(old, name); return err })
}

// DuplicateProfile copies a profile under a new name.
func (a *App) DuplicateProfile(name, copyName string) error {
	return a.write(func(m *profiles.Manager) error { _, err := m.Duplicate(name, copyName); return err })
}

// DeleteProfile deletes a profile. The page asks for a second click first.
func (a *App) DeleteProfile(name string) error {
	return a.write(func(m *profiles.Manager) error { return m.Delete(name) })
}

// ExportProfile asks where to save the file, then writes it. It returns the
// path, or "" when the player cancels.
func (a *App) ExportProfile(name string) (string, error) {
	if a.PickSaveProfile == nil {
		return "", errors.New("saving a file is not available here")
	}
	m, err := a.profiles()
	if err != nil {
		return "", err
	}
	if _, err := m.Preview(name); err != nil {
		return "", err
	}
	file, err := a.PickSaveProfile(profiles.FileName(name))
	if err != nil || file == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(file), profiles.Extension) {
		file += profiles.Extension
	}
	if err := m.Export(name, file); err != nil {
		return "", err
	}
	return saves.Tilde(file), nil
}

// ChooseProfileFile asks for a .patchwire-profile file and previews it. It
// returns an empty preview when the player cancels. It writes nothing.
func (a *App) ChooseProfileFile() (ProfileImportPreview, error) {
	if a.PickOpenProfile == nil {
		return ProfileImportPreview{}, errors.New("choosing a file is not available here")
	}
	file, err := a.PickOpenProfile()
	if err != nil || file == "" {
		return ProfileImportPreview{}, err
	}
	return a.PreviewProfileFile(file)
}

// PreviewProfileFile reads a profile file and says what it holds.
func (a *App) PreviewProfileFile(file string) (ProfileImportPreview, error) {
	m, err := a.profiles()
	if err != nil {
		return ProfileImportPreview{}, err
	}
	pv, err := m.PreviewImport(file)
	if err != nil {
		return ProfileImportPreview{}, err
	}
	return ProfileImportPreview{
		Path: file, Name: pv.Name, Renamed: pv.Renamed, Note: pv.Note, Plan: planInfo(pv.Plan),
		NotesAdded: pv.NotesAdded, TagsAdded: pv.TagsAdded,
	}, nil
}

// ImportProfile saves a profile file as a profile. It does not apply it.
func (a *App) ImportProfile(file string) (ProfileInfo, error) {
	var out ProfileInfo
	err := a.write(func(m *profiles.Manager) error {
		p, err := m.Import(file)
		out = profileInfo(p, "")
		return err
	})
	return out, err
}
