package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/archive"
)

func TestArchiveOverlapsListsPairs(t *testing.T) {
	a, r, _ := newApp(t)
	got, err := a.ArchiveOverlaps()
	if err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if err := os.MkdirAll(r.p.ArchiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, keys := range map[string][]string{"a.archive": {"base/1.mesh", "base/2.mesh"}, "b.archive": {"base/2.mesh"}} {
		var files []archive.File
		for _, k := range keys {
			files = append(files, archive.File{Key: k, Data: []byte(k)})
		}
		if _, err := archive.WriteArchive(filepath.Join(r.p.ArchiveDir, name), files, 1); err != nil {
			t.Fatal(err)
		}
	}
	got, err = a.ArchiveOverlaps()
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	o := got[0]
	if o.Shared != 1 || o.Winner != "a" || !o.A.Unmanaged || o.A.Label != "your file a.archive" || o.Message == "" {
		t.Fatalf("%+v", o)
	}
}
