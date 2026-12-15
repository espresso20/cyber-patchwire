package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/nexus"
)

func (a *App) nexusSearchCmd() *cobra.Command {
	var sortBy string
	var limit int
	var adult bool
	c := &cobra.Command{
		Use:   "search <words>",
		Short: "find Nexus mods whose name holds every word",
		Long: "Searches Nexus Mods by mod name. Every word must appear (\"filter\" also finds \"Filters\"). " +
			"Sort by relevance (default), endorsements, downloads, updated or new. Install one with: patchwire nexus install <id>",
		Example: "  patchwire nexus search stash\n  patchwire nexus search vehicle handling --sort endorsements",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.nexusSearch(strings.Join(args, " "), sortBy, limit, adult)
		},
	}
	c.Flags().StringVar(&sortBy, "sort", "relevance", "relevance, endorsements, downloads, updated or new")
	c.Flags().IntVar(&limit, "limit", 15, "how many mods to show, at most 50")
	c.Flags().BoolVar(&adult, "adult", false, "include mods marked as adult content")
	return c
}

func (a *App) nexusBrowseCmd() *cobra.Command {
	var limit int
	var adult bool
	c := &cobra.Command{
		Use:   "browse [trending|popular|latest|updated]",
		Short: "list popular, newly added or recently updated Nexus mods",
		Long: "Lists Nexus mods: trending (default; the most endorsed of the last 30 days), popular (the most endorsed ever), " +
			"latest (newest first) or updated (most recently updated first). Frameworks PatchWire installs itself are left out.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			list := "trending"
			if len(args) == 1 {
				list = args[0]
			}
			return a.nexusBrowse(list, limit, adult)
		},
	}
	c.Flags().IntVar(&limit, "limit", 15, "how many mods to show")
	c.Flags().BoolVar(&adult, "adult", false, "include mods marked as adult content")
	return c
}

func (a *App) nexusInstallCmd() *cobra.Command {
	var fileID int
	var yes bool
	c := &cobra.Command{
		Use:   "install <id|link>",
		Short: "download a Nexus mod and install it, with the frameworks it needs (Premium)",
		Long: "Downloads the mod's main file from Nexus Mods (or the one --file names), checks it against the size and " +
			"checksum Nexus publishes, and installs it like patchwire add. Frameworks it needs are installed from GitHub. " +
			"Other mods it needs are listed, not installed. Downloads through the API need a Premium account. " +
			"The mod reaches the game on the next build.",
		Example: "  patchwire nexus install 5298\n  patchwire nexus install https://www.nexusmods.com/cyberpunk2077/mods/5298 --file 123456",
		Args:    cobra.ExactArgs(1),
		RunE:    func(_ *cobra.Command, args []string) error { return a.nexusInstall(args[0], fileID, yes) },
	}
	c.Flags().IntVar(&fileID, "file", 0, "the Nexus file id to install, when a mod has several")
	c.Flags().BoolVar(&yes, "yes", false, "install without asking")
	return c
}

func (a *App) nexusSearch(query, sortBy string, limit int, adult bool) error {
	svc, err := a.nexusSvc()
	if err != nil {
		return err
	}
	field, ok := nexus.Sorts[sortBy]
	if !ok {
		return fmt.Errorf("can't sort by %q. Use relevance, endorsements, downloads, updated or new", sortBy)
	}
	mods, total, err := svc.Client.Search(context.Background(), query, field, nexus.MaxSearchResults)
	if err != nil {
		return err
	}
	shown := a.printMods(mods, limit, adult)
	if shown == 0 {
		a.say("No mods found with every word of \"" + query + "\" in their name.")
		return nil
	}
	if total > shown {
		a.say(fmt.Sprintf("Showing %d of %d. Add words to narrow it down, or use --limit.", shown, total))
	}
	a.say("Install one with: patchwire nexus install <id>")
	return nil
}

func (a *App) nexusBrowse(list string, limit int, adult bool) error {
	svc, err := a.nexusSvc()
	if err != nil {
		return err
	}
	mods, err := svc.Browse(context.Background(), list)
	if errors.Is(err, nexus.ErrNoKey) {
		return errors.New("browsing needs a Nexus key. Add one with: patchwire nexus key set")
	}
	if err != nil {
		return err
	}
	var rest []nexus.ModSummary
	for _, m := range mods {
		if m.Framework == "" {
			rest = append(rest, m)
		}
	}
	if a.printMods(rest, limit, adult) == 0 {
		a.say("Nothing to show.")
		return nil
	}
	a.say("Install one with: patchwire nexus install <id>")
	return nil
}

// printMods prints up to limit mods, two lines each, and returns how many it
// printed. Adult mods are skipped unless adult is set.
func (a *App) printMods(mods []nexus.ModSummary, limit int, adult bool) int {
	if limit <= 0 {
		limit = 15
	}
	n := 0
	for _, m := range mods {
		if n == limit {
			break
		}
		if m.Adult && !adult {
			continue
		}
		facts := []string{compact(m.Endorsements) + " endorsements"}
		if !m.Updated.IsZero() {
			facts = append(facts, "updated "+m.Updated.Format("2006-01-02"))
		}
		if m.Category != "" {
			facts = append(facts, m.Category)
		}
		if m.Framework != "" {
			facts = append(facts, "framework: install with patchwire frameworks install "+m.Framework)
		}
		a.say(fmt.Sprintf("%7d  %s  (%s)", m.ID, m.Name, strings.Join(facts, " · ")))
		if m.Summary != "" {
			a.say("         " + clip(m.Summary, 110))
		}
		n++
	}
	return n
}

func (a *App) nexusInstall(ref string, fileID int, yes bool) error {
	svc, err := a.nexusSvc()
	if err != nil {
		return err
	}
	id, err := nexus.ParseModRef(ref)
	if err != nil {
		return err
	}
	if fw, ok := nexus.Frameworks[id]; ok {
		return fmt.Errorf("that is a framework. PatchWire installs it from GitHub: patchwire frameworks install %s", fw)
	}
	ctx := context.Background()
	info, files, err := svc.ModFiles(ctx, id)
	if errors.Is(err, nexus.ErrNoKey) {
		return errors.New("installing from Nexus needs a key. Add one with: patchwire nexus key set")
	}
	if err != nil {
		return err
	}
	file, err := nexus.PickFile(files, fileID)
	var choice *nexus.ChoiceError
	if errors.As(err, &choice) {
		a.say(info.Name + " has several files:")
		for _, f := range choice.Files {
			a.say(fmt.Sprintf("  --file %d  %s %s (%s, %s)", f.ID, f.Name, f.Version, strings.ToLower(f.Category), humanSize(f.SizeKB*1024)))
		}
		return err
	}
	if err != nil {
		return err
	}

	// What the mod's page says it needs. A failure here is not fatal: the
	// import report still names the frameworks the files need.
	reqs, rerr := svc.Client.Requirements(ctx, id)
	if rerr != nil {
		a.say("WARN could not read what this mod needs from Nexus: " + rerr.Error())
	}
	a.say(fmt.Sprintf("Downloading %s: %s %s (%s)", info.Name, file.Name, file.Version, humanSize(fileSize(file))))
	dir := filepath.Join(a.Paths.Repo, "staging", "nexus")
	path, err := svc.Download(ctx, id, file, dir)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(path) }()
	if file.SHA256 != "" {
		a.say("Checksum OK")
	}

	im := importer.New(a.Paths)
	rep, err := im.Inspect(path)
	if err != nil {
		return err
	}
	a.printReport(rep)
	switch rep.Verdict {
	case importer.VerdictRefused:
		return &exitError{code: 1}
	case importer.VerdictInstalled:
		return nil
	case importer.VerdictOK, importer.VerdictUpdate:
	}

	needed := append([]string(nil), rep.Requires...)
	var others []nexus.Requirement
	for _, r := range reqs {
		switch {
		case r.Framework != "":
			needed = append(needed, r.Framework)
		case !r.OtherGame:
			others = append(others, r)
		}
	}
	missing := frameworks.Missing(a.Paths, needed)
	a.sayOtherRequirements(others)

	question := fmt.Sprintf("Install %s? [y/N] ", rep.Name)
	if len(missing) > 0 {
		question = fmt.Sprintf("Install %s, and %s from GitHub? [y/N] ", rep.Name, strings.Join(frameworkTitles(missing), ", "))
	}
	if !yes && !a.confirm(question) {
		a.say("Cancelled. Nothing was installed.")
		return nil
	}
	m, err := im.Install(path)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		src := a.frameworkSource()
		for _, n := range missing {
			f, _ := frameworks.Find(n)
			if _, err := frameworks.Install(a.Paths, f, src, a.say); err != nil {
				return fmt.Errorf("%s is installed, but %s failed: %w", m.Slug, f.Title, err)
			}
		}
		a.fixLoaders()
	}
	state := "on"
	if !m.Enabled {
		state = "off; turn it on with patchwire mods enable " + m.Slug
	}
	a.say(fmt.Sprintf("Slotted in. '%s' is installed (%s). It reaches the game on the next build: run patchwire build.", m.Slug, state))
	return nil
}

// sayOtherRequirements lists the non-framework mods a mod needs, and which of
// them are already installed.
func (a *App) sayOtherRequirements(reqs []nexus.Requirement) {
	if len(reqs) == 0 {
		return
	}
	have := map[int]bool{}
	if cat, err := importer.Discover(a.Paths); err == nil {
		for _, m := range nexus.InstalledFrom(cat) {
			have[m.NexusID] = true
		}
	}
	sort.SliceStable(reqs, func(i, j int) bool { return have[reqs[i].ModID] && !have[reqs[j].ModID] })
	a.say("Its Nexus page says it also needs:")
	for _, r := range reqs {
		line := "  " + r.Name
		switch {
		case r.ModID == 0 && r.URL != "":
			line += " (outside Nexus: " + r.URL + ")"
		case have[r.ModID]:
			line += " (installed)"
		default:
			line += fmt.Sprintf(" (not installed: patchwire nexus install %d)", r.ModID)
		}
		if r.Notes != "" {
			line += ": " + clip(r.Notes, 80)
		}
		a.say(line)
	}
}

func frameworkTitles(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		f, _ := frameworks.Find(n)
		out[i] = f.Title
	}
	return out
}

func fileSize(f nexus.File) int64 {
	if f.SizeBytes > 0 {
		return f.SizeBytes
	}
	return f.SizeKB * 1024
}

// compact writes n as 950, 8.3k or 1.2M.
func compact(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

// clip cuts s to at most n characters, at a word where it can.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return cut + "…"
}
