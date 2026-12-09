//go:build !(darwin && cgo) && !linux

package keychain

import "errors"

var errUnsupported = errors.New("the Keychain is only available on macOS")

type unsupported struct{}

func (unsupported) Get() (string, error)  { return "", errUnsupported }
func (unsupported) Exists() (bool, error) { return false, errUnsupported }
func (unsupported) Set(string) error      { return errUnsupported }
func (unsupported) Delete() error         { return errUnsupported }

// New returns a Store that refuses everything, for builds without the macOS
// Security framework.
func New() Store { return unsupported{} }

// Where names the place the key is kept, for help texts.
func Where() string { return "the macOS Keychain" }
