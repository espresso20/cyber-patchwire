package doctor

import (
	"errors"
	"fmt"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/importer"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// BisectSplit is the mods to enable for the next test: the first half,
// rounded up.
func BisectSplit(candidates []string) []string {
	return append([]string(nil), candidates[:(len(candidates)+1)/2]...)
}

// BisectNarrow returns the candidates left after a test. "bad" (the game
// crashed) keeps the tested mods; "good" (no crash) keeps the rest.
func BisectNarrow(candidates, tested []string, verdict string) ([]string, error) {
	switch verdict {
	case "bad":
		return append([]string(nil), tested...), nil
	case "good":
		var out []string
		for _, name := range candidates {
			if !contains(tested, name) {
				out = append(out, name)
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("verdict must be good or bad, not %q", verdict)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// strList reads a JSON array of strings from the state file. Anything else
// is empty.
func strList(v any) []string {
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// session returns the bisect record in state, or nil when there is none.
func session(st *state.State) map[string]any {
	s, ok := st.Data["bisect"].(map[string]any)
	if !ok || len(s) == 0 {
		return nil
	}
	return s
}

// saveSession writes the bisect record (nil clears it). It reloads state
// first, because build also writes state.
func saveSession(p config.Paths, sess map[string]any) error {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return err
	}
	if sess == nil {
		st.Data["bisect"] = nil
	} else {
		st.Data["bisect"] = sess
	}
	return st.Save(p.StateFile)
}

// setEnabledFlags sets the enabled flag of each named mod, writing mod.json
// only where the flag changes.
func setEnabledFlags(p config.Paths, wanted map[string]bool) error {
	cat, err := importer.Discover(p)
	if err != nil {
		return err
	}
	for _, m := range cat.Mods {
		want, ok := wanted[m.Name]
		if !ok || m.Enabled == want {
			continue
		}
		if m.Downloaded {
			if err := importer.New(p).SetEnabled(m.Name, want); err != nil {
				return err
			}
			continue
		}
		if _, err := mods.SetEnabled(p.ModsDir, m.Name, want); err != nil {
			return err
		}
	}
	return nil
}

func restoreOriginal(p config.Paths, original []string) error {
	cat, err := importer.Discover(p)
	if err != nil {
		return err
	}
	wanted := map[string]bool{}
	for _, m := range cat.Mods {
		wanted[m.Name] = contains(original, m.Name)
	}
	return setEnabledFlags(p, wanted)
}

// askVerdict asks for good, bad or quit. ok is false on quit.
func askVerdict(env Env) (verdict string, ok bool, err error) {
	for {
		answer, err := env.Input("Did the problem happen? [g]ood / [b]ad / [q]uit: ")
		if err != nil {
			return "", false, err
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "g", "good":
			return "good", true, nil
		case "b", "bad":
			return "bad", true, nil
		case "q", "quit":
			return "", false, nil
		}
		env.Notify("Enter g, b or q.")
	}
}

// Bisect finds the one mod that crashes the game by halving the enabled set.
// State persists between runs. abort restores the original set and clears it.
// The steps are the BisectBegin, BisectSetup and BisectVerdict functions the
// app calls too.
func Bisect(p config.Paths, env Env, abort bool) (int, error) {
	notify := env.Notify
	view, err := BisectStatus(p)
	if err != nil {
		return 0, err
	}

	if abort {
		if view == nil {
			notify("No bisect session in progress.")
			return 0, nil
		}
		if err := restoreOriginal(p, view.Original); err != nil {
			return 0, err
		}
		if err := BisectClear(p); err != nil {
			return 0, err
		}
		if err := actionlog.Record(p.ToolLog, "doctor bisect --abort", "ok", []string{p.ModsDir}); err != nil {
			return 0, err
		}
		notify("Bisect aborted. The original mod set is restored in mod.json. Run build to rebuild with it.")
		return 0, nil
	}

	if view == nil {
		v, err := BisectBegin(p, false)
		var tooFew *BisectTooFewError
		var updated *build.GameUpdatedError
		switch {
		case errors.As(err, &tooFew), errors.As(err, &updated):
			notify(err.Error())
			return 1, nil
		case err != nil:
			return 0, err
		}
		view = &v
		notify(fmt.Sprintf("Bisect started with %d enabled mods: %s", len(v.Original), strings.Join(v.Original, ", ")))
	}

	for {
		if view.Done {
			return finishBisect(p, env, *view)
		}
		if !view.Testing {
			v, err := BisectSetup(p)
			if err != nil {
				return 0, err
			}
			view = &v
			if view.Check {
				notify("Testing with every mod off.")
			} else {
				notify(fmt.Sprintf("Testing %d of %d candidate(s): %s", len(view.On), len(view.Candidates), strings.Join(view.On, ", ")))
			}
			res, err := build.Run(p, build.Options{Notify: notify, Compiler: env.compiler()})
			if err != nil {
				return 0, err
			}
			if res.Status == "failed" {
				notify("Build failed. Bisect is paused. Fix the mod errors, then run: patchwire doctor bisect")
				return 1, nil
			}
			notify("Launch the game (patchwire launch, or start Steam), play until the problem shows, then quit the game.")
		}

		verdict, ok, err := askVerdict(env)
		if err != nil {
			return 0, err
		}
		if !ok {
			notify("Paused. Continue with: patchwire doctor bisect. Stop with: patchwire doctor bisect --abort")
			return 0, nil
		}
		v, err := BisectVerdict(p, verdict)
		if err != nil {
			return 0, err
		}
		view = &v
	}
}

func finishBisect(p config.Paths, env Env, view BisectView) (int, error) {
	if err := restoreOriginal(p, view.Original); err != nil {
		return 0, err
	}
	if err := BisectClear(p); err != nil {
		return 0, err
	}
	result := "culprit " + view.Culprit
	if view.NotAMod {
		result = "not a mod"
	}
	if err := actionlog.Record(p.ToolLog, "doctor bisect", result, []string{p.ModsDir}); err != nil {
		return 0, err
	}
	if view.NotAMod {
		env.Notify("The problem happens with every mod off, so it is probably not a mod. Try verifying the game files in Steam.")
	} else {
		env.Notify("Culprit: " + view.Culprit)
	}
	env.Notify("The original mod set is restored in mod.json. Run build to rebuild with it.")
	return 0, nil
}

// BisectRestoreNames switches the mods back so exactly the named ones are on.
func BisectRestoreNames(p config.Paths, original []string) error { return restoreOriginal(p, original) }
