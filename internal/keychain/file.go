package keychain

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// File keeps the key in one file that only the user can read (mode 0600, in a
// 0700 folder). It is the Linux store: a desktop secret service is not there
// over SSH or in Game Mode, and the file works the same everywhere.
type File struct {
	Path string
}

// DefaultFilePath is $XDG_CONFIG_HOME/patchwire/nexus-api-key, else
// ~/.config/patchwire/nexus-api-key.
func DefaultFilePath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "patchwire", Account)
}

// Get implements Store. A file that others can read is refused, so a key
// copied in by hand with loose permissions is not used.
func (f File) Get() (string, error) {
	info, err := os.Stat(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s can be read by other users. Run: chmod 600 %q", f.Path, f.Path)
	}
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", ErrNotFound
	}
	return key, nil
}

// Exists implements Store.
func (f File) Exists() (bool, error) {
	_, err := os.Stat(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Set implements Store. The key is written to a temp file created 0600 and
// renamed into place, so it is never readable by others, even briefly.
func (f File) Set(key string) error {
	dir := filepath.Dir(f.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(key + "\n"); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.Path)
}

// Delete implements Store.
func (f File) Delete() error {
	err := os.Remove(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
