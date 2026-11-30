package profiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// Store is the profiles folder.
type Store struct{ Dir string }

// ForPaths returns the store under the data root.
func ForPaths(p config.Paths) *Store { return &Store{Dir: p.ProfilesDir} }

type stored struct {
	file string
	prof Profile
}

// scan reads every profile file. Names that start with an underscore are the
// reserved last-working files and are not listed. A file that cannot be read
// is skipped.
func (s *Store) scan() ([]stored, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []stored
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, "_") || strings.HasPrefix(n, ".") || !strings.HasSuffix(n, ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.Dir, n))
		if err != nil {
			continue
		}
		p, err := decode(data)
		if err != nil {
			continue
		}
		if _, err := CleanName(p.Name); err != nil {
			continue
		}
		out = append(out, stored{file: filepath.Join(s.Dir, n), prof: p})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].prof.Name), strings.ToLower(out[j].prof.Name)
		if a != b {
			return a < b
		}
		return out[i].file < out[j].file
	})
	return out, nil
}

// List returns every profile, sorted by name without regard to case.
func (s *Store) List() ([]Profile, error) {
	all, err := s.scan()
	if err != nil {
		return nil, err
	}
	out := make([]Profile, 0, len(all))
	for _, e := range all {
		out = append(out, e.prof)
	}
	return out, nil
}

func (s *Store) find(name string) (stored, bool, error) {
	all, err := s.scan()
	if err != nil {
		return stored{}, false, err
	}
	want := strings.ToLower(strings.TrimSpace(name))
	for _, e := range all {
		if strings.ToLower(e.prof.Name) == want {
			return e, true, nil
		}
	}
	return stored{}, false, nil
}

// Get returns the profile called name, matched without regard to case.
func (s *Store) Get(name string) (Profile, error) {
	e, ok, err := s.find(name)
	if err != nil {
		return Profile{}, err
	}
	if !ok {
		return Profile{}, fmt.Errorf("no profile named '%s'", strings.TrimSpace(name))
	}
	return e.prof, nil
}

// Has reports whether a profile called name exists.
func (s *Store) Has(name string) bool {
	_, ok, _ := s.find(name)
	return ok
}

// freeFile returns an unused file path for name's slug.
func (s *Store) freeFile(name string) string {
	base := slug(name)
	for i := 1; ; i++ {
		stem := base
		if i > 1 {
			stem = fmt.Sprintf("%s-%d", base, i)
		}
		path := filepath.Join(s.Dir, stem+".json")
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return path
		}
	}
}

// Create saves a new profile. The name must be new, without regard to case.
func (s *Store) Create(name, note string, entries map[string]ModEntry) (Profile, error) {
	name, err := CleanName(name)
	if err != nil {
		return Profile{}, err
	}
	note, err = CleanNote(note)
	if err != nil {
		return Profile{}, err
	}
	if s.Has(name) {
		return Profile{}, fmt.Errorf("a profile called '%s' already exists", name)
	}
	t := now()
	p := Profile{Schema: Schema, Name: name, Created: t, Updated: t, Note: note, Mods: entries}
	if p.Mods == nil {
		p.Mods = map[string]ModEntry{}
	}
	data, err := encode(p)
	if err != nil {
		return Profile{}, err
	}
	return p, writeAtomic(s.freeFile(name), data)
}

// Update replaces the mods of an existing profile and keeps its name, note
// and creation time.
func (s *Store) Update(name string, entries map[string]ModEntry) (Profile, error) {
	e, ok, err := s.find(name)
	if err != nil {
		return Profile{}, err
	}
	if !ok {
		return Profile{}, fmt.Errorf("no profile named '%s'", strings.TrimSpace(name))
	}
	p := e.prof
	p.Mods = entries
	p.Updated = now()
	data, err := encode(p)
	if err != nil {
		return Profile{}, err
	}
	return p, writeAtomic(e.file, data)
}

// Rename gives a profile a new name. Changing only the case is allowed.
func (s *Store) Rename(old, name string) (Profile, error) {
	name, err := CleanName(name)
	if err != nil {
		return Profile{}, err
	}
	e, ok, err := s.find(old)
	if err != nil {
		return Profile{}, err
	}
	if !ok {
		return Profile{}, fmt.Errorf("no profile named '%s'", strings.TrimSpace(old))
	}
	if other, found, _ := s.find(name); found && other.file != e.file {
		return Profile{}, fmt.Errorf("a profile called '%s' already exists", name)
	}
	p := e.prof
	p.Name = name
	p.Updated = now()
	data, err := encode(p)
	if err != nil {
		return Profile{}, err
	}
	dest := e.file
	if slug(name) != slug(old) {
		dest = s.freeFile(name)
	}
	if err := writeAtomic(dest, data); err != nil {
		return Profile{}, err
	}
	if dest != e.file {
		if err := os.Remove(e.file); err != nil {
			return Profile{}, err
		}
	}
	return p, nil
}

// Duplicate copies a profile under a new name.
func (s *Store) Duplicate(name, copyName string) (Profile, error) {
	p, err := s.Get(name)
	if err != nil {
		return Profile{}, err
	}
	return s.Create(copyName, p.Note, p.Mods)
}

// Delete removes a profile.
func (s *Store) Delete(name string) error {
	e, ok, err := s.find(name)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no profile named '%s'", strings.TrimSpace(name))
	}
	return os.Remove(e.file)
}

// FreeName returns name, or name with " (2)", " (3)" and so on added, so that
// it is not taken. The result is cut to fit the name limit.
func (s *Store) FreeName(name string) string {
	if !s.Has(name) {
		return name
	}
	for i := 2; ; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		r := []rune(name)
		if len(r)+len([]rune(suffix)) > MaxName {
			r = r[:MaxName-len([]rune(suffix))]
		}
		cand := strings.TrimSpace(string(r)) + suffix
		if !s.Has(cand) {
			return cand
		}
	}
}
