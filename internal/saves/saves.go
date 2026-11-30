// Package saves backs up and restores the game's save folder. A backup is one
// zip plus a small JSON sidecar under the save-backups folder. Nothing here
// touches the real save folder unless a Store is pointed at it.
package saves

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// Reasons a backup is made.
const (
	ReasonManual     = "manual"
	ReasonPreBuild   = "pre-build"
	ReasonPreRestore = "pre-restore"
	// ReasonGameUpdate marks the backup made when a game update is detected.
	// It is never pruned.
	ReasonGameUpdate = "game-update"
)

const (
	schema = 1
	// MaxLabel is the longest label a manual backup takes, in characters.
	MaxLabel = 60
	// KeepPreBuild is how many pre-build backups survive a prune.
	KeepPreBuild = 5
	idTimeLayout = "2006-01-02T15-04-05"
)

// ErrNoSaves means the save folder is missing or holds no files.
var ErrNoSaves = userErrorf("There are no saves to back up.")

// ErrGameRunning is what Restore returns while the game is running.
var ErrGameRunning = userErrorf("Quit Cyberpunk 2077 before restoring saves.")

var idRE = regexp.MustCompile(`^saves-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-(manual|pre-build|pre-restore|game-update)$`)

// Backup describes one backup, as the sidecar records it. ID is the file name
// without .zip, and is not stored in the sidecar.
type Backup struct {
	ID          string    `json:"-"`
	Schema      int       `json:"schema"`
	Created     time.Time `json:"created"`
	Reason      string    `json:"reason"`
	Label       string    `json:"label,omitempty"`
	SaveCount   int       `json:"save_count"`
	Saves       []string  `json:"saves"`
	SizeBytes   int64     `json:"size_bytes"`
	ZipBytes    int64     `json:"zip_bytes"`
	Fingerprint string    `json:"fingerprint"`
}

// Info is a read-only look at the save folder.
type Info struct {
	Dir         string
	Exists      bool
	Count       int
	SizeBytes   int64
	BackupCount int
	// Newest is the time of the newest backup, nil when there are none.
	Newest *time.Time
}

// Store works on one save folder and one backups folder. The function fields
// are the seams tests replace; nil means the real thing.
type Store struct {
	SavesDir   string
	BackupsDir string
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
	// Running says whether the game is running. Nil means a real process check.
	Running func() (bool, error)
	// Rename moves a folder. Nil means os.Rename.
	Rename func(oldpath, newpath string) error
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) rename(a, b string) error {
	if s.Rename != nil {
		return s.Rename(a, b)
	}
	return os.Rename(a, b)
}

// FormatBytes writes a size the way the build line shows it: "412 MB".
func FormatBytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	f := float64(n)
	i := 0
	for f >= 1000 && i < len(units)-1 {
		f /= 1000
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	if f >= 100 {
		return fmt.Sprintf("%.0f %s", f, units[i])
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

type fileEntry struct {
	rel   string // slash-separated
	abs   string
	size  int64
	mtime time.Time
	mode  fs.FileMode
}

// walk lists the regular files under dir, sorted by relative path. Symlinks
// and other special files are skipped.
func walk(dir string) ([]fileEntry, error) {
	var out []fileEntry
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out = append(out, fileEntry{rel: filepath.ToSlash(rel), abs: p, size: info.Size(), mtime: info.ModTime(), mode: info.Mode().Perm()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, nil
}

func fingerprint(files []fileEntry) string {
	h := sha256.New()
	for _, f := range files {
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00%d\n", f.rel, f.size, f.mtime.Unix())
	}
	return hex.EncodeToString(h.Sum(nil))
}

// saveNames lists the save folders: the folders directly inside dir.
func saveNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func totalSize(files []fileEntry) int64 {
	var n int64
	for _, f := range files {
		n += f.size
	}
	return n
}

// Fingerprint hashes the sorted relative path, size and mtime of every file in
// dir. A missing folder gives ErrNoSaves.
func Fingerprint(dir string) (string, error) {
	files, err := scan(dir)
	if err != nil {
		return "", err
	}
	return fingerprint(files), nil
}

func scan(dir string) ([]fileEntry, error) {
	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNoSaves
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrNoSaves
	}
	files, err := walk(dir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, ErrNoSaves
	}
	return files, nil
}

// Info reports on the save folder and the backups. It writes nothing.
func (s *Store) Info() (Info, error) {
	in := Info{Dir: s.SavesDir}
	files, err := scan(s.SavesDir)
	switch {
	case err == nil:
		in.Exists = true
		in.SizeBytes = totalSize(files)
		names, err := saveNames(s.SavesDir)
		if err != nil {
			return Info{}, err
		}
		in.Count = len(names)
	case errors.Is(err, ErrNoSaves):
		if st, e := os.Stat(s.SavesDir); e == nil && st.IsDir() {
			in.Exists = true
		}
	default:
		return Info{}, err
	}
	list, err := s.List()
	if err != nil {
		return Info{}, err
	}
	in.BackupCount = len(list)
	if len(list) > 0 {
		t := list[0].Created
		in.Newest = &t
	}
	return in, nil
}

// List returns the backups, newest first. A zip without a readable sidecar is
// left out.
func (s *Store) List() ([]Backup, error) {
	entries, err := os.ReadDir(s.BackupsDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []Backup
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if !idRE.MatchString(id) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.BackupsDir, name)) //nolint:gosec // our own sidecar
		if err != nil {
			continue
		}
		var b Backup
		if json.Unmarshal(data, &b) != nil || b.Schema != schema {
			continue
		}
		if _, err := os.Stat(filepath.Join(s.BackupsDir, id+".zip")); err != nil {
			continue
		}
		b.ID = id
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Created.Equal(out[j].Created) {
			return out[i].Created.After(out[j].Created)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// Create makes a backup of the save folder. The label only counts for manual
// backups.
func (s *Store) Create(reason, label string) (Backup, error) {
	label = strings.TrimSpace(label)
	if reason != ReasonManual {
		label = ""
	}
	if n := len([]rune(label)); n > MaxLabel {
		return Backup{}, userErrorf("The label is %d characters. The most is %d.", n, MaxLabel)
	}
	files, err := scan(s.SavesDir)
	if err != nil {
		return Backup{}, err
	}
	names, err := saveNames(s.SavesDir)
	if err != nil {
		return Backup{}, err
	}
	if err := os.MkdirAll(s.BackupsDir, 0o755); err != nil {
		return Backup{}, err
	}
	created := s.now()
	id := s.freeID(created, reason)
	created, _ = time.ParseInLocation(idTimeLayout, strings.TrimSuffix(strings.TrimPrefix(id, "saves-"), "-"+reason), created.Location())
	b := Backup{
		ID: id, Schema: schema, Created: created, Reason: reason, Label: label,
		SaveCount: len(names), Saves: names, SizeBytes: totalSize(files), Fingerprint: fingerprint(files),
	}
	zipPath := filepath.Join(s.BackupsDir, id+".zip")
	zipBytes, err := writeZip(s.BackupsDir, zipPath, files)
	if err != nil {
		return Backup{}, err
	}
	b.ZipBytes = zipBytes
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		_ = os.Remove(zipPath)
		return Backup{}, err
	}
	if err := writeFileAtomic(filepath.Join(s.BackupsDir, id+".json"), append(data, '\n')); err != nil {
		_ = os.Remove(zipPath)
		return Backup{}, err
	}
	return b, nil
}

// freeID picks the backup id for t, moving on a second at a time when the name
// is taken.
func (s *Store) freeID(t time.Time, reason string) string {
	for {
		id := "saves-" + t.Format(idTimeLayout) + "-" + reason
		_, errZ := os.Stat(filepath.Join(s.BackupsDir, id+".zip"))
		_, errJ := os.Stat(filepath.Join(s.BackupsDir, id+".json"))
		if errZ != nil && errJ != nil {
			return id
		}
		t = t.Add(time.Second)
	}
}

func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// writeZip writes files to a temp name beside dest, then renames it into place.
func writeZip(dir, dest string, files []fileEntry) (int64, error) {
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(dest)+".*")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	zw := zip.NewWriter(tmp)
	for _, f := range files {
		if err := addFile(zw, f); err != nil {
			_ = tmp.Close()
			return 0, err
		}
	}
	if err := zw.Close(); err != nil {
		_ = tmp.Close()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return 0, err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func addFile(zw *zip.Writer, f fileEntry) error {
	h := &zip.FileHeader{Name: f.rel, Method: zip.Deflate, Modified: f.mtime}
	h.SetMode(f.mode)
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	in, err := os.Open(f.abs) //nolint:gosec // a file found by walking the save folder
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	_, err = io.Copy(w, in)
	return err
}

func (s *Store) find(id string) (Backup, error) {
	if !idRE.MatchString(id) {
		return Backup{}, userErrorf("%q is not a backup id.", id)
	}
	list, err := s.List()
	if err != nil {
		return Backup{}, err
	}
	for _, b := range list {
		if b.ID == id {
			return b, nil
		}
	}
	return Backup{}, userErrorf("No backup named %s.", id)
}

// ZipPath is where the zip of backup id lives. The id is checked.
func (s *Store) ZipPath(id string) (string, error) {
	b, err := s.find(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.BackupsDir, b.ID+".zip"), nil
}

// Delete removes the zip and the sidecar of backup id.
func (s *Store) Delete(id string) error {
	b, err := s.find(id)
	if err != nil {
		return err
	}
	for _, ext := range []string{".zip", ".json"} {
		if err := os.Remove(filepath.Join(s.BackupsDir, b.ID+ext)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// BeforeBuild is the step every build runs first. It backs up the saves unless
// they match the newest backup, then keeps the newest KeepPreBuild pre-build
// backups. Progress lines go to notify. An error means the build must not go on.
func (s *Store) BeforeBuild(notify func(string)) error {
	if notify == nil {
		notify = func(string) {}
	}
	fp, err := Fingerprint(s.SavesDir)
	if errors.Is(err, ErrNoSaves) {
		notify("No saves to back up.")
		return nil
	}
	if err != nil {
		return userErrorf("Could not back up your saves: %w. The build was stopped so nothing is lost.", err)
	}
	list, err := s.List()
	if err != nil {
		return userErrorf("Could not read your save backups: %w. The build was stopped so nothing is lost.", err)
	}
	if len(list) > 0 && list[0].Fingerprint == fp {
		notify("Saves unchanged since the last backup.")
		return nil
	}
	b, err := s.Create(ReasonPreBuild, "")
	if err != nil {
		return userErrorf("Could not back up your saves: %w. The build was stopped so nothing is lost.", err)
	}
	notify(fmt.Sprintf("Backed up %s (%s → %s).", plural(b.SaveCount, "save"), FormatBytes(b.SizeBytes), FormatBytes(b.ZipBytes)))
	return s.pruneBeforeBuild()
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// pruneBeforeBuild deletes pre-build backups beyond the newest KeepPreBuild.
// Manual and pre-restore backups are never touched.
func (s *Store) pruneBeforeBuild() error {
	list, err := s.List()
	if err != nil {
		return err
	}
	kept := 0
	for _, b := range list {
		if b.Reason != ReasonPreBuild {
			continue
		}
		kept++
		if kept > KeepPreBuild {
			if err := s.Delete(b.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// cleanName checks one zip entry name and returns it slash-separated. It
// rejects NUL bytes, absolute paths (Unix, Windows drive and UNC) and any
// ".." part. It mirrors importer.cleanName.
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
			return "", fmt.Errorf("%q climbs out of the save folder with a dotdot part", raw)
		}
	}
	return path.Clean(n), nil
}

// DefaultRunning reports whether a process runs from a path that contains
// Cyberpunk2077.
func DefaultRunning() (bool, error) {
	out, err := exec.Command("ps", "-axo", "comm=").Output()
	if err != nil {
		return false, err
	}
	return anyCyberpunk(string(out)), nil
}

func anyCyberpunk(psOut string) bool {
	for _, line := range strings.Split(psOut, "\n") {
		if strings.Contains(line, "Cyberpunk2077") {
			return true
		}
	}
	return false
}

// userErrorf is an error whose text is a sentence for the person, so it keeps
// its capital and full stop.
func userErrorf(format string, a ...any) error { return fmt.Errorf(format, a...) }

// ForPaths is the Store for the paths p: the real save folder and the backups
// folder under the data root.
func ForPaths(p config.Paths) *Store {
	return &Store{SavesDir: p.SavesDir, BackupsDir: p.SaveBackupsDir}
}

// BuildHook is the step a build runs first, for build.Options.BackupSaves. It
// is nil when save_backup_before_build is off.
func BuildHook(p config.Paths) func(notify func(string)) error {
	if !p.BackupSavesBeforeBuild {
		return nil
	}
	return ForPaths(p).BeforeBuild
}

// Ago says how long before now t was, in plain words: "just now", "5 minutes
// ago", "2 days ago". A date older than 30 days is written out.
func Ago(now, t time.Time) string {
	d := now.Sub(t)
	unit := func(n int, word string) string {
		if n == 1 {
			return "1 " + word + " ago"
		}
		return fmt.Sprintf("%d %ss ago", n, word)
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return unit(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return unit(int(d/time.Hour), "hour")
	case d < 30*24*time.Hour:
		return unit(int(d/(24*time.Hour)), "day")
	}
	return t.Format("2006-01-02")
}

// Tilde writes a path under the home folder with ~ in its place.
func Tilde(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// SteamCloudNote is said before a restore.
const SteamCloudNote = "If Steam Cloud is on, Steam may ask which saves to keep the next time you launch. Choose the local ones."
