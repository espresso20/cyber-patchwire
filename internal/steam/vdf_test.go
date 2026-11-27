package steam

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAppLaunchOptionsReadsOnlyTheAppBlock(t *testing.T) {
	found, opts := AppLaunchOptions(readFixture(t, "localconfig.vdf"), AppID)
	if !found {
		t.Fatal("block for 1091500 not found")
	}
	if opts != "-skipStartScreen -noIntro" {
		t.Errorf("options = %q", opts)
	}
}

func TestBlockWithoutLaunchOptionsIsFoundButEmpty(t *testing.T) {
	text := `"UserLocalConfigStore" { "Software" { "Valve" { "Steam" { "apps" {
		"1091500" { "LastPlayed" "1" }
	} } } } }`
	found, opts := AppLaunchOptions(text, AppID)
	if !found || opts != "" {
		t.Errorf("found=%v options=%q, want found and empty", found, opts)
	}
}

func TestNoBlockMeansNotFound(t *testing.T) {
	text := `"UserLocalConfigStore" { "Software" { "Steam" { "apps" { "730" { "LaunchOptions" "-novid" } } } } }`
	found, opts := AppLaunchOptions(text, AppID)
	if found || opts != "" {
		t.Errorf("found=%v options=%q, want not found", found, opts)
	}
}

// The Python scan reads LaunchOptions under the app id even outside "apps",
// and does not count the block as found. Port kept as is.
func TestAppIDOutsideAppsIsNotAnApp(t *testing.T) {
	text := `"x" { "1091500" { "LaunchOptions" "-skipStartScreen" } }`
	found, opts := AppLaunchOptions(text, AppID)
	if found || opts != "-skipStartScreen" {
		t.Errorf("found=%v options=%q, want not found and the options read", found, opts)
	}
}

func TestKeyWithoutValueDoesNotCountAsBlock(t *testing.T) {
	text := `"Steam" { "apps" { "1091500" } }`
	if found, _ := AppLaunchOptions(text, AppID); found {
		t.Error("a bare key with no block was counted as the app")
	}
}

func TestEscapedQuotesInValues(t *testing.T) {
	text := `"Steam" { "apps" { "1091500" { "LaunchOptions" "-name \"x y\"" } } }`
	_, opts := AppLaunchOptions(text, AppID)
	if opts != `-name \"x y\"` {
		t.Errorf("options = %q", opts)
	}
}

func TestLibraryPathsNewFormat(t *testing.T) {
	got := LibraryPaths(readFixture(t, "libraryfolders.vdf"))
	want := []string{"/Users/tester/Library/Application Support/Steam", "/Volumes/Games/SteamLibrary"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("paths = %q, want %q", got, want)
	}
}

func TestLibraryPathsOldFormat(t *testing.T) {
	text := "\"LibraryFolders\"\n{\n\t\"TimeNextStatsReport\"\t\"1\"\n\t\"1\"\t\"/Volumes/Old\"\n}\n"
	got := LibraryPaths(text)
	if !reflect.DeepEqual(got, []string{"/Volumes/Old"}) {
		t.Errorf("paths = %q", got)
	}
}

func TestReadLibraryFoldersAddsSteamFirstAndDedupes(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "steamapps"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := readFixture(t, "libraryfolders.vdf")
	if err := os.WriteFile(filepath.Join(dir, "steamapps", "libraryfolders.vdf"), []byte(strings.ReplaceAll(data, "/Volumes/Games/SteamLibrary", dir+"/")), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadLibraryFolders(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != dir {
		t.Errorf("folders = %q", got)
	}
}

func TestReadLibraryFoldersMissingFileIsEmpty(t *testing.T) {
	got, err := ReadLibraryFolders(t.TempDir())
	if err != nil || got != nil {
		t.Errorf("got %q, %v; want nil, nil", got, err)
	}
}
