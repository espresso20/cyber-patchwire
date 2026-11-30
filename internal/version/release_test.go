package version

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// These tests run the release guards in a throwaway git repo. They never sign,
// build, upload or call gh: make release stops at its guard before any of that,
// and the passing case uses make -n.

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func need(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
}

func run(t *testing.T, dir string, env []string, stdin string, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)
	if out, err := run(t, dir, nil, "", "git", full...); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o755); err != nil { //nolint:gosec // a script in a temp dir
		t.Fatal(err)
	}
}

// scratchRepo is a git repo holding copies of the Makefile and the two scripts,
// a wails.json with productVersion, and a release.local.mk with a made-up
// identity.
func scratchRepo(t *testing.T, product string) string {
	t.Helper()
	need(t, "git", "make", "sh")
	root, dir := repoRoot(t), t.TempDir()
	for _, f := range []string{"Makefile", "tools/release-guard.sh", "tools/publish.sh"} {
		copyFile(t, filepath.Join(root, f), filepath.Join(dir, f))
	}
	wails := `{"info": {"productVersion": "` + product + `"}}` + "\n"
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "patchwire-app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "patchwire-app", "wails.json"), []byte(wails), 0o644); err != nil { //nolint:gosec // temp dir
		t.Fatal(err)
	}
	mk := "SIGN_IDENTITY := Developer ID Application: Test Person (ABCDE12345)\nNOTARY_PROFILE := fake\n"
	if err := os.WriteFile(filepath.Join(dir, "release.local.mk"), []byte(mk), 0o644); err != nil { //nolint:gosec // temp dir
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/dist/\n/release.local.mk\n/RELEASE_NOTES.md\n"), 0o644); err != nil { //nolint:gosec // temp dir
		t.Fatal(err)
	}
	git(t, dir, "init", "-q")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "x")
	return dir
}

func TestReleaseStopsBeforeSigningOnABadVersion(t *testing.T) {
	cases := []struct {
		name    string
		product string
		setup   func(dir string)
		want    string
	}{
		{"no tag", "1.2.3", func(string) {}, "clean version tag"},
		{"tag then a later commit", "1.2.3", func(dir string) {
			git(t, dir, "tag", "v1.2.3")
			git(t, dir, "commit", "-q", "--allow-empty", "-m", "later")
		}, "clean version tag"},
		{"a pre-release tag", "1.2.3", func(dir string) { git(t, dir, "tag", "v1.2.3-rc1") }, "clean version tag"},
		{"changes since the tag", "1.2.3", func(dir string) {
			git(t, dir, "tag", "v1.2.3")
			if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("# edited\n"), 0o644); err != nil { //nolint:gosec // temp dir
				t.Fatal(err)
			}
		}, "clean version tag"},
		{"productVersion differs", "0.1.0", func(dir string) { git(t, dir, "tag", "v1.2.3") }, `productVersion in cmd/patchwire-app/wails.json is "0.1.0"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := scratchRepo(t, c.product)
			c.setup(dir)
			out, err := run(t, dir, nil, "", "make", "release")
			if err == nil {
				t.Fatalf("make release passed its guard:\n%s", out)
			}
			if !strings.Contains(out, c.want) {
				t.Errorf("want %q in:\n%s", c.want, out)
			}
			for _, started := range []string{"codesign", "wails build", "go build", "notarytool"} {
				if strings.Contains(out, started) {
					t.Errorf("%s started before the guard stopped it:\n%s", started, out)
				}
			}
		})
	}
}

func TestReleasePassesTheGuardAndHandsOverTheTeamID(t *testing.T) {
	dir := scratchRepo(t, "1.2.3")
	git(t, dir, "tag", "v1.2.3")
	// -n prints the recipe and runs none of it.
	out, err := run(t, dir, nil, "", "make", "-n", "release")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "make app build TEAM_ID=ABCDE12345") && !strings.Contains(out, "app build TEAM_ID=ABCDE12345") {
		t.Errorf("the Team ID is not passed on:\n%s", out)
	}
	// The guard itself passes on this repo.
	if out, err := run(t, dir, nil, "", "sh", "tools/release-guard.sh", "v1.2.3", "cmd/patchwire-app/wails.json"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestBuildFlagsCarryTheVersionAndNoTeamID(t *testing.T) {
	need(t, "make")
	root := repoRoot(t)
	for _, c := range []struct {
		args      []string
		want, not string
	}{
		{[]string{"VERSION=v1.2.3"}, "version.Version=1.2.3", "TeamID"},
		{[]string{"VERSION=v1.2.3-4-gabc1234-dirty"}, "version.Version=v1.2.3-4-gabc1234-dirty", "TeamID"},
		{[]string{"VERSION=abc1234"}, "version.Version=abc1234", "TeamID"},
		{[]string{"VERSION=v1.2.3", "TEAM_ID=ABCDE12345"}, "version.TeamID=ABCDE12345", "NOPE"},
	} {
		out, err := run(t, root, nil, "", "make", append([]string{"-n", "build"}, c.args...)...)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if !strings.Contains(out, c.want) || strings.Contains(out, c.not) {
			t.Errorf("%v: want %q and not %q in:\n%s", c.args, c.want, c.not, out)
		}
		app, err := run(t, root, nil, "", "make", append([]string{"-n", "app"}, c.args...)...)
		if err != nil || !strings.Contains(app, c.want) {
			t.Errorf("app %v: %v\n%s", c.args, err, app)
		}
	}
}

func TestPublishGuards(t *testing.T) {
	// A stub gh that records a call. Nothing here can reach GitHub.
	bin := t.TempDir()
	marker := filepath.Join(bin, "gh-was-called")
	stub := "#!/bin/sh\necho called > '" + marker + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o755); err != nil { //nolint:gosec // a stub in a temp dir
		t.Fatal(err)
	}
	env := []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")}

	ready := func(t *testing.T) string {
		dir := scratchRepo(t, "1.2.3")
		git(t, dir, "tag", "v1.2.3")
		for _, f := range []string{"dist/PatchWire-v1.2.3-macos-arm64.zip", "dist/patchwire-cli-v1.2.3-macos-arm64.zip", "RELEASE_NOTES.md"} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, f), []byte("x\n"), 0o644); err != nil { //nolint:gosec // temp dir
				t.Fatal(err)
			}
		}
		return dir
	}
	refused := func(t *testing.T, dir, want string) {
		t.Helper()
		out, err := run(t, dir, env, "y\n", "make", "publish")
		if err == nil || !strings.Contains(out, want) {
			t.Fatalf("want a refusal with %q, got %v:\n%s", want, err, out)
		}
		if _, statErr := os.Stat(marker); statErr == nil {
			t.Fatalf("gh was called:\n%s", out)
		}
	}

	t.Run("dirty tree", func(t *testing.T) {
		dir := ready(t)
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("# edited\n"), 0o644); err != nil { //nolint:gosec // temp dir
			t.Fatal(err)
		}
		refused(t, dir, "working tree has changes")
	})
	t.Run("no tag on HEAD", func(t *testing.T) {
		dir := ready(t)
		git(t, dir, "commit", "-q", "--allow-empty", "-m", "later")
		refused(t, dir, "not on a version tag")
	})
	t.Run("a pre-release tag", func(t *testing.T) {
		dir := ready(t)
		git(t, dir, "tag", "-d", "v1.2.3")
		git(t, dir, "tag", "v1.2.3-rc1")
		refused(t, dir, "not on a version tag")
	})
	t.Run("a zip is missing", func(t *testing.T) {
		dir := ready(t)
		if err := os.Remove(filepath.Join(dir, "dist", "patchwire-cli-v1.2.3-macos-arm64.zip")); err != nil {
			t.Fatal(err)
		}
		refused(t, dir, "patchwire-cli-v1.2.3-macos-arm64.zip")
	})
	t.Run("the zips are for another version", func(t *testing.T) {
		dir := ready(t)
		for _, f := range []string{"PatchWire", "patchwire-cli"} {
			if err := os.Rename(filepath.Join(dir, "dist", f+"-v1.2.3-macos-arm64.zip"), filepath.Join(dir, "dist", f+"-v1.2.2-macos-arm64.zip")); err != nil {
				t.Fatal(err)
			}
		}
		refused(t, dir, "Missing dist/PatchWire-v1.2.3-macos-arm64.zip")
	})
	t.Run("no notes", func(t *testing.T) {
		dir := ready(t)
		if err := os.Remove(filepath.Join(dir, "RELEASE_NOTES.md")); err != nil {
			t.Fatal(err)
		}
		refused(t, dir, "RELEASE_NOTES.md is missing")
	})
	t.Run("empty notes", func(t *testing.T) {
		dir := ready(t)
		if err := os.WriteFile(filepath.Join(dir, "RELEASE_NOTES.md"), nil, 0o644); err != nil { //nolint:gosec // temp dir
			t.Fatal(err)
		}
		refused(t, dir, "RELEASE_NOTES.md is missing or empty")
	})
	t.Run("a ready release prints the command and stops on no", func(t *testing.T) {
		dir := ready(t)
		for _, answer := range []string{"n\n", "\n", "yes please\n", ""} {
			out, err := run(t, dir, env, answer, "make", "publish")
			if err == nil {
				t.Fatalf("answer %q published:\n%s", answer, out)
			}
			for _, want := range []string{"gh release create v1.2.3", "PatchWire-v1.2.3-macos-arm64.zip", "patchwire-cli-v1.2.3-macos-arm64.zip", "--notes-file RELEASE_NOTES.md", "[y/N]", "Nothing published."} {
				if !strings.Contains(out, want) {
					t.Errorf("answer %q: want %q in:\n%s", answer, want, out)
				}
			}
			if _, statErr := os.Stat(marker); statErr == nil {
				t.Fatalf("gh was called on answer %q", answer)
			}
		}
	})
}
