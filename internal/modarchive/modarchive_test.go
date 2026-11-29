package modarchive

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

func TestLoadRejectsUnsafeNames(t *testing.T) {
	p := config.Build(t.TempDir(), t.TempDir(), "", "", "")
	if err := os.MkdirAll(filepath.Dir(p.ArchiveLedger), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../x.archive", "a/b.archive", ".hidden.archive", "x.txt", ""} {
		body := `{"schema":1,"files":[{"name":"` + name + `","sha256":"x","mod":"m"}]}`
		if err := os.WriteFile(p.ArchiveLedger, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(p); err == nil {
			t.Errorf("Load accepted %q", name)
		}
	}
}

func TestMissingLedgerIsEmpty(t *testing.T) {
	p := config.Build(t.TempDir(), t.TempDir(), "", "", "")
	l, err := Load(p)
	if err != nil || len(l.Files) != 0 || l.CreatedDir {
		t.Fatalf("%+v %v", l, err)
	}
	if got := Unmanaged(p); len(got) != 0 {
		t.Fatalf("unmanaged: %v", got)
	}
}
