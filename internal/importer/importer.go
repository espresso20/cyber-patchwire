// Package importer installs mods the player downloaded by hand, such as a Nexus
// zip in ~/Downloads. It reads the archive safely, decides whether the mod can
// run on the unmodified Mac game, keeps the files under downloaded/<slug>/ with
// a manifest, and lets the build deploy them like any bundled mod.
//
// One Importer is the whole API: the CLI, the terminal app and the desktop app
// all call it through tui.Real.
package importer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// InstallEnabled is the switch a newly installed mod starts with: off, so the
// player decides what goes into the game. An update keeps the installed mod's
// switch. Tests that model install-then-build set it to true.
var InstallEnabled = false

// Verdict is what Inspect decided.
type Verdict string

// The four verdicts.
const (
	VerdictOK        Verdict = "ok"        // can be installed
	VerdictRefused   Verdict = "refused"   // cannot, see Reasons
	VerdictInstalled Verdict = "installed" // this exact download is already installed
	VerdictUpdate    Verdict = "update"    // a different version of an installed mod
)

// FileInfo is one file that would be installed.
type FileInfo struct {
	Path string `json:"path"` // path in the archive, wrapper folder stripped
	Dest string `json:"dest"` // game-relative destination after the next build
	Size int64  `json:"size"`
}

// Report is what Inspect found in one download.
type Report struct {
	File     string `json:"file"`     // path of the archive
	Filename string `json:"filename"` // its base name
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	NexusID  int    `json:"nexus_id,omitempty"`
	Version  string `json:"version,omitempty"`
	// Uploaded is the upload time in the Nexus file name and Modified the file's
	// own time, both RFC 3339 or empty. They are strings so the app's generated
	// bindings need no time type.
	Uploaded string  `json:"uploaded,omitempty"`
	Modified string  `json:"downloaded,omitempty"`
	Kind     Kind    `json:"kind"`
	Verdict  Verdict `json:"verdict"`
	// Reasons are plain sentences. They explain a refusal, and say what an
	// update replaces.
	Reasons []string `json:"reasons"`
	// Requires names the frameworks the mod needs (Linux only), such as cet
	// or red4ext. Installing goes ahead without them; the build warns.
	Requires []string `json:"requires,omitempty"`
	// OtherGame is set when the archive has no Cyberpunk path at all, so it is
	// probably a mod for another game. Its one reason says so.
	OtherGame bool       `json:"other_game"`
	Files     []FileInfo `json:"files"`
	// Size is the uncompressed size of the archive's entries. For a refused
	// report that is all of them; for the others it is the size of Files.
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	// Installed is the matching manifest for the installed and update verdicts.
	Installed *Manifest `json:"installed,omitempty"`
}

// RefusedError is what Install returns for a refused download.
type RefusedError struct{ Report Report }

func (e *RefusedError) Error() string {
	return fmt.Sprintf("%s can't be installed: %s", e.Report.Name, strings.Join(e.Report.Reasons, " "))
}

// ErrAlreadyInstalled is returned by Install for the installed verdict. The
// manifest returned with it is the installed one.
var ErrAlreadyInstalled = errors.New("already installed")

// Importer works on one set of paths. Make a new one after the paths change.
type Importer struct {
	P config.Paths
}

// New returns an Importer for p.
func New(p config.Paths) *Importer { return &Importer{P: p} }

// plan is what Install needs after an inspection.
type plan struct {
	wanted   map[string]string // archive path -> stripped path
	manifest Manifest          // filled except hashes
}

// Inspect reads the archive at path and reports what installing it would do.
// It writes nothing. An archive that is unreadable or unsafe is a refused
// report, not an error; an error means the file itself could not be used.
func (im *Importer) Inspect(file string) (Report, error) {
	r, _, err := im.inspect(file)
	return r, err
}

func (im *Importer) inspect(file string) (Report, *plan, error) {
	info, err := os.Stat(file)
	if err != nil {
		return Report{}, nil, fmt.Errorf("cannot open %s: %w", file, err)
	}
	if info.IsDir() {
		return Report{}, nil, fmt.Errorf("%s is a folder, not a mod download", file)
	}
	if !isArchiveName(file) {
		return Report{}, nil, fmt.Errorf("%s is not a .zip, .7z or .rar file", filepath.Base(file))
	}
	sum, err := fileSHA(file)
	if err != nil {
		return Report{}, nil, err
	}
	nn := ParseFilename(file)
	rep := Report{
		File: file, Filename: filepath.Base(file), Name: nn.Name, Slug: Slug(nn.Name),
		NexusID: nn.ModID, Version: nn.Version, Uploaded: rfc3339(nn.Uploaded), Modified: rfc3339(info.ModTime()),
		Kind: KindUnknown, Verdict: VerdictRefused, SHA256: sum, Reasons: []string{}, Files: []FileInfo{},
	}

	names, sizes, reds, err := readListing(file)
	if err != nil {
		rep.Size = info.Size()
		var ue *unsafeError
		if errors.As(err, &ue) {
			rep.Reasons = []string{"This archive isn't safe to unpack: " + strings.Join(ue.reasons, "; ") + "."}
		} else {
			rep.Reasons = []string{"Couldn't read this archive: " + err.Error() + "."}
		}
		return rep, nil, nil
	}
	var entriesSize int64
	for _, n := range sizes {
		entriesSize += n
	}
	rep.Size = entriesSize

	c := classify(names, reds)
	rep.Kind = c.Kind
	if len(c.Reasons) > 0 {
		rep.Reasons = c.Reasons
		if !looksLikeCyberpunk(names) {
			rep.OtherGame = true
			rep.Reasons = []string{otherGameReason}
		}
		return rep, nil, nil
	}

	existing, problems := im.load()
	_ = problems
	var replaces *Manifest
	for i := range existing {
		m := &existing[i]
		if m.SourceSHA256 == sum {
			rep.Verdict = VerdictInstalled
			rep.Slug = m.Slug
			rep.Installed = m
			rep.Reasons = []string{"Already installed."}
			rep.Files, _ = filesOf(c.Wanted, sizes, im.deployDest(m.Slug))
			rep.Size = filesSize(rep.Files)
			return rep, nil, nil
		}
		if nn.ModID != 0 && m.NexusID == nn.ModID {
			replaces = m
		}
	}
	if replaces != nil {
		rep.Slug = replaces.Slug
		rep.Installed = replaces
	}
	rep.Files, _ = filesOf(c.Wanted, sizes, im.deployDest(rep.Slug))

	if other, why := im.conflict(rep, replaces, existing); other != "" {
		rep.Reasons = []string{why}
		rep.Files = []FileInfo{}
		rep.Size = entriesSize
		return rep, nil, nil
	}
	rep.Size = filesSize(rep.Files)

	rep.Verdict = VerdictOK
	if replaces != nil {
		rep.Verdict = VerdictUpdate
		rep.Reasons = []string{fmt.Sprintf("Replaces %s %s.", replaces.Name, versionText(replaces.Version))}
	}
	rep.Requires = c.Requires
	pl := &plan{wanted: c.Wanted, manifest: Manifest{
		Schema: ManifestSchema, Name: rep.Name, Slug: rep.Slug, NexusID: rep.NexusID, Version: rep.Version,
		Source: rep.Filename, SourceSHA256: sum, Kind: rep.Kind, Enabled: InstallEnabled, Requires: c.Requires,
	}}
	if replaces != nil {
		pl.manifest.Enabled = replaces.Enabled
	}
	return rep, pl, nil
}

func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func versionText(v string) string {
	if v == "" {
		return "(no version)"
	}
	return "v" + v
}

// readListing walks the archive once: it returns every file name, the sizes,
// and the text of each .reds file. It enforces the size and count limits on
// the bytes actually read as well as on the declared sizes.
func readListing(file string) (names []string, sizes map[string]int64, reds map[string][]byte, err error) {
	sizes = map[string]int64{}
	reds = map[string][]byte{}
	seen := map[string]bool{}
	var read int64
	err = walkArchive(file, func(e entry, open func() (io.Reader, error)) error {
		key := strings.ToLower(e.Name)
		if seen[key] {
			return &unsafeError{reasons: []string{fmt.Sprintf("%s appears twice", e.Name)}}
		}
		seen[key] = true
		names = append(names, e.Name)
		sizes[e.Name] = e.Size
		if strings.EqualFold(path.Ext(e.Name), ".reds") {
			r, err := open()
			if err != nil {
				return err
			}
			data, err := readLimited(r, maxRedsBytes)
			if err != nil {
				return err
			}
			read += int64(len(data))
			if read > MaxTotalBytes {
				return &unsafeError{reasons: []string{fmt.Sprintf("it unpacks to more than %d MB", MaxTotalBytes>>20)}}
			}
			reds[e.Name] = data
		}
		return nil
	})
	return names, sizes, reds, err
}

// deployDest returns a function that gives the game-relative destination of a
// stripped archive path for the mod slug.
func (im *Importer) deployDest(slug string) func(stripped string) string {
	base := im.deployBase()
	return func(stripped string) string {
		lp := lower(stripped)
		if strings.HasPrefix(lp, "r6/scripts/") {
			return path.Join(base, slug, stripped[len("r6/scripts/"):])
		}
		if strings.HasSuffix(lp, ".archive") {
			return path.Join(archiveTargetDir(), path.Base(stripped))
		}
		return looseDest(stripped)
	}
}

// deployBase is the game-relative folder bundled and downloaded mods deploy
// into, r6/scripts/patchwire.
func (im *Importer) deployBase() string {
	if rel, err := filepath.Rel(im.P.GameDir, im.P.OwnedScripts); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return "r6/scripts/patchwire"
}

func filesSize(files []FileInfo) int64 {
	var total int64
	for _, f := range files {
		total += f.Size
	}
	return total
}

func filesOf(wanted map[string]string, sizes map[string]int64, dest func(string) string) ([]FileInfo, int64) {
	out := make([]FileInfo, 0, len(wanted))
	var total int64
	for orig, p := range wanted {
		out = append(out, FileInfo{Path: p, Dest: dest(p), Size: sizes[orig]})
		total += sizes[orig]
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, total
}

func fileSHA(p string) (string, error) {
	f, err := os.Open(p) //nolint:gosec // the download the user chose
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
