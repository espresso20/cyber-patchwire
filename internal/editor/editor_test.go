package editor

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

func onPath(names ...string) func(string) bool {
	return func(name string) bool {
		for _, n := range names {
			if n == name {
				return true
			}
		}
		return false
	}
}

func TestPlanChoices(t *testing.T) {
	const file = "/Users/me/mods/mine/mine.reds"
	cases := []struct {
		name   string
		choice string
		line   int
		path   []string
		want   Command
	}{
		{"auto with code", config.EditorAuto, 12, []string{"code"}, Command{"code", []string{"-g", file + ":12"}}},
		{"auto without code", config.EditorAuto, 12, nil, Command{"open", []string{"-t", file}}},
		{"unknown is auto", "nano", 0, []string{"code"}, Command{"code", []string{"-g", file}}},
		{"vscode with code", config.EditorVSCode, 3, []string{"code"}, Command{"code", []string{"-g", file + ":3"}}},
		{"default ignores code", config.EditorDefault, 3, []string{"code"}, Command{"open", []string{"-t", file}}},
	}
	for _, c := range cases {
		got, err := Plan(c.choice, file, c.line, onPath(c.path...))
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
	if _, err := Plan(config.EditorVSCode, file, 1, onPath()); err == nil || !strings.Contains(err.Error(), "Visual Studio Code is not installed") {
		t.Errorf("vscode without code: %v", err)
	}
}

func TestPlanWithoutLineOmitsIt(t *testing.T) {
	got, _ := Plan(config.EditorAuto, "/a b/x.reds", 0, onPath("code"))
	if !reflect.DeepEqual(got.Args, []string{"-g", "/a b/x.reds"}) {
		t.Fatalf("args = %q", got.Args)
	}
}

func TestOpenRunsArgumentsWithoutShell(t *testing.T) {
	var ran []Command
	o := Opener{
		LookPath: func(name string) (string, error) {
			if name == "code" {
				return "/usr/local/bin/code", nil
			}
			return "", errors.New("not found")
		},
		Run: func(c Command) error { ran = append(ran, c); return nil },
	}
	file := `/Users/me/mods/o'neil "x"/x.reds`
	if err := o.Open(config.EditorAuto, file, 7); err != nil {
		t.Fatal(err)
	}
	want := []Command{{"code", []string{"-g", file + ":7"}}}
	if !reflect.DeepEqual(ran, want) {
		t.Fatalf("ran %+v, want %+v", ran, want)
	}
	o.LookPath = func(string) (string, error) { return "", errors.New("not found") }
	if err := o.Open(config.EditorAuto, file, 7); err != nil {
		t.Fatal(err)
	}
	if got := ran[1]; got.Name != "open" || !reflect.DeepEqual(got.Args, []string{"-t", file}) {
		t.Fatalf("fallback ran %+v", got)
	}
}

func TestOpenReportsRunnerFailure(t *testing.T) {
	o := Opener{
		LookPath: func(string) (string, error) { return "", errors.New("no") },
		Run:      func(Command) error { return errors.New("boom") },
	}
	if err := o.Open(config.EditorDefault, "/x.reds", 0); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
}
