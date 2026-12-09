// Command patchwire-app is the desktop app: a window over the same Go code the
// terminal app runs. The page is in frontend/dist; internal/app is what it calls.
package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/espresso20/cyber-patchwire/internal/app"
	"github.com/espresso20/cyber-patchwire/internal/boot"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/keychain"
	"github.com/espresso20/cyber-patchwire/internal/logview"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	platformSetup()
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	// A start-up failure is shown in a dialog once the window runtime is up.
	paths, repoErr := boot.Paths(config.OSEnv, exe, cwd)
	a := app.New(app.Unavailable(repoErr))
	if repoErr == nil {
		be := app.NewReal(paths)
		be.Keys = keychain.New()
		be.CompatOnline = true
		a = app.New(be)
		a.ErrorLogPath = filepath.Join(filepath.Dir(paths.ToolLog), logview.ErrorLog)
	}
	opts := &options.App{
		Title:            "PatchWire",
		Width:            1180,
		Height:           820,
		MinWidth:         760,
		MinHeight:        560,
		BackgroundColour: &options.RGBA{R: 0x0B, G: 0x0B, B: 0x12, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		// The page registers runtime.OnFileDrop for the Add mods screen. Without
		// this the webview never reports the real paths of dropped files.
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
		OnStartup: func(ctx context.Context) {
			a.Emit = func(event string, data ...any) { runtime.EventsEmit(ctx, event, data...) }
			platformStart(ctx, a.Emit)
			// The update helper waits for this process to exit before it swaps the app.
			a.Quit = func() { runtime.Quit(ctx) }
			a.PickDir = func() (string, error) {
				return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{
					Title:                "Choose the Cyberpunk 2077 folder",
					CanCreateDirectories: false,
				})
			}
			a.PickModsDir = func(start string) (string, error) {
				return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{
					Title:                "Choose your mods folder",
					DefaultDirectory:     start,
					CanCreateDirectories: true,
				})
			}
			a.PickSaveProfile = func(name string) (string, error) {
				return runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
					Title:           "Export profile",
					DefaultFilename: name,
					Filters:         []runtime.FileFilter{{DisplayName: "PatchWire profile (*.patchwire-profile)", Pattern: "*.patchwire-profile"}},
				})
			}
			a.PickOpenProfile = func() (string, error) {
				return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
					Title:   "Import profile",
					Filters: []runtime.FileFilter{{DisplayName: "PatchWire profile (*.patchwire-profile)", Pattern: "*.patchwire-profile"}},
				})
			}
			if repoErr == nil {
				// The daily PatchWire and Nexus checks run in the background. The
				// Nexus one does nothing without a stored key.
				a.StartBackgroundChecks()
				a.StartModWatch()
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
				Message: "Private redscript mods for Cyberpunk 2077 on macOS.\n\nFan-made tool. Not affiliated with or endorsed by CD PROJEKT RED. Cyberpunk 2077 is a trademark of CD PROJEKT S.A.",
			},
		},
	}
	platformOptions(opts)
	return wails.Run(opts)
}
