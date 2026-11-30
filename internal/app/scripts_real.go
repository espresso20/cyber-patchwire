package app

import (
	"os/exec"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// ScriptEditor implements Backend.
func (r *Real) ScriptEditor() string { return r.P.ScriptEditor }

// SetScriptEditor implements Backend.
func (r *Real) SetScriptEditor(choice string) error {
	if err := config.SaveScriptEditor(r.P, choice); err != nil {
		return err
	}
	r.P.ScriptEditor = choice
	return nil
}

// OpenInEditor implements Backend.
func (r *Real) OpenInEditor(path string, line int) error {
	return r.Editor.Open(r.P.ScriptEditor, path, line)
}

// RevealPath implements Backend. It shows the path in Finder, through the
// same reveal the other screens use.
func (r *Real) RevealPath(path string) error {
	if r.Reveal != nil {
		return r.Reveal(path)
	}
	return exec.Command("open", "-R", path).Run() //nolint:gosec // fixed command, path from the mods list
}

func (u unavailable) NewMod(string, string) error    { return u.err }
func (unavailable) ScriptEditor() string             { return config.EditorAuto }
func (u unavailable) SetScriptEditor(string) error   { return u.err }
func (u unavailable) OpenInEditor(string, int) error { return u.err }
func (u unavailable) RevealPath(string) error        { return u.err }
