package importer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseFilename(t *testing.T) {
	cases := []struct {
		in      string
		name    string
		id      int
		version string
		matched bool
	}{
		{"Better Minimap-4321-1-0-1700000000.zip", "Better Minimap", 4321, "1.0", true},
		{"Better Minimap-4321-1-2-3-1700000000.7z", "Better Minimap", 4321, "1.2.3", true},
		{"Solo-77-2-1699999999.rar", "Solo", 77, "2", true},
		{"Fix-Pack-4411-10-0-1a-1700000000.zip", "Fix-Pack", 4411, "10.0.1a", true},
		{"Better Minimap-4321-1-0-1700000000 (1).zip", "Better Minimap", 4321, "1.0", true},
		{"/some/dir/Name With Spaces-9-1-1700000000.zip", "Name With Spaces", 9, "1", true},
		{"my cool mod.zip", "my cool mod", 0, "", false},
		{"Name-4321-1-0.zip", "Name-4321-1-0", 0, "", false},
		{"Name-4321-1-0-17.zip", "Name-4321-1-0-17", 0, "", false}, // time too short
	}
	for _, c := range cases {
		got := ParseFilename(c.in)
		if got.Name != c.name || got.ModID != c.id || got.Version != c.version || got.Matched != c.matched {
			t.Errorf("ParseFilename(%q) = %+v, want %s/%d/%s/%v", c.in, got, c.name, c.id, c.version, c.matched)
		}
		if c.matched && got.Uploaded.Unix() < 1_600_000_000 {
			t.Errorf("ParseFilename(%q) upload time = %v", c.in, got.Uploaded)
		}
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Better Minimap":   "better-minimap",
		"  --Odd__Name!! ": "odd-name",
		"2fast":            "2fast",
		"!!!":              "mod",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func inspectOne(t *testing.T, e *env, entries ...zent) Report {
	t.Helper()
	p := mkZip(t, e.dl, "Fixture Mod-100-1-0-1700000000.zip", entries...)
	r, err := e.im.Inspect(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func joined(r Report) string { return strings.Join(r.Reasons, " | ") }

func TestRedscriptHappyPathWithWrapper(t *testing.T) {
	e := newEnv(t)
	r := inspectOne(t, e, files(
		"FixtureMod/r6/scripts/FixtureMod/greeter.reds", goodReds,
		"FixtureMod/r6/scripts/FixtureMod/sub/more.reds", goodReds,
		"FixtureMod/README.txt", "hello",
		"FixtureMod/preview.png", "png",
	)...)
	if r.Verdict != VerdictOK || r.Kind != KindRedscript {
		t.Fatalf("verdict %s kind %s reasons %v", r.Verdict, r.Kind, r.Reasons)
	}
	if r.Name != "Fixture Mod" || r.NexusID != 100 || r.Version != "1.0" || r.Slug != "fixture-mod" {
		t.Fatalf("report identity: %+v", r)
	}
	want := []string{
		"r6/scripts/patchwire/fixture-mod/FixtureMod/greeter.reds",
		"r6/scripts/patchwire/fixture-mod/FixtureMod/sub/more.reds",
	}
	if len(r.Files) != 2 || r.Files[0].Dest != want[0] || r.Files[1].Dest != want[1] {
		t.Fatalf("files %+v, want dests %v", r.Files, want)
	}
	if r.Files[0].Path != "r6/scripts/FixtureMod/greeter.reds" {
		t.Fatalf("wrapper not stripped: %s", r.Files[0].Path)
	}
	if r.Size != int64(2*len(goodReds)) {
		t.Fatalf("size %d", r.Size)
	}

	m, err := e.im.Install(filepath.Join(e.dl, "Fixture Mod-100-1-0-1700000000.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Schema != 1 || !m.Enabled || m.NexusID != 100 || m.Version != "1.0" || m.Kind != KindRedscript || len(m.Files) != 2 {
		t.Fatalf("manifest %+v", m)
	}
	stored := filepath.Join(e.p.DownloadedDir, "fixture-mod", "r6", "scripts", "FixtureMod", "greeter.reds")
	if data, err := os.ReadFile(stored); err != nil || string(data) != goodReds {
		t.Fatalf("stored file: %v %q", err, data)
	}
	if _, err := os.Stat(filepath.Join(e.p.DownloadedDir, "fixture-mod", "README.txt")); err == nil {
		t.Fatal("readme should not be stored")
	}
	if m.Files[0].SHA256 == "" || m.SourceSHA256 == "" || m.Source != "Fixture Mod-100-1-0-1700000000.zip" || m.InstalledAt == "" {
		t.Fatalf("manifest fields: %+v", m)
	}
	if entries, _ := os.ReadDir(e.p.DownloadedDir); len(entries) != 1 {
		t.Fatalf("staging left behind: %v", entries)
	}
	// Nothing touched the game folder.
	if entries, _ := os.ReadDir(filepath.Join(e.p.GameDir, "r6", "scripts")); len(entries) != 0 {
		t.Fatalf("game folder was touched: %v", entries)
	}
}

func TestRefusals(t *testing.T) {
	reds := func(body string) []zent { return files("r6/scripts/M/m.reds", body) }
	cases := []struct {
		name    string
		entries []zent
		kind    Kind
		want    []string // substrings, each must appear in the reasons
	}{
		{"codeware import", reds("import Codeware.*\nmodule M\n"), KindRedscript, []string{"needs Codeware"}},
		{"codeware use", reds("module M\nfunc F() { let x = Codeware.Foo(); }\n"), KindRedscript, []string{"Needs Codeware", "unmodified Mac game"}},
		{"mod settings property", reds("module M\n@runtimeProperty(\"ModSettings.mod\", \"M\")\nlet x: Int32;\n"), KindRedscript, []string{"Needs Mod Settings"}},
		{"mod settings word", reds("module M\nimport ModSettings.*\n"), KindRedscript, []string{"Mod Settings"}},
		{"codeware only in a comment is fine", reds("module M\n// uses Codeware.Foo someday\n"), KindRedscript, nil},
		{"codeware type with no import", reds("module M\nclass A extends ScriptableSystem {\n  let t: array<ref<ResourceToken>>;\n}\n"), KindRedscript, []string{"Needs Codeware"}},
		{"a codeware name as the mod's own class is fine", reds("module M\nclass Point {}\nfunc F(p: Point) {}\n"), KindRedscript, nil},
		{"cet lua", files("bin/x64/plugins/cyber_engine_tweaks/mods/m/init.lua", "x"), KindCET, []string{"Cyber Engine Tweaks"}},
		{"red4ext dll", files("red4ext/plugins/M/M.dll", "MZ"), KindRED4ext, []string{"RED4ext"}},
		{"archivexl", files("archive/pc/mod/m.archive", "a", "archive/pc/mod/m.archive.xl", "x"), KindArchiveXL, []string{"ArchiveXL"}},
		{"tweakxl", files("r6/tweaks/m/t.yaml", "a: 1"), KindTweakXL, []string{"TweakXL"}},
		{"tweakxl tweak ext", files("r6/tweaks/m/t.tweak", "a"), KindTweakXL, []string{"TweakXL"}},
		{"redmod", files("mods/M/info.json", "{}", "mods/M/archives/a.archive", "a"), KindREDmod, []string{"REDmod"}},
		{"archive in a subfolder", files("archive/pc/mod/sub/m.archive", "a"), KindUnknown, []string{"PatchWire doesn't recognise these files", "sub/m.archive"}},
		{"archive in an unknown folder", files("stuff/m.archive", "a", "more/n.archive", "b"), KindUnknown, []string{"doesn't look like a Cyberpunk 2077 mod"}},
		{"two archives, one name", files("archive/pc/mod/M.archive", "a", "archive/Mac/mod/m.archive", "b"), KindArchive, []string{"Two archive files would both be installed as"}},
		{"unrecognised", files("stuff/other.bin", "a"), KindUnknown, []string{"doesn't look like a Cyberpunk 2077 mod"}},
		{"nothing installable", files("readme.txt", "a"), KindUnknown, []string{"doesn't look like a Cyberpunk 2077 mod"}},
		{"exe", files("m.exe", "MZ"), KindExecutable, []string{"doesn't look like a Cyberpunk 2077 mod"}},
		{"asi", files("bin/x64/plugins/m.asi", "MZ"), KindExecutable, []string{"executable code"}},
		{"dylib", files("m.dylib", "x"), KindExecutable, []string{"doesn't look like a Cyberpunk 2077 mod"}},
		{"app bundle", files("M.app/Contents/MacOS/m", "x"), KindExecutable, []string{"doesn't look like a Cyberpunk 2077 mod"}},
		{"redscript elsewhere", files("scripts/m.reds", "x"), KindUnknown, []string{"PatchWire doesn't recognise these files", "m.reds"}}, // the wrapper strip makes it a bare root .reds
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			r := inspectOne(t, e, c.entries...)
			if c.want == nil {
				if r.Verdict != VerdictOK {
					t.Fatalf("want ok, got %s: %s", r.Verdict, joined(r))
				}
				return
			}
			if r.Verdict != VerdictRefused || r.Kind != c.kind {
				t.Fatalf("verdict %s kind %s (want refused %s): %s", r.Verdict, r.Kind, c.kind, joined(r))
			}
			low := strings.ToLower(joined(r))
			for _, w := range c.want {
				if !strings.Contains(low, strings.ToLower(w)) {
					t.Errorf("reasons %q lack %q", joined(r), w)
				}
			}
			if len(r.Files) != 0 {
				t.Errorf("a refused report lists files: %v", r.Files)
			}
			if _, err := e.im.Install(r.File); err == nil {
				t.Fatal("Install accepted a refused download")
			} else {
				var re *RefusedError
				if !errors.As(err, &re) {
					t.Fatalf("Install error is %T: %v", err, err)
				}
			}
			if _, err := os.Stat(e.p.DownloadedDir); err == nil {
				t.Error("a refused install created the store")
			}
		})
	}
}

func TestMixedArchiveListsEveryBlocker(t *testing.T) {
	e := newEnv(t)
	r := inspectOne(t, e, files(
		"r6/scripts/M/m.reds", "import Codeware.*\n",
		"red4ext/plugins/M/M.dll", "MZ",
		"bin/x64/plugins/cyber_engine_tweaks/mods/m/init.lua", "x",
		"archive/pc/mod/m.archive", "a",
		"r6/tweaks/t.yaml", "a: 1",
		"weird/file.bin", "x",
	)...)
	if r.Verdict != VerdictRefused {
		t.Fatalf("verdict %s", r.Verdict)
	}
	if r.Kind != KindRED4ext {
		t.Errorf("kind %s, want the most specific blocker (red4ext)", r.Kind)
	}
	low := strings.ToLower(joined(r))
	for _, w := range []string{"red4ext", "tweakxl", "cyber engine tweaks", "codeware", "doesn't recognise these files"} {
		if !strings.Contains(low, w) {
			t.Errorf("reasons lack %q: %s", w, joined(r))
		}
	}
	if len(r.Reasons) < 5 {
		t.Errorf("want one reason per blocker, got %d: %v", len(r.Reasons), r.Reasons)
	}
}

func TestRedscriptPlusArchiveIsMixedAndInstallable(t *testing.T) {
	e := newEnv(t)
	r := inspectOne(t, e, files("r6/scripts/M/m.reds", goodReds, "archive/pc/mod/m.archive", "a")...)
	if r.Verdict != VerdictOK || r.Kind != KindMixed {
		t.Fatalf("%s %s %s", r.Verdict, r.Kind, joined(r))
	}
}

func TestNoWrapperStripForRealRoots(t *testing.T) {
	e := newEnv(t)
	r := inspectOne(t, e, files("r6/scripts/M/m.reds", goodReds)...)
	if r.Verdict != VerdictOK || r.Files[0].Path != "r6/scripts/M/m.reds" {
		t.Fatalf("%s %+v %s", r.Verdict, r.Files, joined(r))
	}
}

func TestUnsafeArchives(t *testing.T) {
	long := strings.Repeat("0", 1<<20)
	cases := []struct {
		name    string
		entries func() []zent
		want    string
	}{
		{"dot dot", func() []zent { return files("r6/scripts/M/m.reds", goodReds, "../evil.reds", "x") }, "climbs out"},
		{"dot dot inside", func() []zent { return files("r6/scripts/../../evil.reds", "x") }, "climbs out"},
		{"backslash dot dot", func() []zent { return files("r6\\scripts\\..\\..\\evil.reds", "x") }, "climbs out"},
		{"absolute", func() []zent { return files("/etc/evil.reds", "x") }, "absolute"},
		{"windows drive", func() []zent { return files("C:/evil.reds", "x") }, "absolute"},
		{"nul byte", func() []zent { return files("r6/scripts/M/a\x00b.reds", "x") }, "NUL"},
		{"symlink", func() []zent {
			return []zent{{name: "r6/scripts/M/m.reds", body: goodReds}, {name: "r6/scripts/M/link.reds", body: "/etc/passwd", mode: os.ModeSymlink | 0o777}}
		}, "symbolic link"},
		{"too many files", func() []zent {
			var out []zent
			for i := range MaxFiles + 1 {
				out = append(out, zent{name: "r6/scripts/M/f" + itoa(i) + ".reds"})
			}
			return out
		}, "more than 5000 files"},
		{"too large", func() []zent {
			old := MaxTotalBytes
			MaxTotalBytes = 200 << 20
			t.Cleanup(func() { MaxTotalBytes = old })
			var out []zent
			for i := range 201 {
				out = append(out, zent{name: "r6/scripts/M/big" + itoa(i) + ".reds", body: long})
			}
			return out
		}, "more than 200 MB"},
		{"duplicate", func() []zent { return files("r6/scripts/M/a.reds", "x", "r6/scripts/M/A.reds", "y") }, "appears twice"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			r := inspectOne(t, e, c.entries()...)
			if r.Verdict != VerdictRefused {
				t.Fatalf("verdict %s: %s", r.Verdict, joined(r))
			}
			if !strings.Contains(joined(r), c.want) || !strings.Contains(joined(r), "isn't safe to unpack") {
				t.Fatalf("reasons %q lack %q", joined(r), c.want)
			}
			if _, err := e.im.Install(r.File); err == nil {
				t.Fatal("Install accepted an unsafe archive")
			}
			if _, err := os.Stat(e.p.DownloadedDir); err == nil {
				t.Error("an unsafe install created the store")
			}
			// Nothing escaped next to the archive or the repo.
			for _, bad := range []string{filepath.Join(e.dl, "evil.reds"), filepath.Join(filepath.Dir(e.dl), "evil.reds"), "/etc/evil.reds"} {
				if _, err := os.Stat(bad); err == nil {
					t.Errorf("%s was written", bad)
				}
			}
		})
	}
}

func itoa(i int) string {
	const digits = "0123456789"
	if i == 0 {
		return "0"
	}
	var b []byte
	for ; i > 0; i /= 10 {
		b = append([]byte{digits[i%10]}, b...)
	}
	return string(b)
}

func TestCorruptArchiveIsRefusedNotAnError(t *testing.T) {
	e := newEnv(t)
	p := filepath.Join(e.dl, "Broken-1-1-1700000000.zip")
	if err := os.WriteFile(p, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := e.im.Inspect(p)
	if err != nil || r.Verdict != VerdictRefused || !strings.Contains(joined(r), "Couldn't read this archive") {
		t.Fatalf("%v %s %s", err, r.Verdict, joined(r))
	}
}

func TestInspectRejectsNonArchives(t *testing.T) {
	e := newEnv(t)
	p := filepath.Join(e.dl, "notes.txt")
	_ = os.WriteFile(p, []byte("x"), 0o644)
	if _, err := e.im.Inspect(p); err == nil {
		t.Fatal("want an error for a .txt")
	}
	if _, err := e.im.Inspect(filepath.Join(e.dl, "missing.zip")); err == nil {
		t.Fatal("want an error for a missing file")
	}
}

func TestArchiveLayoutsAllReportTheSameDestination(t *testing.T) {
	for _, src := range []string{"archive/pc/mod/Song.archive", "archive/Mac/mod/Song.archive", "Song.archive"} {
		e := newEnv(t)
		r := inspectOne(t, e, files(src, "a")...)
		if r.Verdict != VerdictOK || r.Kind != KindArchive || len(r.Files) != 1 || r.Files[0].Dest != "archive/Mac/mod/Song.archive" {
			t.Fatalf("%s: %s %s %+v %s", src, r.Verdict, r.Kind, r.Files, joined(r))
		}
	}
}

func TestOtherGameArchiveGetsOneReasonAndANonZeroSize(t *testing.T) {
	e := newEnv(t)
	r := inspectOne(t, e, files(
		"BepInEx/core/x.dll", "MZ",
		"BepInEx/config/x.cfg", "a=1",
	)...)
	if r.Verdict != VerdictRefused || !r.OtherGame {
		t.Fatalf("verdict %s other_game %v: %v", r.Verdict, r.OtherGame, r.Reasons)
	}
	if len(r.Reasons) != 1 || r.Reasons[0] != "This doesn't look like a Cyberpunk 2077 mod." {
		t.Fatalf("reasons = %q", r.Reasons)
	}
	if r.Size != int64(len("MZ")+len("a=1")) {
		t.Fatalf("refused size = %d, want the total of the entries", r.Size)
	}
}

func TestCyberpunkModsAreNotOtherGame(t *testing.T) {
	cases := map[string][]zent{
		"redscript": files("r6/scripts/M/m.reds", goodReds),
		"archive":   files("archive/pc/mod/m.archive", "a"),
		"cet":       files("bin/x64/plugins/cyber_engine_tweaks/mods/m/init.lua", "x"),
	}
	for name, entries := range cases {
		e := newEnv(t)
		r := inspectOne(t, e, entries...)
		if r.OtherGame {
			t.Errorf("%s: other_game set for a Cyberpunk mod: %v", name, r.Reasons)
		}
	}
}

func TestScanDownloadsKeepsNexusNamesOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	e := newEnv(t)
	dl := filepath.Join(home, "Downloads")
	_ = os.MkdirAll(dl, 0o755)
	mkZip(t, dl, "Nexus Mod-5-1-0-1700000000.zip", files("r6/scripts/N/n.reds", goodReds)...)
	mkZip(t, dl, "plain.zip", files("r6/scripts/P/p.reds", goodReds)...)
	reps, err := e.im.Scan(dl)
	if err != nil {
		t.Fatal(err)
	}
	if len(reps) != 1 || reps[0].Filename != "Nexus Mod-5-1-0-1700000000.zip" {
		t.Fatalf("Downloads scan = %+v, want the Nexus-named archive only", reps)
	}
}
