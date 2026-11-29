package importer

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestParseFilenameNewFormat covers the Nexus name shape with a stamp such as
// 2026-11-13T12-12Z in place of the old unix time.
func TestParseFilenameNewFormat(t *testing.T) {
	stamp := time.Date(2026, 11, 13, 12, 12, 0, 0, time.UTC)
	cases := []struct {
		in      string
		name    string
		id      int
		version string
		up      time.Time
	}{
		{"Test of Loyalty Main Menu Music 12507 2.0 2026-11-13T12-12Z gMz5MuE7D.zip", "Test of Loyalty Main Menu Music", 12507, "2.0", stamp},
		{"Mod 2077 Edition 4521 1.2 2026-01-02T03-04Z abC9.zip", "Mod 2077 Edition", 4521, "1.2", time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)},
		{"Test of Loyalty Main Menu Music 12507 2.0 2026-11-13T12-12Z gMz5MuE7D (1).zip", "Test of Loyalty Main Menu Music", 12507, "2.0", stamp},
		{"/dl/Fix 77 1.0.3 2026-11-13T12-12Z x1.7z", "Fix", 77, "1.0.3", stamp},
		{"Fix 77 v1.2 2026-11-13T12-12Z x1.rar", "Fix", 77, "v1.2", stamp},
		{"Fix 78 1.0b 2026-11-13T12-12Z x1.zip", "Fix", 78, "1.0b", stamp},
	}
	for _, c := range cases {
		got := ParseFilename(c.in)
		if !got.Matched || got.Name != c.name || got.ModID != c.id || got.Version != c.version {
			t.Errorf("ParseFilename(%q) = %+v, want %s/%d/%s matched", c.in, got, c.name, c.id, c.version)
		}
		if !got.Uploaded.Equal(c.up) {
			t.Errorf("ParseFilename(%q) upload time = %v, want %v", c.in, got.Uploaded, c.up)
		}
	}
}

// TestParseFilenameNewFormatFallback checks names that do not fit the new
// shape fall back to the bare file name, as the old shape does.
func TestParseFilenameNewFormatFallback(t *testing.T) {
	cases := []struct {
		in   string
		name string
	}{
		{"Name 12 1.0 2026-11-13T12-12Z.zip", "Name 12 1.0 2026-11-13T12-12Z"},       // no suffix
		{"Name 12 1.0 2026-13-13T12-12Z ab.zip", "Name 12 1.0 2026-13-13T12-12Z ab"}, // month 13
		{"Name 12 2026-11-13T12-12Z ab.zip", "Name 12 2026-11-13T12-12Z ab"},         // no version
		{"my cool mod 2026-11-13T12-12Z ab.zip", "my cool mod 2026-11-13T12-12Z ab"},
	}
	for _, c := range cases {
		got := ParseFilename(c.in)
		if got.Matched || got.ModID != 0 || got.Name != c.name {
			t.Errorf("ParseFilename(%q) = %+v, want name %q unmatched", c.in, got, c.name)
		}
	}
}

// TestScanDownloadsKeepsNewFormatNames checks a new-format name counts as
// Nexus-named for the Downloads-only rule.
func TestScanDownloadsKeepsNewFormatNames(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	e := newEnv(t)
	dl := filepath.Join(home, "Downloads")
	_ = os.MkdirAll(dl, 0o755)
	mkZip(t, dl, "Nexus Mod 5 1.0 2026-11-13T12-12Z ab1.zip", files("r6/scripts/N/n.reds", goodReds)...)
	mkZip(t, dl, "plain.zip", files("r6/scripts/P/p.reds", goodReds)...)
	reps, err := e.im.Scan(dl)
	if err != nil {
		t.Fatal(err)
	}
	if len(reps) != 1 || reps[0].Filename != "Nexus Mod 5 1.0 2026-11-13T12-12Z ab1.zip" {
		t.Fatalf("Downloads scan = %+v, want the new-format archive only", reps)
	}
}
