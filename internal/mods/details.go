package mods

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Range is one tier of the settings note: the text shown while the value is
// at or below UpTo. A nil UpTo is the open end, anything above the last
// bounded tier. Only the last range may be open.
type Range struct {
	UpTo *float64
	Tone string
	Text string
}

// rangeTones are the tones a range may name, in the order the docs list them.
var rangeTones = map[string]bool{
	"reduced": true, "normal": true, "mild": true, "strong": true, "extreme": true,
}

// placeholderRE finds each {...} in a preview template.
var placeholderRE = regexp.MustCompile(`\{[^{}]*\}`)

// countPlaceholderRE is {x:N} or {ceil:N} with N a non-negative decimal.
var countPlaceholderRE = regexp.MustCompile(`^\{(x|ceil):(\d+(?:\.\d+)?)\}$`)

// parseNotes reads details, preview and ranges. The last two are not allowed
// on a bool setting.
func parseNotes(def *ModJSON, kind Kind, s *Setting) error {
	details, err := def.paragraphs("details")
	if err != nil {
		return err
	}
	s.Details = details
	if kind == KindBool {
		if def.has("preview") {
			return errors.New("preview is not allowed for bool")
		}
		if def.has("ranges") {
			return errors.New("ranges is not allowed for bool")
		}
		return nil
	}
	preview, err := def.paragraphs("preview")
	if err != nil {
		return err
	}
	for _, line := range preview {
		if err := checkPreview(line); err != nil {
			return err
		}
	}
	s.Preview = preview
	ranges, err := parseRanges(def)
	if err != nil {
		return err
	}
	s.Ranges = ranges
	return nil
}

// checkPreview rejects any {...} that is not one of the placeholders.
func checkPreview(line string) error {
	for _, m := range placeholderRE.FindAllString(line, -1) {
		if m == "{value}" || m == "{pct}" || countPlaceholderRE.MatchString(m) {
			continue
		}
		return fmt.Errorf("preview placeholder %s is not {value}, {pct}, {x:N} or {ceil:N}", m)
	}
	return nil
}

// parseRanges reads the optional ranges list.
func parseRanges(def *ModJSON) ([]Range, error) {
	if !def.has("ranges") {
		return nil, nil
	}
	list, ok := def.field("ranges").([]any)
	if !ok {
		return nil, errors.New(`"ranges" must be a list of objects`)
	}
	out := make([]Range, 0, len(list))
	for i, e := range list {
		obj, ok := e.(*ModJSON)
		if !ok {
			return nil, errors.New(`"ranges" must be a list of objects`)
		}
		var r Range
		if obj.has("up_to") {
			f, ok := obj.field("up_to").(float64)
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, errors.New("range up_to must be a number")
			}
			r.UpTo = &f
		} else if i != len(list)-1 {
			return nil, errors.New("only the last range may omit up_to")
		}
		if r.UpTo != nil && i > 0 && out[i-1].UpTo != nil && *r.UpTo <= *out[i-1].UpTo {
			return nil, errors.New("range up_to values must strictly ascend")
		}
		tone, _ := obj.field("tone").(string)
		if !rangeTones[tone] {
			return nil, fmt.Errorf("range tone must be reduced, normal, mild, strong or extreme, not %v", obj.field("tone"))
		}
		r.Tone = tone
		text, _ := obj.field("text").(string)
		if text == "" {
			return nil, errors.New("range text must not be empty")
		}
		r.Text = text
		out = append(out, r)
	}
	return out, nil
}

// RenderPreview fills each preview template for the value v. It returns nil
// when the setting has no preview.
func (s Setting) RenderPreview(v any) []string {
	if len(s.Preview) == 0 {
		return nil
	}
	f, ok := numberOf(v)
	out := make([]string, 0, len(s.Preview))
	for _, line := range s.Preview {
		out = append(out, placeholderRE.ReplaceAllStringFunc(line, func(m string) string {
			if m == "{value}" {
				return FormatValue(s, v)
			}
			if !ok {
				return m
			}
			if m == "{pct}" {
				return strconv.FormatInt(int64(math.Round(f*100)), 10) + "%"
			}
			sub := countPlaceholderRE.FindStringSubmatch(m)
			n, _ := strconv.ParseFloat(sub[2], 64)
			if sub[1] == "x" {
				return thousands(int64(math.Floor(n*f + 0.5)))
			}
			c := int64(math.Ceil(n*f - 1e-9))
			if n > 0 && c < 1 {
				c = 1
			}
			return thousands(c)
		}))
	}
	return out
}

// RangeFor is the range that applies to v. The first bounded range at or
// above v wins, else the open-ended last range. The bool is false when no
// range applies.
func (s Setting) RangeFor(v any) (Range, bool) {
	f, ok := numberOf(v)
	if !ok || len(s.Ranges) == 0 {
		return Range{}, false
	}
	for _, r := range s.Ranges {
		if r.UpTo != nil && f <= *r.UpTo+1e-9 {
			return r, true
		}
	}
	last := s.Ranges[len(s.Ranges)-1]
	if last.UpTo == nil {
		return last, true
	}
	return Range{}, false
}

// numberOf reads a float or int value as a float64.
func numberOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	}
	return 0, false
}

// thousands writes n with comma separators, as 12,500.
func thousands(n int64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	b.WriteString(sign)
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}
