// Command patchwire-app is the desktop app: a window over the same Go code the
// terminal app runs. The page is in frontend/dist; internal/app is what it calls.
package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"github.com/espresso20/cyber-patchwire/internal/app"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

// builtRepo is the repo folder the app was built from, set by make app with
// -ldflags. It is the fallback when the app is not inside the repo any more.
var builtRepo string

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	// A mismatch is shown in a dialog once the window runtime is up.
	repo, repoErr := app.ResolveRepo(config.OSEnv, exe, cwd, builtRepo)
	a := app.New(app.Unavailable(repoErr))
	if repoErr == nil {
		paths, err := config.Load(repo, config.OSEnv)
		if err != nil {
			repoErr = err
			a = app.New(app.Unavailable(err))
		} else {
			a = app.New(app.NewReal(paths))
		}
	}
	return wails.Run(&options.App{
		Title:            "PatchWire",
		Width:            1180,
		Height:           820,
		MinWidth:         760,
		MinHeight:        560,
		BackgroundColour: &options.RGBA{R: 0x0B, G: 0x0B, B: 0x12, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup: func(ctx context.Context) {
			a.Emit = func(event string, data ...any) { runtime.EventsEmit(ctx, event, data...) }
			a.PickDir = func() (string, error) {
				return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{
					Title:                "Choose the Cyberpunk 2077 folder",
					CanCreateDirectories: false,
				})
			}
			if repoErr != nil {
				_, _ = runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
					Type:    runtime.ErrorDialog,
					Title:   "PatchWire",
					Message: repoErr.Error(),
				})
				runtime.Quit(ctx)
			}
		},
		Bind: []any{a},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarDefault(),
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			About: &mac.AboutInfo{
				Title:   "PatchWire",
				Message: "Private redscript mods for Cyberpunk 2077 on macOS.",
			},
		},
	})
}
