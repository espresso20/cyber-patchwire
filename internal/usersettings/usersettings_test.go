package usersettings

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixture has the real nesting: version, data[] of groups, options[] inside.
// CensorNudity also appears in another group to prove the group scoping.
func fixture(censored bool) string {
	v := "false"
	if censored {
		v = "true"
	}
	return `{
  "version": 152,
  "data": [
    {
      "group_name": "/gameplay/other",
      "options": [
        {
          "name": "CensorNudity",
          "type": "bool",
          "value": true,
          "default_value": false
        }
      ]
    },
    {
      "options": [
        {
          "name": "CensorRegion",
          "type": "bool",
          "value": true,
          "default_value": false
        },
        {
          "name": "CensorNudity",
          "type": "bool",
          "value": ` + v + `,
          "default_value": false
        }
      ],
      "group_name": "/gameplay/misc"
    }
  ]
}
`
}

func setup(t *testing.T, content string) (userData, dataDir string) {
	t.Helper()
	userData, dataDir = t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(userData, FileName), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return
}

func opts(running bool) Options {
	return Options{Running: func() (bool, error) { return running, nil }}
}

func read(t *testing.T, userData string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(userData, FileName))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRead(t *testing.T) {
	for _, want := range []bool{true, false} {
		ud, _ := setup(t, fixture(want))
		got, err := ReadCensorNudity(ud)
		if err != nil || got != want {
			t.Errorf("want %v, got %v, %v", want, got, err)
		}
	}
}

func TestReadIgnoresOtherGroup(t *testing.T) {
	// The other group says true; the misc group says false.
	ud, _ := setup(t, fixture(false))
	if got, _ := ReadCensorNudity(ud); got {
		t.Error("read the CensorNudity from the wrong group")
	}
}

func TestToggleBothWaysChangesOnlyTheValue(t *testing.T) {
	ud, dd := setup(t, fixture(true))
	if err := opts(false).SetCensorNudity(ud, dd, false); err != nil {
		t.Fatal(err)
	}
	if got := read(t, ud); got != fixture(false) {
		t.Errorf("file after uncensor differs by more than the value:\n%s", got)
	}
	// The other group's value is still true.
	if strings.Count(read(t, ud), `"value": true`) != 2 {
		t.Error("other values changed")
	}
	if err := opts(false).SetCensorNudity(ud, dd, true); err != nil {
		t.Fatal(err)
	}
	if got := read(t, ud); got != fixture(true) {
		t.Errorf("file after censor differs:\n%s", got)
	}
}

func TestNoOpWhenUnchanged(t *testing.T) {
	ud, dd := setup(t, fixture(true))
	if err := opts(false).SetCensorNudity(ud, dd, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dd, "backups")); !os.IsNotExist(err) {
		t.Error("a no-op made a backup")
	}
	if read(t, ud) != fixture(true) {
		t.Error("file changed")
	}
}

func TestMissingFile(t *testing.T) {
	ud, dd := t.TempDir(), t.TempDir()
	if _, err := ReadCensorNudity(ud); !errors.Is(err, ErrNoFile) {
		t.Errorf("read err = %v", err)
	}
	if err := opts(false).SetCensorNudity(ud, dd, true); !errors.Is(err, ErrNoFile) {
		t.Errorf("set err = %v", err)
	}
}

func TestMissingOption(t *testing.T) {
	cases := map[string]string{
		"no option":        `{"version":152,"data":[{"group_name":"/gameplay/misc","options":[{"name":"CensorRegion","type":"bool","value":true}]}]}`,
		"wrong group only": `{"version":152,"data":[{"group_name":"/gameplay/other","options":[{"name":"CensorNudity","type":"bool","value":true}]}]}`,
	}
	for name, c := range cases {
		ud, dd := setup(t, c)
		if _, err := ReadCensorNudity(ud); !errors.Is(err, ErrNoOption) {
			t.Errorf("%s: read err = %v", name, err)
		}
		if err := opts(false).SetCensorNudity(ud, dd, false); !errors.Is(err, ErrNoOption) {
			t.Errorf("%s: set err = %v", name, err)
		}
		if read(t, ud) != c {
			t.Errorf("%s: file changed", name)
		}
	}
}

func TestInvalidJSONAndNonBool(t *testing.T) {
	ud, _ := setup(t, `{"data": [`)
	if _, err := ReadCensorNudity(ud); err == nil {
		t.Error("invalid JSON accepted")
	}
	ud, _ = setup(t, `{"data":[{"group_name":"/gameplay/misc","options":[{"name":"CensorNudity","value":"yes"}]}]}`)
	if _, err := ReadCensorNudity(ud); err == nil {
		t.Error("string value accepted")
	}
}

func TestBackupCreatedAndPrunedToFive(t *testing.T) {
	ud, dd := setup(t, fixture(true))
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	censored := true
	for i := 0; i < 8; i++ {
		censored = !censored
		o := Options{Running: func() (bool, error) { return false, nil }, Now: func() time.Time { return base.Add(time.Duration(i) * time.Second) }}
		if err := o.SetCensorNudity(ud, dd, censored); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(dd, "backups", "usersettings")
	ents, err := os.ReadDir(dir)
	if err != nil || len(ents) != 5 {
		t.Fatalf("backups = %d, %v", len(ents), err)
	}
	// Eight toggles at seconds 0..7 make eight backups; the newest five stay.
	if ents[0].Name() != "UserSettings-20260102-030408.json" || ents[4].Name() != "UserSettings-20260102-030412.json" {
		t.Errorf("kept %s .. %s", ents[0].Name(), ents[4].Name())
	}
}

func TestBackupHoldsOriginal(t *testing.T) {
	ud, dd := setup(t, fixture(true))
	o := Options{Running: func() (bool, error) { return false, nil }, Now: func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }}
	if err := o.SetCensorNudity(ud, dd, false); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dd, "backups", "usersettings", "UserSettings-20260102-030405.json"))
	if err != nil || !bytes.Equal(b, []byte(fixture(true))) {
		t.Errorf("backup = %v, %q", err, b)
	}
	// Same second again: a second file, not an overwrite.
	if err := o.SetCensorNudity(ud, dd, true); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(filepath.Join(dd, "backups", "usersettings", "UserSettings-20260102-030405-1.json"))
	if !bytes.Equal(b2, []byte(fixture(false))) {
		t.Error("second backup missing or wrong")
	}
}

func TestRefusesWhileRunning(t *testing.T) {
	ud, dd := setup(t, fixture(true))
	err := opts(true).SetCensorNudity(ud, dd, false)
	if !errors.Is(err, ErrGameActive) {
		t.Fatalf("err = %v", err)
	}
	if read(t, ud) != fixture(true) {
		t.Error("file changed while the game ran")
	}
	if _, err := os.Stat(filepath.Join(dd, "backups")); !os.IsNotExist(err) {
		t.Error("backup made while the game ran")
	}
}

func TestRunningCheckError(t *testing.T) {
	ud, dd := setup(t, fixture(true))
	o := Options{Running: func() (bool, error) { return false, errors.New("boom") }}
	if err := o.SetCensorNudity(ud, dd, false); err == nil || read(t, ud) != fixture(true) {
		t.Errorf("err = %v", err)
	}
}

func TestKeepsFileModeAndLeavesNoTemp(t *testing.T) {
	ud, dd := setup(t, fixture(true))
	if err := os.Chmod(filepath.Join(ud, FileName), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := opts(false).SetCensorNudity(ud, dd, false); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(filepath.Join(ud, FileName))
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}
	ents, _ := os.ReadDir(ud)
	if len(ents) != 1 {
		t.Errorf("leftover files: %v", ents)
	}
}

func TestVerifyRejectsExtraChange(t *testing.T) {
	old := []byte(fixture(true))
	bad := []byte(strings.Replace(fixture(false), `"version": 152`, `"version": 153`, 1))
	if err := verify(old, bad, false); err == nil {
		t.Error("extra change accepted")
	}
	if err := verify(old, []byte(fixture(false)), false); err != nil {
		t.Errorf("clean edit rejected: %v", err)
	}
}
