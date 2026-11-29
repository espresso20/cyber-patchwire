package importer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func install(t *testing.T, e *env, filename string, entries ...zent) Manifest {
	t.Helper()
	p := mkZip(t, e.dl, filename, entries...)
	m, err := e.im.Install(p)
	if err != nil {
		t.Fatalf("install %s: %v", filename, err)
	}
	return m
}

func TestConflictWithBundledMod(t *testing.T) {
	e := newEnv(t)
	e.bundled("fixture-mod", "greeter.reds", goodReds)
	// The bundled mod deploys patchwire/fixture-mod/greeter.reds. A download named
	// "Fixture Mod" with that script lands on the same game path.
	p := mkZip(t, e.dl, "Fixture Mod-100-1-0-1700000000.zip", files("r6/scripts/greeter.reds", goodReds)...)
	_, err := e.im.Install(p)
	var re *RefusedError
	if !errors.As(err, &re) {
		t.Fatalf("want a refusal, got %v", err)
	}
	if !strings.Contains(joined(re.Report), "bundled mod 'fixture-mod'") {
		t.Fatalf("reasons %q do not name the bundled mod", joined(re.Report))
	}
	if _, err := os.Stat(e.p.DownloadedDir); err == nil {
		t.Fatal("store created for a refused install")
	}
}

func TestConflictBetweenDownloadedMods(t *testing.T) {
	e := newEnv(t)
	install(t, e, "First Mod-1-1-0-1700000000.zip", files("r6/scripts/Shared/shared.reds", goodReds)...)
	p := mkZip(t, e.dl, "Second Mod-2-1-0-1700000001.zip", files("r6/scripts/Shared/shared.reds", goodReds+"// other\n")...)
	r, err := e.im.Inspect(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Verdict != VerdictRefused || !strings.Contains(joined(r), "'First Mod'") {
		t.Fatalf("%s: %s", r.Verdict, joined(r))
	}
	if _, err := e.im.Install(p); err == nil {
		t.Fatal("installed a conflicting mod")
	}
	list, _ := e.im.List()
	if len(list) != 1 {
		t.Fatalf("list %v", list)
	}
}

func TestSameNameDifferentFilesIsAConflictAtTheDeployFolder(t *testing.T) {
	e := newEnv(t)
	install(t, e, "Twin-1-1-0-1700000000.zip", files("r6/scripts/A/a.reds", goodReds)...)
	// Different Nexus id, same name: both would deploy into patchwire/twin/.
	p := mkZip(t, e.dl, "Twin-2-1-0-1700000001.zip", files("r6/scripts/A/a.reds", goodReds+"//x")...)
	if _, err := e.im.Install(p); err == nil {
		t.Fatal("two mods named twin installed")
	}
}

func TestReinstallSameSource(t *testing.T) {
	e := newEnv(t)
	entries := files("r6/scripts/M/m.reds", goodReds)
	first := install(t, e, "Same-5-1-0-1700000000.zip", entries...)
	// A browser re-download of the same bytes.
	again := mkZip(t, e.dl, "Same-5-1-0-1700000000 (1).zip", entries...)
	_ = again
	p := filepath.Join(e.dl, "Same-5-1-0-1700000000.zip")
	r, err := e.im.Inspect(p)
	if err != nil || r.Verdict != VerdictInstalled || r.Installed == nil {
		t.Fatalf("%v %s", err, r.Verdict)
	}
	m, err := e.im.Install(p)
	if !errors.Is(err, ErrAlreadyInstalled) || m.Slug != first.Slug || m.InstalledAt != first.InstalledAt {
		t.Fatalf("%v %+v", err, m)
	}
	list, _ := e.im.List()
	if len(list) != 1 {
		t.Fatalf("list %d", len(list))
	}
}

func TestUpdateKeepsEnabledAndReplacesFiles(t *testing.T) {
	e := newEnv(t)
	install(t, e, "Upd-9-1-0-1700000000.zip", files("r6/scripts/U/old.reds", goodReds, "r6/scripts/U/keep.reds", goodReds)...)
	if err := e.im.SetEnabled("upd", false); err != nil {
		t.Fatal(err)
	}
	p := mkZip(t, e.dl, "Upd-9-2-0-1700000500.zip", files("r6/scripts/U/new.reds", goodReds, "r6/scripts/U/keep.reds", goodReds+"//2\n")...)
	r, err := e.im.Inspect(p)
	if err != nil || r.Verdict != VerdictUpdate || !strings.Contains(joined(r), "Replaces Upd v1.0") {
		t.Fatalf("%v %s %s", err, r.Verdict, joined(r))
	}
	m, err := e.im.Install(p)
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != "2.0" || m.Enabled {
		t.Fatalf("manifest %+v: want version 2.0 and still disabled", m)
	}
	dir := filepath.Join(e.p.DownloadedDir, "upd", "r6", "scripts", "U")
	if _, err := os.Stat(filepath.Join(dir, "old.reds")); err == nil {
		t.Fatal("old file survived the update")
	}
	if _, err := os.Stat(filepath.Join(dir, "new.reds")); err != nil {
		t.Fatal("new file missing")
	}
	list, _ := e.im.List()
	if len(list) != 1 || list[0].Version != "2.0" {
		t.Fatalf("list %+v", list)
	}
	entries, _ := os.ReadDir(e.p.DownloadedDir)
	if len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestSetEnabledAndCatalog(t *testing.T) {
	e := newEnv(t)
	e.bundled("hello", "hello.reds", goodReds)
	install(t, e, "Cat Mod-3-1-0-1700000000.zip", files("r6/scripts/C/c.reds", goodReds)...)

	cat, err := e.im.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Mods) != 2 || cat.Mods[0].Name != "hello" || cat.Mods[1].Name != "cat-mod" {
		t.Fatalf("catalog order: %+v", cat.Mods)
	}
	dl := cat.Mods[1]
	if !dl.Downloaded || !dl.Enabled || dl.Title != "Cat Mod" || dl.SHA256 == "" || len(dl.RedsFiles) != 1 || dl.RedsFiles[0] != "C/c.reds" {
		t.Fatalf("downloaded mod: %+v", dl)
	}
	if !strings.HasSuffix(dl.Path, filepath.Join("cat-mod", "r6", "scripts")) {
		t.Fatalf("path %s", dl.Path)
	}
	if cat.Mods[0].Downloaded {
		t.Fatal("bundled mod marked downloaded")
	}

	if err := e.im.SetEnabled("cat-mod", false); err != nil {
		t.Fatal(err)
	}
	cat, _ = e.im.Catalog()
	if cat.Mods[1].Enabled || len(cat.Enabled()) != 1 {
		t.Fatalf("still enabled: %+v", cat.Mods[1])
	}
	if err := e.im.SetEnabled("nope", true); err == nil {
		t.Fatal("enabled a mod that is not there")
	}
	if err := e.im.SetEnabled("../hello", true); err == nil {
		t.Fatal("accepted a path as a slug")
	}
}

func TestCatalogListsBrokenDownloadsAsInvalid(t *testing.T) {
	e := newEnv(t)
	install(t, e, "Cat Mod-3-1-0-1700000000.zip", files("r6/scripts/C/c.reds", goodReds)...)
	if err := os.Remove(filepath.Join(e.p.DownloadedDir, "cat-mod", "r6", "scripts", "C", "c.reds")); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(e.p.DownloadedDir, "junk")
	_ = os.MkdirAll(bad, 0o755)
	cat, err := e.im.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Mods) != 0 || len(cat.Invalid) != 2 {
		t.Fatalf("mods %v invalid %v", cat.Mods, cat.Invalid)
	}
}

func TestCatalogSkipsDownloadSharingABundledName(t *testing.T) {
	e := newEnv(t)
	install(t, e, "Hello-3-1-0-1700000000.zip", files("r6/scripts/C/c.reds", goodReds)...)
	e.bundled("hello", "hello.reds", goodReds) // a later app update adds a bundled "hello"
	cat, _ := e.im.Catalog()
	if len(cat.Mods) != 1 || cat.Mods[0].Downloaded || len(cat.Invalid) != 1 {
		t.Fatalf("mods %+v invalid %+v", cat.Mods, cat.Invalid)
	}
}

func TestRemoveDeletesTheStoreFolder(t *testing.T) {
	e := newEnv(t)
	install(t, e, "Gone-4-1-0-1700000000.zip", files("r6/scripts/G/g.reds", goodReds)...)
	dir := filepath.Join(e.p.DownloadedDir, "gone")
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	if err := e.im.Remove("gone"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("store folder still there")
	}
	if err := e.im.Remove("gone"); err == nil {
		t.Fatal("removed twice")
	}
	for _, bad := range []string{"../repo", "..", ".", "", "a/b"} {
		if err := e.im.Remove(bad); err == nil {
			t.Errorf("Remove(%q) succeeded", bad)
		}
	}
	if _, err := os.Stat(e.p.ModsDir); err != nil {
		t.Fatal("repo mods folder was touched")
	}
	// The action log recorded the install and the removal.
	log, _ := os.ReadFile(e.p.ToolLog)
	if !strings.Contains(string(log), "add gone") || !strings.Contains(string(log), "mods remove gone") {
		t.Fatalf("log:\n%s", log)
	}
}

func TestReinstallAfterRemove(t *testing.T) {
	e := newEnv(t)
	entries := files("r6/scripts/G/g.reds", goodReds)
	install(t, e, "Back-4-1-0-1700000000.zip", entries...)
	if err := e.im.Remove("back"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.im.Install(filepath.Join(e.dl, "Back-4-1-0-1700000000.zip")); err != nil {
		t.Fatalf("reinstall after remove: %v", err)
	}
}

func TestManifestWithUnsafePathIsInvalid(t *testing.T) {
	e := newEnv(t)
	install(t, e, "Evil-4-1-0-1700000000.zip", files("r6/scripts/G/g.reds", goodReds)...)
	mf := filepath.Join(e.p.DownloadedDir, "evil", ManifestFile)
	data, _ := os.ReadFile(mf)
	_ = os.WriteFile(mf, []byte(strings.Replace(string(data), "r6/scripts/G/g.reds", "../../outside.reds", 1)), 0o644)
	cat, _ := e.im.Catalog()
	if len(cat.Mods) != 0 || len(cat.Invalid) != 1 || !strings.Contains(cat.Invalid[0].Reason, "unsafe path") {
		t.Fatalf("%+v %+v", cat.Mods, cat.Invalid)
	}
}

func TestScan(t *testing.T) {
	e := newEnv(t)
	old := mkZip(t, e.dl, "Old Mod-1-1-0-1600000000.zip", files("r6/scripts/O/o.reds", goodReds)...)
	fresh := mkZip(t, e.dl, "Fresh Mod-2-1-0-1700000000.zip", files("r6/scripts/F/f.reds", goodReds)...)
	bad := mkZip(t, e.dl, "Cet Mod-3-1-0-1690000000.zip", files("bin/x64/plugins/cyber_engine_tweaks/mods/x/init.lua", "x")...)
	mkZip(t, e.dl, "not nexus.zip", files("r6/scripts/N/n.reds", goodReds)...)
	_ = os.WriteFile(filepath.Join(e.dl, "Plain-9-1-0-1700000000.txt"), []byte("x"), 0o644)
	_ = os.MkdirAll(filepath.Join(e.dl, "Dir-8-1-0-1700000000.zip"), 0o755)
	sub := filepath.Join(e.dl, "sub")
	_ = os.MkdirAll(sub, 0o755)
	mkZip(t, sub, "Nested-7-1-0-1700000000.zip", files("r6/scripts/N/n.reds", goodReds)...)

	base := time.Now()
	for i, p := range []string{old, bad, fresh} {
		ts := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.im.Install(old); err != nil {
		t.Fatal(err)
	}
	newer := mkZip(t, e.dl, "Old Mod-1-2-0-1700000009.zip", files("r6/scripts/O/o2.reds", goodReds)...)
	ts := base.Add(3 * time.Hour)
	_ = os.Chtimes(newer, ts, ts)

	reps, err := e.im.Scan(e.dl)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range reps {
		got = append(got, r.Filename+"="+string(r.Verdict))
	}
	want := []string{
		"Old Mod-1-2-0-1700000009.zip=update",
		"Fresh Mod-2-1-0-1700000000.zip=ok",
		"Cet Mod-3-1-0-1690000000.zip=refused",
		"Old Mod-1-1-0-1600000000.zip=installed",
		"not nexus.zip=ok",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("scan:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	_ = fresh
	if _, err := e.im.Scan(filepath.Join(e.dl, "missing")); err == nil {
		t.Fatal("want an error for a missing folder")
	}
}
