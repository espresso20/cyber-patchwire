package modwatch

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestWatchDebouncesAndSeesNewFolders(t *testing.T) {
	mods := t.TempDir()
	mine := filepath.Join(mods, "mine")
	if err := os.MkdirAll(filepath.Join(mine, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	stop, err := Watch(mods, func() []string { return []string{mine} }, func() { calls.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	// A burst of writes inside the debounce window makes one call.
	file := filepath.Join(mine, "sub", "mine.reds")
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(file, []byte{byte('a' + i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	waitFor(t, "the first change", func() bool { return calls.Load() >= 1 })
	time.Sleep(Debounce + 200*time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("burst made %d calls, want 1", got)
	}

	// A new folder in the mods folder, then a file inside it, is seen too.
	fresh := filepath.Join(mods, "fresh")
	if err := os.Mkdir(fresh, 0o755); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the new folder", func() bool { return calls.Load() >= 2 })
	before := calls.Load()
	if err := os.WriteFile(filepath.Join(fresh, "fresh.reds"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a file in the new folder", func() bool { return calls.Load() > before })
}
