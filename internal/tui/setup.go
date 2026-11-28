package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// Column layout of the setup list: two spaces of indent, a two-column cursor,
// the six-column badge and a space, then the title column and the detail.
const (
	setupIndent   = "  "
	setupTitleCol = 30
	setupDetailAt = 2 + 2 + 6 + 1 + setupTitleCol
)

// copiedLine is the message after c copies the launch option.
const copiedLine = "Copied " + setup.LaunchOption + ". Paste it into Launch Options."

// reloadSetup runs the setup checks again. It writes nothing.
func (m *Model) reloadSetup() {
	m.steps = m.be.Setup()
	if m.cursor >= len(m.steps) {
		m.cursor = max(len(m.steps)-1, 0)
	}
}

// openSetup opens the setup screen with the cursor on the first step that is
// not Done.
func (m *Model) openSetup() {
	m.reloadSetup()
	m.goTo(screenSetup)
	m.cursor = setup.FirstOpen(m.steps)
}

// onLaunchStep reports whether the highlighted step is the launch option.
func (m *Model) onLaunchStep() bool {
	return m.cursor >= 0 && m.cursor < len(m.steps) && m.steps[m.cursor].Key == setup.LaunchKey
}

// keySetup handles keys on the setup screen. Enter runs the highlighted
// step's action. c copies the launch option only on that step.
func (m *Model) keySetup(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "esc", "q", "b":
		m.goTo(screenMenu)
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, max(len(m.steps)-1, 0))
	case "r":
		m.reloadSetup()
	case "enter":
		return m.runSetupAction()
	case "c":
		if m.onLaunchStep() {
			m.copyLaunchOption()
		}
	}
	return m, nil
}

// setupKeys is the help line for the setup screen. Enter shows what it does
// on the highlighted row. c is shown only on the launch option step.
func (m *Model) setupKeys() []key.Binding {
	h := func(k, d string) key.Binding {
		return key.NewBinding(key.WithKeys(k), key.WithHelp(k, d))
	}
	var keys []key.Binding
	if m.cursor >= 0 && m.cursor < len(m.steps) {
		switch s := m.steps[m.cursor]; {
		case s.Action == "open_mods":
			keys = append(keys, h("enter", "choose mods"))
		case s.Action != "":
			keys = append(keys, h("enter", "fix"))
		case setup.Open(m.steps) == 0:
			keys = append(keys, h("enter", "launch"))
		}
	}
	if m.onLaunchStep() {
		keys = append(keys, h("c", "copy "+setup.LaunchOption))
	}
	return append(keys, h("r", "re-check"), h("esc", "back"))
}

// setupSummary is the line above the list: all done, or how many are open.
func (m *Model) setupSummary() string {
	n := setup.Open(m.steps)
	if n == 0 {
		return m.th.Paint(ui.OK, "Preem. All set. You're ready to play.")
	}
	if n == 1 {
		return m.th.Paint(ui.Warn, "1 thing to do")
	}
	return m.th.Paint(ui.Warn, fmt.Sprintf("%d things to do", n))
}

// setupBody draws the heading, the summary, the step list and the box with
// the highlighted step's instructions.
func (m *Model) setupBody() string {
	out := []string{setupIndent + m.th.Bold(ui.Primary, "SETUP // BOOT SEQUENCE"), setupIndent + m.setupSummary()}
	if len(m.steps) == 0 {
		return strings.Join(append(out, setupIndent+"Nothing to run. No setup checks ran."), "\n")
	}
	for i, s := range m.steps {
		cur := "  "
		plain := m.th.Truncate(s.Title, setupTitleCol-1)
		name := plain
		if i == m.cursor {
			cur = m.th.Cursor() + " "
			name = m.th.Bold(ui.Primary, plain)
		}
		pad := strings.Repeat(" ", setupTitleCol-lipgloss.Width(plain))
		room := max(m.th.Width-setupDetailAt, 10)
		detail := m.th.Truncate(s.Detail, room)
		out = append(out, setupIndent+cur+setup.Badge(m.th, s.State)+" "+name+pad+detail)
	}
	out = append(out, m.th.Rule(), m.setupBox(), m.th.Rule())
	return strings.Join(out, "\n")
}

// setupBox lists the highlighted step: its title, its detail, the one-line
// explanation and the numbered todo list. Done steps have no instructions.
func (m *Model) setupBox() string {
	if m.cursor < 0 || m.cursor >= len(m.steps) {
		return ""
	}
	s := m.steps[m.cursor]
	width := max(m.th.Width-len(setupIndent), 10)
	lines := []string{setupIndent + m.th.Bold(ui.Primary, s.Title)}
	for _, l := range wrapText(s.Detail, width) {
		lines = append(lines, setupIndent+l)
	}
	if s.State == setup.Done {
		return strings.Join(lines, "\n")
	}
	if s.What != "" {
		for _, l := range wrapText(s.What, width) {
			lines = append(lines, setupIndent+l)
		}
	}
	const hang = "       " // 4 spaces, the number, ". "
	for i, item := range s.Todo {
		first := fmt.Sprintf("    %d. ", i+1)
		for j, l := range wrapText(item, max(m.th.Width-len(hang), 10)) {
			if j == 0 {
				lines = append(lines, first+l)
				continue
			}
			lines = append(lines, hang+l)
		}
	}
	return strings.Join(lines, "\n")
}

// setupHint is the dim line under the main menu: how many steps are Needed or
// Blocked. Empty when none are.
func (m *Model) setupHint() string {
	n := setup.Waiting(m.steps)
	if n == 0 {
		return ""
	}
	return m.th.Paint(ui.Dim, fmt.Sprintf("Setup: %d to do", n))
}
