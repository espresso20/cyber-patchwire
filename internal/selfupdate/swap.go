package selfupdate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// helperScript replaces the old app with the new one after PatchWire has quit.
// The paths arrive as arguments, so nothing in it is built from file names.
// It never deletes the old app: it moves it to the Trash, so the player can
// get it back. PATCHWIRE_UPDATE_TICKS is how many half seconds it waits for
// PatchWire to quit; tests lower it.
const helperScript = `#!/bin/sh
# Written by PatchWire for one update. It deletes itself when it is done.
# usage: apply.sh PID OLD_APP NEW_APP WORK_DIR
pid=$1
old=$2
new=$3
work=$4
ticks=${PATCHWIRE_UPDATE_TICKS:-60}

# 1. Wait for PatchWire to quit, up to 30 seconds. If it does not, change nothing.
n=0
while kill -0 "$pid" 2>/dev/null; do
	n=$((n + 1))
	if [ "$n" -gt "$ticks" ]; then
		exit 1
	fi
	sleep 0.5
done

# 2. Move the old app to the Trash.
trash="$HOME/.Trash"
name=$(basename "$old")
dest="$trash/$name"
if [ -e "$dest" ]; then
	dest="$trash/${name%.app} $(date +%Y-%m-%d-%H%M%S).app"
fi
if ! mv "$old" "$dest" 2>/dev/null; then
	dest=""
	osascript -e 'on run argv' -e 'tell application "Finder" to delete (POSIX file (item 1 of argv) as alias)' -e 'end run' "$old" >/dev/null 2>&1
	if [ -e "$old" ]; then
		open "$old"
		exit 1
	fi
fi

# 3. Move the new app into place. If that fails, put the old one back.
if ! mv "$new" "$old"; then
	if [ -n "$dest" ]; then
		mv "$dest" "$old"
		open "$old"
	else
		open -R "$new"
	fi
	exit 1
fi

# 4. Open it.
open "$old"

# 5. Tidy up. Nothing here removes a folder with files in it.
rm -f "$work/PatchWire.zip" "$0"
rmdir "$work/extract" "$work" 2>/dev/null
exit 0
`

// BundleOf returns the .app folder that holds the executable exe, or false
// when exe is not inside one.
func BundleOf(exe string) (string, bool) {
	dir := filepath.Dir(exe)
	for dir != "/" && dir != "." && dir != "" {
		if strings.HasSuffix(dir, ".app") {
			return dir, true
		}
		dir = filepath.Dir(dir)
	}
	return "", false
}

// Writable says whether files can be created in dir.
func Writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".patchwire-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// Outcome says what Install did.
type Outcome struct {
	// Restarting is true when the helper was started and the app must quit now.
	Restarting bool `json:"restarting"`
	// Revealed is the path shown in Finder when PatchWire could not swap itself.
	Revealed string `json:"revealed"`
	// Message is for the player.
	Message string `json:"message"`
}

// Swapper starts the helper that replaces the running app.
type Swapper struct {
	// Exe is the running executable, os.Executable().
	Exe string
	// Pid is the running process, os.Getpid().
	Pid int
	// Writable says whether the folder holding the old app can be changed. Nil
	// means the real test.
	Writable func(dir string) bool
	// Start runs the helper detached. Nil means the real sh, in its own session.
	Start func(script string, args ...string) error
	// Reveal shows a path in Finder. Nil means open -R.
	Reveal func(path string) error
}

func (s Swapper) writable(dir string) bool {
	if s.Writable != nil {
		return s.Writable(dir)
	}
	return Writable(dir)
}

func (s Swapper) start(script string, args ...string) error {
	if s.Start != nil {
		return s.Start(script, args...)
	}
	cmd := exec.Command("/bin/sh", append([]string{script}, args...)...) //nolint:gosec // the script PatchWire just wrote, with paths it chose
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// RevealPath shows path in Finder.
func (s Swapper) RevealPath(path string) error { return s.reveal(path) }

func (s Swapper) reveal(path string) error {
	if s.Reveal != nil {
		return s.Reveal(path)
	}
	return exec.Command("open", "-R", path).Run() //nolint:gosec // a path PatchWire made
}

// Swap starts the helper for p, or, when PatchWire cannot replace itself where
// it runs, shows the new app in Finder. It does not quit the app: the caller
// does that when Outcome.Restarting is true.
func (s Swapper) Swap(p Prepared) (Outcome, error) {
	old, ok := BundleOf(s.Exe)
	if !ok || !s.writable(filepath.Dir(old)) {
		return s.fallback(p, old, ok)
	}
	script := filepath.Join(p.Dir, "apply.sh")
	if err := os.WriteFile(script, []byte(helperScript), 0o700); err != nil { //nolint:gosec // an executable the helper needs, in the private work folder
		return Outcome{}, errors.New("could not write the update helper: " + err.Error())
	}
	if err := s.start(script, strconv.Itoa(s.Pid), old, p.App, p.Dir); err != nil {
		return Outcome{}, errors.New("could not start the update helper: " + err.Error())
	}
	return Outcome{Restarting: true, Message: "The update is verified. PatchWire closes now and opens again as the new version."}, nil
}

func (s Swapper) fallback(p Prepared, old string, inBundle bool) (Outcome, error) {
	_ = os.Remove(filepath.Join(p.Dir, "PatchWire.zip"))
	if err := s.reveal(p.App); err != nil {
		return Outcome{}, errors.New("could not show the new PatchWire in Finder: " + err.Error())
	}
	where := "the folder PatchWire runs from"
	if inBundle {
		where = filepath.Dir(old)
	}
	return Outcome{
		Revealed: p.App,
		Message:  "PatchWire cannot replace itself in " + where + ". The new PatchWire is verified and shown in Finder. Drag PatchWire into Applications, replacing the old one.",
	}, nil
}
