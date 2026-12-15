package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/build"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/frameworks"
	"github.com/espresso20/cyber-patchwire/internal/mods"
	"github.com/espresso20/cyber-patchwire/internal/tui"
)

// fwSource serves a small zip per framework, holding its marker file. It
// never touches the network.
type fwSource struct{ fetched []string }

func (s *fwSource) zip(f frameworks.Framework) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create(f.Marker)
	_, _ = w.Write([]byte(f.Name))
	_ = zw.Close()
	return buf.Bytes()
}

func (s *fwSource) Latest(f frameworks.Framework) (frameworks.Release, error) {
	data := s.zip(f)
	sum := sha256.Sum256(data)
	return frameworks.Release{Tag: "v1.0", Asset: f.Name + ".zip", URL: f.Name, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))}, nil
}

func (s *fwSource) Get(url string, w io.Writer) error {
	s.fetched = append(s.fetched, url)
	f, _ := frameworks.Find(url)
	_, err := w.Write(s.zip(f))
	return err
}

// fwFake adds mods with framework requirements to the real catalog.
type fwFake struct {
	*fake
	extra []mods.Mod
}

func (w fwFake) Catalog() (mods.Catalog, error) {
	cat, err := w.fake.Catalog()
	cat.Mods = append(cat.Mods, w.extra...)
	return cat, err
}

type fwHarness struct {
	a       *App
	p       config.Paths
	src     *fwSource
	running bool
}

// newFrameworkApp is a Linux app over a temp repo and game folder, with an
// enabled mod that needs Codeware and a disabled one that needs CET.
func newFrameworkApp(t *testing.T) *fwHarness {
	t.Helper()
	old := config.Host
	config.Host = config.Linux
	t.Cleanup(func() { config.Host = old })
	_, r, f := newApp(t)
	h := &fwHarness{src: &fwSource{}}
	h.p = config.BuildFor(config.Linux, r.p.Repo, r.p.GameDir, "", "", "")
	f.P = h.p
	f.SteamUserdata = filepath.Join(t.TempDir(), "userdata")
	f.Frameworks = h.src
	f.GameRunning = func() bool { return h.running }
	h.a = New(fwFake{fake: f, extra: []mods.Mod{
		{Name: "needs_codeware", Title: "Needs Codeware", Enabled: true, Requires: []string{"codeware"}},
		{Name: "off_cet", Title: "Off CET", Enabled: false, Requires: []string{"cet"}},
	}})
	return h
}

func byName(list []FrameworkInfo) map[string]FrameworkInfo {
	out := map[string]FrameworkInfo{}
	for _, f := range list {
		out[f.Name] = f
	}
	return out
}

func TestFrameworkListNeeded(t *testing.T) {
	h := newFrameworkApp(t)
	list, err := h.a.FrameworkList()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != len(frameworks.All) {
		t.Fatalf("list has %d, want %d", len(list), len(frameworks.All))
	}
	got := byName(list)
	for _, n := range []string{"codeware", "red4ext", "redscript"} {
		if f := got[n]; !f.Needed || len(f.NeededBy) != 1 || f.NeededBy[0] != "Needs Codeware" || f.Installed || f.Managed {
			t.Errorf("%s = %+v", n, f)
		}
	}
	// A disabled mod's needs do not count.
	if f := got["cet"]; f.Needed || f.NeededBy == nil || len(f.NeededBy) != 0 {
		t.Errorf("cet = %+v", f)
	}
	for _, f := range list {
		if f.About == "" || f.Title == "" {
			t.Errorf("%s has no title or about", f.Name)
		}
	}
	raw, _ := json.Marshal(got["cet"])
	if !strings.Contains(string(raw), `"neededBy":[]`) {
		t.Errorf("json = %s", raw)
	}
}

func TestInstallFrameworksNoNamesInstallsWhatModsNeed(t *testing.T) {
	h := newFrameworkApp(t)
	reg := frameworks.PrefixUserReg(h.p)
	if err := os.MkdirAll(filepath.Dir(reg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, []byte("WINE REGISTRY Version 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := h.a.InstallFrameworks(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(h.src.fetched, ","); got != "red4ext,redscript,codeware" {
		t.Fatalf("installed %s", got)
	}
	if !res.OK || len(res.Output) != 4 || !strings.HasPrefix(res.Output[2], "Installed Codeware 1.0") || !strings.Contains(res.Output[3], "winmm.dll") {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(h.p.GameDir, "red4ext", "plugins", "Codeware", "Codeware.dll")); err != nil {
		t.Fatal(err)
	}
	list, _ := h.a.FrameworkList()
	if f := byName(list)["codeware"]; !f.Installed || !f.Managed || f.Version != "1.0" {
		t.Errorf("codeware = %+v", f)
	}
	// The install set RED4ext's override in the prefix: no loader problem.
	if p := h.a.FrameworkProblems(); len(p) != 0 {
		t.Errorf("problems = %v", p)
	}

	// Nothing left to install.
	h.src.fetched = nil
	res, err = h.a.InstallFrameworks(nil)
	if err != nil || !res.OK || len(h.src.fetched) != 0 || !strings.Contains(res.Line, "every framework") {
		t.Fatalf("second install: %+v %v %v", res, err, h.src.fetched)
	}

	// Update moves each PatchWire-installed one; the same release is a no-op.
	res, err = h.a.UpdateFrameworks()
	if err != nil || !res.OK || len(res.Output) != 3 || !strings.Contains(res.Output[0], "already installed") {
		t.Fatalf("update: %+v %v", res, err)
	}

	if _, err := h.a.InstallFrameworks([]string{"nope"}); err == nil {
		t.Error("unknown name accepted")
	}
}

func TestFrameworksRefuseWhileGameRuns(t *testing.T) {
	h := newFrameworkApp(t)
	if _, err := h.a.InstallFrameworks([]string{"cet"}); err != nil {
		t.Fatal(err)
	}
	h.running = true
	h.src.fetched = nil
	for name, call := range map[string]func() (ActionResult, error){
		"install": func() (ActionResult, error) { return h.a.InstallFrameworks(nil) },
		"update":  h.a.UpdateFrameworks,
		"remove":  func() (ActionResult, error) { return h.a.RemoveFramework("cet") },
	} {
		res, err := call()
		if err != nil || res.OK || res.Line != "Close Cyberpunk 2077 first." {
			t.Errorf("%s: %+v %v", name, res, err)
		}
	}
	if len(h.src.fetched) != 0 {
		t.Errorf("fetched %v while the game ran", h.src.fetched)
	}
	if _, err := os.Stat(filepath.Join(h.p.GameDir, "bin", "x64", "plugins", "cyber_engine_tweaks.asi")); err != nil {
		t.Error("cet removed while the game ran")
	}
	// The refusal released the lock.
	h.running = false
	if res, err := h.a.RemoveFramework("cet"); err != nil || !res.OK {
		t.Fatalf("after quit: %+v %v", res, err)
	}
}

func TestRemoveFramework(t *testing.T) {
	h := newFrameworkApp(t)
	if _, err := h.a.InstallFrameworks([]string{"cet"}); err != nil {
		t.Fatal(err)
	}
	res, err := h.a.RemoveFramework("cet")
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || len(res.Output) != 1 || res.Output[0] != "Removed Cyber Engine Tweaks (1 files)." {
		t.Fatalf("result = %+v", res)
	}
	list, _ := h.a.FrameworkList()
	if f := byName(list)["cet"]; f.Installed || f.Managed {
		t.Errorf("cet = %+v", f)
	}

	// One PatchWire did not install is left alone.
	marker := filepath.Join(h.p.GameDir, "red4ext", "RED4ext.dll")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.a.RemoveFramework("red4ext"); err == nil || !strings.Contains(err.Error(), "not installed by PatchWire") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Error("removed a framework PatchWire did not install")
	}
	if _, err := h.a.RemoveFramework("nope"); err == nil {
		t.Error("unknown name accepted")
	}
}

func TestFrameworksOnMac(t *testing.T) {
	a, _, _ := newApp(t) // the package pins config.Host to macOS
	list, err := a.FrameworkList()
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("list = %v %v", list, err)
	}
	if p := a.FrameworkProblems(); p == nil || len(p) != 0 {
		t.Errorf("problems = %v", p)
	}
	if _, err := a.InstallFrameworks(nil); err == nil || !strings.Contains(err.Error(), "Linux") {
		t.Errorf("install err = %v", err)
	}
	if _, err := a.UpdateFrameworks(); err == nil {
		t.Error("update allowed on macOS")
	}
	if _, err := a.RemoveFramework("cet"); err == nil || !strings.Contains(err.Error(), "Linux") {
		t.Errorf("remove err = %v", err)
	}
}

// faultyBuild fails to compile Codeware's own scripts while its folder is in
// the game, when broken is set.
type faultyBuild struct {
	fwFake
	p      config.Paths
	broken bool
	builds int
}

func (b *faultyBuild) Build(_ tui.Session) (build.Result, error) {
	b.builds++
	if _, err := os.Stat(filepath.Join(b.p.GameDir, "red4ext", "plugins", "Codeware")); err == nil && b.broken {
		return build.Result{Status: "failed", FrameworkFaults: []build.FrameworkFault{{Plugin: "Codeware", Errors: 3}}}, nil
	}
	return build.Result{Status: "ok"}, nil
}

func TestAddFrameworksTakesOutOneThatDoesNotCompile(t *testing.T) {
	h := newFrameworkApp(t)
	b := &faultyBuild{fwFake: h.a.be.(fwFake), p: h.p, broken: true}
	a := New(b)
	notes, refused := a.addFrameworks("Silent Bodies", []string{"codeware"})
	if refused == nil || refused.OK || notes != nil || !strings.Contains(refused.Output[0], "Silent Bodies needs Codeware 1.0") {
		t.Fatalf("refused = %+v, notes %v", refused, notes)
	}
	if _, err := os.Stat(filepath.Join(h.p.GameDir, "red4ext", "plugins", "Codeware")); err == nil {
		t.Fatal("Codeware left in the game")
	}
	if _, err := os.Stat(filepath.Join(h.p.GameDir, "red4ext", "RED4ext.dll")); err != nil {
		t.Fatal("RED4ext, which compiled, was taken out too")
	}
	if b.builds != 2 {
		t.Fatalf("builds = %d, want the trial and the one that restores the mods", b.builds)
	}
	if f := frameworks.Faults(h.p)["codeware"]; f.Version != "1.0" {
		t.Fatalf("fault not recorded: %+v", frameworks.Faults(h.p))
	}

	// Same release again: refused without downloading or building.
	h.src.fetched, b.builds = nil, 0
	_, refused = a.addFrameworks("Silent Bodies", []string{"codeware"})
	if refused == nil || !strings.Contains(refused.Output[1], "no newer release") || len(h.src.fetched) != 0 || b.builds != 0 {
		t.Fatalf("retry of the same release: %+v, fetched %v, builds %d", refused, h.src.fetched, b.builds)
	}

	// A release that compiles stays and clears the fault.
	if err := frameworks.MarkFault(h.p, "codeware", "0.9", time.Now()); err != nil {
		t.Fatal(err)
	}
	b.broken = false
	notes, refused = a.addFrameworks("Silent Bodies", []string{"codeware"})
	if refused != nil || len(notes) == 0 || len(frameworks.Faults(h.p)) != 0 {
		t.Fatalf("second try: %+v %v %v", refused, notes, frameworks.Faults(h.p))
	}
	if _, err := os.Stat(filepath.Join(h.p.GameDir, "red4ext", "plugins", "Codeware", "Codeware.dll")); err != nil {
		t.Fatal("Codeware not installed on the second try")
	}
}

func TestModsShowWhatTheyNeedAndTurnOnRefusesANotReadyOne(t *testing.T) {
	h := newFrameworkApp(t)
	b := &faultyBuild{fwFake: h.a.be.(fwFake), p: h.p, broken: true}
	a := New(b)
	needsOf := func() map[string]string {
		list, err := a.ListMods()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, m := range list {
			for _, n := range m.Needs {
				out[m.ID+"/"+n.Name] = n.State + n.Version
			}
		}
		return out
	}
	if got := needsOf(); got["needs_codeware/codeware"] != "missing" || got["off_cet/cet"] != "missing" {
		t.Fatalf("needs = %v", got)
	}
	if err := frameworks.MarkFault(h.p, "codeware", "1.0", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := needsOf(); got["needs_codeware/codeware"] != "not ready1.0" {
		t.Fatalf("needs = %v", got)
	}
	res, err := a.TurnOnWithNeeds("needs_codeware")
	if err != nil || res.OK || res.Line != "Needs Codeware can't be turned on yet." || !strings.Contains(strings.Join(res.Output, " "), "nothing changed") {
		t.Fatalf("%+v %v", res, err)
	}
	if b.builds != 0 || len(h.src.fetched) != 0 {
		t.Fatalf("tried the known-bad release again: builds %d, fetched %v", b.builds, h.src.fetched)
	}
}
