package app

import (
	"strings"
	"testing"
)

func TestCheckNexusModNeedsAKeyThenAnswers(t *testing.T) {
	a, _, _ := newApp(t) // no Keys: Nexus is not available
	if _, err := a.CheckNexusMod("12507"); err == nil {
		t.Fatal("want an error without a keychain")
	}

	a, _, keys, _, _ := nexusHarness(t)
	_, err := a.CheckNexusMod("12507")
	if err == nil || err.Error() != "Add your Nexus API key in Settings to check a mod's files." {
		t.Fatalf("no key: %v", err)
	}
	_ = keys.Set(nexusTestKey)
	got, err := a.CheckNexusMod("https://www.nexusmods.com/cyberpunk2077/mods/12507?tab=files")
	if err != nil || got.ModID != 12507 || got.Name != "Mod 12507" || got.Files == nil {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := a.CheckNexusMod("https://www.nexusmods.com/skyrim/mods/1"); err == nil || !strings.Contains(err.Error(), "another game") {
		t.Fatalf("other game: %v", err)
	}
}
