package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// View implements tea.Model. The app uses the alternate screen, so each
// frame replaces the last one.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

// render lays out one frame: banner (menu only), status bar, the screen, any
// problem or flash line, and the help line at the bottom.
func (m *Model) render() string {
	var head []string
	if m.screen == screenMenu {
		if sp := m.splash(); sp != "" {
			head = append(head, sp, "")
		}
	}
	bar := m.snap.Bar
	if m.pending {
		bar.Build, bar.BuildLevel = "PENDING", ui.LWarn
	}
	head = append(head, m.th.StatusBar(bar), "")
	if m.screen != screenMenu && m.screen != screenMods && m.screen != screenSettings && m.screen != screenSetup {
		head = append(head, m.th.Bold(ui.Primary, "// "+m.title()), "")
	}
	var tail []string
	if m.problem != "" {
		tail = append(tail, "", m.th.Paint(ui.Fail, m.problem))
	}
	if m.flash != "" {
		tail = append(tail, "", m.th.Paint(ui.Dim, m.flash))
	}
	switch m.screen {
	case screenMods:
		tail = append(tail, m.modsFooter())
	case screenSettings:
		tail = append(tail, m.settingsFooter())
	default:
		tail = append(tail, "", m.help.ShortHelpView(m.bindings()))
	}
	room := 0
	if m.height > 0 {
		room = m.height - partLines(head) - partLines(tail)
	}
	parts := append(append(head, m.body(room)), tail...)
	return strings.Join(parts, "\n")
}

// partLines counts the terminal lines that parts take when joined by newlines.
func partLines(parts []string) int {
	n := 0
	for _, p := range parts {
		n += strings.Count(p, "\n") + 1
	}
	return n
}

// splash is the menu banner: the small logotype until the first window size
// arrives, then the full splash for that size.
func (m *Model) splash() string {
	mode := ui.SplashMode(m.getenv, m.width, m.height, m.th.Plain)
	if mode == ui.ModeOff {
		return ""
	}
	if m.width == 0 {
		return m.th.Banner()
	}
	if mode == ui.ModeImage && !m.imageShown {
		// The inline image is drawn before the program starts. Without it
		// the menu falls back to the pixel tier when it fits.
		mode = ui.ModeASCII
		if m.width >= 80 && m.height >= 24 {
			mode = ui.ModePixels
		}
	}
	return m.th.SplashFrameMode(mode, m.width, m.height, m.splashFrame)
}

func (m *Model) title() string {
	switch m.screen {
	case screenStatus:
		return "STATUS // VITALS"
	case screenMods, screenModFiles, screenModDiff:
		return "MODS // CHROME"
	case screenSettings:
		return "SETTINGS // " + strings.ToUpper(m.mod)
	case screenNewMod:
		return "NEW MOD // FRESH CHROME"
	case screenDoctor:
		return "DOCTOR // RIPPERDOC"
	case screenCheck:
		return "DOCTOR // CHECK"
	case screenLogs:
		return "DOCTOR // LOGS"
	case screenRun:
		return strings.ToUpper(m.run.title)
	case screenReset:
		return "RESET TO STOCK"
	case screenResetChoice:
		return "RESET"
	case screenUninstall:
		return "UNINSTALL"
	case screenFindGame:
		return "SETUP // FIND THE GAME"
	case screenGamePath:
		return "SETUP // GAME FOLDER"
	case screenInstallConfirm:
		return "SETUP // REDSCRIPT"
	}
	return ""
}

func (m *Model) body(room int) string {
	switch m.screen {
	case screenMenu:
		out := m.menuBody(mainMenu)
		if hint := m.setupHint(); hint != "" {
			out += "\n\n" + hint
		}
		return out
	case screenSetup:
		return m.setupBody()
	case screenStatus:
		if len(m.snap.Fields) == 0 {
			return "Static on the line. No status yet. Press r to reload."
		}
		return m.th.Panel("Status", m.th.FieldLines(m.snap.Fields), ui.Primary)
	case screenMods:
		return m.modsBody()
	case screenModFiles:
		return m.th.Panel("Files in "+m.mod, m.lines, ui.Accent)
	case screenModDiff:
		return m.th.Panel("Changed from defaults: "+m.mod, m.lines, ui.Accent)
	case screenSettings:
		return m.settingsBody(room)
	case screenNewMod:
		label := "Mod name"
		if m.newStep == 1 {
			label = "Description for " + m.newName
		}
		return m.th.Bold(ui.Accent, label) + "\n" + m.input.View()
	case screenDoctor:
		return m.menuBody(doctorMenu)
	case screenCheck:
		return m.checkBody()
	case screenLogs:
		return m.logs.View()
	case screenRun:
		return m.runBody()
	case screenReset:
		return m.resetBody()
	case screenResetChoice:
		return m.menuBody(resetChoice)
	case screenUninstall:
		return m.uninstallBody()
	case screenFindGame:
		return m.findGameBody()
	case screenGamePath:
		return m.gamePathBody()
	case screenInstallConfirm:
		return m.installBody()
	}
	return ""
}

// menuBody draws a list with the cursor row selected.
func (m *Model) menuBody(items []menuItem) string {
	rows := make([]string, 0, len(items))
	for i, item := range items {
		if i == m.cursor {
			rows = append(rows, m.th.Select(fmt.Sprintf("%-3s %s", item.key, item.label)))
			continue
		}
		rows = append(rows, "  "+m.th.Bold(ui.Accent, fmt.Sprintf("%-3s", item.key))+" "+item.label)
	}
	return strings.Join(rows, "\n")
}

func (m *Model) modsBody() string {
	if len(m.cat.Mods) == 0 && len(m.cat.Invalid) == 0 {
		return "Empty bay. No mods in " + m.th.Paint(ui.Dim, "mods/") + ". Press n to create one."
	}
	titleOf := func(mod mods.Mod) string {
		if mod.Title != "" {
			return mod.Title
		}
		return mod.Name
	}
	summaryOf := func(mod mods.Mod) string {
		if mod.Summary != "" {
			return mod.Summary
		}
		return mod.Description
	}
	// Row layout: 2 indent, cursor mark and space, [x], space, title, 2 gaps, summary.
	const lead = 2 + 2 + 3 + 1
	tw := 0
	for _, mod := range m.cat.Mods {
		tw = max(tw, lipgloss.Width(titleOf(mod)))
	}
	tw = min(tw, max((m.th.Width-lead)/3, 8))
	sw := max(m.th.Width-lead-tw-2, 0)

	out := []string{"  " + m.th.Bold(ui.Primary, "MODS // CHROME")}
	heading := false
	for i, mod := range m.cat.Mods {
		if mod.Downloaded && !heading {
			heading = true
			out = append(out, "  "+m.th.Bold(ui.Primary, "DOWNLOADED"))
		}
		mark := "  "
		if i == m.cursor {
			mark = m.th.Bold(ui.Accent, m.th.Cursor()) + " "
		}
		title := m.th.Truncate(titleOf(mod), tw)
		title += strings.Repeat(" ", max(tw-lipgloss.Width(title), 0))
		summary := m.th.Truncate(summaryOf(mod), sw)
		if !mod.Enabled {
			summary = m.th.Paint(ui.Dim, summary)
		}
		out = append(out, "  "+mark+m.th.Toggle(mod.Enabled)+" "+title+"  "+summary)
	}
	for _, bad := range m.cat.Invalid {
		row := bad.Name + "  INVALID: " + bad.Reason + " (skipped)"
		out = append(out, "      "+m.th.Paint(ui.Fail, m.th.Truncate(row, max(m.th.Width-6, 0))))
	}
	if mod, ok := m.selectedMod(); ok {
		out = append(out, m.th.Rule(),
			"  "+m.th.Bold(ui.Primary, titleOf(mod))+"  "+m.th.Paint(ui.Dim, "("+mod.Name+")"))
		lines := wrapText(mod.Description, max(m.th.Width-2, 1))
		if len(mod.About) > 0 {
			lines = paragraphLines(mod.About, max(m.th.Width-2, 1))
		}
		for _, line := range lines {
			if line == "" {
				out = append(out, "")
				continue
			}
			out = append(out, "  "+line)
		}
		if m.noSettings {
			out = append(out, "  "+m.th.Paint(ui.Warn, "Plug and play. This mod has no settings."))
		}
		if m.confirmRemove != "" {
			out = append(out, "", "  "+m.th.Paint(ui.Warn, "Remove '"+m.confirmRemove+"' and its files? y/n"))
		}
	}
	for _, w := range m.cat.Warnings() {
		out = append(out, m.th.Paint(ui.Warn, "Warning: "+w))
	}
	return strings.Join(out, "\n")
}

// wrapText breaks s into lines of at most w columns, at spaces. A word wider
// than w is split across lines, so no text is dropped. Empty input gives one
// empty line.
// paragraphLines wraps each paragraph to w, with one empty line between them.
func paragraphLines(paras []string, w int) []string {
	var out []string
	for i, p := range paras {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, wrapText(p, w)...)
	}
	return out
}

func wrapText(s string, w int) []string {
	w = max(w, 1)
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		if lipgloss.Width(word) > w {
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			for lipgloss.Width(word) > w {
				r := []rune(word)
				n := len(r)
				for n > 1 && lipgloss.Width(string(r[:n])) > w {
					n--
				}
				lines = append(lines, string(r[:n]))
				word = string(r[n:])
			}
		}
		switch {
		case line == "":
			line = word
		case lipgloss.Width(line)+1+lipgloss.Width(word) <= w:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	if line != "" || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

// pendingLine is the amber notice above the key hints, or nothing when no
// change is waiting.
func (m *Model) pendingLine() string {
	if !m.pending {
		return ""
	}
	return "  " + m.th.Paint(ui.Warn, "Changes waiting: they apply on next launch. Press L to launch now.") + "\n"
}

// modsFooter is the separator and key line under the detail box.
func (m *Model) modsFooter() string {
	pairs := [][2]string{
		{"space", "on/off"},
		{"enter", "settings"},
		{"e", "edit code"},
		{"f", "files"},
		{"n", "new mod"},
		{"esc", "back"},
	}
	if mod, ok := m.selectedMod(); ok && mod.Downloaded {
		pairs = append(pairs[:2], [][2]string{{"x", "remove"}, {"f", "files"}, {"esc", "back"}}...)
	}
	sep := " · "
	if m.th.Plain {
		sep = " | "
	}
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, m.th.Paint(ui.Accent, p[0])+" "+m.th.Paint(ui.Dim, p[1]))
	}
	return m.th.Rule() + "\n" + m.pendingLine() + "  " + strings.Join(parts, m.th.Paint(ui.Dim, sep))
}

func (m *Model) settingsBody(room int) string {
	mod, ok := m.settingsMod()
	if !ok {
		return "That mod is no longer valid."
	}
	title := mod.Title
	if title == "" {
		title = mod.Name
	}
	crumb := " › "
	if m.th.Plain {
		crumb = " > "
	}
	out := []string{"  " + m.th.Bold(ui.Primary, strings.ToUpper(title)+crumb+"SETTINGS")}
	// The header shows the first about paragraph. room may drop it.
	aboutAt, aboutN := len(out), 0
	if len(mod.About) > 0 {
		block := []string{""}
		for _, line := range paragraphLines(mod.About[:1], max(m.th.Width-2, 1)) {
			if line == "" {
				block = append(block, "")
				continue
			}
			block = append(block, "  "+m.th.Paint(ui.Dim, line))
		}
		block = append(block, "")
		out = append(out, block...)
		aboutN = len(block)
	}
	if len(mod.Settings) == 0 {
		return strings.Join(append(out, "  "+mod.Name+" declares no settings."), "\n")
	}
	// Row layout: 2 indent, cursor mark and space, label column, arrow and space.
	lw := 0
	for _, s := range mod.Settings {
		lw = max(lw, lipgloss.Width(s.Label))
	}
	lw = min(lw+5, max(m.th.Width-4-2-sliderCells-2-10, 8))
	lead := 4 + lw + 2
	// The selected setting's details block is the first thing room drops.
	detailsAt, detailsN := -1, 0
	for i, s := range mod.Settings {
		v := mod.Values[s.Key]
		mark := "  "
		if i == m.cursor {
			mark = m.th.Bold(ui.Accent, m.th.Cursor()) + " "
		}
		label := m.th.Truncate(s.Label, lw-1)
		label += strings.Repeat(" ", max(lw-lipgloss.Width(label), 0))
		if i > 0 {
			out = append(out, "")
		}
		if s.Kind == mods.KindBool {
			tag := m.th.Paint(ui.Dim, "[ OFF ]")
			if on, _ := v.(bool); on {
				tag = m.th.Paint(ui.OK, "[ ON ]")
			}
			out = append(out, "  "+mark+label+tag)
		} else {
			out = append(out, "  "+mark+label+sliderTail(m.th, s, v), sliderBounds(m.th, s, v, lead))
		}
		if i != m.cursor {
			continue
		}
		if m.editing {
			out = append(out, strings.Repeat(" ", 4)+m.th.Bold(ui.Accent, "New value: ")+m.input.View())
			if m.fieldErr != "" {
				out = append(out, strings.Repeat(" ", 4)+m.th.Paint(ui.Fail, m.fieldErr))
			}
		}
		if s.Help != "" {
			for _, line := range wrapText(s.Help, max(m.th.Width-4, 1)) {
				out = append(out, "    "+line)
			}
		}
		notes, details := m.notes(s, v)
		out = append(out, notes...)
		if len(details) > 0 {
			detailsAt, detailsN = len(out), len(details)
			out = append(out, details...)
		}
	}
	if room > 0 && len(out) > room && detailsAt >= 0 {
		out = cutLines(out, detailsAt, detailsN)
	}
	if room > 0 && len(out) > room && aboutN > 0 {
		out = cutLines(out, aboutAt, aboutN)
	}
	return strings.Join(out, "\n")
}

// notes returns the preview and range lines for a setting at value v, and its
// details block: one empty line, then the paragraphs with an empty line
// between them. Both are indented 4 spaces and wrapped to the width less 6.
func (m *Model) notes(s mods.Setting, v mods.Value) (lines, details []string) {
	w := max(m.th.Width-6, 1)
	lead := "→ "
	if m.th.Plain {
		lead = "-> "
	}
	leadW := lipgloss.Width(lead)
	for _, text := range s.RenderPreview(v) {
		for i, l := range wrapText(text, max(w-leadW, 1)) {
			pre := strings.Repeat(" ", leadW)
			if i == 0 {
				pre = lead
			}
			lines = append(lines, "    "+m.th.Paint(ui.Accent, pre+l))
		}
	}
	if r, ok := s.RangeFor(v); ok {
		tag, tone := rangeTag(r.Tone)
		if m.th.Plain {
			tag = "[" + tag + "]"
		}
		tagW := lipgloss.Width(tag) + 2
		for i, l := range wrapText(r.Text, max(w-tagW, 1)) {
			if i == 0 {
				lines = append(lines, "    "+m.th.Bold(tone, tag)+"  "+l)
				continue
			}
			lines = append(lines, "    "+strings.Repeat(" ", tagW)+l)
		}
	}
	if len(s.Details) > 0 {
		details = append(details, "")
		for i, p := range s.Details {
			if i > 0 {
				details = append(details, "")
			}
			for _, l := range wrapText(p, w) {
				details = append(details, "    "+l)
			}
		}
	}
	return lines, details
}

// rangeTag is the tag and colour for a range tone.
func rangeTag(tone string) (string, ui.Tone) {
	switch tone {
	case "reduced":
		return "HARDER", ui.Primary
	case "normal":
		return "NORMAL", ui.OK
	case "mild":
		return "MILD", ui.Accent
	case "strong":
		return "STRONG", ui.Warn
	}
	return "EXTREME", ui.Fail
}

// cutLines drops n lines starting at index at.
func cutLines(lines []string, at, n int) []string {
	out := append([]string{}, lines[:at]...)
	return append(out, lines[at+n:]...)
}

// settingsFooter is the separator, the key line and, after a change, the
// saved line.
func (m *Model) settingsFooter() string {
	arrows := "←/→"
	sep := " · "
	if m.th.Plain {
		arrows, sep = "left/right", " | "
	}
	pairs := [][2]string{{arrows, "adjust"}, {"enter", "type a value"}, {"r", "reset to default"}, {"esc", "back"}}
	if m.editing {
		pairs = [][2]string{{"enter", "save"}, {"esc", "cancel"}}
	}
	parts := make([]string, 0, len(pairs))
	for _, p := range pairs {
		parts = append(parts, m.th.Paint(ui.Accent, p[0])+" "+m.th.Paint(ui.Dim, p[1]))
	}
	out := m.th.Rule() + "\n" + m.pendingLine() + "  " + strings.Join(parts, m.th.Paint(ui.Dim, sep))
	if m.saved {
		out += "\n  " + m.th.Paint(ui.OK, "Locked in. Saved. Changes apply the next time you build or launch.")
	}
	return out
}

func (m *Model) checkBody() string {
	var rows [][]string
	for _, c := range m.checks {
		rows = append(rows, []string{m.th.Badge(ui.LevelOf(c.Status)), c.Label, c.Detail})
		for _, item := range c.Extra {
			rows = append(rows, []string{"", "  " + item, ""})
		}
	}
	if len(rows) == 0 {
		return "Ripperdoc has nothing to report. No checks ran."
	}
	out := m.th.Table([]string{"STATUS", "ITEM", "DETAIL"}, rows)
	if m.checkCode != 0 {
		out += "\n" + m.th.Paint(ui.Fail, "Some checks failed.")
	}
	return out
}

func (m *Model) runBody() string {
	r := m.run
	var b []string
	if r.active {
		b = append(b, m.spin.View()+" "+m.th.Bold(ui.Primary, r.label+m.th.Ellipsis()))
	}
	if r.kind == opCrash && !r.active && len(r.lines) > 0 {
		b = append(b, m.th.Panel("Crash", r.lines, ui.Accent))
	} else {
		b = append(b, r.lines...)
	}
	if r.prompt != nil {
		b = append(b, "", m.th.Bold(ui.Accent, r.prompt.text))
	}
	if r.result != "" {
		b = append(b, "", r.result)
	}
	if !r.active {
		b = append(b, "", m.th.Paint(ui.Dim, "Press esc to go back."))
	}
	return strings.Join(b, "\n")
}

func (m *Model) uninstallBody() string {
	panel := m.th.Panel("Uninstall everything", m.uninstall, ui.Fail)
	return panel + "\n\n" + m.th.Bold(ui.Fail, "Type uninstall, then press enter. Press esc to cancel.") + "\n" + m.input.View()
}

func (m *Model) resetBody() string {
	panel := m.th.Panel("Reset to stock", m.reset, ui.Fail)
	return panel + "\n\n" + m.th.Bold(ui.Fail, "Press y to reset. Press n or esc to cancel.")
}

// bindings returns the help line for the current screen.
func (m *Model) bindings() []key.Binding {
	h := func(k, d string) key.Binding {
		return key.NewBinding(key.WithKeys(k), key.WithHelp(k, d))
	}
	back := h("esc", "back")
	move := key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "move"))
	switch m.screen {
	case screenMenu:
		return []key.Binding{move, h("enter", "select"), h("0-6", "pick"), h("q", "quit")}
	case screenStatus:
		return []key.Binding{h("r", "reload"), back}
	case screenMods:
		return []key.Binding{move, h("space", "toggle"), h("enter", "settings"), h("e", "edit"), h("x", "remove download"), h("n", "new mod"), h("d", "diff"), h("f", "files"), back}
	case screenNewMod:
		return []key.Binding{h("enter", "next"), h("esc", "cancel")}
	case screenDoctor:
		return []key.Binding{move, h("enter", "select"), h("1-5", "pick"), h("a", "abort bisect"), back}
	case screenCheck:
		return []key.Binding{h("r", "run again"), back}
	case screenLogs:
		return []key.Binding{move, back}
	case screenRun:
		if m.run.prompt != nil && !m.run.prompt.confirm {
			return []key.Binding{h("g", "good"), h("b", "bad"), h("q", "pause")}
		}
		if m.run.prompt != nil {
			return []key.Binding{h("y", "yes"), h("n", "no")}
		}
		if m.run.active {
			return []key.Binding{h("ctrl+c", "quit")}
		}
		return []key.Binding{back}
	case screenReset:
		return []key.Binding{h("y", "reset"), h("n", "cancel")}
	case screenResetChoice:
		return []key.Binding{move, h("enter", "select"), h("1-2", "pick"), back}
	case screenUninstall:
		return []key.Binding{h("enter", "uninstall"), h("esc", "cancel")}
	case screenSetup:
		return m.setupKeys()
	case screenFindGame:
		return []key.Binding{move, h("enter", "select"), back}
	case screenGamePath:
		return []key.Binding{h("enter", "save"), back}
	case screenInstallConfirm:
		return []key.Binding{h("y", "install"), h("n", "cancel")}
	}
	return []key.Binding{back}
}
