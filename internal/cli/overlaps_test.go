package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/archive"
)

func putArchive(t *testing.T, dir, name string, keys ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var files []archive.File
	for _, k := range keys {
		files = append(files, archive.File{Key: k, Data: []byte("d " + k)})
	}
	if _, err := archive.WriteArchive(filepath.Join(dir, name), files, 1); err != nil {
		t.Fatal(err)
	}
}

func TestModsOverlaps(t *testing.T) {
	h := newHarness(t, "")
	code, out, _ := h.run("mods", "overlaps")
	if code != 0 || !strings.Contains(out, "No archive overlaps among 0 archive file(s).") {
		t.Fatalf("exit %d, output %s", code, out)
	}
	putArchive(t, h.p.ArchiveDir, "one.archive", "base/x/1.mesh", "base/x/2.mesh")
	putArchive(t, h.p.ArchiveDir, "two.archive", "base/x/2.mesh")
	code, out, _ = h.run("mods", "overlaps")
	if code != 0 || !strings.Contains(out, "Your file one.archive and your file two.archive both change 1 file.") ||
		!strings.Contains(out, "not tested on Mac") || !strings.Contains(out, "When mods conflict") {
		t.Fatalf("exit %d, output %s", code, out)
	}
}
