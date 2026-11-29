package importer

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// zent is one entry for mkZip. A mode with ModeSymlink makes a symlink whose
// target is body.
type zent struct {
	name string
	body string
	mode os.FileMode
}

// mkZip writes a zip in dir and returns its path.
func mkZip(t *testing.T, dir, filename string, entries ...zent) string {
	t.Helper()
	p := filepath.Join(dir, filename)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func files(pairs ...string) []zent {
	var out []zent
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, zent{name: pairs[i], body: pairs[i+1]})
	}
	return out
}

// env is a repo, a game folder and a folder of downloads, all temporary.
type env struct {
	t     *testing.T
	p     config.Paths
	im    *Importer
	dl    string
	clock time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	game := filepath.Join(root, "game")
	for _, d := range []string{filepath.Join(repo, "mods"), filepath.Join(game, "r6", "scripts"), filepath.Join(root, "dl")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	p := config.Build(repo, game, "", filepath.Join(root, "userdata"), filepath.Join(root, "crash"))
	return &env{t: t, p: p, im: New(p), dl: filepath.Join(root, "dl")}
}

// bundled adds a bundled mod with one .reds file.
func (e *env) bundled(name, file, body string) {
	e.t.Helper()
	dir := filepath.Join(e.p.ModsDir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mod.json"), []byte(`{"description":"bundled","enabled":true}`), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

const goodReds = "module Fixture\n\npublic class Greeter {\n  public func Hi() -> Void {}\n}\n"
