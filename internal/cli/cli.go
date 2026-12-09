// Package cli holds the cobra commands. Each command writes plain text and
// returns an error that Run turns into a message and an exit code.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/game"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/keychain"
	"github.com/espresso20/cyber-patchwire/internal/modarchive"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/scriptscan"
	"github.com/espresso20/cyber-patchwire/internal/setup"
	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// App holds the paths and the side-effect boundaries. Tests replace the
// compiler and opener with fakes and point the paths at a temp folder.
type App struct {
	Paths    config.Paths
	In       *bufio.Reader
	Out      io.Writer
	Err      io.Writer
	Compiler build.Compiler
	Opener   game.Opener
	// Runner runs xattr, pgrep and log show for doctor. Nil means the real commands.
	Runner doctor.Runner
	// SteamUserdata is Steam's userdata folder for the launch-options check.
	// Empty means the default under ~/Library.
	SteamUserdata string
	// Editor runs an editor command with the file path. Nil means the real
	// $VISUAL, $EDITOR or open -t fallback.
	Editor func(args []string) error
	// Getenv reads environment variables for the editor choice.
	Getenv func(string) string
	// Home is the home folder for the game search and the Steam libraries.
	// Empty means the real home folder.
	Home string
	// Applications is the /Applications folder for the game search. Empty
	// means /Applications.
	Applications string
	// Downloader fetches the redscript release. Nil means the real GitHub download.
	Downloader setup.Downloader
	// Latest reads the newest redscript release for setup game-update. Nil
	// means GitHub.
	Latest setup.LatestFetcher
	// GameRunning says whether the game runs, before a framework install or
	// remove. Nil means a real process check.
	GameRunning func() bool
	// SteamPIDs lists Steam's processes, for add-to-steam. Nil means a real
	// process check.
	SteamPIDs func() []string
	// Frameworks finds and downloads framework releases. Nil means GitHub.
	Frameworks frameworks.Source
	// Release is the redscript release to install. Zero means the pinned
	// setup.PinnedRelease().
	Release setup.Release
	// SavesRunning says whether the game runs, for saves restore. Nil means a
	// real process check.
	SavesRunning func() (bool, error)
	// Keys keeps the Nexus key. main sets the real Keychain. Nil means the
	// Nexus commands refuse, so tests never reach the real Keychain.
	Keys keychain.Store
	// NexusBase replaces the Nexus API address. Only tests set it.
	NexusBase string
	// SelfUpdateBase replaces the GitHub API address for version --check. Only
	// tests set it.
	SelfUpdateBase string
	// Stdin is where `nexus key set` reads the key. Nil means os.Stdin.
	Stdin *os.File
	// noColor is the --no-color flag.
	noColor bool
}

// theme picks plain or styled output for Out. See ui.Detect.
func (a *App) theme() ui.Theme {
	return ui.Detect(a.Out, a.noColor)
}

// exitError carries a process exit code through cobra without printing.
type exitError struct {
	code int
}

func (e *exitError) Error() string { return fmt.Sprintf("exit %d", e.code) }

// Run executes the command line and returns the process exit code.
func (a *App) Run(args []string) int {
	cmd := a.root()
	cmd.SetArgs(args)
	cmd.SetOut(a.Out)
	cmd.SetErr(a.Err)
	err := cmd.Execute()
	if err == nil {
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.code
	}
	var pe *build.PreflightError
	if errors.As(err, &pe) {
		for _, p := range pe.Problems {
			_, _ = fmt.Fprintln(a.Err, "Missing: "+p)
		}
		return 2
	}
	_, _ = fmt.Fprintln(a.Err, "Error: "+err.Error())
	var ge *build.GameUpdatedError
	if errors.As(err, &ge) {
		_, _ = fmt.Fprintln(a.Err, "Run: patchwire setup game-update")
	}
	return 1
}

func (a *App) root() *cobra.Command {
	root := &cobra.Command{
		Use:           "patchwire",
		Short:         "Build private redscript mods into Cyberpunk 2077 on " + config.Host.Label(),
		Long:          "Build private redscript mods into Cyberpunk 2077 on " + config.Host.Label() + ". Run a command below.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().BoolVar(&a.noColor, "no-color", false, "plain output: no colour, ASCII borders (also NO_COLOR)")
	root.AddCommand(a.statusCmd(), a.modsCmd(), a.buildCmd(), a.launchCmd(), a.resetCmd(), a.doctorCmd(), a.setupCmd(), a.addCmd(), a.savesCmd(), a.logsCmd(), a.profileCmd(), a.nexusCmd(), a.storageCmd(), a.versionCmd(), a.compatCmd(), a.gameCmd(), a.frameworksCmd(), a.addToSteamCmd(), a.launchOptionsCmd())
	return root
}

func (a *App) statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "show game version, cache state, mods and last build",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			snap, err := game.Status(a.Paths)
			if err != nil {
				return err
			}
			th := a.theme()
			a.say(th.StatusBar(snap.Bar))
			a.say("")
			a.say(th.Panel("Status", th.FieldLines(snap.Fields), ui.Primary))
			return nil
		},
	}
}

func (a *App) doctorCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "doctor",
		Short: "diagnostics: check, logs, crash, safe mode, bisect",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			a.say("usage: patchwire doctor {check,logs,crash,safe,bisect}")
			return &exitError{code: 2}
		},
	}
	for _, name := range []string{"check", "logs", "crash", "safe"} {
		c.AddCommand(a.doctorSubCmd(name, "doctor "+name, false))
	}
	c.AddCommand(a.doctorSubCmd("bisect", "guided search for the mod that crashes the game", true))
	return c
}

func (a *App) doctorSubCmd(name, short string, bisect bool) *cobra.Command {
	var abort bool
	c := &cobra.Command{
		Use:   name,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if name == "check" {
				return a.doctorCheck()
			}
			code, err := doctor.Run(a.Paths, name, abort, a.doctorEnv())
			if err != nil {
				return err
			}
			if code != 0 {
				return &exitError{code: code}
			}
			return nil
		},
	}
	if bisect {
		c.Flags().BoolVar(&abort, "abort", false, "abort a bisect session and restore the original mod set")
	}
	return c
}

// doctorCheck prints the checks as a table of badge, item and detail.
func (a *App) doctorCheck() error {
	env := a.doctorEnv()
	runner := env.Runner
	if runner == nil {
		runner = doctor.ExecRunner{}
	}
	checks, code, err := doctor.CheckReport(a.Paths, runner, env.SteamUserdata)
	if err != nil {
		return err
	}
	var rows [][]string
	th := a.theme()
	for _, c := range checks {
		rows = append(rows, []string{th.Badge(ui.LevelOf(c.Status)), c.Label, c.Detail})
		for _, item := range c.Extra {
			rows = append(rows, []string{"", "  " + item, ""})
		}
	}
	a.say(th.Table([]string{"STATUS", "ITEM", "DETAIL"}, rows))
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// doctorEnv wires doctor to the app's runner, compiler and input. Without a
// SteamUserdata the default Steam folder is used.
func (a *App) doctorEnv() doctor.Env {
	userdata := a.SteamUserdata
	if userdata == "" {
		home, _ := os.UserHomeDir()
		userdata = config.SteamUserdata(config.Host, home)
	}
	return doctor.Env{
		Runner:        a.Runner,
		Compiler:      a.Compiler,
		Notify:        a.say,
		SteamUserdata: userdata,
		Input: func(prompt string) (string, error) {
			_, _ = fmt.Fprint(a.Out, prompt)
			line, err := a.In.ReadString('\n')
			if err != nil && line == "" {
				return "", err
			}
			return strings.TrimRight(line, "\r\n"), nil
		},
	}
}

func (a *App) buildCmd() *cobra.Command {
	var force, adopt bool
	c := &cobra.Command{
		Use:   "build",
		Short: "build enabled mods into the game cache",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			res, err := build.Run(a.Paths, a.buildOptions(force, adopt))
			if err != nil {
				return err
			}
			a.buildPanel(res)
			if res.Status == "failed" {
				return &exitError{code: 1}
			}
			return nil
		},
	}
	c.Flags().BoolVar(&force, "force", false, "rebuild even if nothing changed")
	c.Flags().BoolVar(&adopt, "adopt-stock", false, "back up the current live cache as the new stock after confirmation (hotfix without a version change)")
	return c
}

func (a *App) buildOptions(force, adopt bool) build.Options {
	return build.Options{
		Force:       force,
		AdoptStock:  adopt,
		Confirm:     a.confirm,
		Notify:      a.say,
		Compiler:    a.Compiler,
		BackupSaves: saves.BuildHook(a.Paths),
	}
}

func (a *App) launchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "launch",
		Short: "build, then start the game through Steam",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			res, err := game.Launch(a.Paths, a.buildOptions(false, false), a.Opener)
			if err != nil {
				return err
			}
			th := a.theme()
			a.buildPanel(res.Build)
			if res.Failed {
				a.say("Build failed. The game was not launched.")
				return &exitError{code: 1}
			}
			a.say("")
			a.say(th.Bold(ui.Accent, "Jacking in"+th.Ellipsis()))
			a.say(th.Paint(ui.Dim, a.Paths.SteamLaunchURL))
			a.say("If the game crashes, run: patchwire doctor crash")
			return nil
		},
	}
}

func (a *App) resetCmd() *cobra.Command {
	var uninstall, yes bool
	c := &cobra.Command{
		Use:   "reset",
		Short: "restore the stock cache and remove patchwire files from the game",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if !uninstall {
				if yes {
					return errors.New("--yes needs --uninstall")
				}
				return game.Reset(a.Paths, game.ResetOptions{Confirm: a.confirm, Notify: a.say})
			}
			return a.uninstall(yes)
		},
	}
	c.Flags().BoolVar(&uninstall, "uninstall", false, "put the game back exactly as it was and remove the tool's setup; mods and settings are kept")
	c.Flags().BoolVar(&yes, "yes", false, "answer yes to the uninstall question")
	return c
}

// uninstall prints what will go, then runs game.Uninstall. yes answers the
// question for the user.
func (a *App) uninstall(yes bool) error {
	a.printLines(game.UninstallPreview(a.Paths))
	confirm := a.confirm
	if yes {
		confirm = func(string) bool { return true }
	}
	return game.Uninstall(a.Paths, game.UninstallOptions{Confirm: confirm, Notify: a.say, Runner: a.Runner})
}

func (a *App) modsCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "mods",
		Short: "list, enable, disable, create, show, edit, remove or annotate mods",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return a.modsList() },
	}
	c.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "list mods",
			Args:  cobra.NoArgs,
			RunE:  func(*cobra.Command, []string) error { return a.modsList() },
		},
		a.toggleCmd("enable", "enable a mod", true),
		a.toggleCmd("disable", "disable a mod", false),
		a.newCmd(),
		a.showCmd(),
		a.settingsCmd(),
		a.setCmd(),
		a.editCmd(),
		a.removeCmd(),
		a.conflictsCmd(),
		a.overlapsCmd(),
		a.updatesCmd(),
		a.changedCmd(),
		a.noteCmd(),
		a.tagCmd(),
	)
	return c
}

func (a *App) changedCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "changed",
		Short: "list your mods that changed since the last build",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			names, err := build.ChangedPlayerMods(a.Paths)
			if err != nil {
				return err
			}
			if len(names) == 0 {
				a.say("No mod you made has changed since the last build.")
				return nil
			}
			a.say("Changed since the last build:")
			for _, n := range names {
				a.say("  " + n)
			}
			a.say("Run patchwire build to try them.")
			return nil
		},
	}
}

func (a *App) conflictsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "conflicts",
		Short: "list enabled mods that change the same script code",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			cat, err := importer.Discover(a.Paths)
			if err != nil {
				return err
			}
			enabled := cat.Scripted()
			rep := scriptscan.Scan(enabled)
			if len(rep.Conflicts) == 0 {
				a.say(fmt.Sprintf("No script conflicts among %d enabled script mod(s).", len(enabled)))
				return nil
			}
			th := a.theme()
			for _, c := range rep.Conflicts {
				a.say(th.Badge(ui.LevelOf(string(c.Level))) + "  " + c.Message)
				for _, pl := range c.Places {
					a.say(fmt.Sprintf("        %s: %s, line %d", pl.Mod, pl.File, pl.Line))
				}
			}
			a.say("The Help page \"When mods conflict\" in the app says what to do.")
			return nil
		},
	}
}

func (a *App) overlapsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "overlaps",
		Short: "list archive mods that change the same game files",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			cat, err := importer.Discover(a.Paths)
			if err != nil {
				return err
			}
			rep, err := modarchive.Overlaps(a.Paths, cat.Enabled())
			if err != nil {
				return err
			}
			for _, n := range rep.Notes {
				a.say(n)
			}
			if len(rep.Overlaps) == 0 {
				a.say(fmt.Sprintf("No archive overlaps among %d archive file(s).", rep.Checked))
				return nil
			}
			th := a.theme()
			for _, o := range rep.Overlaps {
				a.say(th.Badge(ui.LevelOf("info")) + "  " + o.Message)
			}
			a.say("The Help page \"When mods conflict\" in the app says what this means.")
			return nil
		},
	}
}

func (a *App) toggleCmd(verb, short string, enabled bool) *cobra.Command {
	return &cobra.Command{
		Use:   verb + " <name>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if im := importer.New(a.Paths); im.Has(args[0]) {
				if err := im.SetEnabled(args[0], enabled); err != nil {
					return err
				}
				word, lead := "disabled", "Jacked out."
				if enabled {
					word, lead = "enabled", "Slotted in."
				}
				a.say(fmt.Sprintf("%s Downloaded mod '%s' %s. It changes in the game on the next build.", lead, args[0], word))
				return nil
			}
			path, err := mods.SetEnabled(a.Paths.ModsDir, args[0], enabled)
			if err != nil {
				return err
			}
			word, lead := "disabled", "Jacked out."
			if enabled {
				word, lead = "enabled", "Slotted in."
			}
			a.say(fmt.Sprintf("%s Mod '%s' %s. Changed %s.", lead, args[0], word, path))
			return actionlog.Record(a.Paths.ToolLog, "mods "+verb+" "+args[0], "ok", []string{path})
		},
	}
}

func (a *App) newCmd() *cobra.Command {
	var description string
	c := &cobra.Command{
		Use:   "new [name]",
		Short: "create a mod from the template",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := ""
			if len(args) == 1 {
				name = args[0]
			} else {
				name = strings.TrimSpace(a.prompt("Mod name (lowercase letters, digits, _ or -): "))
			}
			if !cmd.Flags().Changed("description") {
				description = strings.TrimSpace(a.prompt("Description: "))
			}
			dir, err := mods.New(a.Paths.ModsDir, name, description)
			if err != nil {
				return err
			}
			a.say(fmt.Sprintf("Fresh chrome. Created %s/ with mod.json and %s.reds.", dir, name))
			return actionlog.Record(a.Paths.ToolLog, "mods new "+name, "ok", []string{dir})
		},
	}
	c.Flags().StringVar(&description, "description", "", "one-line description for mod.json")
	return c
}

func (a *App) showCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <name>",
		Short: "list a mod's files",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if im := importer.New(a.Paths); im.Has(args[0]) {
				list, err := im.List()
				if err != nil {
					return err
				}
				for _, m := range list {
					if m.Slug == args[0] {
						for _, f := range m.Files {
							a.say(f.Path)
						}
					}
				}
				return nil
			}
			files, err := mods.Files(a.Paths.ModsDir, args[0])
			if err != nil {
				return err
			}
			a.printLines(files)
			return actionlog.Record(a.Paths.ToolLog, "mods show "+args[0], "ok", []string{filepath.Join(a.Paths.ModsDir, args[0])})
		},
	}
}

func (a *App) settingsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "settings <mod>",
		Short: "list a mod's settings",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			m, err := a.findMod(args[0])
			if err != nil {
				return err
			}
			if len(m.Settings) == 0 {
				a.say(fmt.Sprintf("Mod '%s' declares no settings.", m.Name))
				return nil
			}
			for _, s := range m.Settings {
				a.say(fmt.Sprintf("%-16s %-24s value %s   default %s   step %s   unit %s   range %s",
					s.Key, s.Label, valueDisplay(s, m.Values[s.Key]), mods.Literal(s, s.Default), stepDisplay(s), unitDisplay(s), rangeDisplay(s)))
			}
			return nil
		},
	}
}

func (a *App) setCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <mod> <key> <value>",
		Short: "set one setting, validating type and range",
		Args:  cobra.ExactArgs(3),
		RunE: func(_ *cobra.Command, args []string) error {
			m, err := a.findMod(args[0])
			if err != nil {
				return err
			}
			var target *mods.Setting
			for i := range m.Settings {
				if m.Settings[i].Key == args[1] {
					target = &m.Settings[i]
				}
			}
			if target == nil {
				return fmt.Errorf("mod '%s' has no setting '%s'", m.Name, args[1])
			}
			v, err := target.Parse(args[2])
			if err != nil {
				return err
			}
			if err := mods.SetValue(a.Paths.SettingsFile, m.Name, target.Key, v); err != nil {
				return err
			}
			a.say(fmt.Sprintf("Tuned. Set %s.%s to %s. Changed %s.", m.Name, target.Key, mods.Literal(*target, v), a.Paths.SettingsFile))
			return actionlog.Record(a.Paths.ToolLog, fmt.Sprintf("mods set %s %s", m.Name, target.Key), "ok", []string{a.Paths.SettingsFile})
		},
	}
}

func (a *App) editCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "edit <mod>",
		Short: "open the mod's main .reds file in your editor",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			m, err := a.findMod(args[0])
			if err != nil {
				return err
			}
			path := filepath.Join(m.Path, m.Name+".reds")
			if _, err := os.Stat(path); err != nil {
				path = filepath.Join(m.Path, m.RedsFiles[0])
			}
			if err := a.openEditor(path); err != nil {
				return err
			}
			return actionlog.Record(a.Paths.ToolLog, "mods edit "+m.Name, "ok", []string{path})
		},
	}
}

func (a *App) openEditor(path string) error {
	if a.Editor != nil {
		return a.Editor([]string{path})
	}
	getenv := a.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if fields := strings.Fields(getenv(name)); len(fields) > 0 {
			return runCommand(append(fields, path))
		}
	}
	return runCommand(hostos.TextArgv(path))
}

func runCommand(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // the user's own editor
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (a *App) modsList() error {
	cat, err := importer.Discover(a.Paths)
	if err != nil {
		return err
	}
	if len(cat.Mods) == 0 && len(cat.Invalid) == 0 {
		a.say(fmt.Sprintf("Empty bay. No mods in %s.", a.Paths.ModsDir))
	}
	th := a.theme()
	var rows [][]string
	for _, m := range cat.Mods {
		rows = append(rows, []string{m.Name, m.Title, m.Summary, th.Toggle(m.Enabled), m.Description})
	}
	if len(rows) > 0 {
		a.say(th.Table([]string{"NAME", "TITLE", "SUMMARY", "STATE", "DESCRIPTION"}, rows))
	}
	// note: invalid folders get their own narrow table so the reason is not cut at 80 columns.
	var invalid [][]string
	for _, i := range cat.Invalid {
		invalid = append(invalid, []string{i.Name, th.Paint(ui.Fail, "INVALID"), i.Reason + " (skipped)"})
	}
	if len(invalid) > 0 {
		a.say(th.Table([]string{"NAME", "STATE", "DESCRIPTION"}, invalid))
	}
	a.warn(cat.Warnings())
	return actionlog.Record(a.Paths.ToolLog, "mods list", "ok", []string{a.Paths.ModsDir})
}

// findMod returns the valid mod named name, with its settings resolved.
func (a *App) findMod(name string) (mods.Mod, error) {
	cat, err := importer.Discover(a.Paths)
	if err != nil {
		return mods.Mod{}, err
	}
	a.warn(cat.Warnings())
	for _, m := range cat.Mods {
		if m.Name == name {
			return m, nil
		}
	}
	for _, i := range cat.Invalid {
		if i.Name == name {
			return mods.Mod{}, fmt.Errorf("mod '%s' is invalid: %s", name, i.Reason)
		}
	}
	return mods.Mod{}, fmt.Errorf("no mod named '%s' in mods/", name)
}

// rangeDisplay shows a setting's range as "min to max", or "-" for bool.
func rangeDisplay(s mods.Setting) string {
	if s.Min == nil || s.Max == nil {
		return "-"
	}
	return s.BoundText(*s.Min) + " to " + s.BoundText(*s.Max)
}

// valueDisplay shows a setting's current value. Bools keep the true/false
// literal; numbers get their formatted value and unit.
func valueDisplay(s mods.Setting, v mods.Value) string {
	if _, ok := v.(bool); ok {
		return mods.Literal(s, v)
	}
	return mods.FormatValue(s, v)
}

// stepDisplay shows a setting's step, or "-" for bool, which has none.
func stepDisplay(s mods.Setting) string {
	if s.Step == 0 {
		return "-"
	}
	return strconv.FormatFloat(s.Step, 'f', -1, 64)
}

// unitDisplay shows a setting's unit, or "-" when it has none.
func unitDisplay(s mods.Setting) string {
	if s.Unit == "" {
		return "-"
	}
	return s.Unit
}

// buildPanel prints the outcome of a build as a panel.
func (a *App) buildPanel(res build.Result) {
	a.say(a.theme().BuildPanel(res))
}

func (a *App) say(line string) {
	_, _ = fmt.Fprintln(a.Out, line)
}

func (a *App) printLines(lines []string) {
	for _, l := range lines {
		a.say(l)
	}
}

func (a *App) warn(lines []string) {
	for _, l := range lines {
		_, _ = fmt.Fprintln(a.Err, "Warning: "+l)
	}
}

// prompt prints a question and reads one line. End of input gives "".
func (a *App) prompt(question string) string {
	_, _ = fmt.Fprint(a.Out, question)
	line, _ := a.In.ReadString('\n')
	return strings.TrimRight(line, "\r\n")
}

// confirm asks a yes or no question. Only "y" counts as yes.
func (a *App) confirm(question string) bool {
	return strings.EqualFold(strings.TrimSpace(a.prompt(question)), "y")
}
