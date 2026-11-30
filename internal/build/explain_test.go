package build

import (
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
)

var explainMods = []mods.Mod{
	{Name: "gig_money", Title: "Gig Payouts"},
	{Name: "hello", Title: "Hello"},
}

const owned = "/g/r6/scripts/patchwire"

func explain(out string) []Problem { return Explain(out, owned, explainMods) }

func TestExplainOneLineFormats(t *testing.T) {
	cases := []struct {
		name, in, kind, want string
	}{
		{
			"unresolved function, relative path",
			"[ERROR - 2026-11-28T00:14:26Z] r6/scripts/patchwire/gig_money/gig_money.reds:14:9: Unresolved function 'GetPlayerMoney'",
			"unresolved",
			"Gig Payouts: the script calls a function that doesn't exist (GetPlayerMoney) in gig_money.reds, line 14.",
		},
		{
			"unresolved reference, absolute path with spaces",
			"[ERROR - 2026-11-28T00:14:26Z] /Users/x/Steam/Cyberpunk 2077/r6/scripts/patchwire/gig_money/sub/a.reds:3:1: Unresolved reference 'Foo'",
			"unresolved",
			"Gig Payouts: the script uses a name that doesn't exist (Foo) in sub/a.reds, line 3.",
		},
		{
			"unresolved type",
			"[ERROR] patchwire/hello/hello.reds:7:12: Cannot find type 'Widget'",
			"unresolved",
			"Hello: the script uses a type that doesn't exist (Widget) in hello.reds, line 7.",
		},
		{
			"type mismatch",
			"[ERROR - 2026-11-28T00:14:26Z] r6/scripts/patchwire/hello/hello.reds:9:5: Type mismatch: expected Int32, found Float",
			"type",
			"Hello: a value has the wrong type in hello.reds, line 9 (expected Int32, found Float).",
		},
		{
			"duplicate",
			"[ERROR - 2026-11-28T00:14:26Z] r6/scripts/patchwire/hello/hello.reds:2:1: 'Helper' is already defined",
			"duplicate",
			"Hello: the script defines something that is already defined (Helper) in hello.reds, line 2. Another mod or file may define it too.",
		},
		{
			"syntax",
			"[ERROR - 2026-11-28T00:14:26Z] r6/scripts/patchwire/hello/hello.reds:4:20: Unexpected token '}'",
			"syntax",
			"Hello: the script has a syntax error in hello.reds, line 4: Unexpected token '}'.",
		},
		{
			"expected punctuation is a syntax error",
			"[ERROR] r6/scripts/patchwire/hello/hello.reds:4:20: expected ';', found '}'",
			"syntax",
			"Hello: the script has a syntax error in hello.reds, line 4: expected ';', found '}'.",
		},
		{
			"unknown kind falls back to the raw message",
			"[ERROR - 2026-11-28T00:14:26Z] r6/scripts/patchwire/gig_money/gig_money.reds:1:1: The frobnicator is out of cheese",
			"other",
			"Gig Payouts: The frobnicator is out of cheese",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := explain(c.in)
			if len(got) != 1 {
				t.Fatalf("problems = %+v", got)
			}
			if got[0].Sentence != c.want || got[0].Kind != c.kind {
				t.Fatalf("kind %q sentence %q", got[0].Kind, got[0].Sentence)
			}
			if got[0].Raw != strings.TrimSpace(c.in) {
				t.Fatalf("raw %q", got[0].Raw)
			}
		})
	}
}

func TestExplainLocationFirstThenMessageOnTheNextLine(t *testing.T) {
	out := "[INFO - 2026-11-28T00:14:26Z] Compiling 2 files:\n" +
		"r6/scripts/patchwire/gig_money/gig_money.reds\n" +
		"r6/scripts/patchwire/hello/hello.reds\n" +
		"[ERROR - 2026-11-28T00:14:26Z] At r6/scripts/patchwire/gig_money/gig_money.reds:14:9:\n" +
		"  Unresolved reference 'GetPlayerMoney'\n" +
		"   ╭─[r6/scripts/patchwire/gig_money/gig_money.reds:14:9]\n" +
		"14 │   let m = GetPlayerMoney();\n" +
		"[INFO - 2026-11-28T00:14:26Z] Completed with 0 warnings and 1 errors\n"
	got := explain(out)
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	if got[0].Sentence != "Gig Payouts: the script uses a name that doesn't exist (GetPlayerMoney) in gig_money.reds, line 14." {
		t.Fatalf("%q", got[0].Sentence)
	}
	if !strings.Contains(got[0].Raw, "At r6/scripts/patchwire/gig_money/gig_money.reds:14:9:") || !strings.Contains(got[0].Raw, "Unresolved reference") {
		t.Fatalf("raw %q", got[0].Raw)
	}
}

func TestExplainMessageFirstThenLocation(t *testing.T) {
	out := "[ERROR - 2026-11-28T00:14:26Z] Unresolved reference 'Foo'\n" +
		"r6/scripts/patchwire/hello/hello.reds:5:3\n"
	got := explain(out)
	if len(got) != 1 || got[0].Line != 5 || !strings.Contains(got[0].Sentence, "(Foo)") {
		t.Fatalf("%+v", got)
	}
}

func TestExplainIgnoresTheFileListAndWarnings(t *testing.T) {
	out := "[INFO - 2026-11-28T00:14:26Z] Compiling 1 files:\n" +
		"r6/scripts/patchwire/hello/hello.reds\n" +
		"[WARN - 2026-11-28T00:14:26Z] r6/scripts/patchwire/hello/hello.reds:1:1: Unused variable 'x'\n" +
		"[INFO - 2026-11-28T00:14:26Z] Completed with 1 warnings and 0 errors\n"
	if got := explain(out); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestExplainSkipsAModThatIsNotEnabledAndStockErrors(t *testing.T) {
	out := "[ERROR] r6/scripts/patchwire/stranger/a.reds:1:1: Unresolved reference 'X'\n" +
		"[ERROR] r6/scripts/core/b.reds:1:1: Unresolved reference 'Y'\n"
	if got := explain(out); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestExplainNoLineNumber(t *testing.T) {
	got := explain("[ERROR] r6/scripts/patchwire/hello/hello.reds: Unresolved function 'Nope'\n")
	if len(got) != 1 || got[0].Sentence != "Hello: the script calls a function that doesn't exist (Nope) in hello.reds." {
		t.Fatalf("%+v", got)
	}
}

func TestExplainDropsRepeatsAndKeepsOrder(t *testing.T) {
	line := "[ERROR] r6/scripts/patchwire/hello/hello.reds:5:3: Unresolved reference 'Foo'\n"
	out := line + line + "[ERROR] r6/scripts/patchwire/gig_money/gig_money.reds:1:1: Unresolved reference 'Bar'\n"
	got := explain(out)
	if len(got) != 2 || got[0].Mod != "hello" || got[1].Mod != "gig_money" {
		t.Fatalf("%+v", got)
	}
}

func TestFailedBuildPrintsSentencesBeforeTheRawLines(t *testing.T) {
	f := newFakeGame(t)
	f.addMod("bad", map[string]string{"bad.reds": "BROKEN\n"})
	res, lines := f.build(Options{})
	if res.Status != "failed" || len(res.Problems) != 1 {
		t.Fatalf("%s %+v", res.Status, res.Problems)
	}
	if res.Problems[0].Sentence != "bad: BROKEN token" || !strings.Contains(res.Problems[0].Raw, "BROKEN token") {
		t.Fatalf("%+v", res.Problems[0])
	}
	at := func(sub string) int {
		for i, l := range lines {
			if strings.Contains(l, sub) {
				return i
			}
		}
		return -1
	}
	if a, d, r := at("bad: BROKEN token"), at("Details:"), at("Errors in mod 'bad'"); a < 0 || a >= d || d >= r {
		t.Fatalf("order %d %d %d in %q", a, d, r, lines)
	}
}
