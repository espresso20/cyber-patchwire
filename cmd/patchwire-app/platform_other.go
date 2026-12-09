//go:build !linux

package main

import "github.com/wailsapp/wails/v2/pkg/options"

func gameMode() bool { return false }

func platformSetup() {}

func platformOptions(*options.App) {}
