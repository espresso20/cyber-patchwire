package build

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

func TestFirstBuildSaysSoWithoutAList(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.addMod("parked", map[string]string{"parked.reds": goodReds})
	f.setEnabled("parked", false)
	res, _ := f.build(Options{})
	if res.Status != "ok" || res.Changes == nil {
		t.Fatalf("first build: %s, changes %+v", res.Status, res.Changes)
	}
	if got := ChangeLines(res.Changes); !reflect.DeepEqual(got, []string{"First build. 1 mod enabled."}) {
		t.Fatalf("first build lines: %q", got)
	}
}

func TestBuildsListAddedRemovedAndEditedMods(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})

	f.addMod("extra", map[string]string{"extra.reds": goodReds})
	res, _ := f.build(Options{})
	if got := ChangeLines(res.Changes); !reflect.DeepEqual(got, []string{"Added extra."}) {
		t.Fatalf("after an add: %q", got)
	}

	f.setEnabled("extra", false)
	res, _ = f.build(Options{})
	if res.Status != "ok" {
		t.Fatalf("after a disable: %s", res.Status)
	}
	if got := ChangeLines(res.Changes); !reflect.DeepEqual(got, []string{"Removed extra."}) {
		t.Fatalf("after a disable: %q", got)
	}

	mustWrite(t, filepath.Join(f.repo, "mods", "good", "good.reds"), "public class Good2 {}\n")
	res, _ = f.build(Options{})
	if got := ChangeLines(res.Changes); !reflect.DeepEqual(got, []string{"You edited good."}) {
		t.Fatalf("after an edit: %q", got)
	}

	res, _ = f.build(Options{Force: true})
	if got := ChangeLines(res.Changes); !reflect.DeepEqual(got, []string{"No changes since the last build."}) {
		t.Fatalf("forced build with no edits: %q", got)
	}
}

func TestFailedBuildKeepsTheLastSummary(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("good", map[string]string{"good.reds": goodReds})
	f.build(Options{})
	f.addMod("extra", map[string]string{"extra.reds": goodReds})
	f.build(Options{})
	st := f.loadState()
	before := st.LastSummary()

	mustWrite(t, filepath.Join(f.repo, "mods", "extra", "extra.reds"), "BROKEN\n")
	if res, _ := f.build(Options{}); res.Status != "failed" || res.Changes != nil {
		t.Fatalf("broken build: %s, changes %+v", res.Status, res.Changes)
	}
	if got := f.loadState().LastSummary(); !reflect.DeepEqual(got, before) {
		t.Fatalf("a failed build replaced the summary: %+v", got)
	}
}

func TestSettingsAndDownloadsNameTheChange(t *testing.T) {
	gig := func(mult float64) mods.Mod {
		return mods.Mod{
			Name: "gig", Title: "Gig payouts", Enabled: true, SHA256: fmt.Sprint(mult),
			Settings: []mods.Setting{{Key: "m", Kind: mods.KindFloat, Label: "Money", Unit: "x"}},
			Values:   map[string]mods.Value{"m": mult},
		}
	}
	pretty := func(v string) mods.Mod {
		return mods.Mod{
			Name: "pretty", Title: "Pretty Mod", Enabled: true, Downloaded: true, SHA256: v,
			Download: &mods.DownloadMeta{Version: v, Kind: "script"},
		}
	}
	st := state.Empty()
	noteSuccess(st, modSet{enabled: []mods.Mod{gig(2), pretty("1.1")}}, nil, "", &Result{})
	var res Result
	noteSuccess(st, modSet{enabled: []mods.Mod{gig(4), pretty("1.2")}}, &state.Build{Result: "ok"}, "", &res)
	want := []string{"Gig payouts: Money 2.0x → 4.0x.", "Pretty Mod updated from v1.1 to v1.2."}
	if res.Changes == nil || !reflect.DeepEqual(res.Changes.Lines, want) {
		t.Fatalf("lines: %+v", res.Changes)
	}
}

func TestVersionChangeOnADownload(t *testing.T) {
	st := state.Empty()
	old := mods.Mod{
		Name: "pretty", Title: "Pretty Mod", Enabled: true, Downloaded: true, SHA256: "a",
		Download: &mods.DownloadMeta{Version: "1.1", Kind: "script"},
	}
	upd := old
	upd.SHA256 = "b"
	upd.Download = &mods.DownloadMeta{Version: "1.2", Kind: "script"}
	var res Result
	noteSuccess(st, modSet{enabled: []mods.Mod{old}}, nil, "", &res)
	noteSuccess(st, modSet{enabled: []mods.Mod{upd}}, &state.Build{Result: "ok"}, "", &res)
	if got := res.Changes.Lines; !reflect.DeepEqual(got, []string{"Pretty Mod updated from v1.1 to v1.2."}) {
		t.Fatalf("download update: %q", got)
	}
}

func TestLongListEndsWithACount(t *testing.T) {
	st := state.Empty()
	var res Result
	noteSuccess(st, modSet{}, nil, "", &res)
	var many []mods.Mod
	for i := 0; i < 12; i++ {
		many = append(many, mods.Mod{Name: fmt.Sprintf("m%02d", i), Title: fmt.Sprintf("Mod %02d", i), Enabled: true})
	}
	noteSuccess(st, modSet{enabled: many}, &state.Build{Result: "ok"}, "", &res)
	if len(res.Changes.Lines) != maxChangeLines || res.Changes.Lines[maxChangeLines-1] != "And 3 more." {
		t.Fatalf("cap: %q", res.Changes.Lines)
	}
}

func TestUpgradeWithoutARecordSaysCountOnly(t *testing.T) {
	st := state.Empty()
	st.SetLastBuild(&state.Build{Result: "ok", Mods: map[string]string{}})
	var res Result
	noteSuccess(st, modSet{enabled: []mods.Mod{{Name: "a", Title: "A"}, {Name: "b", Title: "B"}}}, &state.Build{Result: "ok"}, "", &res)
	if got := strings.Join(ChangeLines(res.Changes), " "); got != "2 mods enabled." {
		t.Fatalf("upgrade build: %q", got)
	}
}
