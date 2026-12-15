package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// runSetupAction runs the highlighted step's action. Each action that opens
// a screen returns to Setup when it is done. With no action and nothing
// open, Enter launches the game.
func (m *Model) runSetupAction() (tea.Model, tea.Cmd) {
	if m.cursor < 0 || m.cursor >= len(m.steps) {
		return m, nil
	}
	m.setupCursor = m.cursor
	switch m.steps[m.cursor].Action {
	case "find_game":
		return m, m.openFindGame()
	case "install_redscript":
		m.goTo(screenInstallConfirm)
		return m, nil
	case "build":
		return m, m.startBuildAt(screenSetup)
	case "open_mods":
		m.openMods()
		m.fromSetup = true
		return m, nil
	case "copy_launch_option":
		m.copyLaunchOption()
		return m, nil
	}
	if setup.Open(m.steps) == 0 {
		return m, m.startLaunch()
	}
	return m, nil
}

// copyLaunchOption puts the launch option on the clipboard.
func (m *Model) copyLaunchOption() {
	if err := m.be.CopyText(setup.LaunchOption); err != nil {
		m.problem = "Copy failed: " + err.Error()
		return
	}
	m.flash = copiedLine
}

// returnToSetup re-runs the checks and shows Setup with the cursor on row
// cursor, clamped to the steps.
func (m *Model) returnToSetup(cursor int) {
	m.reload()
	m.goTo(screenSetup)
	m.cursor = min(cursor, max(len(m.steps)-1, 0))
}

// afterSetupAction returns to Setup after an action ran. The cursor goes to
// the first open step. When nothing is open it stays on the row that ran.
func (m *Model) afterSetupAction() {
	m.returnToSetup(m.setupCursor)
	if setup.Open(m.steps) > 0 {
		m.cursor = setup.FirstOpen(m.steps)
	}
}

// leaveRun leaves the run screen for the screen it was started from.
func (m *Model) leaveRun() {
	if m.back == screenSetup {
		m.afterSetupAction()
		return
	}
	m.goTo(m.back)
}

// openFindGame lists the game folders found, or goes straight to the path
// input when there are none.
func (m *Model) openFindGame() tea.Cmd {
	m.candidates = m.be.FindGames()
	if len(m.candidates) == 0 {
		return m.openGamePath()
	}
	m.goTo(screenFindGame)
	return nil
}

// openGamePath opens the path input for the game folder.
func (m *Model) openGamePath() tea.Cmd {
	m.goTo(screenGamePath)
	m.startInput("", "path to the game folder")
	m.fieldErr = ""
	return m.input.Focus()
}

// chooseGameDir saves dir as the game folder. On success Setup is shown
// again. On failure the error is returned and nothing changes.
func (m *Model) chooseGameDir(dir string) error {
	if err := m.be.SetGameDir(dir); err != nil {
		return err
	}
	m.afterSetupAction()
	return nil
}

func (m *Model) keyFindGame(k string) (tea.Model, tea.Cmd) {
	n := len(m.candidates)
	switch k {
	case "esc", "q", "b":
		m.returnToSetup(m.setupCursor)
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, n)
	case "enter":
		if m.cursor >= n {
			return m, m.openGamePath()
		}
		if err := m.chooseGameDir(m.candidates[m.cursor].Path); err != nil {
			m.problem = err.Error()
		}
	}
	return m, nil
}

func (m *Model) keyGamePath(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k {
	case "esc":
		if len(m.candidates) > 0 {
			m.goTo(screenFindGame)
			m.cursor = len(m.candidates)
			return m, nil
		}
		m.returnToSetup(m.setupCursor)
		return m, nil
	case "enter":
		value := strings.TrimSpace(m.input.Value())
		if value == "" {
			m.fieldErr = "Type the folder path, or press esc to go back."
			return m, nil
		}
		if err := m.chooseGameDir(value); err != nil {
			m.fieldErr = err.Error()
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// keyInstallConfirm asks before the redscript download. Only y starts it.
func (m *Model) keyInstallConfirm(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "y":
		return m, m.startInstall()
	case "n", "esc", "q", "b":
		m.returnToSetup(m.setupCursor)
	}
	return m, nil
}

// startInstall runs the redscript install on the run screen.
func (m *Model) startInstall() tea.Cmd {
	return m.startRun(opInstall, "Install redscript", "Installing redscript", screenSetup, func(s Session) (any, error) {
		return nil, m.be.InstallRedscript(s)
	})
}

// installSize is the download size in the confirm question.
func installSize() string {
	return fmt.Sprintf("%.1f MB", float64(setup.PinnedRelease().Size)/1e6)
}

// findGameBody lists the candidates, then the row that opens the path input.
func (m *Model) findGameBody() string {
	out := []string{m.th.Bold(ui.Accent, "Choose the game folder")}
	for i, c := range m.candidates {
		cur := "  "
		if i == m.cursor {
			cur = m.th.Cursor() + " "
		}
		line := c.Path + "  " + m.th.Paint(ui.Dim, c.Source+"  "+c.Version)
		out = append(out, cur+m.th.Truncate(line, max(m.th.Width-4, 10)))
	}
	cur := "  "
	if m.cursor == len(m.candidates) {
		cur = m.th.Cursor() + " "
	}
	return strings.Join(append(out, cur+"Enter a path…"), "\n")
}

// gamePathBody is the path input with the error from the last try, in red.
func (m *Model) gamePathBody() string {
	out := []string{
		m.th.Bold(ui.Accent, "Game folder"),
		gamePathPrompt(),
		m.input.View(),
	}
	if m.fieldErr != "" {
		for _, l := range wrapText(m.fieldErr, max(m.th.Width, 10)) {
			out = append(out, m.th.Paint(ui.Fail, l))
		}
	}
	return strings.Join(out, "\n")
}

// installBody is the question before the redscript download.
func (m *Model) installBody() string {
	q := fmt.Sprintf("Download redscript %s (%s) from GitHub and install it into the game folder?", setup.PinnedRelease().Version, installSize())
	return m.th.Bold(ui.Accent, q) + "\n" + m.th.Paint(ui.Dim, "Press y to install. Press n or esc to cancel.")
}

// gamePathPrompt asks for the game folder, naming what is in it on this
// platform.
func gamePathPrompt() string {
	if config.Host == config.Linux {
		return "Type the path to the game folder (the one that holds bin/x64/Cyberpunk2077.exe), then press enter."
	}
	return "Type the path to the folder that holds Cyberpunk2077.app, then press enter."
}
