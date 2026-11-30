// Package modwatch tells the desktop app that the player's mod folders changed.
// It only reports. It never builds, and it writes nothing.
package modwatch

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Debounce is how long the folders must stay quiet before onChange runs.
const Debounce = 500 * time.Millisecond

// Watch watches modsDir (that folder only) and every folder under each root
// that roots returns. onChange runs once per burst of changes, Debounce after
// the last one. roots is called again on each run, so a new mod folder is
// picked up. The returned stop function ends the watch and waits for it.
func Watch(modsDir string, roots func() []string, onChange func()) (func(), error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	added := map[string]bool{}
	addDir := func(dir string) {
		if added[dir] {
			return
		}
		if err := w.Add(dir); err == nil {
			added[dir] = true
		}
	}
	addTree := func(root string) {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				addDir(p)
			}
			return nil
		})
	}
	refresh := func() {
		addDir(modsDir)
		for _, r := range roots() {
			addTree(r)
		}
	}
	refresh()

	done := make(chan struct{})
	var once sync.Once
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		var timer *time.Timer
		var quiet <-chan time.Time
		for {
			select {
			case <-done:
				if timer != nil {
					timer.Stop()
				}
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if ev.Has(fsnotify.Create) {
					if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
						addTree(ev.Name)
					}
				}
				if timer != nil {
					timer.Stop()
				}
				timer = time.NewTimer(Debounce)
				quiet = timer.C
			case <-quiet:
				quiet = nil
				refresh()
				onChange()
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			}
		}
	}()

	stop := func() {
		once.Do(func() {
			close(done)
			_ = w.Close()
			wg.Wait()
		})
	}
	return stop, nil
}
