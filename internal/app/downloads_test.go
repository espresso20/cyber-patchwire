package app

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func downloadZip(t *testing.T, dir, name string, files map[string]string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	out, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for n, body := range files {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	_ = out.Close()
	return p
}

func TestDownloadsFlow(t *testing.T) {
	a, r, _ := newApp(t)
	dl := filepath.Join(filepath.Dir(r.p.Repo), "dl")
	good := downloadZip(t, dl, "Pretty Mod-31-1-0-1700000000.zip", map[string]string{"Pretty/r6/scripts/Pretty/p.reds": "public class Pretty {}\n"})
	cet := downloadZip(t, dl, "Cet Mod-32-1-0-1700000001.zip", map[string]string{"bin/x64/plugins/cyber_engine_tweaks/mods/c/init.lua": "x"})

	reps, err := a.ScanDownloads(dl)
	if err != nil || len(reps) != 2 {
		t.Fatalf("scan: %v %+v", err, reps)
	}
	rep, err := a.InspectDownload(good)
	if err != nil || rep.Verdict != "ok" || rep.Name != "Pretty Mod" {
		t.Fatalf("inspect: %v %+v", err, rep)
	}

	r.recordBuild(t)
	if _, err := a.InstallDownload(cet); err == nil || !strings.Contains(err.Error(), "Cyber Engine Tweaks") {
		t.Fatalf("a refused install should explain itself: %v", err)
	}
	if st, _ := a.Status(); st.BuildState != BuildOK {
		t.Fatalf("a refused install changed the build state: %+v", st)
	}

	m, err := a.InstallDownload(good)
	if err != nil || m.Slug != "pretty-mod" {
		t.Fatalf("install: %v %+v", err, m)
	}
	if st, _ := a.Status(); st.BuildState != BuildPending || st.ModsTotal != 3 || st.ModsOn != 2 {
		t.Fatalf("status after install: %+v", st)
	}
	mods, _ := a.ListMods()
	var found *ModInfo
	for i := range mods {
		if mods[i].ID == "pretty-mod" {
			found = &mods[i]
		}
	}
	if found == nil || !found.Downloaded || !found.Enabled || found.Title != "Pretty Mod" || len(found.Settings) != 0 || found.Download == nil || found.Download.Kind != "redscript" || found.Download.Source != "Pretty Mod-31-1-0-1700000000.zip" || found.Download.NexusID != 31 || len(found.Download.Files) != 1 || found.Download.InstalledAt == "" {
		t.Fatalf("listed: %+v", found)
	}
	if d := found.Download; d.GameBytes != d.Files[0].Size || d.GameBytes == 0 || d.StoredBytes < d.GameBytes {
		t.Fatalf("disk use: stored %d, game %d", d.StoredBytes, d.GameBytes)
	}

	r.recordBuild(t)
	if err := a.SetEnabled("pretty-mod", false); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.Status(); st.BuildState != BuildPending {
		t.Fatalf("disable did not mark pending: %+v", st)
	}
	r.recordBuild(t)
	if err := a.RemoveDownload("pretty-mod"); err != nil {
		t.Fatal(err)
	}
	if st, _ := a.Status(); st.ModsTotal != 2 {
		t.Fatalf("status after remove: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(r.p.DownloadedDir, "pretty-mod")); err == nil {
		t.Fatal("store folder still there")
	}
}

func TestDownloadsStopAfterUninstall(t *testing.T) {
	a, _, _ := newApp(t)
	a.gone = true
	if _, err := a.InstallDownload("x.zip"); !errors.Is(err, ErrUninstalled) {
		t.Errorf("install: %v", err)
	}
	if err := a.RemoveDownload("x"); !errors.Is(err, ErrUninstalled) {
		t.Errorf("remove: %v", err)
	}
}
