//go:build linux

package main

import (
	"context"
	_ "embed"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/gamepad"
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
	if consoleUI() {
		o.AssetServer.Middleware = consolePage
	}
	o.Linux = &linux.Options{
		Icon:             icon,
		ProgramName:      "patchwire",
		WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand,
	}
}

// platformStart reads the controllers and passes their buttons to the page
// as "pad" events (see pad.js). While Cyberpunk 2077 runs they are dropped, so
// buttons pressed in the game never act on PatchWire behind it.
func platformStart(ctx context.Context, emit func(string, ...any)) {
	var game atomic.Bool
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			game.Store(hostos.GameRunning())
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	go gamepad.Watch(ctx, func(e gamepad.Event) { emit("pad", e) }, game.Load)
}

// consoleUI says whether the app opens the controller interface
// (console.html) rather than the desktop one: in Game Mode, or when
// PATCHWIRE_UI is console. PATCHWIRE_UI=desktop keeps the desktop one.
func consoleUI() bool {
	switch os.Getenv("PATCHWIRE_UI") {
	case "console":
		return true
	case "desktop":
		return false
	}
	return gameMode()
}

// consolePage serves console.html for the start page. index.html?desktop
// (the Desktop layout row in its settings) still opens the desktop page.
func consolePage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path == "/" || r.URL.Path == "/index.html") && !r.URL.Query().Has("desktop") {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/console.html"
			next.ServeHTTP(w, r2)
			return
		}
		next.ServeHTTP(w, r)
	})
}
