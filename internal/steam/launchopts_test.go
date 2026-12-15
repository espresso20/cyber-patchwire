package steam

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const lc = "\"UserLocalConfigStore\"\n{\n\t\"Software\"\n\t{\n\t\t\"Valve\"\n\t\t{\n\t\t\t\"Steam\"\n\t\t\t{\n\t\t\t\t\"apps\"\n\t\t\t\t{\n" +
	"\t\t\t\t\t\"1091500\"\n\t\t\t\t\t{\n\t\t\t\t\t\t\"LastPlayed\"\t\t\"1\"\n\t\t\t\t\t}\n" +
	"\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n\t\"apptickets\"\n\t{\n\t\t\"1091500\"\t\t\"abc\"\n\t}\n}\n"

func TestSetAppLaunchOptionsInsertsThenReplaces(t *testing.T) {
	out, err := SetAppLaunchOptions(lc, AppID, `WINEDLLOVERRIDES="winmm,version=n,b" %command% -skipStartScreen`)
	if err != nil {
		t.Fatal(err)
	}
	want := "\t\t\t\t\t\t\"LastPlayed\"\t\t\"1\"\n\t\t\t\t\t\t\"LaunchOptions\"\t\t\"WINEDLLOVERRIDES=\\\"winmm,version=n,b\\\" %command% -skipStartScreen\"\n\t\t\t\t\t}"
	if !strings.Contains(out, want) {
		t.Fatalf("insert:\n%s", out)
	}
	if _, opts := AppLaunchOptions(out, AppID); !HasFlag(opts, SkipStartScreen) {
		t.Fatalf("read back %q", opts)
	}
	out2, err := SetAppLaunchOptions(out, AppID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out2, "\"LaunchOptions\"\t\t\"\"") || strings.Count(out2, "LaunchOptions") != 1 {
		t.Fatalf("replace:\n%s", out2)
	}
	if _, err := SetAppLaunchOptions(strings.Replace(lc, "\"1091500\"\n", "\"1\"\n", 1), AppID, "x"); err != ErrNoAppBlock {
		t.Fatalf("no block: %v", err)
	}
}

func TestWithFlag(t *testing.T) {
	cases := []struct {
		in   string
		on   bool
		want string
	}{
		{"", true, "-skipStartScreen"},
		{"%command% --launcher-skip", true, "%command% --launcher-skip -skipStartScreen"},
		{"-skipStartScreen", false, ""},
		{`X=1 %command% -skipStartScreen -foo`, false, `X=1 %command% -foo`},
		{"%command% -skipStartScreen", false, ""},
		{"-skipStartScreen", true, "-skipStartScreen"},
	}
	for _, c := range cases {
		if got := WithFlag(c.in, SkipStartScreen, c.on); got != c.want {
			t.Errorf("WithFlag(%q, %v) = %q, want %q", c.in, c.on, got, c.want)
		}
	}
	if HasFlag("-skipStartScreenX %command%", SkipStartScreen) {
		t.Error("prefix match")
	}
}

func TestWriteLaunchOptionsBacksUp(t *testing.T) {
	p := filepath.Join(t.TempDir(), "localconfig.vdf")
	if err := os.WriteFile(p, []byte(lc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteLaunchOptions(p, `A="b" %command%`); err != nil {
		t.Fatal(err)
	}
	got, err := ReadLaunchOptions(p)
	if err != nil || got != `A="b" %command%` {
		t.Fatalf("got %q %v", got, err)
	}
	bak, _ := os.ReadFile(p + ".patchwire-bak")
	if string(bak) != lc {
		t.Fatal("backup")
	}
}
