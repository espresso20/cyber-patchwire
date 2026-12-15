package importer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
)

// Install unpacks a download into downloaded/<slug>/ and writes its manifest.
// A refused download comes back as a *RefusedError, a download that is already
// installed as ErrAlreadyInstalled (with the installed manifest). A newer
// version of an installed mod replaces its files and keeps its enabled flag.
//
// Nothing is written to the game folder. The mod reaches the game on the next
// build, which sees the changed set of enabled mods.
func (im *Importer) Install(file string) (Manifest, error) {
	rep, pl, err := im.inspect(file)
	if err != nil {
		return Manifest{}, err
	}
	switch rep.Verdict {
	case VerdictRefused:
		return Manifest{}, &RefusedError{Report: rep}
	case VerdictInstalled:
		return *rep.Installed, ErrAlreadyInstalled
	}

	if err := os.MkdirAll(im.P.DownloadedDir, 0o755); err != nil {
		return Manifest{}, err
	}
	stage, err := os.MkdirTemp(im.P.DownloadedDir, ".staging-")
	if err != nil {
		return Manifest{}, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err := os.Chmod(stage, 0o755); err != nil {
		return Manifest{}, err
	}

	m := pl.manifest
	m.InstalledAt = actionlog.Now()
	dest := im.deployDest(m.Slug)
	if m.Files, err = extract(file, stage, pl.wanted, dest); err != nil {
		return Manifest{}, fmt.Errorf("unpack %s: %w", rep.Filename, err)
	}
	if err := writeManifest(stage, m); err != nil {
		return Manifest{}, err
	}

	final := im.dir(m.Slug)
	var aside string
	if _, err := os.Stat(final); err == nil {
		aside = stage + ".old"
		if err := os.Rename(final, aside); err != nil {
			return Manifest{}, err
		}
	}
	if err := os.Rename(stage, final); err != nil {
		if aside != "" {
			_ = os.Rename(aside, final)
		}
		return Manifest{}, err
	}
	if aside != "" {
		_ = os.RemoveAll(aside)
	}
	result := "ok"
	if rep.Verdict == VerdictUpdate {
		result = "ok (update)"
	}
	if err := actionlog.Record(im.P.ToolLog, "add "+m.Slug, result, []string{final}); err != nil {
		return m, err
	}
	return m, nil
}

// extract writes the wanted files under stage and returns their manifest
// entries. Every target is checked to sit inside stage, files are created
// exclusively, and the bytes read are counted against the size limits.
func extract(file, stage string, wanted map[string]string, dest func(string) string) ([]ManifestEntry, error) {
	var out []ManifestEntry
	var total int64
	root := filepath.Clean(stage) + string(filepath.Separator)
	err := walkArchive(file, func(e entry, open func() (io.Reader, error)) error {
		rel, ok := wanted[e.Name]
		if !ok {
			return nil
		}
		target := filepath.Join(stage, filepath.FromSlash(rel))
		if !strings.HasPrefix(target, root) {
			return fmt.Errorf("%q would land outside the mod folder", rel)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		r, err := open()
		if err != nil {
			return err
		}
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // inside stage, checked above
		if err != nil {
			return err
		}
		h := sha256.New()
		budget := MaxTotalBytes - total
		n, cerr := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, budget+1))
		if err := f.Close(); cerr == nil {
			cerr = err
		}
		if cerr != nil {
			return cerr
		}
		if n > budget {
			return fmt.Errorf("it unpacks to more than %d MB", MaxTotalBytes>>20)
		}
		total += n
		out = append(out, ManifestEntry{Path: rel, Dest: dest(rel), SHA256: hex.EncodeToString(h.Sum(nil)), Size: n})
		return nil
	})
	return out, err
}
