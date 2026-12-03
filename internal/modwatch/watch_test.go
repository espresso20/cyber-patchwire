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

// shortDebounce makes the tests quick and restores the real value after.
func shortDebounce(t *testing.T) {
	t.Helper()
	old := Debounce
	Debounce = 100 * time.Millisecond
	t.Cleanup(func() { Debounce = old })
}

func TestWatchDebouncesAndSeesNewFolders(t *testing.T) {
	mods := t.TempDir()
	mine := filepath.Join(mods, "mine")
	if err := os.MkdirAll(filepath.Join(mine, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	stop, err := Watch(Paths{ModsDir: mods}, func() []string { return []string{mine} }, func() { calls.Add(1) })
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

func TestWatchOneCallForBurstOfStateWrites(t *testing.T) {
	shortDebounce(t)
	root := t.TempDir()
	state := filepath.Join(root, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	stateFile := filepath.Join(state, "state.json")
	var calls atomic.Int32
	stop, err := Watch(Paths{StateFiles: []string{stateFile, filepath.Join(state, "mod-notes.json")}},
		func() []string { return nil }, func() { calls.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	for i := 0; i < 5; i++ {
		if err := os.WriteFile(stateFile, []byte{byte('a' + i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	waitFor(t, "the state write", func() bool { return calls.Load() >= 1 })
	time.Sleep(Debounce + 200*time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("state burst made %d calls, want 1", got)
	}

	// A state file the list does not depend on makes no call.
	if err := os.WriteFile(filepath.Join(state, "compat.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(Debounce + 200*time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("unrelated state file made a call: %d total, want 1", got)
	}
}

func TestWatchSeesNewDownloadedMod(t *testing.T) {
	shortDebounce(t)
	root := t.TempDir()
	downloaded := filepath.Join(root, "downloaded")
	if err := os.MkdirAll(downloaded, 0o755); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	stop, err := Watch(Paths{DownloadedDir: downloaded}, func() []string { return nil }, func() { calls.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	// A mod installed by the CLI: a staging folder is made, filled and renamed.
	stage := filepath.Join(downloaded, ".staging-1")
	if err := os.Mkdir(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the staging folder", func() bool { return calls.Load() >= 1 })
	time.Sleep(Debounce + 200*time.Millisecond)
	before := calls.Load()
	if err := os.Rename(stage, filepath.Join(downloaded, "newmod")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the renamed mod", func() bool { return calls.Load() > before })
	time.Sleep(Debounce + 200*time.Millisecond)
	before = calls.Load()
	if err := os.WriteFile(filepath.Join(downloaded, "newmod", "manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a file in the new mod", func() bool { return calls.Load() > before })
}

func TestWatchMissingFoldersAreNotErrorsAndNotCreated(t *testing.T) {
	shortDebounce(t)
	root := t.TempDir()
	mods := filepath.Join(root, "mods")
	downloaded := filepath.Join(root, "downloaded")
	state := filepath.Join(root, "state")
	var calls atomic.Int32
	stop, err := Watch(Paths{ModsDir: mods, DownloadedDir: downloaded, StateFiles: []string{filepath.Join(state, "state.json")}},
		func() []string { return []string{filepath.Join(root, "missing")} }, func() { calls.Add(1) })
	if err != nil {
		t.Fatalf("missing folders: %v", err)
	}
	defer stop()
	time.Sleep(Debounce + 200*time.Millisecond)
	for _, dir := range []string{mods, downloaded, state, filepath.Join(root, "missing")} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("%s was created or could not be checked: %v", dir, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("watch of missing folders made %d calls, want 0", calls.Load())
	}

	// Once the state folder appears, its state file is seen.
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the new state folder", func() bool { return calls.Load() >= 1 })
	before := calls.Load()
	if err := os.WriteFile(filepath.Join(state, "state.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the state file", func() bool { return calls.Load() > before })
}
