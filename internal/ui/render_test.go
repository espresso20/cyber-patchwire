package ui

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

// golden compares got with testdata/golden/<name>.txt. Run with -update to
// rewrite the file after a deliberate change.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".txt")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if strings.TrimSuffix(string(want), "\n") != got {
		t.Fatalf("%s differs from golden file.\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func TestPlainBadges(t *testing.T) {
	th := Plain(80)
	var lines []string
	for _, l := range []Level{LOK, LWarn, LFail, LInfo} {
		lines = append(lines, th.Badge(l))
	}
	golden(t, "plain_badges", strings.Join(lines, "\n"))
}

func TestPlainBanner(t *testing.T) {
	golden(t, "plain_banner", Plain(80).Banner())
}

func TestPlainPanel(t *testing.T) {
	th := Plain(80)
	got := th.Panel("Build", []string{"3 mods compiled, 0 warnings", "Duration 4.2s"}, OK)
	golden(t, "plain_panel", got)
}

func TestPlainPanelWithoutTitleCutsLongLines(t *testing.T) {
	th := Plain(40)
	got := th.Panel("", []string{strings.Repeat("x", 60)}, Dim)
	golden(t, "plain_panel_cut", got)
}

func TestPlainTableTruncates(t *testing.T) {
	th := Plain(40)
	rows := [][]string{
		{"gig_money", "[x]", "Pays more for gigs and contracts, with a long description"},
		{"hello", "[ ]", "Says hello"},
	}
	golden(t, "plain_table", th.Table([]string{"NAME", "ON", "DESCRIPTION"}, rows))
}

func TestPlainStatusBar(t *testing.T) {
	th := Plain(80)
	bar := th.StatusBar(Bar{
		Game: "2.5.0", GameLevel: LOK,
		Redscript: "1.0.2", RedLevel: LOK,
		Mods: "6/6", ModsLevel: LInfo,
		Build: "OK 11:12", BuildLevel: LOK,
		Cache: "built", CacheLevel: LOK,
	})
	golden(t, "plain_statusbar", bar)
}

func TestPlainFieldLines(t *testing.T) {
	th := Plain(80)
	lines := th.FieldLines([]Field{
		{Level: LOK, Label: "Game version", Value: "2.5.0 (stock recorded: 2.5.0)"},
		{Level: LWarn, Label: "scc", Value: "missing"},
		{Level: LFail, Label: "Game folder", Value: "/nope (missing)"},
	})
	golden(t, "plain_fields", strings.Join(lines, "\n"))
}

func TestPlainCutKeepsEllipsisInside(t *testing.T) {
	th := Plain(40)
	if got := th.cut("abcdefghij", 6); got != "abc..." {
		t.Fatalf("cut = %q", got)
	}
}

func TestDetectIsPlainForWritersThatAreNotTerminals(t *testing.T) {
	var buf bytes.Buffer
	if !Detect(&buf, false).Plain {
		t.Fatal("a bytes.Buffer is not a terminal, so the theme must be plain")
	}
}

func TestDetectNoColorFlagAndEnvironment(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if !Detect(os.Stdout, true).Plain {
		t.Fatal("--no-color must force plain")
	}
	if !Detect(os.Stdout, false).Plain {
		t.Fatal("NO_COLOR set to an empty value must still force plain")
	}
}

func TestStyledThemeEmitsColour(t *testing.T) {
	got := Styled(80).Badge(LOK)
	if !strings.Contains(got, "\x1b[") {
		t.Fatalf("styled badge has no escape codes: %q", got)
	}
	if !strings.Contains(got, "[ OK ]") {
		t.Fatalf("styled badge lost its text: %q", got)
	}
}

func TestLevelOfDoctorStatuses(t *testing.T) {
	cases := map[string]Level{"PASS": LOK, "WARN": LWarn, "FAIL": LFail, "INFO": LInfo}
	for in, want := range cases {
		if got := LevelOf(in); got != want {
			t.Errorf("LevelOf(%s) = %v, want %v", in, got, want)
		}
	}
}
