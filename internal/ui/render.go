package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// logo is the CP2077 logotype: five rows of 3-wide block glyphs.
var logo = map[rune][]string{
	'C': {"███", "█  ", "█  ", "█  ", "███"},
	'P': {"███", "█ █", "███", "█  ", "█  "},
	'2': {"███", "  █", "███", "█  ", "███"},
	'0': {"███", "█ █", "█ █", "█ █", "███"},
	'7': {"███", "  █", "  █", "  █", "  █"},
}

// Banner returns the logotype and the MOD SYSTEM line. Plain mode is one line.
func (t Theme) Banner() string {
	if t.Plain {
		return "CP2077 MOD SYSTEM"
	}
	rows := make([]string, 5)
	for _, r := range "CP2077" {
		g := logo[r]
		for i := range rows {
			if rows[i] != "" {
				rows[i] += " "
			}
			rows[i] += g[i]
		}
	}
	for i := range rows {
		rows[i] = "  " + t.Bold(Primary, rows[i])
	}
	return strings.Join(append(rows, "  "+t.Paint(Dim, "MOD SYSTEM // macOS")), "\n")
}

// Badge returns a fixed-width level label: [ OK ], [WARN], [FAIL] or [INFO].
func (t Theme) Badge(l Level) string {
	var text string
	switch l {
	case LOK:
		text = "[ OK ]"
	case LWarn:
		text = "[WARN]"
	case LFail:
		text = "[FAIL]"
	default:
		text = "[INFO]"
	}
	return t.Bold(ToneOf(l), text)
}

// Panel draws lines inside a box, with the title in the top border. Lines
// wider than the panel wrap onto the next row.
func (t Theme) Panel(title string, lines []string, tone Tone) string {
	g := t.Glyphs()
	border := func(s string) string { return t.Paint(tone, s) }
	tw := lipgloss.Width(title)
	w := 0
	for _, l := range lines {
		w = max(w, lipgloss.Width(l))
	}
	if title != "" {
		w = max(w, tw+1)
	}
	w = max(min(w, t.Width-4), 1)

	var top string
	if title == "" {
		top = border(g.tl + strings.Repeat(g.h, w+2) + g.tr)
	} else {
		fill := max(w+2-(tw+3), 0)
		top = border(g.tl+g.h+" ") + t.Bold(tone, title) + border(" "+strings.Repeat(g.h, fill)+g.tr)
	}
	out := []string{top}
	for _, l := range lines {
		for _, part := range strings.Split(lipgloss.Wrap(l, w, ""), "\n") {
			pad := strings.Repeat(" ", w-lipgloss.Width(part))
			out = append(out, border(g.v)+" "+part+pad+" "+border(g.v))
		}
	}
	out = append(out, border(g.bl+strings.Repeat(g.h, w+2)+g.br))
	return strings.Join(out, "\n")
}

// Field is one line of a status panel: a level, a label and a value.
type Field struct {
	Level Level
	Label string
	Value string
}

// FieldLines formats fields as "[ OK ] Label   value" rows, labels aligned.
// Long values wrap under the value column.
func (t Theme) FieldLines(fields []Field) []string {
	width := 0
	for _, f := range fields {
		width = max(width, lipgloss.Width(f.Label))
	}
	badgeWidth := lipgloss.Width(t.Badge(LOK))
	valueWidth := max(t.Width-4-badgeWidth-1-width-2, 10)
	indent := strings.Repeat(" ", badgeWidth+1+width+2)
	var out []string
	for _, f := range fields {
		label := t.Paint(Dim, fmt.Sprintf("%-*s", width, f.Label))
		wrapped := strings.Split(lipgloss.Wrap(f.Value, valueWidth, ""), "\n")
		out = append(out, t.Badge(f.Level)+" "+label+"  "+wrapped[0])
		for _, rest := range wrapped[1:] {
			out = append(out, indent+rest)
		}
	}
	return out
}

// Table draws aligned columns. Cells wider than the space left are cut with
// an ellipsis, widest column first, so the table fits the theme width. Cells
// must be plain text, because cutting does not keep escape codes intact.
func (t Theme) Table(headers []string, rows [][]string) string {
	return t.TableSelected(headers, rows, -1)
}

// TableSelected is Table with the row at selected (0-based) marked with the
// cursor and set in bold. Pass -1 for no selection.
func (t Theme) TableSelected(headers []string, rows [][]string, selected int) string {
	g := t.Glyphs()
	const gap = 2
	marker := 0
	if selected >= 0 {
		marker = 2
	}
	cols := len(headers)
	widths := make([]int, cols)
	for i, h := range headers {
		widths[i] = lipgloss.Width(h)
	}
	for _, r := range rows {
		for i := 0; i < cols && i < len(r); i++ {
			widths[i] = max(widths[i], lipgloss.Width(r[i]))
		}
	}
	avail := t.Width - marker - gap*(cols-1)
	for sum(widths) > avail {
		widest := 0
		for i := range widths {
			if widths[i] > widths[widest] {
				widest = i
			}
		}
		if widths[widest] <= 4 {
			break
		}
		widths[widest]--
	}

	var b strings.Builder
	line := func(prefix string, cells []string, style func(string) string) {
		parts := make([]string, cols)
		for i := range cols {
			cell := ""
			if i < len(cells) {
				cell = cells[i]
			}
			cell = t.cut(cell, widths[i])
			parts[i] = style(cell) + strings.Repeat(" ", widths[i]-lipgloss.Width(cell))
		}
		b.WriteString(strings.TrimRight(prefix+strings.Join(parts, strings.Repeat(" ", gap)), " "))
		b.WriteString("\n")
	}
	none := strings.Repeat(" ", marker)
	if marker == 0 {
		none = ""
	}
	line(none, headers, func(s string) string { return t.Bold(Accent, s) })
	rule := make([]string, cols)
	for i, w := range widths {
		rule[i] = strings.Repeat(g.h, w)
	}
	line(none, rule, func(s string) string { return t.Paint(Dim, s) })
	for i, r := range rows {
		if i == selected {
			line(g.cursor+" ", r, func(s string) string { return t.Bold(Primary, s) })
			continue
		}
		line(none, r, func(s string) string { return s })
	}
	return strings.TrimRight(b.String(), "\n")
}

// Truncate shortens plain text to w display columns, ending with the ellipsis.
func (t Theme) Truncate(s string, w int) string { return t.cut(s, w) }

// Rule returns a full-width separator line in the dim tone.
func (t Theme) Rule() string {
	return t.Paint(Dim, strings.Repeat(t.Glyphs().h, t.Width))
}

// cut shortens a plain cell to w columns, ending with the ellipsis.
func (t Theme) cut(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	more := t.Glyphs().more
	keep := max(w-lipgloss.Width(more), 0)
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes)) > keep {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + more
}

func sum(v []int) int {
	total := 0
	for _, x := range v {
		total += x
	}
	return total
}

// Bar is the status bar: game, redscript, mods, last build and cache.
type Bar struct {
	Game       string
	GameLevel  Level
	Redscript  string
	RedLevel   Level
	Mods       string
	ModsLevel  Level
	Build      string
	BuildLevel Level
	Cache      string
	CacheLevel Level
}

// StatusBar draws the bar as one boxed row. Values are coloured by level.
func (t Theme) StatusBar(b Bar) string {
	seg := func(label, value string, l Level) string {
		return t.Paint(Dim, label+" ") + t.Bold(ToneOf(l), value)
	}
	sep := t.Paint(Dim, t.Glyphs().sep)
	row := strings.Join([]string{
		seg("GAME", b.Game, b.GameLevel),
		seg("REDSCRIPT", b.Redscript, b.RedLevel),
		seg("MODS", b.Mods, b.ModsLevel),
		seg("BUILD", b.Build, b.BuildLevel),
		seg("CACHE", b.Cache, b.CacheLevel),
	}, sep)
	return t.Panel("", []string{row}, Dim)
}
