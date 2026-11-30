package state

// BuildMod is one enabled mod as the last successful build saw it.
type BuildMod struct {
	Title      string                  `json:"title"`
	Downloaded bool                    `json:"downloaded,omitempty"`
	Version    string                  `json:"version,omitempty"`
	Settings   map[string]BuildSetting `json:"settings,omitempty"`
}

// BuildSetting is one setting's label and the value as the player reads it.
type BuildSetting struct {
	Label string `json:"label"`
	Shown string `json:"shown"`
}

// BuildSummary is what changed in the last successful build. Lines are the
// changes against the build before it. Compared is false when no earlier
// successful build recorded its mods, so there is nothing to compare with.
type BuildSummary struct {
	Time     string   `json:"time"`
	LogPath  string   `json:"log_path,omitempty"`
	First    bool     `json:"first,omitempty"`
	Compared bool     `json:"compared"`
	Enabled  int      `json:"enabled"`
	Lines    []string `json:"lines"`
}

// BuildMods returns the enabled mods the last successful build recorded, keyed
// by mod name. Nil when no build has recorded any.
func (s *State) BuildMods() map[string]BuildMod {
	raw, ok := s.Data["build_mods"]
	if !ok || raw == nil {
		return nil
	}
	var out map[string]BuildMod
	if err := reencode(raw, &out); err != nil {
		return nil
	}
	return out
}

// SetBuildMods stores the enabled mods of a successful build. Nil removes the key.
func (s *State) SetBuildMods(m map[string]BuildMod) {
	if m == nil {
		delete(s.Data, "build_mods")
		return
	}
	s.Data["build_mods"] = m
}

// LastSummary returns the summary of the last successful build, or nil.
func (s *State) LastSummary() *BuildSummary {
	raw, ok := s.Data["build_summary"]
	if !ok || raw == nil {
		return nil
	}
	var out BuildSummary
	if err := reencode(raw, &out); err != nil {
		return nil
	}
	return &out
}

// SetLastSummary stores the summary of a successful build. Nil removes the key.
func (s *State) SetLastSummary(b *BuildSummary) {
	if b == nil {
		delete(s.Data, "build_summary")
		return
	}
	if b.Lines == nil {
		b.Lines = []string{}
	}
	s.Data["build_summary"] = b
}
