package cli

import (
	"context"
	"errors"
	"time"

	"github.com/spf13/cobra"

	"github.com/espresso20/cyber-patchwire/internal/selfupdate"
	"github.com/espresso20/cyber-patchwire/internal/version"
)

func (a *App) versionCmd() *cobra.Command {
	var check bool
	c := &cobra.Command{
		Use:   "version",
		Short: "show the PatchWire version, and with --check the latest release",
		Long: "Shows the version this PatchWire was built as. With --check it asks GitHub for the latest release, " +
			"which sends one request to api.github.com and nothing else. The command line never installs an update: " +
			"it prints the release page so you can download the new version yourself.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return a.versionRun(check) },
	}
	c.Flags().BoolVar(&check, "check", false, "ask GitHub for the latest release")
	return c
}

func (a *App) versionRun(check bool) error {
	cur := version.Version
	dev := version.IsDev()
	if dev {
		a.say("PatchWire " + cur + " (development build)")
	} else {
		a.say("PatchWire " + cur)
	}
	if !check {
		return nil
	}
	if dev {
		a.say("Development build: updates are off.")
		return nil
	}
	svc := selfupdate.NewService(a.Paths, cur)
	svc.Base = a.SelfUpdateBase
	svc.Insecure = a.SelfUpdateBase != ""
	ctx, cancel := context.WithTimeout(context.Background(), 2*selfupdate.RequestTimeout)
	defer cancel()
	st, err := svc.Check(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		return errors.New("could not check for a new version: " + err.Error())
	}
	switch {
	case st.Available:
		line := "Latest: " + st.Version
		if t, err := time.Parse(time.RFC3339, st.Published); err == nil {
			line += " (released " + t.Format("2006-01-02") + ")"
		}
		a.say(line)
		a.say("Release page: " + st.ReleaseURL)
		a.say("This command does not update PatchWire. Download the new version from that page, or update from Settings in the app.")
	case st.NoInfo:
		a.say("GitHub has no release information for PatchWire yet.")
	default:
		a.say("You have the latest version.")
	}
	return nil
}
