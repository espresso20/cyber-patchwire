package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const nudityFixture = `{
  "version": 152,
  "data": [
    {
      "group_name": "/gameplay/misc",
      "options": [
        {
          "name": "CensorNudity",
          "type": "bool",
          "value": true,
          "default_value": false
        }
      ]
    }
  ]
}
`

func nudityHarness(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t, "")
	h.app.SavesRunning = func() (bool, error) { return false, nil }
	if err := os.MkdirAll(h.p.UserData, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(h.p.UserData, "UserSettings.json")
	if err := os.WriteFile(file, []byte(nudityFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	return h, file
}

func TestGameNudityShowAndSet(t *testing.T) {
	h, file := nudityHarness(t)
	if code, out, _ := h.run("game", "nudity"); code != 0 || strings.TrimSpace(out) != "censored" {
		t.Fatalf("show: exit %d, %q", code, out)
	}
	if code, out, errOut := h.run("game", "nudity", "uncensor"); code != 0 || !strings.Contains(out, "Nudity is now uncensored.") {
		t.Fatalf("uncensor: exit %d, %q, %q", code, out, errOut)
	}
	b, _ := os.ReadFile(file)
	if string(b) != strings.Replace(nudityFixture, `"value": true`, `"value": false`, 1) {
		t.Error("file differs by more than the value")
	}
	if _, out, _ := h.run("game", "nudity"); strings.TrimSpace(out) != "uncensored" {
		t.Fatalf("show after: %q", out)
	}
	if code, out, _ := h.run("game", "nudity", "uncensor"); code != 0 || !strings.Contains(out, "Already uncensored.") {
		t.Fatalf("repeat: exit %d, %q", code, out)
	}
	if code, out, _ := h.run("game", "nudity", "censor"); code != 0 || !strings.Contains(out, "Nudity is now censored.") {
		t.Fatalf("censor: exit %d, %q", code, out)
	}
	if m, _ := filepath.Glob(filepath.Join(h.p.Repo, "backups", "usersettings", "UserSettings-*.json")); len(m) != 2 {
		t.Errorf("backups = %v", m)
	}
}

func TestGameNudityRefusedWhileGameRuns(t *testing.T) {
	h, file := nudityHarness(t)
	h.app.SavesRunning = func() (bool, error) { return true, nil }
	code, _, errOut := h.run("game", "nudity", "uncensor")
	if code != 1 || !strings.Contains(errOut, "Quit Cyberpunk 2077 first.") {
		t.Fatalf("exit %d, err %s", code, errOut)
	}
	if b, _ := os.ReadFile(file); string(b) != nudityFixture {
		t.Error("file changed while the game ran")
	}
}

func TestGameNudityMissingFileAndBadArg(t *testing.T) {
	h := newHarness(t, "")
	h.app.SavesRunning = func() (bool, error) { return false, nil }
	if code, _, errOut := h.run("game", "nudity"); code != 1 || !strings.Contains(errOut, "UserSettings.json was not found") {
		t.Fatalf("exit %d, err %s", code, errOut)
	}
	h, _ = nudityHarness(t)
	if code, _, errOut := h.run("game", "nudity", "maybe"); code != 1 || !strings.Contains(errOut, "Use censor or uncensor") {
		t.Fatalf("exit %d, err %s", code, errOut)
	}
}
