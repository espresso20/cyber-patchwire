//go:build linux

package keychain

// New returns the Linux store: a file only the user can read.
func New() Store { return File{Path: DefaultFilePath()} }

// Where names the place the key is kept, for help texts.
func Where() string { return DefaultFilePath() + " (readable only by you)" }
