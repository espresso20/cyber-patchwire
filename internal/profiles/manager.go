package profiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/notes"
	"github.com/espresso20/cyber-patchwire/internal/state"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

// Manager does everything a screen or command does with profiles: it reads
// the current setup through T, keeps the profile files, and tracks which
// profile is active in the state file.
type Manager struct {
	P config.Paths
	T Target
}

// Status feeds the profile picker.
type Status struct {
	// Active is the name of the profile last applied or saved, "" when none
	// or when it was deleted.
	Active string
	// Edited is true when the setup differs from the active profile.
	Edited bool
	// CanUndo is true when a last working build is kept.
	CanUndo  bool
	Profiles []Profile
}

func (m *Manager) store() *Store { return ForPaths(m.P) }

func (m *Manager) loadState() (*state.State, error) { return state.Load(m.P.StateFile) }

func (m *Manager) setActive(name string) error {
	st, err := m.loadState()
	if err != nil {
		return err
	}
	st.SetActiveProfile(name)
	return st.Save(m.P.StateFile)
}

func (m *Manager) record(action string) {
	_ = actionlog.Record(m.P.ToolLog, action, "ok", []string{m.P.ProfilesDir})
}

// Status reads the picker's state.
func (m *Manager) Status() (Status, error) {
	var out Status
	list, err := m.store().List()
	if err != nil {
		return out, err
	}
	out.Profiles = list
	st, err := m.loadState()
	if err != nil {
		return out, err
	}
	if name := st.ActiveProfile(); name != "" {
		if p, err := m.store().Get(name); err == nil {
			out.Active = p.Name
			cat, err := m.T.Catalog()
			if err != nil {
				return out, err
			}
			plan, _ := Make(cat, p)
			out.Edited = len(plan.Changes) > 0
		}
	}
	last, err := LastWorking(m.P)
	if err != nil {
		return out, err
	}
	out.CanUndo = last != nil
	return out, nil
}

// SaveActive writes the current setup into the active profile.
func (m *Manager) SaveActive() (Profile, error) {
	st, err := m.loadState()
	if err != nil {
		return Profile{}, err
	}
	name := st.ActiveProfile()
	if name == "" || !m.store().Has(name) {
		return Profile{}, errors.New("no profile is active; use Save as to make one")
	}
	return m.saveInto(name)
}

// SaveInto writes the current setup into the named profile and makes it active.
func (m *Manager) SaveInto(name string) (Profile, error) { return m.saveInto(name) }

func (m *Manager) saveInto(name string) (Profile, error) {
	cat, err := m.T.Catalog()
	if err != nil {
		return Profile{}, err
	}
	p, err := m.store().Update(name, Capture(cat))
	if err != nil {
		return Profile{}, err
	}
	m.record("profile save " + p.Name)
	return p, m.setActive(p.Name)
}

// SaveAs writes the current setup as a new profile and makes it active.
func (m *Manager) SaveAs(name, note string) (Profile, error) {
	cat, err := m.T.Catalog()
	if err != nil {
		return Profile{}, err
	}
	p, err := m.store().Create(name, note, Capture(cat))
	if err != nil {
		return Profile{}, err
	}
	m.record("profile save " + p.Name)
	return p, m.setActive(p.Name)
}

// Preview says what applying the named profile would do. It writes nothing.
func (m *Manager) Preview(name string) (Plan, error) {
	p, err := m.store().Get(name)
	if err != nil {
		return Plan{}, err
	}
	cat, err := m.T.Catalog()
	if err != nil {
		return Plan{}, err
	}
	plan, _ := Make(cat, p)
	return plan, nil
}

// Apply makes the setup match the named profile and makes it active. It marks
// the build pending when anything changed, and never builds.
func (m *Manager) Apply(name string) (Plan, error) {
	p, err := m.store().Get(name)
	if err != nil {
		return Plan{}, err
	}
	plan, err := m.applyProfile(p)
	if err != nil {
		return plan, err
	}
	m.record("profile apply " + p.Name)
	return plan, m.setActive(p.Name)
}

func (m *Manager) applyProfile(p Profile) (Plan, error) {
	cat, err := m.T.Catalog()
	if err != nil {
		return Plan{}, err
	}
	plan, _ := Make(cat, p)
	if _, err := Apply(m.T, plan); err != nil {
		return plan, err
	}
	return plan, nil
}

// PreviewUndo says what Undo would change. It writes nothing.
func (m *Manager) PreviewUndo() (Plan, error) {
	last, err := LastWorking(m.P)
	if err != nil {
		return Plan{}, err
	}
	if last == nil {
		return Plan{}, errNoLastWorking
	}
	cat, err := m.T.Catalog()
	if err != nil {
		return Plan{}, err
	}
	plan, _ := Make(cat, *last)
	return plan, nil
}

var errNoLastWorking = errors.New("there is no last working build yet. One is kept after a build succeeds")

// Undo applies the last working build. The active profile stays as it was,
// so the picker shows it as edited if the setups differ.
func (m *Manager) Undo() (Plan, error) {
	last, err := LastWorking(m.P)
	if err != nil {
		return Plan{}, err
	}
	if last == nil {
		return Plan{}, errNoLastWorking
	}
	plan, err := m.applyProfile(*last)
	if err != nil {
		return plan, err
	}
	m.record("profile undo")
	return plan, nil
}

// Rename renames a profile and follows it if it is the active one.
func (m *Manager) Rename(old, name string) (Profile, error) {
	st, err := m.loadState()
	if err != nil {
		return Profile{}, err
	}
	wasActive := strings.EqualFold(st.ActiveProfile(), strings.TrimSpace(old))
	p, err := m.store().Rename(old, name)
	if err != nil {
		return Profile{}, err
	}
	m.record("profile rename " + p.Name)
	if wasActive {
		return p, m.setActive(p.Name)
	}
	return p, nil
}

// Duplicate copies a profile.
func (m *Manager) Duplicate(name, copyName string) (Profile, error) {
	p, err := m.store().Duplicate(name, copyName)
	if err != nil {
		return Profile{}, err
	}
	m.record("profile duplicate " + p.Name)
	return p, nil
}

// Delete removes a profile. If it was the active one, none is active.
func (m *Manager) Delete(name string) error {
	st, err := m.loadState()
	if err != nil {
		return err
	}
	wasActive := strings.EqualFold(st.ActiveProfile(), strings.TrimSpace(name))
	if err := m.store().Delete(name); err != nil {
		return err
	}
	m.record("profile delete " + strings.TrimSpace(name))
	if wasActive {
		return m.setActive("")
	}
	return nil
}

// Export writes the named profile to file. The file holds names, versions,
// Nexus ids and settings, never mod files.
func (m *Manager) Export(name, file string) error {
	p, err := m.store().Get(name)
	if err != nil {
		return err
	}
	p.ExportedBy = "PatchWire " + version.Version
	kept, err := notes.Load(m.P.ModNotesFile)
	if err != nil {
		return err
	}
	for id, e := range p.Mods {
		if n := kept.Get(id); n.Note != "" || len(n.Tags) > 0 {
			e.Note, e.Tags = n.Note, n.Tags
			p.Mods[id] = e
		}
	}
	data, err := encode(p)
	if err != nil {
		return err
	}
	if err := writeAtomic(file, data); err != nil {
		return err
	}
	m.record("profile export " + p.Name)
	return nil
}

// ImportPreview is what the file holds and what applying it would do.
type ImportPreview struct {
	// Name is the name it will be saved under; it differs from the file's
	// name when that one is taken or too long.
	Name string
	Note string
	Plan Plan
	// Renamed says Name is not the name in the file.
	Renamed bool
	// NotesAdded and TagsAdded count what applying the import would add to
	// the notes file. Importing it adds exactly these.
	NotesAdded int
	TagsAdded  int
}

func readFile(file string) (Profile, error) {
	f, err := os.Open(file)
	if err != nil {
		return Profile{}, fmt.Errorf("cannot open %s: %w", filepath.Base(file), unwrapPath(err))
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return Profile{}, err
	}
	if len(data) > maxFile {
		return Profile{}, errors.New("this file is too big to be a profile")
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !json.Valid(data) {
		return Profile{}, errors.New("this is not a PatchWire profile: it is not valid JSON")
	}
	return decode(data)
}

func unwrapPath(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// incoming reads file and returns the profile to save, cleaned against the
// installed mods, with its plan.
func (m *Manager) incoming(file string) (Profile, Plan, bool, error) {
	p, err := readFile(file)
	if err != nil {
		return Profile{}, Plan{}, false, err
	}
	cat, err := m.T.Catalog()
	if err != nil {
		return Profile{}, Plan{}, false, err
	}
	plan, clean := Make(cat, p)
	// Make drops notes and tags. They come back for the mods it kept.
	for id, e := range clean.Mods {
		if src, ok := p.Mods[id]; ok {
			e.Note, e.Tags = src.Note, src.Tags
			clean.Mods[id] = e
		}
	}
	name := strings.TrimSpace(p.Name)
	renamed := false
	if _, err := CleanName(name); err != nil {
		name = shortenName(name)
		renamed = true
	}
	free := m.store().FreeName(name)
	if free != name {
		renamed = true
	}
	clean.Name = free
	note, err := CleanNote(p.Note)
	if err != nil {
		note = strings.TrimSpace(string([]rune(strings.TrimSpace(p.Note))[:MaxNote]))
	}
	clean.Note = note
	clean.ExportedBy = ""
	return clean, plan, renamed, nil
}

func shortenName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= ' ' && r != 0x7f {
			b.WriteRune(r)
		}
	}
	r := []rune(strings.TrimSpace(b.String()))
	if len(r) > MaxName {
		r = r[:MaxName]
	}
	if len(r) == 0 {
		return "Imported profile"
	}
	return strings.TrimSpace(string(r))
}

// PreviewImport reads file and says what it holds. It writes nothing.
func (m *Manager) PreviewImport(file string) (ImportPreview, error) {
	p, plan, renamed, err := m.incoming(file)
	if err != nil {
		return ImportPreview{}, err
	}
	s, err := notes.Load(m.P.ModNotesFile)
	if err != nil {
		return ImportPreview{}, err
	}
	nn, nt := mergeModNotes(s, p.Mods)
	return ImportPreview{Name: p.Name, Note: p.Note, Plan: plan, Renamed: renamed, NotesAdded: nn, TagsAdded: nt}, nil
}

// Import saves file as a profile. It does not apply it. The notes and tags in
// the file are merged into the notes file; a saved profile holds setups only.
func (m *Manager) Import(file string) (Profile, error) {
	p, _, _, err := m.incoming(file)
	if err != nil {
		return Profile{}, err
	}
	s, err := notes.Load(m.P.ModNotesFile)
	if err != nil {
		return Profile{}, err
	}
	nn, nt := mergeModNotes(s, p.Mods)
	for id, e := range p.Mods {
		e.Note, e.Tags = "", nil
		p.Mods[id] = e
	}
	saved, err := m.store().Create(p.Name, p.Note, p.Mods)
	if err != nil {
		return Profile{}, err
	}
	if nn+nt > 0 {
		if err := s.Save(m.P.ModNotesFile); err != nil {
			return Profile{}, err
		}
	}
	m.record("profile import " + saved.Name)
	return saved, nil
}

// mergeModNotes adds the notes and tags that mods carries to s, and returns
// how many notes and how many tags it added. A note is set only on a mod that
// has none. A tag is added while the mod has fewer than notes.MaxTags tags;
// a tag that is not valid, or that would not fit, is dropped. The mods are
// visited in name order, so the counts do not depend on map order.
func mergeModNotes(s notes.Store, mods map[string]ModEntry) (addedNotes, addedTags int) {
	ids := make([]string, 0, len(mods))
	for id := range mods {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := mods[id]
		if e.Note != "" && s.Get(id).Note == "" {
			if note, ok := incomingNote(e.Note); ok {
				if _, err := s.SetNote(id, note); err == nil {
					addedNotes++
				}
			}
		}
		for _, t := range e.Tags {
			before := len(s.Get(id).Tags)
			if _, err := s.AddTag(id, t); err != nil {
				continue
			}
			if len(s.Get(id).Tags) > before {
				addedTags++
			}
		}
	}
	return addedNotes, addedTags
}

// incomingNote cuts a note from a file to the note limit and checks it. A
// note that is still not valid is dropped.
func incomingNote(text string) (string, bool) {
	r := []rune(strings.TrimSpace(text))
	if len(r) > notes.MaxNote {
		r = r[:notes.MaxNote]
	}
	clean, err := notes.CleanNote(string(r))
	if err != nil || clean == "" {
		return "", false
	}
	return clean, true
}

// LastWorkingFile, PreviousWorkingFile and BisectOriginalFile are the reserved
// file names. They start with an underscore, so no list shows them.
const (
	LastWorkingFile     = "_last-working.json"
	PreviousWorkingFile = "_previous-working.json"
	BisectOriginalFile  = "_bisect-original.json"
)

// SaveBisectOriginal records the current setup as the one a broken-mod search
// puts back. It overwrites an older one.
func SaveBisectOriginal(p config.Paths) error {
	cat, err := importer.Discover(p)
	if err != nil {
		return err
	}
	cur := Profile{Schema: Schema, Name: "Before the search for a broken mod", Created: now(), Updated: now(), Mods: Capture(cat)}
	data, err := encode(cur)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(p.ProfilesDir, BisectOriginalFile), data)
}

// BisectOriginal reads the setup saved before a search, or nil when there is none.
func BisectOriginal(p config.Paths) (*Profile, error) { return readReserved(p, BisectOriginalFile) }

// RemoveBisectOriginal deletes the saved setup. A missing file is fine.
func RemoveBisectOriginal(p config.Paths) error {
	err := os.Remove(filepath.Join(p.ProfilesDir, BisectOriginalFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ApplyBisectOriginal puts the setup saved before a search back, mods and
// settings. It leaves the active profile alone and never builds. ok is false
// when no setup was saved.
func (m *Manager) ApplyBisectOriginal() (plan Plan, ok bool, err error) {
	orig, err := BisectOriginal(m.P)
	if err != nil || orig == nil {
		return Plan{}, false, err
	}
	plan, err = m.applyProfile(*orig)
	if err != nil {
		return plan, true, err
	}
	m.record("profile apply bisect original")
	return plan, true, nil
}

// LastWorking reads the last working build, or nil when there is none.
func LastWorking(p config.Paths) (*Profile, error) { return readReserved(p, LastWorkingFile) }

// PreviousWorking reads the working build before the last one, or nil.
func PreviousWorking(p config.Paths) (*Profile, error) { return readReserved(p, PreviousWorkingFile) }

func readReserved(p config.Paths, file string) (*Profile, error) {
	data, err := os.ReadFile(filepath.Join(p.ProfilesDir, file))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	prof, err := decode(data)
	if err != nil {
		return nil, nil //nolint:nilerr // a damaged file is the same as none
	}
	return &prof, nil
}

// WriteLastWorking records the current setup as the last working build. The
// build calls it after a successful build only. A different setup moves the
// old last one to the previous slot; the same setup rewrites the last one and
// leaves the previous one alone.
func WriteLastWorking(p config.Paths) error {
	cat, err := importer.Discover(p)
	if err != nil {
		return err
	}
	cur := Profile{Schema: Schema, Name: "Last working build", Created: now(), Updated: now(), Mods: Capture(cat)}
	old, err := LastWorking(p)
	if err != nil {
		return err
	}
	last := filepath.Join(p.ProfilesDir, LastWorkingFile)
	if old != nil {
		cur.Created = old.Created
		if !sameMods(old.Mods, cur.Mods) {
			if err := os.MkdirAll(p.ProfilesDir, 0o755); err != nil {
				return err
			}
			if err := os.Rename(last, filepath.Join(p.ProfilesDir, PreviousWorkingFile)); err != nil {
				return err
			}
			cur.Created = cur.Updated
		}
	}
	data, err := encode(cur)
	if err != nil {
		return err
	}
	return writeAtomic(last, data)
}

func sameMods(a, b map[string]ModEntry) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}
