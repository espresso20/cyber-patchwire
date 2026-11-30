package saves

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// SaveInfo is what the Saves screen shows for one save folder. Partial is set
// when the metadata file is missing or cannot be read; the other fields are
// then only what the folder itself says.
type SaveInfo struct {
	Name       string        `json:"name"`
	Kind       string        `json:"kind"`
	Timestamp  time.Time     `json:"timestamp"`
	Modified   time.Time     `json:"modified"`
	Level      float64       `json:"level"`
	StreetCred float64       `json:"streetCred"`
	LifePath   string        `json:"lifePath"`
	Difficulty string        `json:"difficulty"`
	PlayTime   time.Duration `json:"playTime"`
	BuildPatch string        `json:"buildPatch"`
	QuestLabel string        `json:"questLabel"`
	Platform   string        `json:"platform"`
	Partial    bool          `json:"partial"`
}

// saveMetaFile is the part of metadata.N.json that SaveInfo reads.
type saveMetaFile struct {
	Data struct {
		Metadata *struct {
			TimestampString   string  `json:"timestampString"`
			Level             float64 `json:"level"`
			StreetCred        float64 `json:"streetCred"`
			LifePath          string  `json:"lifePath"`
			Difficulty        string  `json:"difficulty"`
			PlayTime          float64 `json:"playTime"`
			BuildPatch        string  `json:"buildPatch"`
			TrackedQuestEntry string  `json:"trackedQuestEntry"`
			Platform          string  `json:"platform"`
		} `json:"metadata"`
	} `json:"Data"`
}

const saveTimestampLayout = "15:04:05, 02.01.2006"

var (
	saveKindRE    = regexp.MustCompile(`^([A-Za-z]+)-\d+$`)
	metaNameRE    = regexp.MustCompile(`^metadata\.(\d+)\.json$`)
	questPrefixRE = regexp.MustCompile(`^q\d{3}_`)
	saveKinds     = map[string]string{
		"AutoSave":            "Auto",
		"QuickSave":           "Quick",
		"ManualSave":          "Manual",
		"PointOfNoReturnSave": "Point of no return",
		"EndGameSave":         "End game",
	}
)

// saveKind maps a save folder name such as "AutoSave-0" to its kind.
func saveKind(name string) string {
	m := saveKindRE.FindStringSubmatch(name)
	if m == nil {
		return "Other"
	}
	if k, ok := saveKinds[m[1]]; ok {
		return k
	}
	return "Other"
}

// highestMeta returns the metadata file with the highest N among names, such as
// "metadata.10.json" over "metadata.2.json". The bool is false when none match.
func highestMeta(names []string) (string, bool) {
	best := ""
	bestN := -1
	for _, n := range names {
		m := metaNameRE.FindStringSubmatch(n)
		if m == nil {
			continue
		}
		v, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		if v > bestN {
			best, bestN = n, v
		}
	}
	return best, bestN >= 0
}

// questLabel turns a tracked quest path into the label the Saves screen shows.
func questLabel(entry string) string {
	segs := strings.Split(entry, "/")
	if len(segs) < 4 {
		return ""
	}
	s := questPrefixRE.ReplaceAllString(segs[3], "")
	s = strings.ReplaceAll(s, "_", " ")
	if s == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// FormatPlayTime writes d as "H h M min", or "M min" under an hour.
func FormatPlayTime(d time.Duration) string {
	if d <= 0 {
		return "0 min"
	}
	h := int(d / time.Hour)
	m := int((d % time.Hour) / time.Minute)
	if h == 0 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}

// buildSave makes a SaveInfo from a folder name, its modified time and the
// bytes of its metadata file. hasMeta is false when there is no metadata file.
func buildSave(name string, modified time.Time, meta []byte, hasMeta bool) SaveInfo {
	info := SaveInfo{Name: name, Kind: saveKind(name), Modified: modified}
	if !hasMeta {
		info.Partial = true
		return info
	}
	var f saveMetaFile
	if err := json.Unmarshal(meta, &f); err != nil || f.Data.Metadata == nil {
		info.Partial = true
		return info
	}
	md := f.Data.Metadata
	if t, err := time.ParseInLocation(saveTimestampLayout, md.TimestampString, time.Local); err == nil {
		info.Timestamp = t
	}
	info.Level = md.Level
	info.StreetCred = md.StreetCred
	info.LifePath = md.LifePath
	info.Difficulty = md.Difficulty
	info.PlayTime = time.Duration(md.PlayTime * float64(time.Second))
	info.BuildPatch = md.BuildPatch
	info.QuestLabel = questLabel(md.TrackedQuestEntry)
	info.Platform = md.Platform
	return info
}

// ReadSave reads the save folder dir. Only a failure to stat the folder itself
// is an error; a missing or bad metadata file gives a Partial SaveInfo.
func ReadSave(dir string) (SaveInfo, error) {
	st, err := os.Stat(dir)
	if err != nil {
		return SaveInfo{}, err
	}
	name := filepath.Base(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return buildSave(name, st.ModTime(), nil, false), nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Type().IsRegular() {
			names = append(names, e.Name())
		}
	}
	metaName, ok := highestMeta(names)
	if !ok {
		return buildSave(name, st.ModTime(), nil, false), nil
	}
	data, err := os.ReadFile(filepath.Join(dir, metaName))
	if err != nil {
		return buildSave(name, st.ModTime(), nil, false), nil
	}
	return buildSave(name, st.ModTime(), data, true), nil
}

// sortSaves puts the newest save first. Timestamp is the key, and Modified is
// used when Timestamp is zero.
func sortSaves(list []SaveInfo) {
	key := func(s SaveInfo) time.Time {
		if s.Timestamp.IsZero() {
			return s.Modified
		}
		return s.Timestamp
	}
	sort.SliceStable(list, func(i, j int) bool {
		return key(list[i]).After(key(list[j]))
	})
}

// ListSaves reads every save folder under savesDir: each subfolder that holds a
// sav.dat file. One bad save never fails the list. A missing folder gives an
// empty list.
func ListSaves(savesDir string) ([]SaveInfo, error) {
	entries, err := os.ReadDir(savesDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return []SaveInfo{}, nil
		}
		return nil, err
	}
	out := []SaveInfo{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(savesDir, e.Name())
		st, err := os.Stat(filepath.Join(dir, "sav.dat"))
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		info, err := ReadSave(dir)
		if err != nil {
			continue
		}
		out = append(out, info)
	}
	sortSaves(out)
	return out, nil
}

// ListBackupSaves reads the saves inside backup backupID without unpacking it.
// Each top-level folder with a sav.dat is one save. Thumbnails are not read.
// The list is newest first, as ListSaves sorts it.
func (s *Store) ListBackupSaves(backupID string) ([]SaveInfo, error) {
	zipPath, err := s.ZipPath(backupID)
	if err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, userErrorf("Could not open the backup: %w", err)
	}
	defer func() { _ = zr.Close() }()

	type folder struct {
		hasSav   bool
		modified time.Time
		metas    map[string]*zip.File
	}
	folders := map[string]*folder{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name, rest, ok := strings.Cut(f.Name, "/")
		if !ok || name == "" || strings.Contains(rest, "/") {
			continue
		}
		fd := folders[name]
		if fd == nil {
			fd = &folder{metas: map[string]*zip.File{}}
			folders[name] = fd
		}
		switch {
		case rest == "sav.dat":
			fd.hasSav = true
			fd.modified = f.Modified
		case metaNameRE.MatchString(rest):
			fd.metas[rest] = f
		}
	}

	names := make([]string, 0, len(folders))
	for name := range folders {
		names = append(names, name)
	}
	sort.Strings(names)

	out := []SaveInfo{}
	for _, name := range names {
		fd := folders[name]
		if !fd.hasSav {
			continue
		}
		metaNames := make([]string, 0, len(fd.metas))
		for n := range fd.metas {
			metaNames = append(metaNames, n)
		}
		best, ok := highestMeta(metaNames)
		if !ok {
			out = append(out, buildSave(name, fd.modified, nil, false))
			continue
		}
		data, err := readZipFile(fd.metas[best])
		if err != nil {
			return nil, userErrorf("Could not read the backup: %w", err)
		}
		out = append(out, buildSave(name, fd.modified, data, true))
	}
	sortSaves(out)
	return out, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}
