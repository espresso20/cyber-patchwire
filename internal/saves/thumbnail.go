package saves

import (
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
)

// maxThumbnailBytes is the largest screenshot.png SaveThumbnail will read.
const maxThumbnailBytes = 2 * 1024 * 1024

// SaveThumbnail returns the screenshot of save folder name under savesDir as a
// PNG data URL. The name must be a direct child folder of savesDir. The file
// is stat-ed first, so a file over the cap is refused without being read.
func SaveThumbnail(savesDir, name string) (string, error) {
	if err := checkSaveName(name); err != nil {
		return "", err
	}
	dir := filepath.Join(savesDir, name)
	st, err := os.Stat(dir)
	if err != nil {
		return "", userErrorf("No save called %s.", name)
	}
	if !st.IsDir() {
		return "", userErrorf("No save called %s.", name)
	}
	p := filepath.Join(dir, "screenshot.png")
	fi, err := os.Stat(p)
	if err != nil {
		return "", userErrorf("Could not read the screenshot for %s: %w", name, err)
	}
	if !fi.Mode().IsRegular() {
		return "", userErrorf("Could not read the screenshot for %s.", name)
	}
	if fi.Size() > maxThumbnailBytes {
		return "", userErrorf("The screenshot is too large to show.")
	}
	f, err := os.Open(p)
	if err != nil {
		return "", userErrorf("Could not read the screenshot for %s: %w", name, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxThumbnailBytes+1))
	if err != nil {
		return "", userErrorf("Could not read the screenshot for %s: %w", name, err)
	}
	if len(data) > maxThumbnailBytes {
		return "", userErrorf("The screenshot is too large to show.")
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data), nil
}
