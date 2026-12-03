package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const censorFixture = `{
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

func TestGameOptionsAndSetter(t *testing.T) {
	a, r, f := newApp(t)
	f.SavesRunning = func() (bool, error) { return false, nil }

	// No settings file yet: unavailable, with a sentence.
	if got := a.GameOptions(); got.Unavailable == "" || got.CensorNudity {
		t.Fatalf("no file: %+v", got)
	}

	if err := os.MkdirAll(r.p.UserData, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(r.p.UserData, "UserSettings.json")
	if err := os.WriteFile(file, []byte(censorFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := a.GameOptions(); got.Unavailable != "" || !got.CensorNudity {
		t.Fatalf("censored file: %+v", got)
	}

	// The game runs: refused, with the sentence, file untouched.
	f.SavesRunning = func() (bool, error) { return true, nil }
	err := a.SetCensorNudity(false)
	if err == nil || !strings.Contains(err.Error(), "Quit Cyberpunk 2077") {
		t.Fatalf("running err = %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != censorFixture {
		t.Error("file changed while the game ran")
	}

	f.SavesRunning = func() (bool, error) { return false, nil }
	if err := a.SetCensorNudity(false); err != nil {
		t.Fatal(err)
	}
	if got := a.GameOptions(); got.CensorNudity || got.Unavailable != "" {
		t.Fatalf("after set: %+v", got)
	}
	if b, _ := os.ReadFile(file); string(b) != strings.Replace(censorFixture, `"value": true`, `"value": false`, 1) {
		t.Error("set changed more than the value")
	}
	// The backup goes under the data root.
	if m, _ := filepath.Glob(filepath.Join(r.p.Repo, "backups", "usersettings", "UserSettings-*.json")); len(m) != 1 {
		t.Errorf("backups = %v", m)
	}
}
