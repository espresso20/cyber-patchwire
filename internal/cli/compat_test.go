package cli

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompatListsTheBuiltInEntries(t *testing.T) {
	h := newHarness(t, "")
	code, out, errText := h.run("compat")
	if code != 0 || errText != "" {
		t.Fatalf("exit %d, %q %q", code, out, errText)
	}
	for _, want := range []string{
		"Works-on-Mac list, updated 2026-12-02: 0 entries.", "not a guarantee",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if len(h.opener.urls) != 0 {
		t.Error("listing opened a browser")
	}
}

func TestCompatShowsOneEntryOrSaysThereIsNone(t *testing.T) {
	h := newHarness(t, "")
	cache := `{"checked_at":"2026-12-02T08:00:00Z","list":{"schema":1,"updated":"2026-12-03","mods":[` +
		`{"nexus_id":4321,"name":"Neon Rain Skybox","status":"works","game_version":"2.5.0","notes":"Skybox changes. Archive mod, installed through PatchWire.","tested":"2026-11-29"}]}}`
	write(t, filepath.Join(h.p.StateDir, "compat.json"), cache)
	code, out, _ := h.run("compat", "4321")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"Neon Rain Skybox (Nexus mod 4321)", "result:        WORKS ON MAC", "game version:  2.5.0", "tested:        2026-11-29", "notes:"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	code, out, _ = h.run("compat", "999")
	if code != 0 || !strings.Contains(out, "No result is listed for Nexus mod 999.") {
		t.Fatalf("exit %d, %q", code, out)
	}
	for _, bad := range []string{"abc", "0", "12x"} {
		code, _, errText := h.run("compat", bad)
		if code != 1 || !strings.Contains(errText, "is not a Nexus id") {
			t.Errorf("%s: exit %d, %q", bad, code, errText)
		}
	}
}

func TestCompatUsesTheDownloadedCopyWhenNewer(t *testing.T) {
	h := newHarness(t, "")
	cache := `{"checked_at":"2026-12-02T08:00:00Z","list":{"schema":1,"updated":"2026-12-03","mods":[` +
		`{"nexus_id":31,"name":"Pretty Mod","status":"broken","game_version":"2.5.0","notes":"Crashes at the menu.","tested":"2026-12-01"}]}}`
	write(t, filepath.Join(h.p.StateDir, "compat.json"), cache)
	_, out, _ := h.run("compat")
	if !strings.Contains(out, "updated 2026-12-03") || !strings.Contains(out, "BROKEN ON MAC") || strings.Contains(out, "4321") {
		t.Fatalf("%s", out)
	}
}

func installPretty(t *testing.T, h *harness) {
	t.Helper()
	if code, out, _ := h.run("add", "--yes", h.goodZip("Pretty Mod-31-1-0-1700000000.zip")); code != 0 {
		t.Fatalf("add: exit %d\n%s", code, out)
	}
}

func TestCompatReportPrintsTheURLAndOpensOnConfirmation(t *testing.T) {
	h := newHarness(t, "y\n")
	installPretty(t, h)
	code, out, errText := h.run("compat", "report", "pretty-mod", "partly")
	if code != 0 || errText != "" {
		t.Fatalf("exit %d, %q %q", code, out, errText)
	}
	if len(h.opener.urls) != 1 {
		t.Fatalf("opened %v", h.opener.urls)
	}
	u := h.opener.urls[0]
	if !strings.Contains(out, u) {
		t.Errorf("the output does not show the address that was opened:\n%s", out)
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host != "github.com" || parsed.Path != "/espresso20/cyber-patchwire/issues/new" {
		t.Fatalf("%v %s", err, u)
	}
	q := parsed.Query()
	for k, v := range map[string]string{
		"template": "compat-report.yml", "mod_name": "Pretty Mod", "nexus_id": "31", "mod_version": "1.0",
		"status": "Partly works", "game_version": "2.5.0", "mod_kind": "redscript",
	} {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if strings.Contains(u, h.p.Repo) || strings.Contains(u, filepath.Dir(h.p.Repo)) || strings.Contains(u, ".zip") {
		t.Errorf("the address has a path: %s", u)
	}
	for _, want := range []string{"Open this in your browser?", "Your browser opened a prefilled report on GitHub. Nothing was sent until you submit it there."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestCompatReportDeclinedOpensNothing(t *testing.T) {
	h := newHarness(t, "n\n")
	installPretty(t, h)
	code, out, _ := h.run("compat", "report", "pretty-mod", "works")
	if code != 0 || len(h.opener.urls) != 0 || !strings.Contains(out, "https://github.com/espresso20/cyber-patchwire/issues/new?") || !strings.Contains(out, "Not opened. Nothing was sent.") {
		t.Fatalf("exit %d, opened %v\n%s", code, h.opener.urls, out)
	}
}

func TestCompatReportYesSkipsTheQuestion(t *testing.T) {
	h := newHarness(t, "")
	installPretty(t, h)
	code, out, _ := h.run("compat", "report", "--yes", "pretty-mod", "broken")
	if code != 0 || len(h.opener.urls) != 1 || strings.Contains(out, "[y/N]") {
		t.Fatalf("exit %d, opened %v\n%s", code, h.opener.urls, out)
	}
	if !strings.Contains(h.opener.urls[0], "status=Doesn%27t+work") {
		t.Errorf("%s", h.opener.urls[0])
	}
}

func TestCompatReportRefusals(t *testing.T) {
	h := newHarness(t, "")
	installPretty(t, h)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"pretty-mod", "great"}, "is not a result"},
		{[]string{"nope", "works"}, "no downloaded mod named 'nope'"},
		{[]string{"gig_money", "works"}, "only a downloaded mod can be reported"},
	} {
		code, _, errText := h.run(append([]string{"compat", "report"}, c.args...)...)
		if code != 1 || !strings.Contains(errText, c.want) {
			t.Errorf("%v: exit %d, %q", c.args, code, errText)
		}
	}
	if len(h.opener.urls) != 0 {
		t.Errorf("a refused report opened %v", h.opener.urls)
	}
	zip := zipAt(t, h.downloads(), "Handmade.zip", map[string]string{"Handmade/r6/scripts/H/h.reds": "module H\n"})
	if code, out, _ := h.run("add", "--yes", zip); code != 0 {
		t.Fatalf("add: %d %s", code, out)
	}
	code, _, errText := h.run("compat", "report", "handmade", "works")
	if code != 1 || !strings.Contains(errText, "no Nexus id") {
		t.Errorf("a mod without a Nexus id: exit %d, %q", code, errText)
	}
}
