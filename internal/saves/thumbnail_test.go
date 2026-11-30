package saves

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// thumbFixture makes savesDir/<name>/screenshot.png with body and returns savesDir.
func thumbFixture(t *testing.T, name, body string) string {
	t.Helper()
	savesDir := t.TempDir()
	dir := filepath.Join(savesDir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "screenshot.png"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return savesDir
}

func TestSaveThumbnailHappyPath(t *testing.T) {
	body := "\x89PNG\r\n\x1a\nhand made"
	savesDir := thumbFixture(t, "AutoSave-0", body)
	got, err := SaveThumbnail(savesDir, "AutoSave-0")
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(got, prefix) {
		t.Fatalf("got prefix %.30q, want %q", got, prefix)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(got, prefix))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != body {
		t.Fatalf("decoded body %q, want %q", raw, body)
	}
}

func TestSaveThumbnailRejectsOverCap(t *testing.T) {
	body := strings.Repeat("x", 2*1024*1024+1)
	savesDir := thumbFixture(t, "ManualSave-1", body)
	_, err := SaveThumbnail(savesDir, "ManualSave-1")
	if err == nil {
		t.Fatal("want an error for a screenshot over 2 MB")
	}
	if err.Error() != "The screenshot is too large to show." {
		t.Fatalf("error %q", err)
	}
}

func TestSaveThumbnailRejectsBadNames(t *testing.T) {
	savesDir := thumbFixture(t, "AutoSave-0", "png")
	for _, name := range []string{"", ".", "..", "../AutoSave-0", "AutoSave-0/..", "a/b", `a\b`, `..\AutoSave-0`} {
		if _, err := SaveThumbnail(savesDir, name); err == nil {
			t.Errorf("name %q: want an error", name)
		}
	}
}

func TestSaveThumbnailMissingFileIsAnError(t *testing.T) {
	savesDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(savesDir, "AutoSave-0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveThumbnail(savesDir, "AutoSave-0"); err == nil {
		t.Fatal("want an error when screenshot.png is missing")
	}
}

func TestSaveThumbnailMissingSaveIsAnError(t *testing.T) {
	savesDir := t.TempDir()
	if _, err := SaveThumbnail(savesDir, "AutoSave-9"); err == nil {
		t.Fatal("want an error for a save folder that does not exist")
	}
}
