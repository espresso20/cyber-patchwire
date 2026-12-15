package app

import (
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/hostos"
)

// PlatformInfo tells the page where it runs.
type PlatformInfo struct {
	// Name is macOS or Linux, for the footer.
	Name string `json:"name"`
	// Linux is true for the Windows game under Proton.
	Linux bool `json:"linux"`
	// GameMode is true in a gamescope session (Game Mode on a handheld), where
	// the page expects a controller and touch rather than a mouse.
	GameMode bool `json:"gameMode"`
}

// Platform says where the app runs.
func (a *App) Platform() PlatformInfo {
	name := "macOS"
	if config.Host == config.Linux {
		name = "Linux"
	}
	return PlatformInfo{Name: name, Linux: config.Host == config.Linux, GameMode: hostos.GameModeSession()}
}
