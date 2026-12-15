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
// "installed", "will install" (a framework PatchWire adds), "missing" (another
// Nexus mod the player installs from its own page) or "outside" (not on Nexus).
type NexusNeed struct {
	nexus.Requirement
	State string `json:"state"`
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
	for _, r := range reqs {
		if r.OtherGame {
			continue
		}
		n := NexusNeed{Requirement: r}
		switch {
		case r.Framework != "" && present[r.Framework]:
			n.State = "installed"
		case r.Framework != "":
			n.State = "will install"
		case r.ModID == 0:
			n.State = "outside"
		case have[r.ModID].NexusID != 0:
			n.State = "installed"
		default:
			n.State = "missing"
		}
		d.Needs = append(d.Needs, n)
	}
	// Installed requirements last: what still needs doing comes first.
	sort.SliceStable(d.Needs, func(i, j int) bool { return d.Needs[i].State != "installed" && d.Needs[j].State == "installed" })
	return d, nil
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
func (a *App) NexusInstall(id, fileID int) (NexusInstallResult, error) {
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
	m, err := a.InstallDownload(path)
	if err != nil {
		return NexusInstallResult{}, err
	}
	res := NexusInstallResult{Mod: m.Slug, Enabled: m.Enabled, Update: rep.Verdict == importer.VerdictUpdate}
	verb := "Installed "
	if res.Update {
		verb = "Updated "
	}
	res.ActionResult = ActionResult{OK: true, Line: verb + rep.Name + ".", Output: []string{}}

	needed := append([]string(nil), rep.Requires...)
	for _, r := range reqs {
		if r.Framework != "" {
			needed = append(needed, r.Framework)
		}
	}
	if config.Host == config.Linux {
		if env, err := a.be.FrameworkEnv(); err == nil {
			if missing := frameworks.Missing(env.Paths, needed); len(missing) > 0 {
				fr, err := a.InstallFrameworks(missing)
				if err != nil {
					res.Output = append(res.Output, "The mod is installed, but its frameworks are not: "+err.Error())
				} else {
					res.Output = append(res.Output, fr.Line)
					if !fr.OK {
						res.Output = append(res.Output, "Its frameworks are not installed yet: install them on the Frameworks screen.")
					}
				}
			}
		}
	}
	return res, nil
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
