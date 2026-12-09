package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogErrorAppendsAndRotates(t *testing.T) {
	a := &App{}
	if err := a.LogError("build", "x"); err == nil {
		t.Fatal("no path, no error")
	}
	a.ErrorLogPath = filepath.Join(t.TempDir(), "logs", "errors.log")
	if err := a.LogError("build", "scc missing\nsecond line"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(a.ErrorLogPath)
	if !strings.Contains(string(data), "| build\n    scc missing\n    second line\n") {
		t.Fatalf("log = %q", data)
	}
	if err := os.WriteFile(a.ErrorLogPath, make([]byte, errLogMax+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.LogError("ui", "after"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.ErrorLogPath + ".1"); err != nil {
		t.Fatal("not rotated")
	}
}
