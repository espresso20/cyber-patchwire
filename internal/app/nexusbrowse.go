package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/nexus"
)

// NexusMod is one mod in the Browse screen's lists. Installed says whether a
// downloaded mod has this Nexus id; Update is the newer version when one is
// known.
type NexusMod struct {
	nexus.ModSummary
	Installed bool   `json:"installed"`
	Update    string `json:"update,omitempty"`
}

// NexusSearchResult is one page of search results.
type NexusSearchResult struct {
	Mods  []NexusMod `json:"mods"`
	Total int        `json:"total"`
}

// NexusFile is one file of a mod, as the details panel shows it.
type NexusFile struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Category string `json:"category"`
	Size     int64  `json:"size"`
	Uploaded string `json:"uploaded,omitempty"`
}

// NexusNeed is one thing a mod needs, with what PatchWire will do about it:
// "installed", "will install" (a framework PatchWire adds), "not ready" (a
// framework whose last tried release did not compile here), "missing"
// (another Nexus mod, which Install installs first), "optional" (one its
// notes call optional, left out) or "outside" (not on Nexus).
type NexusNeed struct {
	nexus.Requirement
	State string `json:"state"`
	// FaultVersion is the framework release that did not compile, with "not ready".
	FaultVersion string `json:"faultVersion,omitempty"`
}

// NexusDetails is everything the details panel shows about one mod.
type NexusDetails struct {
	ID       int         `json:"id"`
	Name     string      `json:"name"`
	Version  string      `json:"version"`
	Updated  string      `json:"updated,omitempty"`
	URL      string      `json:"url"`
	Files    []NexusFile `json:"files"`
	FileID   int         `json:"fileId"` // the file Install picks, 0 when the player must choose
	Needs    []NexusNeed `json:"needs"`
	NeedsErr string      `json:"needsErr,omitempty"`
	// Installed is the PatchWire id of the downloaded mod with this Nexus id,
	// and InstalledVersion its version.
	Installed        string `json:"installed,omitempty"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	Premium          bool   `json:"premium"`
}

// NexusInstallResult is what installing a Nexus mod did.
type NexusInstallResult struct {
	ActionResult
	// Mod is the PatchWire id of the installed mod, and Enabled whether it is on.
	Mod     string `json:"mod,omitempty"`
	Enabled bool   `json:"enabled"`
	Update  bool   `json:"update"`
	// Also are the PatchWire ids of the mods it needs, installed now or
	// before: turn them on with it.
	Also []string `json:"also"`
}

var errNeedKey = userError("Add your Nexus API key in Settings first.")

func (a *App) nexusSvc() (*nexus.Service, error) {
	svc := a.be.Nexus()
	if svc == nil {
		return nil, errNoNexus
	}
	return svc, nil
}

// installedByNexus maps Nexus mod ids to the downloaded mods that came from them.
func installedByNexus(cat mods.Catalog) map[int]nexus.Installed {
	out := map[int]nexus.Installed{}
	for _, m := range nexus.InstalledFrom(cat) {
		out[m.NexusID] = m
	}
	return out
}

// decorate marks installed mods and leaves out adult mods and, when
// noFrameworks is set, the frameworks PatchWire installs itself.
func (a *App) decorate(list []nexus.ModSummary, noFrameworks bool) []NexusMod {
	cat, _ := a.be.Catalog()
	have := installedByNexus(cat)
	ups := a.updates(cat)
	out := []NexusMod{}
	for _, m := range list {
		if m.Adult || (noFrameworks && m.Framework != "") {
			continue
		}
		nm := NexusMod{ModSummary: m}
		if in, ok := have[m.ID]; ok {
			nm.Installed = true
			if u, ok := ups[in.ID]; ok {
				nm.Update = u.Version
			}
		}
		out = append(out, nm)
	}
	return out
}

// NexusBrowse lists Nexus mods: trending, latest or updated. Frameworks and
// adult-content mods are left out. Needs a stored key.
func (a *App) NexusBrowse(list string) ([]NexusMod, error) {
	svc, err := a.nexusSvc()
	if err != nil {
		return nil, err
	}
	mods, err := svc.Browse(context.Background(), list)
	if errors.Is(err, nexus.ErrNoKey) {
		return nil, errNeedKey
	}
	if err != nil {
		return nil, err
	}
	return a.decorate(mods, true), nil
}

// NexusSearch finds mods whose name holds every word of query. sort is one of
// relevance, endorsements, downloads, updated or new. Adult-content mods are
// left out. It needs no key.
func (a *App) NexusSearch(query, sortBy string) (NexusSearchResult, error) {
	svc, err := a.nexusSvc()
	if err != nil {
		return NexusSearchResult{}, err
	}
	field, ok := nexus.Sorts[sortBy]
	if !ok {
		field = nexus.Sorts["relevance"]
	}
	mods, total, err := svc.Client.Search(context.Background(), query, field, nexus.MaxSearchResults)
	if err != nil {
		return NexusSearchResult{}, err
	}
	return NexusSearchResult{Mods: a.decorate(mods, false), Total: total}, nil
}

// NexusDetails reads one mod's files and what it needs, and says what
// installing it would do. Needs a stored key.
func (a *App) NexusDetails(id int) (NexusDetails, error) {
	svc, err := a.nexusSvc()
	if err != nil {
		return NexusDetails{}, err
	}
	ctx := context.Background()
	info, files, err := svc.ModFiles(ctx, id)
	if errors.Is(err, nexus.ErrNoKey) {
		return NexusDetails{}, errNeedKey
	}
	if err != nil {
		return NexusDetails{}, err
	}
	d := NexusDetails{
		ID: id, Name: info.Name, Version: info.Version, Files: []NexusFile{}, Needs: []NexusNeed{},
		URL: fmt.Sprintf("https://www.nexusmods.com/%s/mods/%d", nexus.Game, id),
	}
	if info.Updated > 0 {
		d.Updated = time.Unix(info.Updated, 0).UTC().Format(time.RFC3339)
	}
	if st := svc.Status(); st.Account != nil {
		d.Premium = st.Account.Premium
	}
	current := nexus.PickFiles(files)
	for _, f := range current {
		nf := NexusFile{ID: f.ID, Name: f.Name, Version: f.Version, Category: f.Category, Size: f.SizeBytes}
		if nf.Size == 0 {
			nf.Size = f.SizeKB * 1024
		}
		if f.Uploaded > 0 {
			nf.Uploaded = time.Unix(f.Uploaded, 0).UTC().Format(time.RFC3339)
		}
		d.Files = append(d.Files, nf)
	}
	if f, err := nexus.PickFile(files, 0); err == nil {
		d.FileID = f.ID
	}
	cat, _ := a.be.Catalog()
	have := installedByNexus(cat)
	if in, ok := have[id]; ok {
		d.Installed, d.InstalledVersion = in.ID, in.Version
	}
	reqs, err := svc.Client.Requirements(ctx, id)
	if err != nil {
		d.NeedsErr = err.Error()
	}
	present := a.presentFrameworks()
	faults := a.frameworkFaults()
	for _, r := range reqs {
		if r.OtherGame {
			continue
		}
		n := NexusNeed{Requirement: r}
		switch {
		case r.Framework != "" && present[r.Framework]:
			n.State = "installed"
		case r.Framework != "" && faults[r.Framework].Version != "":
			n.State = "not ready"
			n.FaultVersion = faults[r.Framework].Version
		case r.Framework != "":
			n.State = "will install"
		case r.ModID == 0:
			n.State = "outside"
		case have[r.ModID].NexusID != 0:
			n.State = "installed"
		case optionalNeed(r):
			n.State = "optional"
		default:
			n.State = "missing"
		}
		d.Needs = append(d.Needs, n)
	}
	// Installed requirements last: what still needs doing comes first.
	sort.SliceStable(d.Needs, func(i, j int) bool { return d.Needs[i].State != "installed" && d.Needs[j].State == "installed" })
	return d, nil
}

// frameworkFaults lists the frameworks whose last tried release did not
// compile. Off Linux there are none.
func (a *App) frameworkFaults() map[string]frameworks.Fault {
	if config.Host != config.Linux {
		return map[string]frameworks.Fault{}
	}
	env, err := a.be.FrameworkEnv()
	if err != nil {
		return map[string]frameworks.Fault{}
	}
	return frameworks.Faults(env.Paths)
}

// presentFrameworks says which frameworks are in the game. Off Linux there are none.
func (a *App) presentFrameworks() map[string]bool {
	out := map[string]bool{}
	if config.Host != config.Linux {
		return out
	}
	env, err := a.be.FrameworkEnv()
	if err != nil {
		return out
	}
	for _, f := range frameworks.All {
		if frameworks.Present(env.Paths, f) {
			out[f.Name] = true
		}
	}
	return out
}

// nexusDownloadDir is where downloads wait to be installed: the user cache,
// not /tmp, which can be held in memory and a mod can be 2 GB.
func nexusDownloadDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "patchwire", "nexus"), nil
}

// NexusInstall downloads file fileID of mod id (0: the mod's main file),
// checks it against the size and sha256 Nexus publishes, and installs it with
// the frameworks it needs. An installed mod is updated in place and keeps its
// on/off state. The mod reaches the game on the next build. Needs Premium.
//
// The Nexus mods it lists as needed are installed first, up to maxNeedDepth
// deep; when one of them cannot be, the mod is not installed either. Needs
// marked optional, and needs outside Nexus, are left to the player.
func (a *App) NexusInstall(id, fileID int) (NexusInstallResult, error) {
	res, err := a.nexusInstall(id, fileID, map[int]bool{}, 0)
	if res.Also == nil {
		res.Also = []string{}
	}
	return res, err
}

// maxNeedDepth is how deep NexusInstall follows needs of needs.
const maxNeedDepth = 3

func (a *App) nexusInstall(id, fileID int, seen map[int]bool, depth int) (NexusInstallResult, error) {
	seen[id] = true
	svc, err := a.nexusSvc()
	if err != nil {
		return NexusInstallResult{}, err
	}
	if fw, ok := nexus.Frameworks[id]; ok {
		f, _ := frameworks.Find(fw)
		return NexusInstallResult{}, userError(f.Title + " is a framework: install it on the Frameworks screen.")
	}
	ctx := context.Background()
	_, files, err := svc.ModFiles(ctx, id)
	if errors.Is(err, nexus.ErrNoKey) {
		return NexusInstallResult{}, errNeedKey
	}
	if err != nil {
		return NexusInstallResult{}, err
	}
	file, err := nexus.PickFile(files, fileID)
	if err != nil {
		return NexusInstallResult{}, err
	}
	reqs, _ := svc.Client.Requirements(ctx, id) // the files still name the frameworks they need
	dir, err := nexusDownloadDir()
	if err != nil {
		return NexusInstallResult{}, err
	}
	path, err := svc.Download(ctx, id, file, dir)
	if err != nil {
		return NexusInstallResult{}, err
	}
	defer func() { _ = os.Remove(path) }()

	rep, err := a.be.InspectDownload(path)
	if err != nil {
		return NexusInstallResult{}, err
	}
	switch rep.Verdict {
	case importer.VerdictRefused:
		return NexusInstallResult{ActionResult: ActionResult{OK: false, Line: "PatchWire can't install " + rep.Name + ".", Output: rep.Reasons}}, nil
	case importer.VerdictInstalled:
		res := NexusInstallResult{ActionResult: ActionResult{OK: true, Line: rep.Name + " is already installed.", Output: []string{}}}
		if rep.Installed != nil {
			res.Mod, res.Enabled = rep.Installed.Slug, rep.Installed.Enabled
		}
		return res, nil
	case importer.VerdictOK, importer.VerdictUpdate:
	}
	needed := append([]string(nil), rep.Requires...)
	for _, r := range reqs {
		if r.Framework != "" {
			needed = append(needed, r.Framework)
		}
	}
	notes, refused := a.addFrameworks(rep.Name, needed)
	if refused != nil {
		return NexusInstallResult{ActionResult: *refused}, nil
	}
	needNotes, also, refused, err := a.installNeeds(rep.Name, reqs, seen, depth)
	if err != nil {
		return NexusInstallResult{}, err
	}
	if refused != nil {
		return NexusInstallResult{ActionResult: *refused}, nil
	}
	notes = append(needNotes, notes...)

	m, err := a.InstallDownload(path)
	if err != nil {
		return NexusInstallResult{}, err
	}
	res := NexusInstallResult{Mod: m.Slug, Enabled: m.Enabled, Update: rep.Verdict == importer.VerdictUpdate}
	verb := "Installed "
	if res.Update {
		verb = "Updated "
	}
	res.ActionResult = ActionResult{OK: true, Line: verb + rep.Name + ".", Output: notes}
	res.Also = also
	return res, nil
}

// optionalNeed says whether a need's notes mark it optional.
func optionalNeed(r nexus.Requirement) bool {
	return strings.Contains(strings.ToLower(r.Notes), "optional")
}

// installNeeds installs the Nexus mods in reqs that mod needs and the player
// lacks. also lists the PatchWire ids of every needed mod, installed now or
// before. refused says why mod cannot be installed, when a need cannot.
func (a *App) installNeeds(mod string, reqs []nexus.Requirement, seen map[int]bool, depth int) (notes, also []string, refused *ActionResult, err error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return nil, nil, nil, err
	}
	have := map[int]string{}
	for _, in := range nexus.InstalledFrom(cat) {
		have[in.NexusID] = in.ID
	}
	refuse := func(lines ...string) *ActionResult {
		return &ActionResult{OK: false, Line: mod + " can't be installed.", Output: append(lines,
			mod+" was not installed. Your game is as it was.")}
	}
	for _, r := range reqs {
		if r.OtherGame || r.Framework != "" || r.ModID == 0 || optionalNeed(r) || seen[r.ModID] {
			continue
		}
		if slug, ok := have[r.ModID]; ok {
			also = append(also, slug)
			continue
		}
		if depth+1 > maxNeedDepth {
			return nil, nil, refuse(mod + " needs " + r.Name + ", and the mods it needs go deeper than PatchWire follows. Install " + r.Name + " from its own page first."), nil
		}
		sub, err := a.nexusInstall(r.ModID, 0, seen, depth+1)
		var choice *nexus.ChoiceError
		switch {
		case errors.As(err, &choice):
			return nil, nil, refuse(mod + " needs " + r.Name + ", which comes in several files. Install " + r.Name + " from its own page first, choosing the file you want."), nil
		case errors.Is(err, nexus.ErrNeedsPremium), errors.Is(err, errNeedKey):
			return nil, nil, nil, err
		case err != nil:
			return nil, nil, refuse(mod + " needs " + r.Name + ", which PatchWire couldn't install: " + err.Error()), nil
		case !sub.OK:
			return nil, nil, refuse(append([]string{mod + " needs " + r.Name + ". " + sub.Line}, sub.Output...)...), nil
		}
		notes = append(notes, "Installed "+r.Name+", which it needs.")
		notes = append(notes, sub.Output...)
		if sub.Mod != "" {
			also = append(also, sub.Mod)
		}
		also = append(also, sub.Also...)
	}
	return notes, also, nil, nil
}

// addFrameworks installs the frameworks in needed that the game lacks, on
// Linux, then builds to see that their scripts compile. A framework whose
// scripts fail is taken out again and the build rerun, so the game is as it
// was; refused then says why mod cannot be installed yet. notes are lines for
// the player either way.
func (a *App) addFrameworks(mod string, needed []string) (notes []string, refused *ActionResult) {
	notes = []string{}
	if config.Host != config.Linux {
		return notes, nil
	}
	env, err := a.be.FrameworkEnv()
	if err != nil {
		return notes, nil
	}
	missing := frameworks.Missing(env.Paths, needed)
	if len(missing) == 0 {
		return notes, nil
	}
	added := frameworks.Missing(env.Paths, withNeeds(missing))
	if stuck := stillFaulty(env, added); len(stuck) > 0 {
		which := strings.Join(stuck, " and ")
		return nil, &ActionResult{
			OK:   false,
			Line: mod + " can't work yet.",
			Output: []string{
				mod + " needs " + which + ", which does not compile with this version of the game.",
				"PatchWire tried it before and there is no newer release yet, so nothing was installed. Your game is as it was.",
			},
		}
	}
	fr, err := a.InstallFrameworks(missing)
	if err != nil {
		return append(notes, "Its frameworks are not installed: "+err.Error()), nil
	}
	notes = append(notes, fr.Line)
	if !fr.OK {
		return append(notes, "Its frameworks are not installed yet: install them on the Frameworks screen."), nil
	}

	faulty, err := a.compileFaults()
	if err != nil {
		return notes, nil // the build could not run; the player's own build will say why
	}
	recs, _ := frameworks.Records(env.Paths)
	var broken []string
	for _, n := range added {
		f, _ := frameworks.Find(n)
		folder := strings.ToLower(f.PluginFolder())
		if folder == "" || !faulty[folder] {
			_ = frameworks.ClearFault(env.Paths, n)
			continue
		}
		_ = frameworks.MarkFault(env.Paths, n, recs[n].Version, time.Now())
		_, _ = a.RemoveFramework(n)
		broken = append(broken, f.Title+" "+recs[n].Version)
	}
	if len(broken) == 0 {
		return notes, nil
	}
	_, _ = a.compileFaults() // put the player's mods back in the game
	which := strings.Join(broken, " and ")
	return nil, &ActionResult{
		OK:   false,
		Line: mod + " can't work yet.",
		Output: []string{
			mod + " needs " + which + ", and that release does not compile with this version of the game yet.",
			"PatchWire took it out again and did not install " + mod + ". Your game is as it was.",
			"Try again after a new release comes out: PatchWire always installs the newest one.",
		},
	}
}

// stillFaulty lists, as "Title version", the frameworks in names whose
// newest release is the one that already failed to compile. A framework
// whose newest release cannot be read is tried again.
func stillFaulty(env FrameworkEnv, names []string) []string {
	faults := frameworks.Faults(env.Paths)
	var out []string
	for _, n := range names {
		fault, ok := faults[n]
		if !ok {
			continue
		}
		f, _ := frameworks.Find(n)
		rel, err := env.Source.Latest(f)
		if err != nil || strings.TrimPrefix(rel.Tag, "v") != fault.Version {
			continue
		}
		out = append(out, f.Title+" "+fault.Version)
	}
	return out
}

// compileFaults runs a build and returns the plugin folders, lower-cased,
// whose own scripts failed to compile.
func (a *App) compileFaults() (map[string]bool, error) {
	sess, err := a.begin()
	if err != nil {
		return nil, err
	}
	defer a.end()
	res, err := a.be.Build(sess)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, f := range res.FrameworkFaults {
		out[strings.ToLower(f.Plugin)] = true
	}
	return out, nil
}

// NexusUpdateAll installs the newer version of every downloaded mod that has
// one on Nexus, as the last update check found. Mods keep their on/off state.
func (a *App) NexusUpdateAll() (ActionResult, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return ActionResult{}, err
	}
	installed := nexus.InstalledFrom(cat)
	ups := a.updates(cat)
	out := ActionResult{OK: true, Output: []string{}}
	done := 0
	for _, m := range installed {
		if _, ok := ups[m.ID]; !ok {
			continue
		}
		r, err := a.NexusInstall(m.NexusID, 0)
		switch {
		case err != nil:
			out.OK = false
			out.Output = append(out.Output, m.Title+": "+err.Error())
		case !r.OK:
			out.OK = false
			out.Output = append(out.Output, m.Title+": "+strings.Join(append([]string{r.Line}, r.Output...), " "))
		default:
			done++
			out.Output = append(out.Output, r.Line)
		}
	}
	switch {
	case done == 0 && out.OK:
		out.Line = "Every mod is up to date."
	case out.OK:
		out.Line = fmt.Sprintf("Updated %d mods. Build to use them.", done)
	default:
		out.Line = fmt.Sprintf("Updated %d mods; some could not be updated.", done)
	}
	return out, nil
}

// TurnOnWithNeeds installs the frameworks mod id needs and the game lacks,
// checks that they compile (see addFrameworks), then turns the mod on. When
// a framework can't be added, the mod stays off and the result says why.
func (a *App) TurnOnWithNeeds(id string) (ActionResult, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return ActionResult{}, err
	}
	var m mods.Mod
	for _, c := range cat.Mods {
		if c.Name == id {
			m = c
		}
	}
	if m.Name == "" {
		return ActionResult{}, userError("There is no mod called '" + id + "'.")
	}
	notes, refused := a.addFrameworks(m.Title, m.Requires)
	if refused != nil {
		refused.Line = m.Title + " can't be turned on yet."
		for i, l := range refused.Output {
			l = strings.ReplaceAll(l, "did not install "+m.Title, "kept "+m.Title+" off")
			refused.Output[i] = strings.ReplaceAll(l, "so nothing was installed", "so nothing changed")
		}
		return *refused, nil
	}
	if err := a.SetEnabled(id, true); err != nil {
		return ActionResult{}, err
	}
	return ActionResult{OK: true, Line: "Turned on " + m.Title + ". Build to apply.", Output: notes}, nil
}
