package doctor

import (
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
func Bisect(p config.Paths, env Env, abort bool) (int, error) {
	st, err := state.Load(p.StateFile)
	if err != nil {
		return 0, err
	}
	sess := session(st)
	notify := env.Notify

	if abort {
		if sess == nil {
			notify("No bisect session in progress.")
			return 0, nil
		}
		if err := restoreOriginal(p, strList(sess["original"])); err != nil {
			return 0, err
		}
		if err := saveSession(p, nil); err != nil {
			return 0, err
		}
		if err := actionlog.Record(p.ToolLog, "doctor bisect --abort", "ok", []string{p.ModsDir}); err != nil {
			return 0, err
		}
		notify("Bisect aborted. The original mod set is restored in mod.json. Run build to rebuild with it.")
		return 0, nil
	}

	if sess == nil {
		cat, err := importer.Discover(p)
		if err != nil {
			return 0, err
		}
		var enabled []string
		for _, m := range cat.Enabled() {
			enabled = append(enabled, m.Name)
		}
		if len(enabled) < 2 {
			notify(fmt.Sprintf("Bisect needs at least 2 enabled mods. Enabled now: %d.", len(enabled)))
			return 1, nil
		}
		sess = map[string]any{
			"original":   enabled,
			"candidates": enabled,
			"tested":     nil,
			"started":    actionlog.Now(),
		}
		if err := saveSession(p, sess); err != nil {
			return 0, err
		}
		notify(fmt.Sprintf("Bisect started with %d enabled mods: %s", len(enabled), strings.Join(enabled, ", ")))
	}

	for {
		candidates := strList(sess["candidates"])
		if len(candidates) == 1 {
			culprit := candidates[0]
			if err := restoreOriginal(p, strList(sess["original"])); err != nil {
				return 0, err
			}
			if err := saveSession(p, nil); err != nil {
				return 0, err
			}
			if err := actionlog.Record(p.ToolLog, "doctor bisect", "culprit "+culprit, []string{p.ModsDir}); err != nil {
				return 0, err
			}
			notify("Culprit: " + culprit)
			notify("The original mod set is restored in mod.json. Run build to rebuild with it.")
			return 0, nil
		}

		if sess["tested"] == nil {
			tested := BisectSplit(candidates)
			sess["tested"] = tested
			if err := saveSession(p, sess); err != nil {
				return 0, err
			}
			wanted := map[string]bool{}
			for _, name := range strList(sess["original"]) {
				wanted[name] = contains(tested, name)
			}
			if err := setEnabledFlags(p, wanted); err != nil {
				return 0, err
			}
			notify(fmt.Sprintf("Testing %d of %d candidate(s): %s", len(tested), len(candidates), strings.Join(tested, ", ")))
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
		narrowed, err := BisectNarrow(candidates, strList(sess["tested"]), verdict)
		if err != nil {
			return 0, err
		}
		sess["candidates"] = narrowed
		sess["tested"] = nil
		if err := saveSession(p, sess); err != nil {
			return 0, err
		}
	}
}
