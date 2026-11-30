package profiles

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// Change is one thing applying a profile would change.
type Change struct {
	Mod   string `json:"mod"`
	Title string `json:"title"`
	// Kind is "on", "off" or "setting".
	Kind  string `json:"kind"`
	Key   string `json:"key,omitempty"`
	Label string `json:"label,omitempty"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	// Text is the change as one plain sentence.
	Text string `json:"text"`
}

// Missing is a downloaded mod the profile uses that is not installed.
type Missing struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	NexusID int    `json:"nexusId,omitempty"`
	URL     string `json:"url,omitempty"`
	Version string `json:"version,omitempty"`
}

// Plan is what applying a profile to the current setup would do.
type Plan struct {
	Changes []Change
	Missing []Missing
	// Ignored lists entries the profile has that PatchWire skips: mods it
	// does not have, settings a mod does not declare, values of the wrong type.
	Ignored []string
	// Adjusted lists values that were clamped into a setting's range.
	Adjusted []string
	ops      []op
}

type op struct {
	mod, key string
	enable   *bool
	value    mods.Value
	reset    bool
}

// Target is what applying a profile changes. tui.Real implements it, so a
// profile goes through the same code the Mods screen uses.
type Target interface {
	Catalog() (mods.Catalog, error)
	SetEnabled(name string, on bool) error
	SetSetting(mod, key string, v mods.Value) error
	ResetSetting(mod, key string) error
}

// Make works out what applying p to the catalog would change. It writes
// nothing. The cleaned profile it returns drops unknown settings and mods,
// and holds clamped values, so it is safe to store.
func Make(cat mods.Catalog, p Profile) (Plan, Profile) {
	var plan Plan
	clean := p
	clean.Mods = map[string]ModEntry{}
	byName := make(map[string]mods.Mod, len(cat.Mods))
	for _, m := range cat.Mods {
		byName[m.Name] = m
	}
	ids := make([]string, 0, len(p.Mods))
	for id := range p.Mods {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := p.Mods[id]
		if !mods.NameRE.MatchString(id) {
			plan.Ignored = append(plan.Ignored, fmt.Sprintf("The profile has an entry called %q, which is not a mod name. It is ignored.", shorten(id, 60)))
			continue
		}
		m, installed := byName[id]
		if !installed {
			if !e.Downloaded {
				plan.Ignored = append(plan.Ignored, fmt.Sprintf("The profile uses %s, which PatchWire does not have. It is ignored.", id))
				continue
			}
			c := cleanDownloaded(e)
			clean.Mods[id] = c
			name := c.Name
			if name == "" {
				name = id
			}
			plan.Missing = append(plan.Missing, Missing{ID: id, Name: name, NexusID: c.NexusID, URL: c.NexusURL, Version: c.Version})
			continue
		}
		clean.Mods[id] = cleanInstalled(&plan, m, e)
	}
	for _, m := range cat.Mods {
		e, in := clean.Mods[m.Name]
		on := in && e.Enabled
		if on != m.Enabled {
			kind, text := "on", "Turn on "+m.Title+"."
			if !on {
				kind, text = "off", "Turn off "+m.Title+"."
			}
			plan.Changes = append(plan.Changes, Change{Mod: m.Name, Title: m.Title, Kind: kind, Text: text})
			v := on
			plan.ops = append(plan.ops, op{mod: m.Name, enable: &v})
		}
		if !in {
			continue
		}
		for _, s := range m.Settings {
			raw, has := e.Settings[s.Key]
			if !has {
				continue
			}
			if valuesEqual(raw, m.Values[s.Key]) {
				continue
			}
			from, to := mods.FormatValue(s, m.Values[s.Key]), mods.FormatValue(s, raw)
			plan.Changes = append(plan.Changes, Change{
				Mod: m.Name, Title: m.Title, Kind: "setting", Key: s.Key, Label: s.Label, From: from, To: to,
				Text: fmt.Sprintf("%s: %s changes from %s to %s.", m.Title, s.Label, from, to),
			})
			plan.ops = append(plan.ops, op{mod: m.Name, key: s.Key, value: raw, reset: valuesEqual(raw, s.Default)})
		}
	}
	return plan, clean
}

// cleanInstalled checks one entry for a mod that is installed. Settings the
// mod does not declare and values of the wrong type are dropped, and numbers
// are rounded and clamped by the same Normalize the sliders use.
func cleanInstalled(plan *Plan, m mods.Mod, e ModEntry) ModEntry {
	out := ModEntry{Enabled: e.Enabled}
	if m.Downloaded || m.Download != nil {
		out = cleanDownloaded(e)
		out.Enabled = e.Enabled
		if len(e.Settings) > 0 {
			plan.Ignored = append(plan.Ignored, fmt.Sprintf("%s has no settings, so the profile's settings for it are ignored.", m.Title))
		}
		return out
	}
	keys := make([]string, 0, len(e.Settings))
	for k := range e.Settings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	known := map[string]mods.Setting{}
	for _, s := range m.Settings {
		known[s.Key] = s
	}
	for _, k := range keys {
		s, ok := known[k]
		if !ok {
			plan.Ignored = append(plan.Ignored, fmt.Sprintf("%s has no setting called %q. It is ignored.", m.Title, shorten(k, 60)))
			continue
		}
		raw := e.Settings[k]
		if out.Settings == nil {
			out.Settings = map[string]any{}
		}
		switch s.Kind {
		case mods.KindBool:
			b, ok := raw.(bool)
			if !ok {
				plan.Ignored = append(plan.Ignored, fmt.Sprintf("%s: %s must be on or off. The profile's value is ignored.", m.Title, s.Label))
				continue
			}
			out.Settings[k] = b
		default:
			f, ok := raw.(float64)
			if !ok {
				if i, isInt := raw.(int64); isInt {
					f, ok = float64(i), true
				}
			}
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
				plan.Ignored = append(plan.Ignored, fmt.Sprintf("%s: %s must be a number. The profile's value is ignored.", m.Title, s.Label))
				continue
			}
			v := s.Normalize(f)
			if n, _ := numberOf(v); n != f && outsideRange(s, f) {
				plan.Adjusted = append(plan.Adjusted, fmt.Sprintf("%s: %s is %s in the profile, outside %s to %s. It becomes %s.",
					m.Title, s.Label, trimFloat(f), s.BoundText(*s.Min), s.BoundText(*s.Max), mods.FormatValue(s, v)))
			}
			out.Settings[k] = v
		}
	}
	return out
}

func outsideRange(s mods.Setting, f float64) bool {
	return s.Min != nil && s.Max != nil && (f < *s.Min || f > *s.Max)
}

func trimFloat(f float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", f), "0"), ".")
}

// cleanDownloaded keeps the identifying fields of a downloaded mod, bounded,
// and rebuilds the Nexus link from the id. The file's own link is not trusted.
func cleanDownloaded(e ModEntry) ModEntry {
	out := ModEntry{
		Enabled: e.Enabled, Downloaded: true,
		Name: shorten(strings.TrimSpace(e.Name), 100), Version: shorten(strings.TrimSpace(e.Version), 60),
	}
	if e.NexusID > 0 && e.NexusID < 100_000_000 {
		out.NexusID = e.NexusID
		out.NexusURL = NexusURL(e.NexusID)
	}
	if isHex(e.SHA256) && len(e.SHA256) <= 64 {
		out.SHA256 = strings.ToLower(e.SHA256)
	}
	return out
}

func isHex(s string) bool {
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func shorten(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "..."
}

func numberOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	}
	return 0, false
}

func valuesEqual(a, b any) bool {
	if x, ok := a.(bool); ok {
		y, ok := b.(bool)
		return ok && x == y
	}
	x, okx := numberOf(a)
	y, oky := numberOf(b)
	return okx && oky && x == y
}

// Apply makes the changes in plan through t. It stops at the first error and
// reports how many changes were made before it.
func Apply(t Target, plan Plan) (int, error) {
	done := 0
	for _, o := range plan.ops {
		var err error
		switch {
		case o.enable != nil:
			err = t.SetEnabled(o.mod, *o.enable)
		case o.reset:
			err = t.ResetSetting(o.mod, o.key)
		default:
			err = t.SetSetting(o.mod, o.key, o.value)
		}
		if err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

// Summary is the one-line result shown after applying or previewing.
func (p Plan) Summary() string {
	switch n := len(p.Changes); n {
	case 0:
		return "Nothing changed. Your mods already match."
	case 1:
		return "1 change. Build to apply."
	default:
		return fmt.Sprintf("%d changes. Build to apply.", n)
	}
}
