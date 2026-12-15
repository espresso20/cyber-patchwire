// Package gamepad reads game controllers straight from Linux input devices
// and reports button presses to the app's page.
//
// The page cannot rely on the browser Gamepad API: WebKitGTK passes
// controller input only to a window the window system marks active, and in
// gamescope (Game Mode on a handheld) the app's window is never marked so.
// Reading /dev/input here works in every session.
package gamepad

// Button names sent to the page. Directions come from the D-pad and the
// left stick.
const (
	Up    = "up"
	Down  = "down"
	Left  = "left"
	Right = "right"
	A     = "a"
	B     = "b"
	X     = "x"
	Y     = "y"
	LB    = "lb"
	RB    = "rb"
	View  = "view"
	Start = "start"
)

// Event is one change: a button pressed or released, or the right stick's
// vertical position for scrolling (Button "scroll", Value from -1 to 1).
type Event struct {
	Button string  `json:"b"`
	Down   bool    `json:"d"`
	Value  float64 `json:"v,omitempty"`
}

// Scroll is the Button of right-stick events.
const Scroll = "scroll"
