package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// FrameworkInfo is one framework, in the shape the page draws.
type FrameworkInfo struct {
	Name      string `json:"name"`  // e.g. "cet"
	Title     string `json:"title"` // e.g. "Cyber Engine Tweaks"
	Installed bool   `json:"installed"`
	// Version is the version PatchWire installed, "" when none or unknown.
	Version string `json:"version"`
	// Needed is set when an enabled mod requires it, directly or through
	// another framework it requires.
	Needed bool `json:"needed"`
	// NeededBy lists the titles of the enabled mods that require it.
	NeededBy []string `json:"neededBy"`
	// Managed is set when PatchWire installed it, so RemoveFramework works.
	Managed bool `json:"managed"`
	// About is one plain sentence on what it is for.
	About string `json:"about"`
}

// FrameworkEnv is what the frameworks calls work on.
type FrameworkEnv struct {
	Paths         config.Paths
	Source        frameworks.Source
	GameRunning   func() bool
	SteamUserdata string
}

// frameworkAbout says what each framework is for.
var frameworkAbout = map[string]string{
	"cet":          "Runs Lua mods and adds an in-game console.",
	"red4ext":      "Loads native plugins into the game.",
	"redscript":    "The game-side loader for script mods.",
	"archivexl":    "Lets mods add new items and appearances.",
	"tweakxl":      "Lets mods change the game's records.",
	"codeware":     "A library many script mods use.",
	"mod_settings": "Adds a Mods menu to the game's settings.",
}

var errFrameworksLinux = userError("Frameworks run on the Windows game only, which Linux plays through Proton. The macOS game cannot load them.")

// FrameworkEnv implements Backend.
func (r *Real) FrameworkEnv() (FrameworkEnv, error) {
	env := FrameworkEnv{Paths: r.P, Source: r.Frameworks, GameRunning: r.GameRunning, SteamUserdata: r.SteamUserdata}
	if env.Source == nil {
		env.Source = frameworks.GitHub{}
	}
	if env.GameRunning == nil {
		env.GameRunning = hostos.GameRunning
	}
	if env.SteamUserdata == "" {
		home, _ := os.UserHomeDir()
		env.SteamUserdata = config.SteamUserdata(config.Host, home)
	}
	return env, nil
}

func (u unavailable) FrameworkEnv() (FrameworkEnv, error) { return FrameworkEnv{}, u.err }

// neededBy maps each framework an enabled mod needs, with the frameworks
// those need, to the titles of the mods that need it.
func neededBy(enabled []mods.Mod) map[string][]string {
	out := map[string][]string{}
	for _, m := range enabled {
		title := m.Title
		if title == "" {
			title = m.Name
		}
		for _, n := range withNeeds(m.Requires) {
			out[n] = append(out[n], title)
		}
	}
	return out
}

// withNeeds adds the frameworks names need, in install order. Unknown names
// are dropped.
func withNeeds(names []string) []string {
	want := map[string]bool{}
	var add func(string)
	add = func(n string) {
		if want[n] {
			return
		}
		want[n] = true
		if f, ok := frameworks.Find(n); ok {
			for _, d := range f.Needs {
				add(d)
			}
		}
	}
	for _, n := range names {
		add(n)
	}
	var out []string
	for _, n := range frameworks.Names() {
		if want[n] {
			out = append(out, n)
		}
	}
	return out
}

// FrameworkList lists every framework PatchWire knows, with whether it is in
// the game and which enabled mods need it. On macOS it is empty.
func (a *App) FrameworkList() ([]FrameworkInfo, error) {
	out := []FrameworkInfo{}
	if config.Host != config.Linux {
		return out, nil
	}
	env, err := a.be.FrameworkEnv()
	if err != nil {
		return nil, err
	}
	if !frameworks.Supported(env.Paths) {
		return out, nil
	}
	list, err := frameworks.Statuses(env.Paths)
	if err != nil {
		return nil, err
	}
	recs, err := frameworks.Records(env.Paths)
	if err != nil {
		return nil, err
	}
	cat, err := a.be.Catalog()
	if err != nil {
		return nil, err
	}
	needs := neededBy(cat.Enabled())
	for _, s := range list {
		by := needs[s.Name]
		if by == nil {
			by = []string{}
		}
		_, managed := recs[s.Name]
		out = append(out, FrameworkInfo{
			Name:      s.Name,
			Title:     s.Title,
			Installed: s.Present,
			Version:   s.Version,
			Needed:    len(by) > 0,
			NeededBy:  by,
			Managed:   managed,
			About:     frameworkAbout[s.Name],
		})
	}
	return out, nil
}

// frameworkSession starts a framework change: it refuses off Linux, and while
// the game runs it returns a refusal result instead of a session. The caller
// ends the session with a.end() when one is returned.
func (a *App) frameworkSession() (*session, FrameworkEnv, *ActionResult, error) {
	if config.Host != config.Linux {
		return nil, FrameworkEnv{}, nil, errFrameworksLinux
	}
	env, err := a.be.FrameworkEnv()
	if err != nil {
		return nil, env, nil, err
	}
	if !frameworks.Supported(env.Paths) {
		return nil, env, nil, errFrameworksLinux
	}
	sess, err := a.begin()
	if err != nil {
		return nil, env, nil, err
	}
	if env.GameRunning() {
		a.end()
		return nil, env, &ActionResult{OK: false, Line: "Close Cyberpunk 2077 first.", Output: []string{}}, nil
	}
	return sess, env, nil, nil
}

// frameworkSay sends every line to the page as it comes, and keeps the
// "Kept ..." lines for the result.
type frameworkSay struct {
	sess *session
	last string
	kept []string
}

func (s *frameworkSay) say(line string) {
	s.sess.Say(line)
	if strings.HasPrefix(line, "Kept ") {
		s.kept = append(s.kept, line)
		return
	}
	s.last = line
}

// install installs want in order. Output has one line per framework, the
// last thing its install said.
func (a *App) installFrameworks(sess *session, env FrameworkEnv, want []string, verb string) (ActionResult, error) {
	sw := &frameworkSay{sess: sess}
	output := []string{}
	for _, n := range want {
		f, _ := frameworks.Find(n)
		sw.last = ""
		if _, err := frameworks.Install(env.Paths, f, env.Source, sw.say); err != nil {
			return ActionResult{}, fmt.Errorf("%s: %w", f.Title, err)
		}
		if sw.last != "" {
			output = append(output, sw.last)
		}
	}
	output = append(output, fixLoaderLines(env.Paths)...)
	line := fmt.Sprintf("%s %d frameworks.", verb, len(want))
	if len(want) == 1 {
		f, _ := frameworks.Find(want[0])
		line = fmt.Sprintf("%s %s.", verb, f.Title)
	}
	return ActionResult{OK: true, Line: line, Output: output, Kept: sw.kept}, nil
}

// InstallFrameworks installs the named frameworks and the ones they need,
// from their latest GitHub releases, each checked against its sha256. With no
// names it installs every framework an enabled mod needs that is not in the
// game, with the ones those need.
func (a *App) InstallFrameworks(names []string) (ActionResult, error) {
	for _, n := range names {
		if _, ok := frameworks.Find(n); !ok {
			return ActionResult{}, userError(fmt.Sprintf("'%s' is not a framework. Known: %s.", n, strings.Join(frameworks.Names(), ", ")))
		}
	}
	sess, env, refused, err := a.frameworkSession()
	if sess == nil {
		if refused != nil {
			return *refused, nil
		}
		return ActionResult{}, err
	}
	defer a.end()
	var want []string
	if len(names) > 0 {
		want = withNeeds(names)
	} else {
		cat, err := a.be.Catalog()
		if err != nil {
			return ActionResult{}, err
		}
		var needed []string
		for _, m := range cat.Enabled() {
			needed = append(needed, m.Requires...)
		}
		for _, n := range frameworks.Missing(env.Paths, needed) {
			if _, ok := frameworks.Find(n); ok {
				want = append(want, n)
			}
		}
		if len(want) == 0 {
			return ActionResult{OK: true, Line: "Your mods have every framework they need.", Output: []string{}}, nil
		}
	}
	return a.installFrameworks(sess, env, want, "Installed")
}

// UpdateFrameworks moves every framework PatchWire installed to its latest
// release.
func (a *App) UpdateFrameworks() (ActionResult, error) {
	sess, env, refused, err := a.frameworkSession()
	if sess == nil {
		if refused != nil {
			return *refused, nil
		}
		return ActionResult{}, err
	}
	defer a.end()
	recs, err := frameworks.Records(env.Paths)
	if err != nil {
		return ActionResult{}, err
	}
	var want []string
	for _, n := range frameworks.Names() {
		if _, ok := recs[n]; ok {
			want = append(want, n)
		}
	}
	if len(want) == 0 {
		return ActionResult{OK: true, Line: "PatchWire has installed no frameworks yet, so there is nothing to update.", Output: []string{}}, nil
	}
	return a.installFrameworks(sess, env, want, "Updated")
}

// RemoveFramework deletes the files PatchWire installed for the framework,
// keeping any that changed since. A framework PatchWire did not install is
// left alone, with an error that says so.
func (a *App) RemoveFramework(name string) (ActionResult, error) {
	f, ok := frameworks.Find(name)
	if !ok {
		return ActionResult{}, userError(fmt.Sprintf("'%s' is not a framework. Known: %s.", name, strings.Join(frameworks.Names(), ", ")))
	}
	sess, env, refused, err := a.frameworkSession()
	if sess == nil {
		if refused != nil {
			return *refused, nil
		}
		return ActionResult{}, err
	}
	defer a.end()
	sw := &frameworkSay{sess: sess}
	if err := frameworks.Remove(env.Paths, f, sw.say); err != nil {
		return ActionResult{}, err
	}
	output := []string{}
	if sw.last != "" {
		output = append(output, sw.last)
	}
	return ActionResult{OK: true, Line: sw.last, Output: output, Kept: sw.kept}, nil
}

// FrameworkProblems lists, one sentence each, the installed frameworks that
// cannot start under Proton because their loader DLL has no native override.
// It is empty when all is well and off Linux.
func (a *App) FrameworkProblems() []string {
	out := []string{}
	if config.Host != config.Linux {
		return out
	}
	env, err := a.be.FrameworkEnv()
	if err != nil || !frameworks.Supported(env.Paths) {
		return out
	}
	return append(out, frameworks.LoaderProblems(env.Paths, doctor.LaunchOptions(env.SteamUserdata))...)
}

// modNeeds lists the frameworks m needs and their state. Off Linux, where
// mods that need frameworks are refused, it is empty.
func modNeeds(m mods.Mod, present map[string]bool, faults map[string]frameworks.Fault) []ModNeed {
	out := []ModNeed{}
	if config.Host != config.Linux {
		return out
	}
	for _, n := range m.Requires {
		f, ok := frameworks.Find(n)
		if !ok {
			continue
		}
		need := ModNeed{Name: n, Title: f.Title, State: "missing"}
		switch {
		case present[n]:
			need.State = "installed"
		case faults[n].Version != "":
			need.State, need.Version = "not ready", faults[n].Version
		}
		out = append(out, need)
	}
	return out
}
