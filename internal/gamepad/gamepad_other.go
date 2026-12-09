//go:build !linux

package gamepad

import "context"

// Watch does nothing outside Linux: on macOS the page uses the browser
// Gamepad API.
func Watch(ctx context.Context, _ func(Event), _ func() bool) { <-ctx.Done() }
