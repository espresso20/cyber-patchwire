// Package state reads and writes state/state.json, the same file the Python
// tool uses. Unknown keys are kept, so a file written by either tool survives
// a round trip through the other.
package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Build is the last_build record.
type Build struct {
	Time                  string            `json:"time"`
	Result                string            `json:"result"`
	Mods                  map[string]string `json:"mods"`
	CacheSHA256           *string           `json:"cache_sha256"`
	SCCExitCode           *int              `json:"scc_exit_code"`
	Warnings              *int              `json:"warnings"`
	Errors                *int              `json:"errors"`
	CompilationSuccessful bool              `json:"compilation_successful"`
	LogPath               *string           `json:"log_path"`
	Notes                 []string          `json:"notes"`
}

// Launch is the last_launch record.
type Launch struct {
	Time        string  `json:"time"`
	BuildSHA256 *string `json:"build_sha256"`
}

// GameUpdate is the game_update record: a game version change PatchWire has
// seen and not yet rebuilt for. It lives until a build succeeds on the new
// version. Stock is "" until the stock backup is settled, then "new" (taken
// from the updated game files) or "kept" (the old backup is still right).
type GameUpdate struct {
	Old         string `json:"old"`
	New         string `json:"new"`
	Detected    string `json:"detected"`
	SavesBackup string `json:"saves_backup"`
	Stock       string `json:"stock"`
}

// State is the whole state file. Data holds every key, including ones this
// package does not know about.
type State struct {
	Data map[string]any
}

// Empty returns a state with the four known keys set to null.
func Empty() *State {
	return &State{Data: map[string]any{
		"stock_sha256":       nil,
		"stock_game_version": nil,
		"last_build":         nil,
		"last_launch":        nil,
	}}
}

// Load reads the state file. A missing file gives an empty state.
func Load(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Empty(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("state file %s is not valid JSON: %w", path, err)
	}
	if m == nil {
		return nil, fmt.Errorf("state file %s must contain a JSON object", path)
	}
	st := Empty()
	for k, v := range m {
		st.Data[k] = v
	}
	return st, nil
}

// Save writes the state to a temp file in the same folder, then renames it
// over path. The output matches Python's json.dump(indent=2, sort_keys=True)
// followed by a newline.
func (s *State) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s.Data); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(buf.Bytes())
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmpName, path)
	}
	if werr != nil {
		_ = os.Remove(tmpName)
		return werr
	}
	return nil
}

// StockSHA256 returns the recorded stock hash, or "" when none is recorded.
func (s *State) StockSHA256() string {
	v, _ := s.Data["stock_sha256"].(string)
	return v
}

// SetStock records the stock hash and game version.
func (s *State) SetStock(sha, version string) {
	s.Data["stock_sha256"] = nullable(sha)
	s.Data["stock_game_version"] = nullable(version)
}

// StockGameVersion returns the recorded stock game version, or "".
func (s *State) StockGameVersion() string {
	v, _ := s.Data["stock_game_version"].(string)
	return v
}

// LastBuild returns the last_build record, or nil when none is recorded.
func (s *State) LastBuild() (*Build, error) {
	raw, ok := s.Data["last_build"]
	if !ok || raw == nil {
		return nil, nil
	}
	var b Build
	if err := reencode(raw, &b); err != nil {
		return nil, fmt.Errorf("last_build in state: %w", err)
	}
	return &b, nil
}

// SetLastBuild stores the last_build record.
func (s *State) SetLastBuild(b *Build) {
	if b != nil {
		// Python writes empty containers as {} and [], never null.
		if b.Mods == nil {
			b.Mods = map[string]string{}
		}
		if b.Notes == nil {
			b.Notes = []string{}
		}
	}
	s.Data["last_build"] = b
}

// LastLaunch returns the last_launch record, or nil when none is recorded.
func (s *State) LastLaunch() (*Launch, error) {
	raw, ok := s.Data["last_launch"]
	if !ok || raw == nil {
		return nil, nil
	}
	var l Launch
	if err := reencode(raw, &l); err != nil {
		return nil, fmt.Errorf("last_launch in state: %w", err)
	}
	return &l, nil
}

// SetLastLaunch stores the last_launch record.
func (s *State) SetLastLaunch(l *Launch) {
	s.Data["last_launch"] = l
}

// GameUpdate returns the game_update record, or nil when none is recorded.
func (s *State) GameUpdate() *GameUpdate {
	raw, ok := s.Data["game_update"]
	if !ok || raw == nil {
		return nil
	}
	var g GameUpdate
	if err := reencode(raw, &g); err != nil {
		return nil
	}
	return &g
}

// SetGameUpdate stores the game_update record. Nil removes the key.
func (s *State) SetGameUpdate(g *GameUpdate) {
	if g == nil {
		delete(s.Data, "game_update")
		return
	}
	s.Data["game_update"] = g
}

// PlayerHashes maps each player-made mod to its content hash at the last
// successful build. Nil when no build has recorded any.
func (s *State) PlayerHashes() map[string]string {
	raw, ok := s.Data["player_mod_hashes"]
	if !ok || raw == nil {
		return nil
	}
	var out map[string]string
	if err := reencode(raw, &out); err != nil {
		return nil
	}
	return out
}

// SetPlayerHashes stores the player-made mod hashes. Nil removes the key.
func (s *State) SetPlayerHashes(h map[string]string) {
	if h == nil {
		delete(s.Data, "player_mod_hashes")
		return
	}
	s.Data["player_mod_hashes"] = h
}

// ActiveProfile returns the name of the profile last applied or saved, or "".
func (s *State) ActiveProfile() string {
	v, _ := s.Data["active_profile"].(string)
	return v
}

// SetActiveProfile records the active profile name. An empty name removes the key.
func (s *State) SetActiveProfile(name string) {
	if name == "" {
		delete(s.Data, "active_profile")
		return
	}
	s.Data["active_profile"] = name
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func reencode(in any, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}
