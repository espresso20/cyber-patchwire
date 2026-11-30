package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/editor"
)

// recordEditor replaces the editor and the reveal with recorders, so a test
// never starts an editor or Finder. found lists the programs on the fake PATH.
func recordEditor(f *fake, found ...string) *[]editor.Command {
	var ran []editor.Command
	f.Real.Editor = editor.Opener{
		LookPath: func(name string) (string, error) {
			for _, n := range found {
				if n == name {
					return "/fake/" + name, nil
				}
			}
			return "", errors.New("not found")
		},
		Run: func(c editor.Command) error { ran = append(ran, c); return nil },
	}
	return &ran
}

func TestCreateScriptModMakesAPlayerMod(t *testing.T) {
	a, r, _ := newApp(t)
	m, err := a.CreateScriptMod("my_mod", "Pays me more")
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "my_mod" || !m.PlayerMade || m.Downloaded {
		t.Fatalf("created mod = %+v", m)
	}
	if _, err := os.Stat(filepath.Join(r.p.ModsDir, "my_mod", "my_mod.reds")); err != nil {
		t.Fatalf("script missing: %v", err)
	}
	if _, err := a.CreateScriptMod("my_mod", "again"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second create: %v", err)
	}
	if _, err := a.CreateScriptMod("Bad Name", ""); err == nil {
		t.Fatal("a name with a space was accepted")
	}
	if _, err := a.CreateScriptMod("two_lines", "one\ntwo"); err == nil || !strings.Contains(err.Error(), "one line") {
		t.Fatalf("two-line description: %v", err)
	}
}

func TestOpenScriptOnlyForPlayerMods(t *testing.T) {
	a, r, f := newApp(t)
	ran := recordEditor(f, "code")
	if _, err := a.CreateScriptMod("my_mod", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenScript("my_mod", "my_mod.reds", 4); err != nil {
		t.Fatal(err)
	}
	want := []editor.Command{{Name: "code", Args: []string{"-g", filepath.Join(r.p.ModsDir, "my_mod", "my_mod.reds") + ":4"}}}
	if !reflect.DeepEqual(*ran, want) {
		t.Fatalf("ran %+v, want %+v", *ran, want)
	}
	if err := a.OpenScript("gig_money", "gig_money.reds", 1); err == nil || !strings.Contains(err.Error(), "not one you made") {
		t.Fatalf("bundled mod: %v", err)
	}
	if err := a.OpenScript("my_mod", "../gig_money/gig_money.reds", 1); err == nil {
		t.Fatal("a path that leaves the mod folder was opened")
	}
	if len(*ran) != 1 {
		t.Fatalf("refused opens still ran an editor: %+v", *ran)
	}
}

func TestScriptEditorChoiceIsSavedAndUsed(t *testing.T) {
	a, _, f := newApp(t)
	ran := recordEditor(f, "code")
	if a.ScriptEditor() != config.EditorAuto {
		t.Fatalf("default = %q", a.ScriptEditor())
	}
	if err := a.SetScriptEditor(config.EditorDefault); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateScriptMod("my_mod", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenScript("my_mod", "my_mod.reds", 0); err != nil {
		t.Fatal(err)
	}
	if len(*ran) != 1 || (*ran)[0].Name != "open" || (*ran)[0].Args[0] != "-t" {
		t.Fatalf("default editor ran %+v", *ran)
	}
	if err := a.SetScriptEditor("emacs"); err == nil {
		t.Fatal("an unknown choice was saved")
	}
	info, err := a.SettingsInfo()
	if err != nil || info.ScriptEditor != config.EditorDefault {
		t.Fatalf("settings editor = %q, %v", info.ScriptEditor, err)
	}
}

func TestRevealModShowsItsFolder(t *testing.T) {
	a, r, f := newApp(t)
	var shown []string
	f.Real.Reveal = func(p string) error { shown = append(shown, p); return nil }
	if _, err := a.CreateScriptMod("my_mod", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.RevealMod("my_mod"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(shown, []string{filepath.Join(r.p.ModsDir, "my_mod")}) {
		t.Fatalf("revealed %v", shown)
	}
	if err := a.RevealMod("gig_money"); err == nil {
		t.Fatal("a bundled mod folder was revealed through the player path")
	}
}
