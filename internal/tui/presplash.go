package tui

import (
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/espresso20/cyber-patchwire/internal/ui"
)

// imageSplashTime is how long the inline-image splash stays up.
const imageSplashTime = 1200 * time.Millisecond

// start runs the program. On a terminal that takes the inline-image splash,
// the image is drawn first: the renderer measures and diffs lines, so it
// cannot carry an image escape in View(). The splash enters the alternate
// screen, the program then enters it again and leaves it once, which puts
// the user back on the normal screen.
func start(m *Model) error {
	if showImageSplash(m) {
		m.imageShown = true
		m.splashFrame = ui.SplashFinalFrame
	}
	_, err := tea.NewProgram(m).Run()
	return err
}

// showImageSplash draws the image splash and waits for the timeout or a key.
// It reports whether the splash was shown.
func showImageSplash(m *Model) bool {
	in, out := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if m.th.Plain || !term.IsTerminal(in) || !term.IsTerminal(out) {
		return false
	}
	cols, rows, err := term.GetSize(out)
	if err != nil || ui.SplashMode(m.getenv, cols, rows, m.th.Plain) != ui.ModeImage {
		return false
	}
	screen := ui.ImageSplashScreen(cols, rows)
	if screen == "" {
		return false
	}
	old, err := term.MakeRaw(in)
	if err != nil {
		return false
	}
	_, _ = os.Stdout.WriteString("\x1b[?1049h" + screen)
	waitForKey(in, imageSplashTime)
	drainInput(in)
	_ = term.Restore(in, old)
	_, _ = os.Stdout.WriteString("\x1b[2J\x1b[H")
	return true
}

// waitForKey returns after d or when fd has input, and reads that one byte.
// It polls, so no goroutine is left holding a read on stdin that would take
// the first key meant for the program.
func waitForKey(fd int, d time.Duration) {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, int(d.Milliseconds()))
	if err != nil || n == 0 {
		return
	}
	var b [1]byte
	_, _ = unix.Read(fd, b[:])
}

// drainInput discards the rest of a key's bytes, such as an arrow key's escape
// sequence, so they do not reach the menu as typing.
func drainInput(fd int) {
	var buf [64]byte
	for {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		if n, err := unix.Poll(fds, 25); err != nil || n == 0 {
			return
		}
		if n, _ := unix.Read(fd, buf[:]); n <= 0 {
			return
		}
	}
}
