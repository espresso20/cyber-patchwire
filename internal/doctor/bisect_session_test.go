package doctor

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

func modNames(n int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, fmt.Sprintf("m%d", i))
	}
	return out
}

// play runs a whole search against a pretend game. broken says whether the
// problem shows for the mods that are on. It returns the final view and the
// number of rounds taken.
func play(t *testing.T, g *testGame, verify bool, broken func(on []string) bool) (BisectView, int) {
	t.Helper()
	view, err := BisectBegin(g.p, verify)
	if err != nil {
		t.Fatal(err)
	}
	rounds := 0
	for !view.Done {
		view, err = BisectSetup(g.p)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := strings.Join(g.enabledNames(), ","), strings.Join(view.On, ","); got != want {
			t.Fatalf("enabled %q, round says %q", got, want)
		}
		if rounds+1 > view.Total {
			t.Fatalf("round %d is past the promised total %d", rounds+1, view.Total)
		}
		verdict := "good"
		if broken(g.enabledNames()) {
			verdict = "bad"
		}
		view, err = BisectVerdict(g.p, verdict)
		if err != nil {
			t.Fatal(err)
		}
		rounds++
	}
	return view, rounds
}

func TestBisectSessionFindsEveryCulprit(t *testing.T) {
	for _, n := range []int{2, 5, 8} {
		for culprit := 0; culprit < n; culprit++ {
			t.Run(fmt.Sprintf("%dmods-culprit%d", n, culprit), func(t *testing.T) {
				g := newTestGame(t)
				names := modNames(n)
				for _, name := range names {
					g.addMod(name, true)
				}
				bad := names[culprit]
				view, rounds := play(t, g, false, func(on []string) bool { return contains(on, bad) })
				if view.Culprit != bad || view.NotAMod {
					t.Fatalf("culprit %q, not a mod %v; want %s", view.Culprit, view.NotAMod, bad)
				}
				if rounds > BisectRounds(n) {
					t.Errorf("%d rounds for %d mods, at most %d", rounds, n, BisectRounds(n))
				}
			})
		}
	}
}

func TestBisectSessionWithTheCheckRound(t *testing.T) {
	g := newTestGame(t)
	names := modNames(5)
	for _, name := range names {
		g.addMod(name, true)
	}
	view, rounds := play(t, g, true, func(on []string) bool { return contains(on, "m3") })
	if view.Culprit != "m3" || rounds > BisectRounds(5)+1 {
		t.Fatalf("culprit %q after %d rounds", view.Culprit, rounds)
	}
}

func TestBisectSessionAllOffStillBroken(t *testing.T) {
	g := newTestGame(t)
	for _, name := range modNames(4) {
		g.addMod(name, true)
	}
	// The problem is there whatever is on, so the search lands on a mod and the
	// last round, with every mod off, shows it is not one.
	view, _ := play(t, g, true, func([]string) bool { return true })
	if !view.NotAMod || view.Culprit != "" {
		t.Fatalf("view = %+v", view)
	}
}

func TestBisectSessionOneModIsRefused(t *testing.T) {
	g := newTestGame(t)
	g.addMod("a", true)
	g.addMod("b", false)
	var tooFew *BisectTooFewError
	if _, err := BisectBegin(g.p, false); !errors.As(err, &tooFew) || tooFew.Enabled != 1 {
		t.Fatalf("err = %v", err)
	}
	if v, _ := BisectStatus(g.p); v != nil {
		t.Error("a session was written")
	}
}

func TestBisectSessionSavesAndClearsTheOriginal(t *testing.T) {
	g := newTestGame(t)
	for _, name := range modNames(3) {
		g.addMod(name, true)
	}
	if _, err := BisectBegin(g.p, false); err != nil {
		t.Fatal(err)
	}
	orig, err := profiles.BisectOriginal(g.p)
	if err != nil || orig == nil || len(orig.Mods) != 3 {
		t.Fatalf("original = %+v, %v", orig, err)
	}
	if list, _ := profiles.ForPaths(g.p).List(); len(list) != 0 {
		t.Errorf("the reserved profile is listed: %+v", list)
	}
	if _, err := BisectBegin(g.p, false); !errors.Is(err, ErrBisectActive) {
		t.Errorf("second begin: %v", err)
	}
	if err := BisectClear(g.p); err != nil {
		t.Fatal(err)
	}
	if orig, _ := profiles.BisectOriginal(g.p); orig != nil {
		t.Error("the saved setup is still there")
	}
}

func TestBisectSessionSurvivesAReload(t *testing.T) {
	g := newTestGame(t)
	for _, name := range modNames(4) {
		g.addMod(name, true)
	}
	if _, err := BisectBegin(g.p, true); err != nil {
		t.Fatal(err)
	}
	if _, err := BisectSetup(g.p); err != nil {
		t.Fatal(err)
	}
	// Everything the next run knows comes from the state file.
	v, err := BisectStatus(g.p)
	if err != nil || v == nil || !v.Testing || v.Round != 1 || strings.Join(v.On, ",") != "m0,m1" || v.Total != 3 {
		t.Fatalf("view = %+v, %v", v, err)
	}
	again, err := BisectSetup(g.p)
	if err != nil || strings.Join(again.On, ",") != "m0,m1" {
		t.Fatalf("setup again = %+v, %v", again, err)
	}
}

func TestBisectSessionBlockedByAGameUpdate(t *testing.T) {
	g := newTestGame(t)
	for _, name := range modNames(3) {
		g.addMod(name, true)
	}
	st, _ := state.Load(g.p.StateFile)
	st.SetGameUpdate(&state.GameUpdate{Old: "2.4.0", New: "2.5.0"})
	if err := st.Save(g.p.StateFile); err != nil {
		t.Fatal(err)
	}
	var ge *build.GameUpdatedError
	if _, err := BisectBegin(g.p, false); !errors.As(err, &ge) {
		t.Fatalf("err = %v", err)
	}
	if v, _ := BisectStatus(g.p); v != nil {
		t.Error("a session was written")
	}
}

func TestBisectCLIAndSessionShareState(t *testing.T) {
	g := newTestGame(t)
	for _, name := range modNames(4) {
		g.addMod(name, true)
	}
	// The app starts and sets up round 1; the terminal answers it and carries on.
	if _, err := BisectBegin(g.p, false); err != nil {
		t.Fatal(err)
	}
	if _, err := BisectSetup(g.p); err != nil {
		t.Fatal(err)
	}
	env, lines, _, _ := g.env("b", "g")
	if code, err := Bisect(g.p, env, false); err != nil || code != 0 {
		t.Fatalf("code %d, err %v, lines %q", code, err, *lines)
	}
	if !contains(*lines, "Culprit: m1") {
		t.Errorf("lines = %q", *lines)
	}
	if got := strings.Join(g.enabledNames(), ","); got != "m0,m1,m2,m3" {
		t.Errorf("enabled = %s", got)
	}
}
