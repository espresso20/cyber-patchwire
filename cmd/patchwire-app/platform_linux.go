//go:build linux

package main

import (
	_ "embed"
	"os"
	"strconv"

	"github.com/espresso20/cyber-patchwire/internal/hostos"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

// icon is the window icon.
//
//go:embed linux/patchwire.png
var icon []byte

// gameMode reports whether the app runs inside a gamescope session: Game Mode
// on Bazzite, SteamOS and the Steam Deck.
func gameMode() bool { return hostos.GameModeSession() }

// platformSetup runs before the window toolkit starts. In Game Mode the page
// scales itself to the screen (see pad.js), so nothing is set there.
// PATCHWIRE_UI_SCALE (1, 2 or 3) sets GDK_SCALE for desktops where the app
// looks too small. A GDK_SCALE the user set is kept.
func platformSetup() {
	if _, set := os.LookupEnv("GDK_SCALE"); set {
		return
	}
	if v, err := strconv.Atoi(os.Getenv("PATCHWIRE_UI_SCALE")); err == nil && v >= 1 && v <= 3 {
		_ = os.Setenv("GDK_SCALE", strconv.Itoa(v))
	}
}

// platformOptions fills the Linux window options. Small handheld screens
// (the desktop on a 7-inch 1080p screen is about 914x514 at its usual
// scaling) need a smaller minimum size; the page lays itself out for them.
// In Game Mode the window fills the screen, elsewhere it starts maximised.
func platformOptions(o *options.App) {
	o.MinWidth, o.MinHeight = 640, 400
	o.WindowStartState = options.Maximised
	if gameMode() {
		o.WindowStartState = options.Fullscreen
	}
	o.Linux = &linux.Options{
		Icon:             icon,
		ProgramName:      "patchwire",
		WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand,
	}
}
