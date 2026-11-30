package scriptscan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// mod writes files under a temp folder and returns the mod that holds them.
func mod(t *testing.T, name, title string, files map[string]string) mods.Mod {
	t.Helper()
	dir := t.TempDir()
	m := mods.Mod{Name: name, Title: title, Path: dir, Enabled: true}
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		m.RedsFiles = append(m.RedsFiles, rel)
	}
	return m
}

func one(t *testing.T, rep Report, level Level, kind string) Conflict {
	t.Helper()
	var found []Conflict
	for _, c := range rep.Conflicts {
		if c.Level == level && c.Kind == kind {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one %s %s conflict, got %d in %+v", level, kind, len(found), rep.Conflicts)
	}
	return found[0]
}

func TestReplaceFromTwoModsWarns(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "@replaceMethod(PlayerPuppet)\nprotected cb func OnGameAttached() -> Bool { return true; }\n"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "@replaceMethod(PlayerPuppet) public func OnGameAttached() -> Bool { return false; }"})
	rep := Scan([]mods.Mod{a, b})
	c := one(t, rep, Warn, "replace")
	want := "Only one of these mods' changes to PlayerPuppet.OnGameAttached takes effect: Alpha, Beta."
	if c.Message != want {
		t.Fatalf("message = %q", c.Message)
	}
	if strings.Contains(c.Message, "wins") {
		t.Fatal("the message must not say which mod wins")
	}
	if rep.Worst() != Warn || len(rep.For("a")) != 1 || len(rep.For("c")) != 0 {
		t.Fatalf("worst %s, for(a) %d", rep.Worst(), len(rep.For("a")))
	}
	if c.Places[0].Line != 2 && c.Places[1].Line != 2 {
		t.Fatalf("places %+v", c.Places)
	}
}

func TestOneModReplacingTwiceIsNotAConflict(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{
		"a.reds": "@replaceMethod(X) func F() {}",
		"b.reds": "@replaceMethod(X) func F() {}",
	})
	if rep := Scan([]mods.Mod{a}); len(rep.Conflicts) != 0 {
		t.Fatalf("%+v", rep.Conflicts)
	}
}

func TestWrapChainsAndIsOnlyRecorded(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "@wrapMethod(PlayerPuppet)\nprotected cb func OnGameAttached() -> Bool { return wrappedMethod(); }"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "@wrapMethod(PlayerPuppet) protected cb func OnGameAttached() -> Bool { return wrappedMethod(); }"})
	rep := Scan([]mods.Mod{a, b})
	if len(rep.Conflicts) != 0 {
		t.Fatalf("wraps must not conflict: %+v", rep.Conflicts)
	}
	if got := rep.Wraps["PlayerPuppet.OnGameAttached"]; len(got) != 2 {
		t.Fatalf("wraps = %v", rep.Wraps)
	}
}

func TestReplaceAndWrapFromDifferentModsIsInfo(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "@replaceMethod(X) func F() {}"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "@wrapMethod(X) func F() { wrappedMethod(); }"})
	rep := Scan([]mods.Mod{a, b})
	c := one(t, rep, Info, "replace-wrap")
	if !strings.Contains(c.Message, "Alpha replaces X.F and Beta wraps it") || rep.Has(Warn) || rep.Has(Fail) {
		t.Fatalf("%q %+v", c.Message, rep.Conflicts)
	}
	// The same mod replacing and wrapping is its own business.
	same := mod(t, "s", "Same", map[string]string{"s.reds": "@replaceMethod(X) func F() {}\n@wrapMethod(X) func F() {}"})
	if rep := Scan([]mods.Mod{same}); len(rep.Conflicts) != 0 {
		t.Fatalf("%+v", rep.Conflicts)
	}
}

func TestAddMethodAndAddFieldDuplicatesFail(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "@addMethod(PlayerPuppet) public func Ping() {}\n@addField(PlayerPuppet) public persistent let counter: Int32;"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "@addMethod(PlayerPuppet) func Ping() {}\n@addField(PlayerPuppet) let counter: Float;"})
	rep := Scan([]mods.Mod{a, b})
	m := one(t, rep, Fail, "add")
	if m.Message != "These mods both define PlayerPuppet.Ping. The build will probably fail: Alpha, Beta." {
		t.Fatalf("%q", m.Message)
	}
	f := one(t, rep, Fail, "field")
	if f.Target != "PlayerPuppet.counter" {
		t.Fatalf("%+v", f)
	}
	if rep.Worst() != Fail {
		t.Fatal(rep.Worst())
	}
}

func TestDifferentFieldsAndMethodsDoNotConflict(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "@addMethod(PlayerPuppet) func Ping() {}\n@addField(PlayerPuppet) let one: Int32;"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "@addMethod(PlayerPuppet) func Pong() {}\n@addField(PlayerPuppet) let two: Int32;\n@addMethod(Other) func Ping() {}"})
	if rep := Scan([]mods.Mod{a, b}); len(rep.Conflicts) != 0 {
		t.Fatalf("%+v", rep.Conflicts)
	}
}

func TestTopLevelDefinitionsAreScopedByModule(t *testing.T) {
	same1 := mod(t, "a", "Alpha", map[string]string{"a.reds": "module Shared\npublic func Helper() -> Int32 { return 1; }\npublic class Box {}\nstruct Pair {}\nenum Mode { A = 0 }"})
	same2 := mod(t, "b", "Beta", map[string]string{"b.reds": "module Shared\npublic func Helper() -> Int32 { return 2; }\nclass Box {}\nstruct Pair {}\nenum Mode { A = 0 }"})
	rep := Scan([]mods.Mod{same1, same2})
	got := map[string]bool{}
	for _, c := range rep.Conflicts {
		if c.Level != Fail || c.Kind != "def" {
			t.Fatalf("%+v", c)
		}
		got[c.Target] = true
	}
	for _, want := range []string{"Shared.Helper", "Shared.Box", "Shared.Pair", "Shared.Mode"} {
		if !got[want] {
			t.Errorf("missing %s in %v", want, got)
		}
	}

	other := mod(t, "c", "Gamma", map[string]string{"c.reds": "module Other\npublic func Helper() -> Int32 { return 3; }\nclass Box {}"})
	if rep := Scan([]mods.Mod{same1, other}); len(rep.Conflicts) != 0 {
		t.Fatalf("different modules must not conflict: %+v", rep.Conflicts)
	}
}

func TestDefaultModuleDefinitionsConflict(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "func Helper() {}"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "public func Helper() {}"})
	c := one(t, Scan([]mods.Mod{a, b}), Fail, "def")
	if c.Target != "Helper" {
		t.Fatalf("%+v", c)
	}
}

func TestMethodsInsideClassesAreNotDefinitions(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "module M\nclass One {\n  public func Run() {}\n  let x: Int32;\n}"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "module M\nclass Two {\n  public func Run() {}\n}"})
	if rep := Scan([]mods.Mod{a, b}); len(rep.Conflicts) != 0 {
		t.Fatalf("%+v", rep.Conflicts)
	}
}

func TestCommentsHideAnnotations(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "// @replaceMethod(X) func F() {}\n/* @replaceMethod(X)\nfunc F() {} /* nested */ func G() {} */\n@wrapMethod(X) func F() {}"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "@replaceMethod(X) func F() {}\n// public func Helper() {}"})
	rep := Scan([]mods.Mod{a, b})
	// Only the live wrap in a and the replace in b: INFO, not WARN.
	if rep.Has(Warn) || rep.Has(Fail) || !rep.Has(Info) {
		t.Fatalf("%+v", rep.Conflicts)
	}
	both := mod(t, "c", "Gamma", map[string]string{"c.reds": "// @replaceMethod(X) func F() {}"})
	if rep := Scan([]mods.Mod{b, both}); len(rep.Conflicts) != 0 {
		t.Fatalf("a commented-out annotation must not count: %+v", rep.Conflicts)
	}
}

func TestStringLiteralsHideAnnotations(t *testing.T) {
	body := "module M\n" +
		"public func Say() -> String {\n  return \"@replaceMethod(X) func F() {} // not a comment\";\n}\n" +
		"public func Escaped() -> String { return \"a \\\" @replaceMethod(X) func F() \"; }\n"
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": body})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "@replaceMethod(X) func F() {}"})
	if rep := Scan([]mods.Mod{a, b}); len(rep.Conflicts) != 0 {
		t.Fatalf("%+v", rep.Conflicts)
	}
	// A string holding // must not swallow the code after it.
	c := mod(t, "c", "Gamma", map[string]string{"c.reds": "public func S() -> String { return \"http://x\"; }\n@replaceMethod(X) func F() {}"})
	if rep := Scan([]mods.Mod{b, c}); !rep.Has(Warn) {
		t.Fatalf("code after a string with // was lost: %+v", rep.Conflicts)
	}
}

func TestConditionalDeclarationsAreIgnored(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "@if(ModuleExists(\"Other\"))\n@replaceMethod(X) func F() {}"})
	b := mod(t, "b", "Beta", map[string]string{"b.reds": "@replaceMethod(X) func F() {}"})
	if rep := Scan([]mods.Mod{a, b}); len(rep.Conflicts) != 0 {
		t.Fatalf("%+v", rep.Conflicts)
	}
}

func TestGeneratedSettingsNeverConflict(t *testing.T) {
	st := mods.Setting{Key: "multiplier", Kind: mods.KindFloat, Default: 2.0}
	mk := func(name string) mods.Mod {
		m := mod(t, name, name, map[string]string{name + ".reds": "module PatchWire.Own" + name + "\npublic func Use() -> Float { return SettingMultiplier(); }"})
		m.Settings = []mods.Setting{st}
		m.Values = map[string]mods.Value{}
		return m
	}
	a, b := mk("alpha"), mk("beta")
	if !strings.Contains(a.SettingsReds(), "func SettingMultiplier") {
		t.Fatalf("test assumes the generated file defines SettingMultiplier:\n%s", a.SettingsReds())
	}
	if rep := Scan([]mods.Mod{a, b}); len(rep.Conflicts) != 0 {
		t.Fatalf("zz_settings.reds is per mod and module-scoped: %+v", rep.Conflicts)
	}
}

func TestThreeModsListAllOfThem(t *testing.T) {
	var list []mods.Mod
	for _, n := range []string{"c", "a", "b"} {
		list = append(list, mod(t, n, strings.ToUpper(n), map[string]string{n + ".reds": "@replaceMethod(X) func F() {}"}))
	}
	c := one(t, Scan(list), Warn, "replace")
	if strings.Join(c.Mods, ",") != "a,b,c" || !strings.HasSuffix(c.Message, "A, B, C.") {
		t.Fatalf("%+v", c)
	}
}

func TestUnreadableFileIsSkipped(t *testing.T) {
	a := mod(t, "a", "Alpha", map[string]string{"a.reds": "func F() {}"})
	a.RedsFiles = append(a.RedsFiles, "missing.reds")
	if rep := Scan([]mods.Mod{a}); len(rep.Conflicts) != 0 {
		t.Fatalf("%+v", rep.Conflicts)
	}
}

func TestParseIsCachedByContent(t *testing.T) {
	src := "func CachedOnce() {}"
	first := parse(src)
	if again := parse(src); again != first {
		t.Fatal("the same content must come from the cache")
	}
	if parse(src+" ") == first {
		t.Fatal("different content must not share an entry")
	}
}
