package modarchive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/archive"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

func newPaths(t *testing.T) config.Paths {
	t.Helper()
	root := t.TempDir()
	return config.Build(filepath.Join(root, "repo"), filepath.Join(root, "game"), "", filepath.Join(root, "ud"), filepath.Join(root, "crash"))
}

// writeArc writes an archive holding the named depot paths.
func writeArc(t *testing.T, path string, keys ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var files []archive.File
	for _, k := range keys {
		files = append(files, archive.File{Key: k, Data: []byte("data " + k)})
	}
	if _, err := archive.WriteArchive(path, files, 1); err != nil {
		t.Fatal(err)
	}
}

func modWith(t *testing.T, p config.Paths, slug, title, archiveName string, keys ...string) mods.Mod {
	t.Helper()
	path := filepath.Join(p.DownloadedDir, slug, archiveName)
	writeArc(t, path, keys...)
	sum, err := Sha256File(path)
	if err != nil {
		t.Fatal(err)
	}
	return mods.Mod{
		Name: slug, Title: title, Downloaded: true, Enabled: true,
		Archives: []mods.Archive{{Name: archiveName, Path: path, SHA256: sum}},
	}
}

func TestOverlapPairAndWinner(t *testing.T) {
	p := newPaths(t)
	a := modWith(t, p, "mod_a", "Mod A", "a_look.archive", "base/x/1.mesh", "base/x/2.mesh", "base/x/3.mesh")
	b := modWith(t, p, "mod_b", "Mod B", "b_look.archive", "base/x/2.mesh", "base/x/3.mesh", "base/x/9.mesh")
	rep, err := Overlaps(p, []mods.Mod{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Overlaps) != 1 {
		t.Fatalf("%+v", rep)
	}
	o := rep.Overlaps[0]
	if o.Shared != 2 || o.Winner != "a" || o.A.ID != "mod_a" || o.B.ID != "mod_b" {
		t.Fatalf("%+v", o)
	}
	want := "Mod A and Mod B both change 2 files. Mod A probably wins (loads first; a prediction, not tested on Mac)."
	if o.Message != want {
		t.Fatalf("message %q", o.Message)
	}
	if rep.Verified {
		t.Error("report claims the rule is verified")
	}
}

func TestOrderIsAsciiCaseSensitive(t *testing.T) {
	p := newPaths(t)
	a := modWith(t, p, "mod_a", "Mod A", "aaa.archive", "base/x/1.mesh")
	b := modWith(t, p, "mod_b", "Mod B", "Zzz.archive", "base/x/1.mesh")
	rep, _ := Overlaps(p, []mods.Mod{a, b})
	// "Z" sorts before "a", so Mod B loads first.
	if len(rep.Overlaps) != 1 || rep.Overlaps[0].Winner != "b" {
		t.Fatalf("%+v", rep.Overlaps)
	}
}

func TestNoOverlap(t *testing.T) {
	p := newPaths(t)
	a := modWith(t, p, "mod_a", "Mod A", "a.archive", "base/x/1.mesh")
	b := modWith(t, p, "mod_b", "Mod B", "b.archive", "base/x/2.mesh")
	rep, err := Overlaps(p, []mods.Mod{a, b})
	if err != nil || len(rep.Overlaps) != 0 || rep.Checked != 2 {
		t.Fatalf("%+v %v", rep, err)
	}
}

func TestUnmanagedFileOverlap(t *testing.T) {
	p := newPaths(t)
	a := modWith(t, p, "mod_a", "Mod A", "b.archive", "base/x/1.mesh", "base/x/2.mesh")
	writeArc(t, filepath.Join(p.ArchiveDir, "Mine.archive"), "base/x/2.mesh")
	rep, err := Overlaps(p, []mods.Mod{a})
	if err != nil || len(rep.Overlaps) != 1 {
		t.Fatalf("%+v %v", rep, err)
	}
	o := rep.Overlaps[0]
	if o.A.Label != "Mod A" || o.B.Label != "your file Mine.archive" || !o.B.Unmanaged || o.Shared != 1 || o.Winner != "b" {
		t.Fatalf("%+v", o)
	}
	if !strings.Contains(o.Message, "Your file Mine.archive probably wins") {
		t.Fatalf("message %q", o.Message)
	}
}

func TestTwoUnmanagedFilesOverlap(t *testing.T) {
	p := newPaths(t)
	writeArc(t, filepath.Join(p.ArchiveDir, "one.archive"), "base/x/1.mesh")
	writeArc(t, filepath.Join(p.ArchiveDir, "two.archive"), "base/x/1.mesh")
	rep, _ := Overlaps(p, nil)
	if len(rep.Overlaps) != 1 || rep.Overlaps[0].Winner != "a" {
		t.Fatalf("%+v", rep.Overlaps)
	}
}

func TestSplitWinnerIsUnknown(t *testing.T) {
	p := newPaths(t)
	// Mod A holds one resource in a late file and one in an early file; B sits between.
	path := filepath.Join(p.DownloadedDir, "mod_a")
	writeArc(t, filepath.Join(path, "a1.archive"), "base/x/1.mesh")
	writeArc(t, filepath.Join(path, "c1.archive"), "base/x/2.mesh")
	s1, _ := Sha256File(filepath.Join(path, "a1.archive"))
	s2, _ := Sha256File(filepath.Join(path, "c1.archive"))
	a := mods.Mod{Name: "mod_a", Title: "Mod A", Archives: []mods.Archive{
		{Name: "a1.archive", Path: filepath.Join(path, "a1.archive"), SHA256: s1},
		{Name: "c1.archive", Path: filepath.Join(path, "c1.archive"), SHA256: s2},
	}}
	b := modWith(t, p, "mod_b", "Mod B", "b1.archive", "base/x/1.mesh", "base/x/2.mesh")
	rep, _ := Overlaps(p, []mods.Mod{a, b})
	if len(rep.Overlaps) != 1 || rep.Overlaps[0].Winner != "" || !strings.Contains(rep.Overlaps[0].Message, "not known") {
		t.Fatalf("%+v", rep.Overlaps)
	}
	if rep.Overlaps[0].Shared != 2 {
		t.Fatalf("%+v", rep.Overlaps[0])
	}
}

func TestCacheHitsAndReuse(t *testing.T) {
	p := newPaths(t)
	a := modWith(t, p, "mod_a", "Mod A", "a.archive", "base/x/1.mesh")
	b := modWith(t, p, "mod_b", "Mod B", "b.archive", "base/x/1.mesh", "base/x/other.mesh")
	first, _ := Overlaps(p, []mods.Mod{a, b})
	if first.CacheHits != 0 || first.Checked != 2 {
		t.Fatalf("%+v", first)
	}
	second, _ := Overlaps(p, []mods.Mod{a, b})
	if second.CacheHits != 2 || len(second.Overlaps) != 1 {
		t.Fatalf("%+v", second)
	}
	// A cache entry that is damaged is read again from the archive.
	idx := filepath.Join(p.StateDir, "archive-index", a.Archives[0].SHA256+".idx")
	if err := os.WriteFile(idx, []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	third, _ := Overlaps(p, []mods.Mod{a, b})
	if third.CacheHits != 1 || len(third.Overlaps) != 1 {
		t.Fatalf("%+v", third)
	}
}

func TestCorruptArchiveIsSkippedWithNote(t *testing.T) {
	p := newPaths(t)
	a := modWith(t, p, "mod_a", "Mod A", "a.archive", "base/x/1.mesh")
	if err := os.MkdirAll(p.ArchiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.ArchiveDir, "broken.archive"), []byte("not an archive at all, just text"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A header that claims a huge index must not allocate it.
	hdr := make([]byte, 64)
	copy(hdr, "RDAR")
	hdr[8], hdr[16], hdr[17], hdr[18], hdr[19] = 40, 0xff, 0xff, 0xff, 0xff
	if err := os.WriteFile(filepath.Join(p.ArchiveDir, "huge.archive"), hdr, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Overlaps(p, []mods.Mod{a})
	if err != nil || len(rep.Overlaps) != 0 || len(rep.Notes) != 2 {
		t.Fatalf("%+v %v", rep, err)
	}
	if !strings.HasPrefix(rep.Notes[0], "Skipped broken.archive: ") || !strings.HasPrefix(rep.Notes[1], "Skipped huge.archive: ") {
		t.Fatalf("%v", rep.Notes)
	}
}

func TestMissingFolderAndNoMods(t *testing.T) {
	p := newPaths(t)
	rep, err := Overlaps(p, nil)
	if err != nil || len(rep.Overlaps) != 0 || rep.Checked != 0 {
		t.Fatalf("%+v %v", rep, err)
	}
}

func TestSameNameAsUnmanagedFileIsLeftOut(t *testing.T) {
	p := newPaths(t)
	a := modWith(t, p, "mod_a", "Mod A", "same.archive", "base/x/1.mesh")
	writeArc(t, filepath.Join(p.ArchiveDir, "Same.archive"), "base/x/1.mesh")
	rep, _ := Overlaps(p, []mods.Mod{a})
	if len(rep.Overlaps) != 0 {
		t.Fatalf("%+v", rep.Overlaps)
	}
}
