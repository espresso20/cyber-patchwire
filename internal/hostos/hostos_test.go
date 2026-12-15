package hostos

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// onPlatform sets the platform, the environment and the programs on PATH for
// one test.
func onPlatform(t *testing.T, p config.Platform, env map[string]string, path ...string) {
	t.Helper()
	oldHost, oldLook, oldEnv := config.Host, LookPath, Getenv
	t.Cleanup(func() { config.Host, LookPath, Getenv = oldHost, oldLook, oldEnv })
	config.Host = p
	Getenv = func(k string) string { return env[k] }
	LookPath = func(name string) (string, error) {
		for _, n := range path {
			if n == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestMacCommandsAreUnchanged(t *testing.T) {
	onPlatform(t, config.Mac, nil)
	cases := map[string][2][]string{
		"reveal": {RevealArgv("/a/b.txt"), {"open", "-R", "/a/b.txt"}},
		"text":   {TextArgv("/a/b.txt"), {"open", "-t", "/a/b.txt"}},
		"url":    {URLArgv("steam://rungameid/1091500"), {"open", "steam://rungameid/1091500"}},
		"game":   {GameRunningArgv(), {"pgrep", "-x", "Cyberpunk2077"}},
	}
	for name, c := range cases {
		if !reflect.DeepEqual(c[0], c[1]) {
			t.Errorf("%s: got %q, want %q", name, c[0], c[1])
		}
	}
}

func TestLinuxRevealOpensTheFolder(t *testing.T) {
	onPlatform(t, config.Linux, nil)
	dir := t.TempDir()
	file := filepath.Join(dir, "x.log")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := RevealArgv(file); !reflect.DeepEqual(got, []string{"xdg-open", dir}) {
		t.Errorf("file: %q", got)
	}
	if got := RevealArgv(dir); !reflect.DeepEqual(got, []string{"xdg-open", dir}) {
		t.Errorf("folder: %q", got)
	}
}

func TestLinuxTextUsesATerminalEditorOverSSH(t *testing.T) {
	onPlatform(t, config.Linux, nil, "vi", "nano")
	if got := TextArgv("/f"); !reflect.DeepEqual(got, []string{"nano", "/f"}) {
		t.Errorf("no display: %q", got)
	}
	onPlatform(t, config.Linux, map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "nano")
	if got := TextArgv("/f"); !reflect.DeepEqual(got, []string{"xdg-open", "/f"}) {
		t.Errorf("desktop: %q", got)
	}
}

func TestLinuxSteamURLGoesToSteam(t *testing.T) {
	onPlatform(t, config.Linux, nil, "steam")
	if got := URLArgv("steam://rungameid/1091500"); !reflect.DeepEqual(got, []string{"steam", "steam://rungameid/1091500"}) {
		t.Errorf("steam: %q", got)
	}
	if got := URLArgv("https://example.org"); !reflect.DeepEqual(got, []string{"xdg-open", "https://example.org"}) {
		t.Errorf("web: %q", got)
	}
	if got := GameRunningArgv(); !reflect.DeepEqual(got, []string{"pgrep", "-f", `Cyberpunk2077\.exe`}) {
		t.Errorf("pgrep: %q", got)
	}
}
