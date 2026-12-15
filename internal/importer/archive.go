package importer

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
)

// Limits on what one archive may hold. They are checked against the sizes the
// archive declares and again against the bytes actually read. Files are
// streamed, never held whole, so the size limit is about disk use: big
// texture and vehicle mods run to a gigabyte or more.
const (
	MaxFiles = 5000
	// maxRedsBytes caps one .reds file held in memory for the Codeware scan.
	maxRedsBytes = 8 << 20
)

// MaxTotalBytes is the most one archive may unpack to. It is a variable only
// so a test can lower it.
var MaxTotalBytes int64 = 2 << 30

// entry is one regular file in an archive.
type entry struct {
	Name string // slash-separated, no leading slash, checked safe
	Size int64  // declared uncompressed size
}

// walker visits the regular files of an archive. open reads the entry's bytes
// and is only valid during the call. Visiting stops on the first error.
type walker func(e entry, open func() (io.Reader, error)) error

// unsafeError says why an archive was rejected before anything was read.
type unsafeError struct{ reasons []string }

func (e *unsafeError) Error() string { return strings.Join(e.reasons, "; ") }

// cleanName checks one archive path and returns it slash-separated. It rejects
// NUL bytes, absolute paths (Unix, Windows drive and UNC) and any ".." part.
func cleanName(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) {
		return "", errors.New("a file name contains a NUL byte")
	}
	n := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(n, "/") || (len(n) >= 2 && n[1] == ':') {
		return "", fmt.Errorf("%q is an absolute path", raw)
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return "", fmt.Errorf("%q climbs out of the mod folder with a dotdot part", raw)
		}
	}
	return path.Clean(n), nil
}

// guard tracks the safety rules while an archive is read.
type guard struct {
	files   int
	total   int64
	reasons []string
}

func (g *guard) bad(format string, a ...any) {
	if len(g.reasons) < 5 {
		g.reasons = append(g.reasons, fmt.Sprintf(format, a...))
	}
}

// admit applies the checks to one regular entry. It returns the clean name and
// false when the entry must be skipped.
func (g *guard) admit(raw string, size int64) (string, bool) {
	name, err := cleanName(raw)
	if err != nil {
		g.bad("%v", err)
		return "", false
	}
	g.files++
	if size > 0 {
		g.total += size
	}
	if g.files > MaxFiles {
		g.bad("it holds more than %d files", MaxFiles)
	}
	if g.total > MaxTotalBytes {
		g.bad("it unpacks to more than %d MB", MaxTotalBytes>>20)
	}
	return name, true
}

func (g *guard) err() error {
	if len(g.reasons) == 0 {
		return nil
	}
	// de-duplicate the count messages, keep order
	seen := map[string]bool{}
	var out []string
	for _, r := range g.reasons {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return &unsafeError{reasons: out}
}

// walkArchive walks every regular file in the archive at src. Symlinks, hard
// links, odd names and oversized archives are collected as an *unsafeError and
// no content is read for them. fn only runs when the whole listing is safe, so
// it is called in a second pass for formats that cannot list without reading.
func walkArchive(src string, fn walker) error {
	switch strings.ToLower(filepath.Ext(src)) {
	case ".zip":
		return walkZip(src, fn)
	case ".7z":
		return walk7z(src, fn)
	case ".rar":
		return walkRar(src, fn)
	}
	return fmt.Errorf("%s is not a .zip, .7z or .rar file", filepath.Base(src))
}

func walkZip(src string, fn walker) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("cannot read the zip: %w", err)
	}
	defer func() { _ = zr.Close() }()
	var g guard
	type item struct {
		f    *zip.File
		name string
	}
	var items []item
	for _, f := range zr.File {
		mode := f.Mode()
		switch {
		case mode&fs.ModeSymlink != 0:
			g.bad("it contains a symbolic link (%s)", f.Name)
			continue
		case mode&(fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket|fs.ModeIrregular) != 0:
			g.bad("it contains a special file (%s)", f.Name)
			continue
		case f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/"):
			if _, err := cleanName(f.Name); err != nil {
				g.bad("%v", err)
			}
			continue
		}
		name, ok := g.admit(f.Name, int64(min(f.UncompressedSize64, 1<<62)))
		if ok {
			items = append(items, item{f, name})
		}
	}
	if err := g.err(); err != nil {
		return err
	}
	for _, it := range items {
		f := it.f
		err := fn(entry{Name: it.name, Size: int64(f.UncompressedSize64)}, func() (io.Reader, error) { //nolint:gosec // bounded by MaxTotalBytes above
			return f.Open()
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func walk7z(src string, fn walker) error {
	sr, err := sevenzip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("cannot read the 7z: %w", err)
	}
	defer func() { _ = sr.Close() }()
	var g guard
	type item struct {
		f    *sevenzip.File
		name string
	}
	var items []item
	for _, f := range sr.File {
		info := f.FileInfo()
		mode := info.Mode()
		switch {
		case mode&fs.ModeSymlink != 0 || f.Attributes&0x400 != 0: // unix symlink or Windows reparse point
			g.bad("it contains a symbolic link (%s)", f.Name)
			continue
		case mode&(fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket|fs.ModeIrregular) != 0:
			g.bad("it contains a special file (%s)", f.Name)
			continue
		case info.IsDir():
			if _, err := cleanName(f.Name); err != nil {
				g.bad("%v", err)
			}
			continue
		}
		name, ok := g.admit(f.Name, int64(min(f.UncompressedSize, 1<<62)))
		if ok {
			items = append(items, item{f, name})
		}
	}
	if err := g.err(); err != nil {
		return err
	}
	for _, it := range items {
		f := it.f
		err := fn(entry{Name: it.name, Size: int64(f.UncompressedSize)}, func() (io.Reader, error) { //nolint:gosec // bounded by MaxTotalBytes above
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			return &closeAtEOF{Reader: rc, c: rc}, nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// closeAtEOF closes the underlying reader once it returns an error or EOF.
type closeAtEOF struct {
	io.Reader
	c io.Closer
}

func (r *closeAtEOF) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil {
		_ = r.c.Close()
	}
	return n, err
}

// walkRar reads a rar in two passes, because the reader is sequential: the
// first pass checks every header, the second hands out the contents.
func walkRar(src string, fn walker) error {
	var g guard
	err := rarEach(src, func(h *rardecode.FileHeader, _ io.Reader) error {
		g.checkRar(h)
		return nil
	})
	if err != nil {
		return err
	}
	if err := g.err(); err != nil {
		return err
	}
	return rarEach(src, func(h *rardecode.FileHeader, r io.Reader) error {
		if h.IsDir {
			return nil
		}
		name, err := cleanName(h.Name)
		if err != nil {
			return err
		}
		return fn(entry{Name: name, Size: h.UnPackedSize}, func() (io.Reader, error) { return r, nil })
	})
}

func (g *guard) checkRar(h *rardecode.FileHeader) {
	switch {
	case h.Encrypted || h.HeaderEncrypted:
		g.bad("it is password protected")
	case h.LinkType != 0 || h.Mode()&fs.ModeSymlink != 0:
		g.bad("it contains a link (%s)", h.Name)
	case h.IsDir:
		if _, err := cleanName(h.Name); err != nil {
			g.bad("%v", err)
		}
	default:
		size := h.UnPackedSize
		if h.UnKnownSize {
			size = 0
		}
		g.admit(h.Name, size)
	}
}

func rarEach(src string, fn func(*rardecode.FileHeader, io.Reader) error) error {
	rc, err := rardecode.OpenReader(src)
	if err != nil {
		return fmt.Errorf("cannot read the rar: %w", err)
	}
	defer func() { _ = rc.Close() }()
	for {
		h, err := rc.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("cannot read the rar: %w", err)
		}
		if err := fn(h, rc); err != nil {
			return err
		}
	}
}

// readLimited reads at most limit bytes and fails when there is more.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("a file is larger than %d MB", limit>>20)
	}
	return data, nil
}
