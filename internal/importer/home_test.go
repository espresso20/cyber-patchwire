package importer

import (
	"fmt"
	"os"
	"testing"
)

// TestMain points HOME at a throwaway folder, so any fallback to the real home
// (crash reports, the CD Projekt Red folder) lands in temp, never in ~/Library.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "patchwire-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.Setenv("HOME", home); err != nil {
		fmt.Fprintln(os.Stderr, err)
		_ = os.RemoveAll(home)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
