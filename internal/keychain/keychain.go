// Package keychain keeps the Nexus personal API key: in the macOS Keychain on
// macOS, and on Linux in a file only the user can read (see File).
// On macOS the key is a generic password with service "PatchWire" and account
// "nexus-api-key". It is never passed on a command line and never written to a
// log. Tests use Memory or a File in a temp folder, not the real Keychain.
package keychain

import (
	"errors"
	"sync"
)

// Service and Account name the Keychain item.
const (
	Service = "PatchWire"
	Account = "nexus-api-key"
)

// ErrNotFound is returned by Get when no key is stored.
var ErrNotFound = errors.New("no key is stored")

// Store keeps one secret.
type Store interface {
	// Get returns the stored key, or ErrNotFound.
	Get() (string, error)
	// Exists says whether a key is stored without reading it, so it never
	// asks the system for access to the secret.
	Exists() (bool, error)
	// Set stores key, replacing any earlier one.
	Set(key string) error
	// Delete removes the key. Deleting when none is stored is not an error.
	Delete() error
}

// Memory is an in-memory Store for tests.
type Memory struct {
	mu  sync.Mutex
	key string
	set bool
	// Err, when set, is returned by every call.
	Err error
}

// Get implements Store.
func (m *Memory) Get() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return "", m.Err
	}
	if !m.set {
		return "", ErrNotFound
	}
	return m.key, nil
}

// Exists implements Store.
func (m *Memory) Exists() (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.set, m.Err
}

// Set implements Store.
func (m *Memory) Set(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	m.key, m.set = key, true
	return nil
}

// Delete implements Store.
func (m *Memory) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	m.key, m.set = "", false
	return nil
}
