package actionlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordRenamesLegacyLogOnFirstWrite(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "cp2077.log")
	logFile := filepath.Join(dir, "patchwire.log")
	if err := os.WriteFile(legacy, []byte("old line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Record(logFile, "status", "ok", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); err == nil {
		t.Fatal("legacy cp2077.log still exists after the first write")
	}
	got, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(got), "old line\n") || !strings.Contains(string(got), "| status | ok | -") {
		t.Fatalf("patchwire.log = %q", got)
	}
}

func TestRecordKeepsLegacyLogWhenNewLogExists(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "cp2077.log")
	logFile := filepath.Join(dir, "patchwire.log")
	if err := os.WriteFile(legacy, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logFile, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Record(logFile, "status", "ok", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatal("legacy log was touched although patchwire.log exists")
	}
}
