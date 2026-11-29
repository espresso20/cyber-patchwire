package mods

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Kind is the type of a setting.
type Kind string

// The three setting types in mod.json.
const (
	KindFloat Kind = "float"
	KindInt   Kind = "int"
	KindBool  Kind = "bool"
)

// Value is a resolved setting value: float64, int64 or bool.
type Value = any

// Setting is one declared tunable from mod.json.
type Setting struct {
	Key     string
	Kind    Kind
	Default Value
	Min     *float64 // nil for bool
	Max     *float64 // nil for bool
	Step    float64  // 0.1 for float, 1 for int when absent, 0 for bool
	Unit    string   // shown after the value, "" when absent
	Label   string
	Help    string
	Details []string // paragraphs from mod.json, nil when absent
	Preview []string // templates rendered by RenderPreview, nil when absent
	Ranges  []Range  // tiered notes matched by RangeFor, nil when absent
}

// KeyRE is the rule for setting keys.
var KeyRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// ParseSchema reads the "settings" object from mod.json. A missing key gives
// no settings.
func ParseSchema(meta *ModJSON) ([]Setting, error) {
	raw := meta.field("settings")
	if raw == nil {
		return nil, nil
	}
	obj, ok := raw.(*ModJSON)
	if !ok {
		return nil, errors.New("settings must be an object")
	}
	out := make([]Setting, 0, len(obj.keys))
	for _, key := range obj.keys {
		s, err := parseOne(key, obj.vals[key])
		if err != nil {
			return nil, fmt.Errorf("setting '%s': %w", key, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func parseOne(key string, raw any) (Setting, error) {
	if !KeyRE.MatchString(key) {
		return Setting{}, errors.New("key must match ^[a-z][a-z0-9_]*$")
	}
	def, ok := raw.(*ModJSON)
	if !ok {
		return Setting{}, errors.New("must be an object")
	}
	typ, _ := def.field("type").(string)
	kind := Kind(typ)
	switch kind {
	case KindFloat, KindInt, KindBool:
	default:
		return Setting{}, fmt.Errorf("type must be float, int or bool, not %v", def.field("type"))
	}
	s := Setting{Key: key, Kind: kind, Label: key}
	if l, ok := def.field("label").(string); ok && l != "" {
		s.Label = l
	}
	if h, ok := def.field("help").(string); ok {
		s.Help = h
	}
	unit, _, err := def.text("unit")
	if err != nil {
		return Setting{}, err
	}
	s.Unit = unit
	if !def.has("default") {
		return Setting{}, errors.New("default is required")
	}
	d := def.field("default")
	if err := parseNotes(def, kind, &s); err != nil {
		return Setting{}, err
	}
	if kind == KindBool {
		if def.has("min") {
			return Setting{}, errors.New("min is not allowed for bool")
		}
		if def.has("max") {
			return Setting{}, errors.New("max is not allowed for bool")
		}
		if def.has("step") {
			return Setting{}, errors.New("step is not allowed for bool")
		}
		b, ok := d.(bool)
		if !ok {
			return Setting{}, errors.New("default must be true or false")
		}
		s.Default = b
		return s, nil
	}
	step, err := parseStep(def, kind)
	if err != nil {
		return Setting{}, err
	}
	s.Step = step
	lo, okMin := numberField(def, "min")
	hi, okMax := numberField(def, "max")
	if !okMin || !okMax {
		return Setting{}, errors.New("min and max are required numbers for " + typ)
	}
	if lo > hi {
		return Setting{}, errors.New("min is greater than max")
	}
	s.Min, s.Max = &lo, &hi
	dv, ok := d.(float64)
	if !ok {
		return Setting{}, errors.New("default must be a number")
	}
	if dv < lo || dv > hi {
		return Setting{}, fmt.Errorf("default %s is outside the range %s to %s", formatNumber(dv), formatNumber(lo), formatNumber(hi))
	}
	if kind == KindInt {
		if dv != math.Trunc(dv) || !isIntegralRange(lo) || !isIntegralRange(hi) {
			return Setting{}, errors.New("int settings need whole-number default, min and max")
		}
		s.Default = int64(dv)
	} else {
		s.Default = dv
	}
	return s, nil
}

func numberField(def *ModJSON, name string) (float64, bool) {
	v, ok := def.field(name).(float64)
	return v, ok && !math.IsNaN(v) && !math.IsInf(v, 0)
}

// parseStep reads the optional step. Absent, it is 0.1 for float and 1 for int.
func parseStep(def *ModJSON, kind Kind) (float64, error) {
	step := 0.1
	if kind == KindInt {
		step = 1
	}
	if !def.has("step") {
		return step, nil
	}
	v, ok := def.field("step").(float64)
	if !ok || v <= 0 {
		return 0, errors.New("step must be a number greater than 0")
	}
	return v, nil
}

func isIntegralRange(v float64) bool {
	return v == math.Trunc(v)
}

func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// LoadValues reads config/settings.json. A missing file gives no values.
func LoadValues(path string) (map[string]map[string]any, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	var top map[string]any
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if top == nil {
		return nil, fmt.Errorf("%s must contain a JSON object", path)
	}
	out := make(map[string]map[string]any, len(top))
	for mod, v := range top {
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: entry '%s' must be an object", path, mod)
		}
		out[mod] = obj
	}
	return out, nil
}

// SaveValues writes config/settings.json atomically. Mods with no values are
// left out.
func SaveValues(path string, values map[string]map[string]any) error {
	clean := map[string]map[string]any{}
	for mod, kv := range values {
		if len(kv) > 0 {
			clean[mod] = kv
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(clean); err != nil {
		return err
	}
	return writeAtomic(path, buf.Bytes())
}

// SetValue stores one value for mod and key in settingsFile. The caller
// validates the value first with Setting.Parse.
func SetValue(settingsFile, mod, key string, v Value) error {
	values, err := LoadValues(settingsFile)
	if err != nil {
		return err
	}
	if values[mod] == nil {
		values[mod] = map[string]any{}
	}
	values[mod][key] = v
	return SaveValues(settingsFile, values)
}

// ResetValue removes the saved value, so the default applies again.
func ResetValue(settingsFile, mod, key string) error {
	values, err := LoadValues(settingsFile)
	if err != nil {
		return err
	}
	delete(values[mod], key)
	return SaveValues(settingsFile, values)
}

// Parse turns user text into a value of this setting's type and checks it
// against the range. Out-of-range values are refused, not clamped.
func (s Setting) Parse(text string) (Value, error) {
	text = strings.TrimSpace(text)
	switch s.Kind {
	case KindBool:
		switch text {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, fmt.Errorf("%s is a bool: use true or false", s.Key)
	case KindInt:
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s is an int: use a whole number such as %v", s.Key, s.Default)
		}
		if err := s.checkRange(float64(n)); err != nil {
			return nil, err
		}
		return n, nil
	default:
		f, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("%s is a float: use a number such as %s", s.Key, Literal(s, s.Default))
		}
		if err := s.checkRange(f); err != nil {
			return nil, err
		}
		return f, nil
	}
}

func (s Setting) checkRange(v float64) error {
	if s.Min == nil || s.Max == nil {
		return nil
	}
	if v < *s.Min || v > *s.Max {
		return fmt.Errorf("%s must be between %s and %s", s.Key, s.BoundText(*s.Min), s.BoundText(*s.Max))
	}
	return nil
}

// BoundText formats a range bound the way the setting's values are written.
func (s Setting) BoundText(v float64) string {
	if s.Kind == KindInt {
		return strconv.FormatInt(int64(v), 10)
	}
	return Literal(s, v)
}

// Normalize turns a number into a value this setting accepts: rounded to the
// decimal places of its step, clamped to the range, and an int64 for ints. The
// slider in the terminal app and the desktop app both use it, so a value set
// in either is stored the same way. Unlike Parse it clamps instead of refusing.
func (s Setting) Normalize(v float64) Value {
	if r, err := strconv.ParseFloat(strconv.FormatFloat(v, 'f', decimalsOf(s.Step), 64), 64); err == nil {
		v = r
	}
	if s.Min != nil {
		v = max(v, *s.Min)
	}
	if s.Max != nil {
		v = min(v, *s.Max)
	}
	if s.Kind == KindInt {
		return int64(math.Round(v))
	}
	return v
}

// decimalsOf is how many digits follow the point when v is written in full.
func decimalsOf(v float64) int {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if i := strings.IndexByte(text, '.'); i >= 0 {
		return len(text) - i - 1
	}
	return 0
}

// Changed reports whether v differs from the default.
func (s Setting) Changed(v Value) bool {
	return v != s.Default
}

// FormatValue is the player-facing text for v. Floats have two decimals with
// trailing zeros trimmed, keeping one digit after the point. Ints are plain and
// bools are on or off. The unit follows with no space.
func FormatValue(s Setting, v Value) string {
	var text string
	switch x := v.(type) {
	case bool:
		text = "off"
		if x {
			text = "on"
		}
	case int64:
		text = strconv.FormatInt(x, 10)
	case float64:
		text = strings.TrimRight(strconv.FormatFloat(x, 'f', 2, 64), "0")
		if strings.HasSuffix(text, ".") {
			text += "0"
		}
	default:
		text = fmt.Sprint(v)
	}
	return text + s.Unit
}

// Literal is the redscript literal for v under this setting's type. Floats
// always have a decimal point.
func Literal(_ Setting, v Value) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		text := formatNumber(x)
		if !strings.Contains(text, ".") {
			text += ".0"
		}
		return text
	}
	return fmt.Sprint(v)
}

// RedsType is the redscript type name for the setting.
func (s Setting) RedsType() string {
	switch s.Kind {
	case KindBool:
		return "Bool"
	case KindInt:
		return "Int32"
	default:
		return "Float"
	}
}

// PascalKey is the key in PascalCase: cost_multiplier becomes CostMultiplier.
func PascalKey(key string) string {
	var b strings.Builder
	for _, part := range strings.Split(key, "_") {
		if part != "" {
			b.WriteString(upperFirst(part))
		}
	}
	return b.String()
}

// FuncName is the generated accessor for the setting.
func (s Setting) FuncName() string {
	return "Setting" + PascalKey(s.Key)
}

// SettingsSource is the text of zz_settings.reds for a mod. Settings are
// written in key order, separated by blank lines.
func SettingsSource(modName string, settings []Setting, values map[string]Value) string {
	var b strings.Builder
	fmt.Fprintf(&b, "module PatchWire.%s\n", PascalName(modName))
	for _, s := range settings {
		v, ok := values[s.Key]
		if !ok {
			v = s.Default
		}
		fmt.Fprintf(&b, "\npublic func %s() -> %s {\n  return %s;\n}\n", s.FuncName(), s.RedsType(), Literal(s, v))
	}
	return b.String()
}

// resolveAll turns saved values into usable ones. A missing value takes the
// default. A value of the wrong type takes the default, and an out-of-range
// value is clamped. Each case adds a warning.
func resolveAll(modName string, settings []Setting, saved map[string]any) (map[string]Value, []string) {
	out := make(map[string]Value, len(settings))
	var warnings []string
	known := map[string]bool{}
	for _, s := range settings {
		known[s.Key] = true
		raw, ok := saved[s.Key]
		if !ok {
			out[s.Key] = s.Default
			continue
		}
		v, warn := resolveOne(modName, s, raw)
		out[s.Key] = v
		if warn != "" {
			warnings = append(warnings, warn)
		}
	}
	var extra []string
	for k := range saved {
		if !known[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		warnings = append(warnings, fmt.Sprintf("settings: %s.%s is not declared by the mod, ignored", modName, k))
	}
	return out, warnings
}

func resolveOne(modName string, s Setting, raw any) (Value, string) {
	where := modName + "." + s.Key
	switch s.Kind {
	case KindBool:
		if b, ok := raw.(bool); ok {
			return b, ""
		}
		return s.Default, fmt.Sprintf("settings: %s must be true or false, using default %v", where, s.Default)
	case KindInt:
		f, ok := raw.(float64)
		if !ok || f != math.Trunc(f) {
			return s.Default, fmt.Sprintf("settings: %s must be a whole number, using default %v", where, s.Default)
		}
		clamped, changed := clamp(s, f)
		if changed {
			return int64(clamped), fmt.Sprintf("settings: %s %s is out of range, clamped to %s", where, formatNumber(f), formatNumber(clamped))
		}
		return int64(clamped), ""
	default:
		f, ok := raw.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return s.Default, fmt.Sprintf("settings: %s must be a number, using default %s", where, Literal(s, s.Default))
		}
		clamped, changed := clamp(s, f)
		if changed {
			return clamped, fmt.Sprintf("settings: %s %s is out of range, clamped to %s", where, formatNumber(f), formatNumber(clamped))
		}
		return clamped, ""
	}
}

func clamp(s Setting, v float64) (float64, bool) {
	if s.Min == nil || s.Max == nil {
		return v, false
	}
	if v < *s.Min {
		return *s.Min, true
	}
	if v > *s.Max {
		return *s.Max, true
	}
	return v, false
}

// Diff lists settings whose value differs from the default, as "key value".
func Diff(settings []Setting, values map[string]Value) []string {
	var out []string
	for _, s := range settings {
		v, ok := values[s.Key]
		if ok && s.Changed(v) {
			out = append(out, fmt.Sprintf("%s %s (default %s)", s.Key, Literal(s, v), Literal(s, s.Default)))
		}
	}
	return out
}
