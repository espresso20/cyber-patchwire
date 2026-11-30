package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/profiles"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// bisectApp is an app with n mods that are all on, named m0, m1 and so on.
func bisectApp(t *testing.T, n int) (*App, repo, *fake) {
	t.Helper()
	a, r, f := newApp(t)
	f.buildRes = build.Result{Status: "ok"}
	if err := a.SetEnabled("gig_money", false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("m%d", i)
		dir := filepath.Join(r.p.ModsDir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".reds"), []byte("// "+name), 0o644); err != nil {
			t.Fatal(err)
		}
		body := `{"description": "mod ` + name + `", "title": "Mod ` + name + `", "enabled": true}`
		if err := os.WriteFile(filepath.Join(dir, "mod.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return a, r, f
}

func onNow(t *testing.T, a *App) string {
	t.Helper()
	list, err := a.ListMods()
	if err != nil {
		t.Fatal(err)
	}
	var on []string
	for _, m := range list {
		if m.Enabled {
			on = append(on, m.ID)
		}
	}
	return strings.Join(on, ",")
}

func ids(mods []BisectMod) string {
	var out []string
	for _, m := range mods {
		out = append(out, m.ID)
	}
	return strings.Join(out, ",")
}

// answerFor says what a player would answer for the mods that are on, when the
// problem comes from culprit ("" means it comes from nothing a mod does).
func answerFor(on []string, culprit string, always bool) string {
	if always {
		return "broken"
	}
	for _, id := range on {
		if id == culprit {
			return "broken"
		}
	}
	return "works"
}

func TestBisectFullRunFindsTheModInEveryPosition(t *testing.T) {
	for _, n := range []int{2, 5, 8} {
		for pos := 0; pos < n; pos++ {
			t.Run(fmt.Sprintf("%dmods-culprit%d", n, pos), func(t *testing.T) {
				a, r, _ := bisectApp(t, n)
				r.recordBuild(t)
				want := onNow(t, a)
				culprit := fmt.Sprintf("m%d", pos)

				info, err := a.BisectStart()
				if err != nil || info.State != "round" || info.Round != 1 || info.Error != "" {
					t.Fatalf("start: %+v %v", info, err)
				}
				if info.Enabled != n {
					t.Errorf("enabled = %d", info.Enabled)
				}
				rounds := 1
				for info.State == "round" {
					if got := onNow(t, a); got != ids(info.On) {
						t.Fatalf("mods on %q, card says %q", got, ids(info.On))
					}
					if info.AllOff && len(info.On) != 0 {
						t.Fatalf("the check round has mods on: %+v", info)
					}
					if info.Round > info.Total {
						t.Fatalf("round %d of %d", info.Round, info.Total)
					}
					info, err = a.BisectAnswer(answerFor(strings.Split(onNow(t, a), ","), culprit, false))
					if err != nil {
						t.Fatal(err)
					}
					rounds++
				}
				if info.State != "result" || info.Culprit.ID != culprit || info.NotAMod || info.Culprit.Title != "Mod "+culprit {
					t.Fatalf("result: %+v", info)
				}
				if rounds > doctor.BisectRounds(n)+2 {
					t.Errorf("%d rounds for %d mods", rounds, n)
				}

				// The first choice: switch the culprit off and restore the rest.
				after, err := a.BisectRestore(true)
				if err != nil || after.State != "start" || !strings.Contains(after.Notice, "Mod "+culprit+" is switched off") {
					t.Fatalf("restore: %+v %v", after, err)
				}
				var rest []string
				for _, s := range strings.Split(want, ",") {
					if s != culprit {
						rest = append(rest, s)
					}
				}
				if got := onNow(t, a); got != strings.Join(rest, ",") {
					t.Fatalf("after restore %q, want %q", got, strings.Join(rest, ","))
				}
				if st, _ := a.Status(); st.BuildState != BuildPending {
					t.Errorf("build state = %v, want pending", st.BuildState)
				}
				if v, _ := a.be.BisectStatus(); v != nil {
					t.Error("the search is still recorded")
				}
				if o, _ := profiles.BisectOriginal(r.p); o != nil {
					t.Error("the saved setup is still there")
				}
			})
		}
	}
}

func TestBisectOneModCannotStart(t *testing.T) {
	a, _, _ := bisectApp(t, 1)
	info, err := a.BisectStatus()
	if err != nil || info.State != "start" || !strings.Contains(info.Blocked, "at least 2 mods") || info.Enabled != 1 {
		t.Fatalf("%+v %v", info, err)
	}
	if _, err := a.BisectStart(); err == nil || !strings.Contains(err.Error(), "at least 2") {
		t.Fatalf("start: %v", err)
	}
}

func TestBisectRestoreEverythingAsItWas(t *testing.T) {
	a, r, _ := bisectApp(t, 4)
	r.recordBuild(t)
	want := onNow(t, a)
	if _, err := a.SetValue("gig_money", "multiplier", 4.0); err != nil {
		t.Fatal(err)
	}
	if _, err := a.BisectStart(); err != nil {
		t.Fatal(err)
	}
	// A settings change in the middle is undone too.
	_, _ = a.SetValue("gig_money", "multiplier", 9.0)
	mustAnswer(t, a, "broken")
	mustAnswer(t, a, "works")
	info := mustAnswer(t, a, "works") // the last round has every mod off
	if info.State != "result" {
		t.Fatalf("%+v", info)
	}
	after, err := a.BisectRestore(false)
	if err != nil || !strings.Contains(after.Notice, "back as they were") {
		t.Fatalf("%+v %v", after, err)
	}
	if got := onNow(t, a); got != want {
		t.Fatalf("on %q, want %q", got, want)
	}
	list, _ := a.ListMods()
	if list[0].Values["multiplier"] != 4.0 {
		t.Fatalf("multiplier = %v", list[0].Values["multiplier"])
	}
}

func mustAnswer(t *testing.T, a *App, verdict string) BisectInfo {
	t.Helper()
	info, err := a.BisectAnswer(verdict)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestBisectCancelRestoresAtAnyRound(t *testing.T) {
	a, r, _ := bisectApp(t, 5)
	r.recordBuild(t)
	want := onNow(t, a)
	if _, err := a.BisectStart(); err != nil {
		t.Fatal(err)
	}
	mustAnswer(t, a, "broken")
	if onNow(t, a) == want {
		t.Fatal("the test setup should differ from the original")
	}
	recordBuildKeepingSearch(t, r) // the fake build does not record what it built
	info, err := a.BisectCancel()
	if err != nil || info.State != "start" || info.Notice == "" {
		t.Fatalf("%+v %v", info, err)
	}
	if got := onNow(t, a); got != want {
		t.Fatalf("on %q, want %q", got, want)
	}
	if st, _ := a.Status(); st.BuildState != BuildPending {
		t.Errorf("build state = %v, want pending", st.BuildState)
	}
	if v, _ := a.be.BisectStatus(); v != nil {
		t.Error("search still recorded")
	}
	// Cancelling with nothing to cancel is quiet.
	if info, err := a.BisectCancel(); err != nil || info.State != "start" {
		t.Fatalf("%+v %v", info, err)
	}
}

func TestBisectSkipStopsWithANoteAndNoGuess(t *testing.T) {
	a, r, _ := bisectApp(t, 4)
	r.recordBuild(t)
	want := onNow(t, a)
	if _, err := a.BisectStart(); err != nil {
		t.Fatal(err)
	}
	info := mustAnswer(t, a, "skip")
	if info.State != "start" || !strings.Contains(info.Notice, "without naming a mod") || info.Culprit.ID != "" {
		t.Fatalf("%+v", info)
	}
	if got := onNow(t, a); got != want {
		t.Fatalf("on %q, want %q", got, want)
	}
	if v, _ := a.be.BisectStatus(); v != nil {
		t.Error("search still recorded")
	}
}

func TestBisectAllModsOffStillBroken(t *testing.T) {
	a, _, _ := bisectApp(t, 4)
	info, err := a.BisectStart()
	if err != nil {
		t.Fatal(err)
	}
	for info.State == "round" {
		info = mustAnswer(t, a, "broken")
	}
	if info.State != "result" || !info.NotAMod || info.Culprit.ID != "" {
		t.Fatalf("%+v", info)
	}
	// There is no mod to switch off.
	if _, err := a.BisectRestore(true); err == nil {
		t.Fatal("switching off a mod that was never named should fail")
	}
	if _, err := a.BisectRestore(false); err != nil {
		t.Fatal(err)
	}
	if got := onNow(t, a); got != "m0,m1,m2,m3" {
		t.Fatalf("on %q", got)
	}
}

func TestBisectSurvivesARestart(t *testing.T) {
	a, r, _ := bisectApp(t, 5)
	info, err := a.BisectStart()
	if err != nil {
		t.Fatal(err)
	}
	mustAnswer(t, a, "broken")
	// A new app over the same folder is what reopening the window is.
	b := New(&fake{Real: NewReal(r.p), buildRes: build.Result{Status: "ok"}})
	got, err := b.BisectStatus()
	if err != nil || got.State != "round" || got.Round != 2 || got.Total != info.Total || ids(got.On) != onNow(t, b) {
		t.Fatalf("after restart: %+v %v (first round %+v)", got, err, info)
	}
	cont, err := b.BisectContinue()
	if err != nil || cont.State != "round" || cont.Round != 2 || cont.Error != "" {
		t.Fatalf("continue: %+v %v", cont, err)
	}
}

func TestBisectFailedBuildKeepsTheRoundForRetry(t *testing.T) {
	a, _, f := bisectApp(t, 4)
	one := 1
	f.buildRes = build.Result{Status: "failed", SCCExit: &one}
	info, err := a.BisectStart()
	if err != nil || info.State != "round" || !strings.Contains(info.Error, "The build failed") {
		t.Fatalf("%+v %v", info, err)
	}
	f.buildRes = build.Result{Status: "ok"}
	again, err := a.BisectContinue()
	if err != nil || again.Error != "" || again.Round != 1 || ids(again.On) != ids(info.On) {
		t.Fatalf("%+v %v", again, err)
	}
}

func TestBisectSharesStateWithTheTerminal(t *testing.T) {
	a, r, _ := bisectApp(t, 4)
	if _, err := a.BisectStart(); err != nil {
		t.Fatal(err)
	}
	// The terminal sees the round the app set up and pauses on it.
	var lines []string
	env := doctor.Env{
		Notify: func(s string) { lines = append(lines, s) },
		Input:  func(string) (string, error) { return "q", nil },
	}
	if code, err := doctor.Bisect(r.p, env, false); err != nil || code != 0 {
		t.Fatalf("code %d, err %v, lines %q", code, err, lines)
	}
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "Paused.") {
		t.Fatalf("lines %q", lines)
	}
	// The terminal gives the answer to round 1; the app carries on at round 2.
	if _, err := doctor.BisectVerdict(r.p, "bad"); err != nil {
		t.Fatal(err)
	}
	info, err := a.BisectContinue()
	if err != nil || info.State != "round" || info.Round != 2 || ids(info.On) != "m0" {
		t.Fatalf("%+v %v", info, err)
	}
	// The terminal aborts a search the app started.
	lines = nil
	if code, err := doctor.Bisect(r.p, env, true); err != nil || code != 0 {
		t.Fatalf("abort: code %d, err %v", code, err)
	}
	if got := onNow(t, a); got != "m0,m1,m2,m3" {
		t.Fatalf("on %q", got)
	}
	if st, _ := a.BisectStatus(); st.State != "start" {
		t.Fatalf("%+v", st)
	}
}

func TestBisectBlockedByAGameUpdate(t *testing.T) {
	a, r, f, _ := func() (*App, repo, *fake, *recordingOpener) { return updatedApp(t, "cache bytes") }()
	_ = f
	for _, n := range []string{"m0", "m1"} {
		dir := filepath.Join(r.p.ModsDir, n)
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, n+".reds"), []byte("// "+n), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "mod.json"), []byte(`{"description":"x","enabled":true}`), 0o644)
	}
	info, err := a.BisectStatus()
	if err != nil || !strings.Contains(info.Blocked, "Cyberpunk updated to 2.5.1") {
		t.Fatalf("%+v %v", info, err)
	}
	if _, err := a.BisectStart(); err == nil || !strings.Contains(err.Error(), "Cyberpunk updated") {
		t.Fatalf("start: %v", err)
	}
	if st, _ := state.Load(r.p.StateFile); st.Data["bisect"] != nil {
		t.Error("a search was recorded")
	}
	if got := onNow(t, a); !strings.Contains(got, "m0,m1") {
		t.Errorf("mods changed: %q", got)
	}
}

// recordBuildKeepingSearch is recordBuild without throwing away the search.
func recordBuildKeepingSearch(t *testing.T, r repo) {
	t.Helper()
	saved, err := state.Load(r.p.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	bis := saved.Data["bisect"]
	r.recordBuild(t)
	st, err := state.Load(r.p.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	st.Data["bisect"] = bis
	if err := st.Save(r.p.StateFile); err != nil {
		t.Fatal(err)
	}
}
