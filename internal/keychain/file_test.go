package keychain

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileStoreKeepsTheKeyPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "conf", "patchwire", Account)
	var s Store = File{Path: path}
	if ok, err := s.Exists(); ok || err != nil {
		t.Fatalf("empty: %v %v", ok, err)
	}
	if _, err := s.Get(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty get: %v", err)
	}
	if err := s.Set("abc"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("def"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(); err != nil || got != "def" {
		t.Fatalf("got %q %v", got, err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v", info.Mode().Perm())
	}
	dir, _ := os.Stat(filepath.Dir(path))
	if dir.Mode().Perm() != 0o700 {
		t.Fatalf("folder mode %v", dir.Mode().Perm())
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(); err == nil {
		t.Fatal("a key others can read was used")
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(); err != nil {
		t.Fatalf("second delete: %v", err)
	}
}
