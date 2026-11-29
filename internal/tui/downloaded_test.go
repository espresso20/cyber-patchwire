package tui

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
)

func withDownloaded(be *fakeBackend) *fakeBackend {
	be.mods = append(be.mods, mods.Mod{
		Name: "better-minimap", Title: "Better Minimap", Summary: "downloaded · v1.0 · Nexus mod 12507",
		Description: "downloaded · v1.0 · Nexus mod 12507", Enabled: true, Downloaded: true, Values: map[string]mods.Value{},
	})
	return be
}

func TestDownloadedModsListUnderTheirOwnHeading(t *testing.T) {
	be := withDownloaded(sample())
	m := newModel(t, be)
	press(t, m, "2")
	body := m.modsBody()
	head := strings.Index(body, "DOWNLOADED")
	if head < 0 {
		t.Fatalf("no DOWNLOADED heading:\n%s", body)
	}
	if strings.Index(body, "Better Minimap") < head {
		t.Fatalf("downloaded mod is listed above its heading:\n%s", body)
	}
	if strings.Contains(strings.ToUpper(body[:head]), "BETTER MINIMAP") {
		t.Fatalf("downloaded mod is listed above its heading:\n%s", body)
	}
}

func TestNoDownloadedHeadingWithoutDownloads(t *testing.T) {
	m := newModel(t, sample())
	press(t, m, "2")
	if strings.Contains(m.modsBody(), "DOWNLOADED") {
		t.Fatal("heading shown with no downloaded mods")
	}
}

func TestDownloadedModToggles(t *testing.T) {
	be := withDownloaded(sample())
	m := newModel(t, be)
	press(t, m, "2")
	for range len(be.mods) - 1 {
		press(t, m, "down")
	}
	press(t, m, "space")
	if got := be.enabled[len(be.enabled)-1]; got != "better-minimap=false" {
		t.Fatalf("toggle calls: %v", be.enabled)
	}
}

func TestRemoveDownloadedAsksFirst(t *testing.T) {
	be := withDownloaded(sample())
	m := newModel(t, be)
	press(t, m, "2")
	for range len(be.mods) - 1 {
		press(t, m, "down")
	}
	press(t, m, "x")
	if !strings.Contains(m.modsBody(), "Remove 'better-minimap'") || len(be.removed) != 0 {
		t.Fatalf("no prompt, or removed early:\n%s", m.modsBody())
	}
	press(t, m, "n")
	if len(be.removed) != 0 || m.confirmRemove != "" {
		t.Fatalf("n should cancel: removed %v, confirm %q", be.removed, m.confirmRemove)
	}
	press(t, m, "x", "y")
	if len(be.removed) != 1 || be.removed[0] != "better-minimap" {
		t.Fatalf("removed: %v", be.removed)
	}
	if m.cursor >= len(m.cat.Mods) {
		t.Fatalf("cursor %d past the list of %d", m.cursor, len(m.cat.Mods))
	}
	if !strings.Contains(m.flash, "next build") || !m.pending {
		t.Fatalf("flash %q pending %v", m.flash, m.pending)
	}
}

func TestRemoveKeyIgnoresBundledMods(t *testing.T) {
	be := withDownloaded(sample())
	m := newModel(t, be)
	press(t, m, "2", "x", "y")
	if len(be.removed) != 0 || m.confirmRemove != "" {
		t.Fatalf("x on a bundled mod acted: %v %q", be.removed, m.confirmRemove)
	}
}

func TestEditIsRefusedForDownloadedMods(t *testing.T) {
	be := withDownloaded(sample())
	m := newModel(t, be)
	press(t, m, "2")
	for range len(be.mods) - 1 {
		press(t, m, "down")
	}
	_, cmd := m.Update(keyMsg("e"))
	if cmd != nil || !strings.Contains(m.flash, "can't be edited") {
		t.Fatalf("cmd %v flash %q", cmd, m.flash)
	}
}

func TestRealRoutesDownloadedModsToTheImporter(t *testing.T) {
	r, _ := realIn(t)
	dl := t.TempDir()
	src := zipFile(t, dl, "Route Mod-21-1-0-1700000000.zip", "r6/scripts/R/r.reds", "public class R {}\n")

	if _, err := r.InstallDownload(src); err != nil {
		t.Fatal(err)
	}
	cat, err := r.Catalog()
	if err != nil || len(cat.Mods) != 1 || !cat.Mods[0].Downloaded || cat.Mods[0].Name != "route-mod" {
		t.Fatalf("catalog: %v %+v", err, cat)
	}
	files, err := r.ModFiles("route-mod")
	if err != nil || len(files) != 1 || files[0] != "r6/scripts/R/r.reds" {
		t.Fatalf("files: %v %v", err, files)
	}
	if err := r.SetEnabled("route-mod", false); err != nil {
		t.Fatal(err)
	}
	if cat, _ = r.Catalog(); cat.Mods[0].Enabled {
		t.Fatal("SetEnabled did not reach the downloaded mod")
	}
	reps, err := r.ScanDownloads(dl)
	if err != nil || len(reps) != 1 || reps[0].Verdict != "installed" {
		t.Fatalf("scan: %v %+v", err, reps)
	}
	if rep, err := r.InspectDownload(src); err != nil || rep.Verdict != "installed" {
		t.Fatalf("inspect: %v %+v", err, rep)
	}
	if err := r.RemoveDownload("route-mod"); err != nil {
		t.Fatal(err)
	}
	if cat, _ = r.Catalog(); len(cat.Mods) != 0 {
		t.Fatalf("still listed: %+v", cat.Mods)
	}
}

func zipFile(t *testing.T, dir, name, entry, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	out, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	w, _ := zw.Create(entry)
	_, _ = w.Write([]byte(body))
	_ = zw.Close()
	_ = out.Close()
	return p
}
