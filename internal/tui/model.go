// Package tui is the Bubble Tea app that runs when patchwire is started with no
// arguments in a terminal. Every side effect goes through Backend.
package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

type screen int

const (
	screenMenu screen = iota
	screenStatus
	screenMods
	screenModFiles
	screenModDiff
	screenSettings
	screenNewMod
	screenDoctor
	screenCheck
	screenLogs
	screenRun
	screenReset
	screenSetup
	screenFindGame
	screenGamePath
	screenInstallConfirm
	screenResetChoice
	screenUninstall
)

type opKind int

const (
	opBuild opKind = iota
	opLaunch
	opCrash
	opSafe
	opBisect
	opReset
	opInstall
	opUninstall
)

// runState is one long operation: its output, its pending question and its
// final result.
type runState struct {
	kind   opKind
	title  string
	label  string
	lines  []string
	prompt *promptMsg
	active bool
	result string
	ch     chan tea.Msg
}

// menuItem is one row of the main menu.
type menuItem struct {
	key   string
	label string
}

var mainMenu = []menuItem{
	{"0", "Setup"},
	{"1", "Status"},
	{"2", "Mods (chrome)"},
	{"3", "Build"},
	{"4", "Launch (jack in)"},
	{"5", "Doctor (ripperdoc)"},
	{"6", "Reset to stock"},
	{"q", "Quit (delta)"},
}

// resetChoice is the screen under "Reset to stock" in the main menu.
var resetChoice = []menuItem{
	{"1", "Reset to stock: restore the game's scripts and remove the mod scripts. The tool stays set up."},
	{"2", "Uninstall everything: put the game back exactly as it was and remove the tool's setup. Mods and settings are kept."},
}

var doctorMenu = []menuItem{
	{"1", "Check"},
	{"2", "Logs"},
	{"3", "Crash"},
	{"4", "Safe"},
	{"5", "Bisect"},
	{"a", "Abort bisect"},
}

// Model is the app state. It implements tea.Model with a pointer receiver.
type Model struct {
	be     Backend
	th     ui.Theme
	getenv func(string) string

	width, height int

	// splashFrame is the splash frame on the menu: 0 to 3 glitch the art
	// on start, ui.SplashFinalFrame is the settled splash.
	splashFrame int
	// imageShown is set when the inline-image splash ran before the program.
	imageShown bool

	screen screen
	back   screen
	cursor int
	mod    string

	// noSettings is set when enter was pressed on a mod without settings.
	noSettings bool

	snap    game.Snapshot
	pending bool
	cat     mods.Catalog
	flash   string
	// confirmRemove is the slug of a downloaded mod waiting for y or n.
	confirmRemove string
	problem       string

	editing bool
	// fieldErr is the validation error under the typed-value field; saved is
	// set after the first change made on the settings screen.
	fieldErr string
	saved    bool
	input    textinput.Model
	newName  string
	newStep  int

	checks    []doctor.Check
	checkCode int
	logs      viewport.Model
	lines     []string

	// steps is the setup checklist, re-run by reloadSetup.
	steps []setup.Step
	// setupCursor is the row Enter was pressed on, so Setup can come back
	// to it. fromSetup is set when Mods was opened from Setup.
	setupCursor int
	fromSetup   bool
	// candidates are the game folders found by find_game.
	candidates []setup.Candidate

	run       *runState
	spin      spinner.Model
	help      help.Model
	reset     []string
	uninstall []string
}

// New returns the app for a backend. getenv reads $VISUAL and $EDITOR; nil
// means os.Getenv. It loads status and the mod list once.
func New(be Backend, th ui.Theme, getenv func(string) string) *Model {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	ti := textinput.New()
	m := &Model{
		be:     be,
		th:     th,
		getenv: getenv,
		input:  ti,
		logs:   viewport.New(viewport.WithWidth(th.Width), viewport.WithHeight(20)),
		spin:   spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(th.Style(ui.Primary))),
		help:   newHelp(th),
	}
	m.reload()
	return m
}

// newHelp styles the help line from the theme. Plain themes get no colour.
func newHelp(th ui.Theme) help.Model {
	h := help.New()
	h.Styles = help.Styles{
		Ellipsis:       th.Style(ui.Dim),
		ShortKey:       th.Style(ui.Accent),
		ShortDesc:      th.Style(ui.Dim),
		ShortSeparator: th.Style(ui.Dim),
		FullKey:        th.Style(ui.Accent),
		FullDesc:       th.Style(ui.Dim),
		FullSeparator:  th.Style(ui.Dim),
	}
	return h
}

// Init implements tea.Model. Plain output has no glitch, so it schedules no ticks.
func (m *Model) Init() tea.Cmd {
	if m.th.Plain || m.splashFrame >= ui.SplashFinalFrame {
		return nil
	}
	return splashTick()
}

// splashTickMsg advances the splash glitch by one frame.
type splashTickMsg struct{}

// splashTick waits one splash frame (90ms) before the next glitch frame.
func splashTick() tea.Cmd {
	return tea.Tick(90*time.Millisecond, func(time.Time) tea.Msg { return splashTickMsg{} })
}

// editorDoneMsg reports that the external editor exited.
type editorDoneMsg struct{ err error }

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.th = m.th.WithWidth(msg.Width)
		m.logs.SetWidth(m.th.Width)
		m.logs.SetHeight(max(msg.Height-10, 5))
		return m, nil
	case tea.KeyPressMsg:
		return m.key(msg)
	case lineMsg:
		m.run.lines = append(m.run.lines, msg.text)
		return m, m.waitRun()
	case promptMsg:
		m.run.prompt = &msg
		return m, nil
	case doneMsg:
		m.finishRun(msg)
		return m, nil
	case spinner.TickMsg:
		if m.run == nil || !m.run.active {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case splashTickMsg:
		if m.splashFrame >= ui.SplashFinalFrame {
			return m, nil
		}
		m.splashFrame++
		if m.splashFrame < ui.SplashFinalFrame {
			return m, splashTick()
		}
		return m, nil
	case editorDoneMsg:
		if msg.err != nil {
			m.problem = "The editor exited with an error: " + msg.err.Error()
		}
		m.reload()
		return m, nil
	}
	return m, nil
}

// reload refreshes the status bar and the mod list from disk.
func (m *Model) reload() {
	m.pending = m.be.Pending()
	if snap, err := m.be.Status(); err == nil {
		m.snap = snap
	} else {
		m.problem = "Status: " + err.Error()
	}
	if cat, err := m.be.Catalog(); err == nil {
		m.cat = cat
	} else {
		m.problem = "Mods: " + err.Error()
	}
	m.reloadSetup()
}

func (m *Model) goTo(s screen) {
	m.screen = s
	m.cursor = 0
	m.problem = ""
	m.flash = ""
}

// key routes a key press to the handler for the current screen.
func (m *Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.screen {
	case screenMenu:
		return m.keyMenu(k)
	case screenStatus:
		return m.keyStatus(k)
	case screenMods:
		if k == "L" {
			return m, m.startLaunch()
		}
		return m.keyMods(k)
	case screenModFiles, screenModDiff:
		if k == "esc" || k == "q" || k == "b" || k == "enter" {
			m.goTo(screenMods)
		}
	case screenSettings:
		return m.keySettings(k, msg)
	case screenNewMod:
		return m.keyNewMod(k, msg)
	case screenDoctor:
		return m.keyDoctor(k)
	case screenCheck:
		return m.keyCheck(k)
	case screenLogs:
		if k == "esc" || k == "q" || k == "b" {
			m.goTo(screenDoctor)
			return m, nil
		}
		var cmd tea.Cmd
		m.logs, cmd = m.logs.Update(msg)
		return m, cmd
	case screenRun:
		return m.keyRun(k)
	case screenReset:
		return m.keyReset(k)
	case screenSetup:
		return m.keySetup(k)
	case screenFindGame:
		return m.keyFindGame(k)
	case screenGamePath:
		return m.keyGamePath(k, msg)
	case screenInstallConfirm:
		return m.keyInstallConfirm(k)
	case screenResetChoice:
		return m.keyResetChoice(k)
	case screenUninstall:
		return m.keyUninstall(k, msg)
	}
	return m, nil
}

func (m *Model) keyMenu(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "up", "k":
		m.cursor = (m.cursor + len(mainMenu) - 1) % len(mainMenu)
	case "down", "j":
		m.cursor = (m.cursor + 1) % len(mainMenu)
	case "enter":
		return m.activate(mainMenu[m.cursor].key)
	case "0", "1", "2", "3", "4", "5", "6", "q":
		return m.activate(k)
	}
	return m, nil
}

func (m *Model) activate(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "0":
		m.openSetup()
	case "1":
		m.openStatus()
	case "2":
		m.openMods()
	case "3":
		return m, m.startBuild()
	case "4":
		return m, m.startLaunch()
	case "5":
		m.goTo(screenDoctor)
	case "6":
		m.goTo(screenResetChoice)
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) openStatus() {
	m.reload()
	m.goTo(screenStatus)
}

func (m *Model) openMods() {
	m.reload()
	m.fromSetup = false
	m.goTo(screenMods)
}

func (m *Model) keyStatus(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "esc", "q", "b":
		m.goTo(screenMenu)
	case "r":
		m.reload()
	}
	return m, nil
}

// validMods returns the mods that the cursor can select, in list order.
func (m *Model) validMods() []mods.Mod { return m.cat.Mods }

func (m *Model) selectedMod() (mods.Mod, bool) {
	list := m.validMods()
	if m.cursor < 0 || m.cursor >= len(list) {
		return mods.Mod{}, false
	}
	return list[m.cursor], true
}

// openSettings opens the settings screen for a mod.
func (m *Model) openSettings(mod mods.Mod) {
	m.mod = mod.Name
	m.goTo(screenSettings)
	m.saved = false
	m.editing = false
	m.fieldErr = ""
}

func (m *Model) keyMods(k string) (tea.Model, tea.Cmd) {
	list := m.validMods()
	m.noSettings = false
	if m.confirmRemove != "" {
		slug := m.confirmRemove
		m.confirmRemove = ""
		if k == "y" {
			if err := m.be.RemoveDownload(slug); err != nil {
				m.problem = err.Error()
			} else {
				m.flash = "removed " + slug + ". The game copy goes at the next build"
			}
			m.reload()
			m.cursor = min(m.cursor, max(len(m.validMods())-1, 0))
		}
		return m, nil
	}
	switch k {
	case "esc", "q", "b":
		if m.fromSetup {
			m.fromSetup = false
			m.returnToSetup(m.setupCursor)
			return m, nil
		}
		m.goTo(screenMenu)
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, max(len(list)-1, 0))
	case "space":
		mod, ok := m.selectedMod()
		if !ok {
			return m, nil
		}
		if err := m.be.SetEnabled(mod.Name, !mod.Enabled); err != nil {
			m.problem = err.Error()
		}
		m.reload()
		m.flash = "changes take effect on next build"
	case "s":
		mod, ok := m.selectedMod()
		if !ok {
			return m, nil
		}
		m.openSettings(mod)
	case "x":
		mod, ok := m.selectedMod()
		if !ok || !mod.Downloaded {
			return m, nil
		}
		m.confirmRemove = mod.Name
	case "e":
		mod, ok := m.selectedMod()
		if !ok {
			return m, nil
		}
		if mod.Downloaded {
			m.flash = "downloaded mods can't be edited here. Remove it and install a new download"
			return m, nil
		}
		argv := editorArgv(m.getenv, mainFile(mod))
		cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // the user's own editor
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return editorDoneMsg{err: err} })
	case "n":
		m.newName = ""
		m.newStep = 0
		m.startInput("", "mod name, lowercase letters, digits, _ or -")
		m.goTo(screenNewMod)
		return m, m.input.Focus()
	case "enter":
		mod, ok := m.selectedMod()
		if !ok {
			return m, nil
		}
		if len(mod.Settings) == 0 {
			m.noSettings = true
			return m, nil
		}
		m.openSettings(mod)
	case "f":
		mod, ok := m.selectedMod()
		if !ok {
			return m, nil
		}
		files, err := m.be.ModFiles(mod.Name)
		if err != nil {
			m.problem = err.Error()
			return m, nil
		}
		m.lines = files
		m.mod = mod.Name
		m.goTo(screenModFiles)
	case "d":
		mod, ok := m.selectedMod()
		if !ok {
			return m, nil
		}
		m.lines = mods.Diff(mod.Settings, mod.Values)
		if len(m.lines) == 0 {
			m.lines = []string{"Nothing tweaked. All settings are at their defaults."}
		}
		m.mod = mod.Name
		m.goTo(screenModDiff)
	}
	return m, nil
}

func (m *Model) startInput(value, placeholder string) {
	m.input.SetValue(value)
	m.input.Placeholder = placeholder
	m.input.CharLimit = 80
}

func (m *Model) keySettings(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	mod, _ := m.settingsMod()
	if m.editing {
		switch k {
		case "esc":
			m.editing = false
			m.fieldErr = ""
			m.problem = ""
			return m, nil
		case "enter":
			return m.commitSetting(mod)
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	settings := mod.Settings
	switch k {
	case "L":
		return m, m.startLaunch()
	case "esc", "q", "b":
		m.reloadBack(screenMods)
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, max(len(settings)-1, 0))
	case "left":
		return m.adjust(mod, -1)
	case "right":
		return m.adjust(mod, 1)
	case "shift+left", "[":
		return m.adjust(mod, -10)
	case "shift+right", "]":
		return m.adjust(mod, 10)
	case "space":
		if len(settings) > 0 && settings[m.cursor].Kind == mods.KindBool {
			return m.adjust(mod, 1)
		}
	case "enter":
		if len(settings) == 0 {
			return m, nil
		}
		s := settings[m.cursor]
		m.editing = true
		m.problem = ""
		m.fieldErr = ""
		m.startInput(mods.Literal(s, mod.Values[s.Key]), "")
		return m, m.input.Focus()
	case "r":
		if len(settings) == 0 {
			return m, nil
		}
		s := settings[m.cursor]
		m.problem = ""
		if err := m.be.ResetSetting(mod.Name, s.Key); err != nil {
			m.problem = err.Error()
			return m, nil
		}
		m.saved = true
		m.reload()
	}
	return m, nil
}

// adjust moves the highlighted setting by n steps, or toggles a bool, and
// saves the result at once. A move that changes nothing saves nothing.
func (m *Model) adjust(mod mods.Mod, n int) (tea.Model, tea.Cmd) {
	if m.cursor >= len(mod.Settings) {
		return m, nil
	}
	s := mod.Settings[m.cursor]
	cur := mod.Values[s.Key]
	var next mods.Value
	if s.Kind == mods.KindBool {
		on, _ := cur.(bool)
		next = !on
	} else {
		next = stepValue(s, numberOf(cur), n)
		if next == cur {
			return m, nil
		}
	}
	m.problem = ""
	if err := m.be.SetSetting(mod.Name, s.Key, next); err != nil {
		m.problem = err.Error()
		return m, nil
	}
	m.saved = true
	m.reload()
	return m, nil
}

// reloadBack returns to a list screen, keeping the cursor on the mod.
func (m *Model) reloadBack(s screen) {
	m.reload()
	m.goTo(s)
	if s == screenMods {
		for i, mod := range m.validMods() {
			if mod.Name == m.mod {
				m.cursor = i
			}
		}
	}
}

// settingsMod returns the mod whose settings are open.
func (m *Model) settingsMod() (mods.Mod, bool) {
	for _, mod := range m.validMods() {
		if mod.Name == m.mod {
			return mod, true
		}
	}
	return mods.Mod{}, false
}

// commitSetting parses the typed value and saves it when it is valid.
func (m *Model) commitSetting(mod mods.Mod) (tea.Model, tea.Cmd) {
	if m.cursor >= len(mod.Settings) {
		m.editing = false
		return m, nil
	}
	s := mod.Settings[m.cursor]
	v, err := s.Parse(m.input.Value())
	if err != nil {
		m.fieldErr = fieldError(s, err)
		return m, nil
	}
	m.fieldErr = ""
	if err := m.be.SetSetting(mod.Name, s.Key, v); err != nil {
		m.problem = err.Error()
		return m, nil
	}
	m.editing = false
	m.saved = true
	m.reload()
	m.problem = ""
	return m, nil
}

func (m *Model) keyNewMod(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k {
	case "esc":
		m.reloadBack(screenMods)
		return m, nil
	case "enter":
		value := strings.TrimSpace(m.input.Value())
		if m.newStep == 0 {
			if value == "" {
				m.problem = "A mod name is needed."
				return m, nil
			}
			m.newName = value
			m.newStep = 1
			m.startInput("", "description (optional)")
			return m, m.input.Focus()
		}
		if err := m.be.NewMod(m.newName, value); err != nil {
			m.problem = err.Error()
			return m, nil
		}
		m.mod = m.newName
		m.reloadBack(screenMods)
		m.flash = "created mod " + m.mod
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) keyDoctor(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "esc", "q", "b":
		m.goTo(screenMenu)
		return m, nil
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
		return m, nil
	case "down", "j":
		m.cursor = min(m.cursor+1, len(doctorMenu)-1)
		return m, nil
	case "enter":
		return m.activateDoctor(doctorMenu[m.cursor].key)
	case "1", "2", "3", "4", "5", "a":
		return m.activateDoctor(k)
	}
	return m, nil
}

func (m *Model) activateDoctor(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "1":
		m.checks, m.checkCode = nil, 0
		checks, code, err := m.be.Checks()
		if err != nil {
			m.problem = err.Error()
			return m, nil
		}
		m.checks, m.checkCode = checks, code
		m.goTo(screenCheck)
	case "2":
		c := &collector{}
		if _, err := m.be.Doctor(c, "logs", false); err != nil {
			m.problem = err.Error()
			return m, nil
		}
		m.logs.SetContent(strings.Join(c.lines, "\n"))
		m.logs.GotoTop()
		m.goTo(screenLogs)
	case "3":
		return m, m.startDoctor(opCrash, "Crash", "Collecting crash data", "crash", false)
	case "4":
		return m, m.startDoctor(opSafe, "Safe", "Building with zero mods", "safe", false)
	case "5":
		return m, m.startDoctor(opBisect, "Bisect", "Bisecting", "bisect", false)
	case "a":
		return m, m.startDoctor(opBisect, "Bisect abort", "Restoring the original mod set", "bisect", true)
	}
	return m, nil
}

func (m *Model) keyCheck(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "esc", "q", "b":
		m.goTo(screenDoctor)
	case "r":
		m.activateDoctor("1")
	}
	return m, nil
}

func (m *Model) keyReset(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "y":
		return m, m.startReset()
	case "n", "esc", "q", "b":
		m.goTo(screenMenu)
	}
	return m, nil
}

func (m *Model) keyResetChoice(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, len(resetChoice)-1)
	case "enter":
		return m.chooseReset(m.cursor)
	case "1", "2":
		return m.chooseReset(int(k[0] - '1'))
	case "esc", "q", "b":
		m.goTo(screenMenu)
	}
	return m, nil
}

// chooseReset opens the reset panel (row 0) or the uninstall panel (row 1).
func (m *Model) chooseReset(row int) (tea.Model, tea.Cmd) {
	if row == 0 {
		m.reset = m.be.ResetPreview()
		m.goTo(screenReset)
		return m, nil
	}
	m.uninstall = m.be.UninstallPreview()
	m.goTo(screenUninstall)
	m.startInput("", "uninstall")
	return m, m.input.Focus()
}

// keyUninstall takes the typed word. Anything else is refused; esc cancels.
func (m *Model) keyUninstall(k string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k {
	case "esc":
		m.input.Blur()
		m.goTo(screenMenu)
		return m, nil
	case "enter":
		if strings.TrimSpace(m.input.Value()) != "uninstall" {
			m.problem = "Type uninstall to confirm."
			return m, nil
		}
		m.input.Blur()
		return m, m.startUninstall()
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) keyRun(k string) (tea.Model, tea.Cmd) {
	r := m.run
	if r.prompt != nil {
		var answer string
		if r.prompt.confirm {
			switch k {
			case "y":
				answer = "y"
			case "n", "esc", "enter":
				answer = "n"
			}
		} else {
			switch k {
			case "g", "b", "q":
				answer = k
			}
		}
		if answer == "" {
			return m, nil
		}
		r.lines = append(r.lines, r.prompt.text+" "+answer)
		r.prompt.reply <- answer
		r.prompt = nil
		return m, m.waitRun()
	}
	if r.active {
		return m, nil
	}
	switch k {
	case "esc", "q", "b", "enter":
		m.leaveRun()
	}
	return m, nil
}

// startRun runs an operation in a goroutine and switches to the run screen.
func (m *Model) startRun(kind opKind, title, label string, back screen, run func(Session) (any, error)) tea.Cmd {
	ch := make(chan tea.Msg)
	m.run = &runState{kind: kind, title: title, label: label, active: true, ch: ch}
	m.back = back
	m.goTo(screenRun)
	go func() {
		res, err := run(chanSession{out: ch})
		ch <- doneMsg{res: res, err: err}
	}()
	return tea.Batch(m.spin.Tick, m.waitRun())
}

// waitRun returns a command that reads the next message from the operation.
func (m *Model) waitRun() tea.Cmd {
	ch := m.run.ch
	return func() tea.Msg { return <-ch }
}

func (m *Model) startBuild() tea.Cmd { return m.startBuildAt(screenMenu) }

// startBuildAt runs the build and returns to back when the user leaves the
// result.
func (m *Model) startBuildAt(back screen) tea.Cmd {
	return m.startRun(opBuild, "Build", "Compiling your chrome", back, func(s Session) (any, error) {
		return m.be.Build(s)
	})
}

func (m *Model) startLaunch() tea.Cmd {
	return m.startRun(opLaunch, "Launch", "Compiling your chrome", screenMenu, func(s Session) (any, error) {
		return m.be.Launch(s)
	})
}

func (m *Model) startDoctor(kind opKind, title, label, name string, abort bool) tea.Cmd {
	return m.startRun(kind, title, label, screenDoctor, func(s Session) (any, error) {
		code, err := m.be.Doctor(s, name, abort)
		return code, err
	})
}

func (m *Model) startReset() tea.Cmd {
	return m.startRun(opReset, "Reset to stock", "Restoring the stock cache", screenMenu, func(s Session) (any, error) {
		rs := &resetSession{Session: s}
		return nil, m.be.Reset(rs)
	})
}

func (m *Model) startUninstall() tea.Cmd {
	return m.startRun(opUninstall, "Uninstall", "Uninstalling", screenMenu, func(s Session) (any, error) {
		return nil, m.be.Uninstall(&resetSession{Session: s})
	})
}

// finishRun stores the result of the operation and refreshes the status.
func (m *Model) finishRun(msg doneMsg) {
	r := m.run
	r.active = false
	r.prompt = nil
	var panel string
	switch {
	case msg.err != nil:
		panel = m.th.Panel("Error", []string{msg.err.Error()}, ui.Fail)
	case r.kind == opBuild:
		if res, ok := msg.res.(build.Result); ok {
			panel = m.th.BuildPanel(res)
		}
	case r.kind == opLaunch:
		if res, ok := msg.res.(game.LaunchResult); ok {
			panel = m.launchResult(res)
		}
	case r.kind == opUninstall:
		panel = m.th.Panel("Uninstall", []string{"The game is back to stock. Mods and settings are kept."}, ui.OK)
	case r.kind == opInstall:
		panel = m.th.Panel("Install redscript", []string{"Redscript " + setup.PinnedRelease().Version + " is installed. Preem."}, ui.OK)
	case r.kind == opSafe || r.kind == opBisect || r.kind == opCrash:
		if code, ok := msg.res.(int); ok && code != 0 {
			panel = m.th.Panel(r.title, []string{fmt.Sprintf("Finished with exit code %d.", code)}, ui.Fail)
		}
	}
	r.result = panel
	m.reload()
}

// launchResult shows the build outcome, then "Jacking in…" with the Steam
// URL and the crash hint.
func (m *Model) launchResult(res game.LaunchResult) string {
	panel := m.th.BuildPanel(res.Build)
	if res.Failed {
		return panel + "\n" + m.th.Paint(ui.Fail, "Build failed. The game was not launched.")
	}
	return panel + "\n\n" + m.th.Bold(ui.Accent, "Jacking in"+m.th.Ellipsis()) + "\n" +
		m.th.Paint(ui.Dim, m.be.SteamURL()) + "\n" +
		"If the game crashes, run: patchwire doctor crash"
}

// mainFile is the mod's main .reds file, or its first .reds file.
func mainFile(m mods.Mod) string {
	path := filepath.Join(m.Path, m.Name+".reds")
	if _, err := os.Stat(path); err != nil && len(m.RedsFiles) > 0 {
		return filepath.Join(m.Path, m.RedsFiles[0])
	}
	return path
}

// editorArgv is the editor command for path: $VISUAL, then $EDITOR, then
// the platform's text opener (open -t on macOS).
func editorArgv(getenv func(string) string, path string) []string {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if fields := strings.Fields(getenv(name)); len(fields) > 0 {
			return append(fields, path)
		}
	}
	return hostos.TextArgv(path)
}

// Run starts the app full screen and returns when the user quits.
func Run(be Backend, th ui.Theme) error {
	return start(New(be, th, os.Getenv))
}

// RunSetup is Run with the Setup screen open first. Esc from it goes to the
// main menu.
func RunSetup(be Backend, th ui.Theme) error {
	m := New(be, th, os.Getenv)
	m.openSetup()
	return start(m)
}

// fieldError words a parse failure for the field: the key prefix is dropped
// from the range message, so it reads "Must be between 1.0 and 10.0".
func fieldError(s mods.Setting, err error) string {
	text := err.Error()
	if rest, ok := strings.CutPrefix(text, s.Key+" must be"); ok {
		return "Must be" + rest
	}
	return text
}
