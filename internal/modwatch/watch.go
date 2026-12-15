// Package modwatch tells the desktop app that the player's mod state changed
// on disk. It only reports. It never builds, and it writes nothing.
package modwatch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Debounce is how long the folders must stay quiet before onChange runs. It is
// a variable so tests can shorten it.
var Debounce = 500 * time.Millisecond

// Paths is what the watch covers.
type Paths struct {
	// ModsDir is the mods folder. Each mod's own folder is watched too, so a
	// CLI enable or disable (which rewrites mod.json) is seen.
	ModsDir string
	// DownloadedDir is the downloaded-mods folder. Every folder under it is
	// watched: install, remove and enable or disable all write there.
	DownloadedDir string
	// StateFiles are files in the state folder. The folder is watched, and only
	// writes to these files (by file name) count. Other state files, such as
	// the update checks, do not change the mod list.
	StateFiles []string
}

// Watch watches p.ModsDir (that folder and each mod folder directly in it),
// every folder under p.DownloadedDir, every folder under each root that roots
// returns, and the named state files. onChange runs once per burst of changes,
// Debounce after the last one. roots is called again on each run, so a new mod
// folder is picked up. A folder that does not exist is not an error and is not
// created; its parent is watched so it is picked up when it appears. The
// returned stop function ends the watch and waits for it.
func Watch(p Paths, roots func() []string, onChange func()) (func(), error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	stateNames := map[string]map[string]bool{}
	stateDirs := map[string]bool{}
	for _, f := range p.StateFiles {
		dir := filepath.Dir(f)
		if stateNames[dir] == nil {
			stateNames[dir] = map[string]bool{}
		}
		stateNames[dir][filepath.Base(f)] = true
		stateDirs[dir] = true
	}
	targets := []string{}
	for _, t := range []string{p.ModsDir, p.DownloadedDir} {
		if t != "" {
			targets = append(targets, filepath.Clean(t))
		}
	}
	for dir := range stateDirs {
		targets = append(targets, dir)
	}

	// addDir watches dir. It adds the watch again even when dir was watched
	// before: on Linux a folder renamed into place (a mod's staging folder)
	// keeps its old watch, which inotify then drops after the rename, so a
	// record of what was added would go stale. Adding a watched folder again
	// does no harm.
	addDir := func(dir string) {
		if dir == "" || dir == "." {
			return
		}
		_ = w.Add(dir)
	}
	addTree := func(root string) {
		if root == "" {
			return
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				addDir(p)
			}
			return nil
		})
	}
	// relevant says whether a change at path p should start a debounce.
	relevant := func(path string, rs []string) bool {
		path = filepath.Clean(path)
		if within(path, p.ModsDir) || within(path, p.DownloadedDir) {
			return true
		}
		for _, r := range rs {
			if within(path, r) {
				return true
			}
		}
		for dir := range stateDirs {
			if path == dir {
				return true
			}
			if filepath.Dir(path) == dir && stateNames[dir][filepath.Base(path)] {
				return true
			}
		}
		return false
	}
	var rootsNow []string
	refresh := func() {
		rootsNow = roots()
		if p.ModsDir != "" {
			addDir(filepath.Clean(p.ModsDir))
			if entries, err := os.ReadDir(p.ModsDir); err == nil {
				for _, e := range entries {
					if e.IsDir() {
						addDir(filepath.Join(p.ModsDir, e.Name()))
					}
				}
			}
		}
		addTree(filepath.Clean(p.DownloadedDir))
		for _, r := range rootsNow {
			addTree(r)
		}
		for dir := range stateDirs {
			addDir(dir)
		}
		// Parents of the targets, so a missing folder that appears is seen.
		for _, t := range targets {
			if t != "" {
				addDir(filepath.Dir(t))
			}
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
				if !relevant(ev.Name, rootsNow) {
					continue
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

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	if dir == "" {
		return false
	}
	dir = filepath.Clean(dir)
	if path == dir {
		return true
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
