package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/profiles"
)

func TestProfilesThroughTheApp(t *testing.T) {
	a, r, _ := newApp(t)
	r.recordBuild(t)

	st, err := a.ProfilesState()
	if err != nil || st.Active != "" || st.Edited || st.CanUndo || len(st.Profiles) != 0 {
		t.Fatalf("empty state: %+v %v", st, err)
	}
	if err := a.SaveProfile(); err == nil {
		t.Fatal("Save with no active profile is an error")
	}
	if _, err := a.SaveProfileAs("Vanilla+", "start here"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetValue("gig_money", "multiplier", 6.0); err != nil {
		t.Fatal(err)
	}
	if err := a.SetEnabled("plain", true); err != nil {
		t.Fatal(err)
	}
	st, _ = a.ProfilesState()
	if st.Active != "Vanilla+" || !st.Edited || len(st.Profiles) != 1 || !st.Profiles[0].Active || st.Profiles[0].Mods != 2 || st.Profiles[0].On != 1 {
		t.Fatalf("state after editing: %+v", st)
	}

	pv, err := a.PreviewProfile("vanilla+")
	if err != nil || len(pv.Changes) != 2 || pv.Summary != "2 changes. Build to apply." {
		t.Fatalf("preview: %+v %v", pv, err)
	}
	if v, _ := a.SetValue("gig_money", "multiplier", 6.0); v.Value != 6.0 {
		t.Fatal("a preview must not change anything")
	}

	plan, err := a.ApplyProfile("Vanilla+")
	if err != nil || len(plan.Changes) != 2 {
		t.Fatalf("apply: %+v %v", plan, err)
	}
	if status, _ := a.Status(); status.BuildState != BuildOK {
		t.Fatalf("the setup is back to what was built, so nothing is pending: %+v", status)
	}
	list, _ := a.ListMods()
	if list[0].Values["multiplier"] != 2.0 || list[1].Enabled {
		t.Fatalf("mods after apply: %+v", list)
	}
	st, _ = a.ProfilesState()
	if st.Edited {
		t.Fatal("applying clears the edited flag")
	}

	// A profile that differs from the last build marks the build pending.
	if err := a.SetEnabled("plain", true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SaveProfileAs("Both on", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ApplyProfile("Vanilla+"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ApplyProfile("Both on"); err != nil {
		t.Fatal(err)
	}
	if status, _ := a.Status(); status.BuildState != BuildPending {
		t.Fatalf("applying should mark the build pending: %+v", status)
	}
	if err := a.DeleteProfile("Both on"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ApplyProfile("Vanilla+"); err != nil {
		t.Fatal(err)
	}

	// Undo needs a last working build.
	if _, err := a.UndoToLastWorking(); err == nil {
		t.Fatal("undo with none should be an error")
	}
	if _, err := a.PreviewUndo(); err == nil {
		t.Fatal("preview undo with none should be an error")
	}
	if err := profiles.WriteLastWorking(r.p); err != nil {
		t.Fatal(err)
	}
	st, _ = a.ProfilesState()
	if !st.CanUndo {
		t.Fatal("CanUndo after a good build")
	}
	_, _ = a.SetValue("gig_money", "tier", 5.0)
	if pv, err := a.PreviewUndo(); err != nil || len(pv.Changes) != 1 {
		t.Fatalf("preview undo: %+v %v", pv, err)
	}
	plan, err = a.UndoToLastWorking()
	if err != nil || len(plan.Changes) != 1 {
		t.Fatalf("undo: %+v %v", plan, err)
	}

	// Rename, duplicate, export, import, delete.
	if err := a.DuplicateProfile("Vanilla+", "Chaos"); err != nil {
		t.Fatal(err)
	}
	if err := a.RenameProfile("Chaos", "Chaos run"); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteProfile("Vanilla+"); err != nil {
		t.Fatal(err)
	}
	st, _ = a.ProfilesState()
	if st.Active != "" || len(st.Profiles) != 1 || st.Profiles[0].Name != "Chaos run" {
		t.Fatalf("after delete: %+v", st)
	}

	dir := t.TempDir()
	if _, err := a.ExportProfile("Chaos run"); err == nil {
		t.Fatal("export without a dialog hook should fail plainly")
	}
	var suggested string
	a.PickSaveProfile = func(name string) (string, error) { suggested = name; return filepath.Join(dir, "out"), nil }
	path, err := a.ExportProfile("Chaos run")
	if err != nil || suggested != "chaos-run.patchwire-profile" || !strings.HasSuffix(path, "out.patchwire-profile") {
		t.Fatalf("export: %q %q %v", path, suggested, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.patchwire-profile")); err != nil {
		t.Fatal("the extension is added when the player leaves it off")
	}
	a.PickSaveProfile = func(string) (string, error) { return "", nil }
	if p, err := a.ExportProfile("Chaos run"); p != "" || err != nil {
		t.Fatalf("cancel: %q %v", p, err)
	}
	a.PickOpenProfile = func() (string, error) { return filepath.Join(dir, "out.patchwire-profile"), nil }
	pv2, err := a.ChooseProfileFile()
	if err != nil || pv2.Name != "Chaos run (2)" || !pv2.Renamed {
		t.Fatalf("choose: %+v %v", pv2, err)
	}
	info, err := a.ImportProfile(pv2.Path)
	if err != nil || info.Name != "Chaos run (2)" || info.Active {
		t.Fatalf("import: %+v %v", info, err)
	}
	a.PickOpenProfile = func() (string, error) { return "", nil }
	if pv, err := a.ChooseProfileFile(); err != nil || pv.Name != "" {
		t.Fatalf("cancelled choose: %+v %v", pv, err)
	}
}

func TestProfileChangesRefusedWhileBuilding(t *testing.T) {
	a, _, _ := newApp(t)
	a.running = true
	if _, err := a.SaveProfileAs("X", ""); err != ErrBusy {
		t.Fatalf("want ErrBusy, got %v", err)
	}
}

func TestProfilesUnavailable(t *testing.T) {
	a := New(Unavailable(os.ErrNotExist))
	if _, err := a.ProfilesState(); err == nil {
		t.Fatal("unavailable backend should return its error")
	}
}
