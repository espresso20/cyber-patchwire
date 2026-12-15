package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/keychain"
	"github.com/espresso20/cyber-patchwire/internal/nexus"
	"github.com/espresso20/cyber-patchwire/internal/saves"
	"github.com/espresso20/cyber-patchwire/internal/storage"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

var errNoKeychain = errors.New("the Keychain is not available here")

// nexusSvc is the Nexus service over a.Keys. With no Keys it refuses, so a
// test that forgets to set one cannot reach the real Keychain.
func (a *App) nexusSvc() (*nexus.Service, error) {
	if a.Keys == nil {
		return nil, errNoKeychain
	}
	svc := nexus.NewService(a.Paths, a.Keys, version.Version)
	svc.Client.Base = a.NexusBase
	return svc, nil
}

func (a *App) nexusCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "nexus",
		Short: "find, install and update Nexus mods, and store your Nexus key",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return a.nexusStatus() },
	}
	key := &cobra.Command{
		Use:   "key",
		Short: "store or remove your Nexus personal API key in " + keychain.Where(),
		Args:  cobra.NoArgs,
	}
	key.AddCommand(
		&cobra.Command{
			Use:   "set",
			Short: "read a key from standard input, check it with Nexus Mods and store it",
			Long: "Reads the key from standard input without showing it, so it never appears on a command line. " +
				"The key is checked with Nexus Mods and stored in " + keychain.Where() + " only when Nexus accepts it.",
			Args: cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error { return a.nexusKeySet() },
		},
		&cobra.Command{
			Use:   "remove",
			Short: "delete the stored key",
			Args:  cobra.NoArgs,
			RunE: func(*cobra.Command, []string) error {
				svc, err := a.nexusSvc()
				if err != nil {
					return err
				}
				if err := svc.RemoveKey(); err != nil {
					return err
				}
				a.say("The Nexus key is removed from " + keychain.Where() + ".")
				return nil
			},
		},
	)
	c.AddCommand(key, a.nexusCheckCmd(), a.nexusSearchCmd(), a.nexusBrowseCmd(), a.nexusInstallCmd(), &cobra.Command{
		Use:   "status",
		Short: "say whether a key is stored and when mods were last checked",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return a.nexusStatus() },
	})
	return c
}

func (a *App) nexusCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check <id|link>",
		Short: "say which files of a Nexus mod would install on the Mac game, without downloading",
		Long: "Reads the mod's file list from Nexus Mods (needs a stored key) and judges each file with the same rules as `patchwire add`. " +
			"Nothing is downloaded. A script that needs Codeware or Mod Settings is only noticed when the file is added.",
		Example: "  patchwire nexus check 12507\n  patchwire nexus check https://www.nexusmods.com/cyberpunk2077/mods/12507",
		Args:    cobra.ExactArgs(1),
		RunE:    func(_ *cobra.Command, args []string) error { return a.nexusCheck(args[0]) },
	}
}

func (a *App) nexusCheck(ref string) error {
	svc, err := a.nexusSvc()
	if err != nil {
		return err
	}
	res, err := svc.CheckMod(context.Background(), ref)
	if err != nil {
		return err
	}
	a.say(res.Name)
	for _, f := range res.Files {
		label := f.Name
		if f.Version != "" {
			label += " " + f.Version
		}
		switch f.State {
		case nexus.StateWorks:
			a.say(label + ": works")
		default:
			a.say(label + ": " + f.State + ": " + strings.Join(f.Reasons, " "))
		}
	}
	if len(res.Files) == 0 {
		a.say("No current files on this mod.")
	}
	if res.Hidden > 0 {
		a.say(fmt.Sprintf("%d more files not checked. See %s", res.Hidden, res.URL))
	}
	return nil
}

// readSecret reads one line without echo from a terminal, or plain from a pipe.
func (a *App) readSecret() (string, error) {
	in := a.Stdin
	if in == nil {
		in = os.Stdin
	}
	if term.IsTerminal(int(in.Fd())) {
		_, _ = fmt.Fprint(a.Err, "Nexus personal API key (input is hidden): ")
		b, err := term.ReadPassword(int(in.Fd()))
		_, _ = fmt.Fprintln(a.Err)
		return string(b), err
	}
	line, err := a.In.ReadString('\n')
	if err != nil && line == "" {
		return "", errors.New("no key was given on standard input")
	}
	return strings.TrimSpace(line), nil
}

func (a *App) nexusKeySet() error {
	svc, err := a.nexusSvc()
	if err != nil {
		return err
	}
	key, err := a.readSecret()
	if err != nil {
		return err
	}
	acct, err := svc.SaveKey(context.Background(), key)
	if err != nil {
		return err
	}
	a.say("Signed in as " + acct.Name + " · " + accountKind(acct))
	a.say("The key is stored in " + keychain.Where() + ". It is only sent to Nexus Mods.")
	return nil
}

func accountKind(a nexus.Account) string {
	if a.Premium {
		return "Premium"
	}
	return "Free"
}

func (a *App) nexusStatus() error {
	svc, err := a.nexusSvc()
	if err != nil {
		return err
	}
	st := svc.Status()
	switch {
	case st.KeyError != "":
		a.say("Key: could not read " + keychain.Where() + " (" + st.KeyError + ")")
	case !st.HasKey:
		a.say("Key: none stored. Add one with: patchwire nexus key set")
	case st.Account != nil:
		a.say("Key: stored. Signed in as " + st.Account.Name + " · " + accountKind(*st.Account))
	default:
		a.say("Key: stored")
	}
	a.say("Update checks: " + map[bool]string{true: "on, once a day", false: "off"}[a.Paths.NexusAutoCheck])
	if st.LastChecked.IsZero() {
		a.say("Last checked: never")
	} else {
		a.say("Last checked: " + st.LastChecked.Local().Format("2006-01-02 15:04"))
	}
	return nil
}

func (a *App) updatesCmd() *cobra.Command {
	var check bool
	c := &cobra.Command{
		Use:   "updates",
		Short: "list downloaded mods that have a newer version on Nexus Mods",
		Long: "Lists what the last check found. With --check, asks Nexus Mods first (needs a stored key). " +
			"To update a mod, download the new version into your mods folder and add it again.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return a.modsUpdates(check) },
	}
	c.Flags().BoolVar(&check, "check", false, "ask Nexus Mods now")
	return c
}

func (a *App) modsUpdates(check bool) error {
	svc, err := a.nexusSvc()
	if err != nil {
		return err
	}
	cat, err := importer.Discover(a.Paths)
	if err != nil {
		return err
	}
	installed := nexus.InstalledFrom(cat)
	if !svc.Status().HasKey {
		if check {
			return errors.New("no Nexus key is stored. Add one with: patchwire nexus key set")
		}
		a.say("No Nexus key is stored, so no update checks run. Add one with: patchwire nexus key set")
		return nil
	}
	if check {
		res, err := svc.Check(context.Background(), installed)
		if err != nil {
			return err
		}
		a.say(fmt.Sprintf("Checked %d of %d mods.", res.Checked, len(installed)))
		if res.Failed > 0 {
			a.say(fmt.Sprintf("%d could not be checked.", res.Failed))
		}
		if res.Stopped != "" {
			a.say(res.Stopped)
		}
	}
	ups := svc.Updates(installed)
	if len(ups) == 0 {
		a.say("No updates found.")
		return nil
	}
	for _, m := range installed {
		if u, ok := ups[m.ID]; ok {
			a.say(fmt.Sprintf("%s: installed %s, Nexus has %s. https://www.nexusmods.com/%s/mods/%d?tab=files", m.Title, orUnknown(m.Version), u.Version, nexus.Game, m.NexusID))
		}
	}
	a.say("Download the new version into your mods folder, then add it with: patchwire add")
	return nil
}

func orUnknown(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}

func (a *App) storageCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "storage",
		Short: "show how much disk PatchWire uses",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			for _, it := range storage.Report(a.Paths) {
				size := saves.FormatBytes(it.Bytes)
				if !it.Exists {
					size = "none yet"
				}
				a.say(fmt.Sprintf("%-16s %10s  %s", it.Title, size, saves.Tilde(it.Dir)))
			}
			plan := storage.OldBuildLogs(a.Paths, time.Now(), storage.LogAge)
			if len(plan.Paths) > 0 {
				a.say(fmt.Sprintf("%d build logs older than 30 days could be deleted in the app (Settings), freeing %s.", len(plan.Paths), saves.FormatBytes(plan.Bytes)))
			}
			return nil
		},
	}
}
