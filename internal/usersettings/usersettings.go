// Package usersettings reads and changes the game's own UserSettings.json.
// Only the "censor nudity" option is handled. The file is edited as text so
// the game's formatting and key order stay as they were.
package usersettings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/hostos"
)

const (
	// FileName is the settings file inside the game's user folder.
	FileName   = "UserSettings.json"
	groupName  = "/gameplay/misc"
	optionName = "CensorNudity"
	keepBackup = 5
)

// Errors that are sentences for the person, so they keep a capital and a
// full stop.
var (
	ErrNoFile     = userError("The game's UserSettings.json was not found. Start the game once so it creates the file.")
	ErrNoOption   = userError("UserSettings.json has no Censor nudity option. Start the game once and open Settings > Gameplay.")
	ErrGameActive = userError("Quit Cyberpunk 2077 first. The game rewrites UserSettings.json when it quits, so a change made now would be lost.")
)

// Options replaces the process check and the clock. The zero value uses the
// real ones.
type Options struct {
	// Running says whether the game runs. Nil asks pgrep.
	Running func() (bool, error)
	// Now is the clock for backup names. Nil means time.Now.
	Now func() time.Time
}

// ReadCensorNudity reports whether the game censors nudity. true is censored.
func ReadCensorNudity(userData string) (bool, error) {
	data, err := readFile(userData)
	if err != nil {
		return false, err
	}
	loc, err := locate(data)
	return loc.value, err
}

// SetCensorNudity is Options{}.SetCensorNudity.
func SetCensorNudity(userData, dataDir string, censored bool) error {
	return Options{}.SetCensorNudity(userData, dataDir, censored)
}

// SetCensorNudity makes the option censored or not. It refuses while the game
// runs, does nothing when the value is already right, backs the file up under
// dataDir/backups/usersettings (newest 5 kept), changes only that one value and
// writes the file atomically.
func (o Options) SetCensorNudity(userData, dataDir string, censored bool) error {
	running := o.Running
	if running == nil {
		running = pgrepRunning
	}
	if r, err := running(); err != nil {
		return userErrorf("Could not check whether the game is running: %w", err)
	} else if r {
		return ErrGameActive
	}
	data, err := readFile(userData)
	if err != nil {
		return err
	}
	loc, err := locate(data)
	if err != nil {
		return err
	}
	if loc.value == censored {
		return nil
	}
	next := make([]byte, 0, len(data))
	next = append(next, data[:loc.start]...)
	next = append(next, strconv.FormatBool(censored)...)
	next = append(next, data[loc.end:]...)
	if err := verify(data, next, censored); err != nil {
		return err
	}

	path := filepath.Join(userData, FileName)
	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	if err := backup(data, filepath.Join(dataDir, "backups", "usersettings"), now()); err != nil {
		return userErrorf("Could not back up UserSettings.json, so nothing was changed: %w", err)
	}
	return writeAtomic(path, next)
}

func readFile(userData string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(userData, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoFile
	}
	return data, err
}

type location struct {
	value      bool
	start, end int // the bool token in the file
}

type scalar struct {
	path string
	tok  json.Token
	end  int
}

// locate finds the one CensorNudity option inside the one /gameplay/misc group.
func locate(data []byte) (location, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var out []scalar
	if err := walk(dec, "", &out); err != nil {
		return location{}, fmt.Errorf("UserSettings.json is not valid JSON: %w", err)
	}
	groups := map[string]bool{} // "data/3" is the misc group
	for _, s := range out {
		if str, ok := s.tok.(string); ok && str == groupName && strings.HasSuffix(s.path, "/group_name") && strings.Count(s.path, "/") == 2 && strings.HasPrefix(s.path, "data/") {
			groups[strings.TrimSuffix(s.path, "/group_name")] = true
		}
	}
	options := map[string]bool{} // "data/3/options/7"
	for _, s := range out {
		str, ok := s.tok.(string)
		if !ok || str != optionName || !strings.HasSuffix(s.path, "/name") {
			continue
		}
		opt := strings.TrimSuffix(s.path, "/name")
		parts := strings.Split(opt, "/")
		if len(parts) == 4 && parts[2] == "options" && groups[strings.Join(parts[:2], "/")] {
			options[opt] = true
		}
	}
	var found []location
	for _, s := range out {
		if !strings.HasSuffix(s.path, "/value") || !options[strings.TrimSuffix(s.path, "/value")] {
			continue
		}
		b, ok := s.tok.(bool)
		if !ok {
			return location{}, userError("The Censor nudity option in UserSettings.json is not true or false. Nothing was changed.")
		}
		lit := strconv.FormatBool(b)
		start := s.end - len(lit)
		if start < 0 || string(data[start:s.end]) != lit {
			return location{}, userError("Could not find the Censor nudity value in UserSettings.json. Nothing was changed.")
		}
		found = append(found, location{value: b, start: start, end: s.end})
	}
	if len(found) != 1 {
		return location{}, ErrNoOption
	}
	return found[0], nil
}

// walk reads one JSON value and records every scalar with its slash path and
// the byte offset just after it.
func walk(dec *json.Decoder, path string, out *[]scalar) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	join := func(k string) string {
		if path == "" {
			return k
		}
		return path + "/" + k
	}
	if d, ok := tok.(json.Delim); ok {
		switch d {
		case '{':
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return err
				}
				key, _ := kt.(string)
				if err := walk(dec, join(strings.ReplaceAll(key, "/", "\x00")), out); err != nil {
					return err
				}
			}
		case '[':
			for i := 0; dec.More(); i++ {
				if err := walk(dec, join(strconv.Itoa(i)), out); err != nil {
					return err
				}
			}
		}
		_, err := dec.Token() // closing delimiter
		return err
	}
	*out = append(*out, scalar{path: path, tok: tok, end: int(dec.InputOffset())})
	return nil
}

// verify parses both texts and requires them to be equal except for the one
// option value.
func verify(oldData, newData []byte, censored bool) error {
	var before, after any
	if err := json.Unmarshal(oldData, &before); err != nil {
		return err
	}
	if err := json.Unmarshal(newData, &after); err != nil {
		return userErrorf("The edited file would not be valid JSON. Nothing was changed: %w", err)
	}
	opt := findOption(before)
	if opt == nil {
		return ErrNoOption
	}
	opt["value"] = censored
	if !reflect.DeepEqual(before, after) {
		return userError("The edit would change more than the Censor nudity value. Nothing was changed.")
	}
	return nil
}

func findOption(root any) map[string]any {
	top, _ := root.(map[string]any)
	groups, _ := top["data"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		if gm["group_name"] != groupName {
			continue
		}
		opts, _ := gm["options"].([]any)
		for _, o := range opts {
			om, _ := o.(map[string]any)
			if om["name"] == optionName {
				return om
			}
		}
	}
	return nil
}

func backup(data []byte, dir string, now time.Time) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	stamp := now.UTC().Format("20060102-150405")
	var f *os.File
	for i := 0; ; i++ {
		name := "UserSettings-" + stamp + ".json"
		if i > 0 {
			name = fmt.Sprintf("UserSettings-%s-%d.json", stamp, i)
		}
		var err error
		f, err = os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || i > 99 {
			return err
		}
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return prune(dir)
}

// prune keeps the newest keepBackup backups. Names sort by time.
func prune(dir string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "UserSettings-") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > keepBackup {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}

func writeAtomic(path string, data []byte) (err error) {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".UserSettings-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = io.Copy(tmp, bytes.NewReader(data)); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// pgrepRunning asks pgrep for the game process. pgrep exits 1 for no match.
func pgrepRunning() (bool, error) {
	err := hostos.Run(hostos.GameRunningArgv())
	if err == nil {
		return true, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

// userError and userErrorf make errors whose text is a sentence for the
// person, so it keeps its capital and full stop.
func userError(msg string) error { return errors.New(msg) }

func userErrorf(format string, a ...any) error { return fmt.Errorf(format, a...) }
