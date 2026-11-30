// Package storage measures the disk PatchWire uses and deletes old build logs.
// Build logs are the only thing it deletes.
package storage

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/actionlog"
	"github.com/espresso20/cyber-patchwire/internal/config"
)

// LogAge is how old a build log must be before it can be deleted.
const LogAge = 30 * 24 * time.Hour

// IDs of the rows, in the order the screen shows them.
const (
	Downloads = "downloads"
	SaveBacks = "save-backups"
	BuildLogs = "logs"
	Reports   = "reports"
	Staging   = "staging"
	Stock     = "stock"
)

// Item is one folder PatchWire keeps data in.
type Item struct {
	ID     string
	Title  string
	Dir    string
	Bytes  int64
	Exists bool
}

// DirSize adds up the regular files under dir. Links are not followed. A
// missing folder is 0.
func DirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			n += info.Size()
		}
		return nil
	})
	return n
}

// Report measures each folder. It writes nothing.
func Report(p config.Paths) []Item {
	rows := []Item{
		{ID: Downloads, Title: "Downloaded mods", Dir: p.DownloadedDir},
		{ID: SaveBacks, Title: "Save backups", Dir: p.SaveBackupsDir},
		{ID: BuildLogs, Title: "Build logs", Dir: p.LogsDir},
		{ID: Reports, Title: "Reports", Dir: p.ReportsDir},
		{ID: Staging, Title: "Staging folder", Dir: filepath.Join(p.Repo, "staging")},
		{ID: Stock, Title: "Stock backups", Dir: p.BackupsDir},
	}
	for i := range rows {
		if info, err := os.Stat(rows[i].Dir); err == nil && info.IsDir() {
			rows[i].Exists = true
			rows[i].Bytes = DirSize(rows[i].Dir)
		}
	}
	return rows
}

// Dir returns the folder of row id, or "" when id is not a row.
func Dir(p config.Paths, id string) string {
	for _, it := range Report(p) {
		if it.ID == id {
			return it.Dir
		}
	}
	return ""
}

// Plan is what DeleteOldBuildLogs would remove.
type Plan struct {
	// Paths are the build logs and their folders, with the home folder as is.
	Paths []string
	Bytes int64
}

// OldBuildLogs lists the build logs older than age. A build log is a
// build-* file or folder directly in the logs folder. The newest build is
// always kept, so Doctor can still explain the last build. Nothing else in
// logs/ is touched, the activity log included.
func OldBuildLogs(p config.Paths, now time.Time, age time.Duration) Plan {
	entries, err := os.ReadDir(p.LogsDir)
	if err != nil {
		return Plan{}
	}
	type entry struct {
		name string
		when time.Time
	}
	var all []entry
	newestStem := ""
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "build-") || e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		// The name carries the build's time. A folder's own modified time moves
		// whenever something is written in it, so it is only the fallback.
		when := info.ModTime()
		if t, err := time.ParseInLocation("20060102-150405", strings.TrimSuffix(strings.TrimPrefix(name, "build-"), ".log"), time.Local); err == nil {
			when = t
		}
		all = append(all, entry{name, when})
		if stem := strings.TrimSuffix(name, ".log"); stem > newestStem {
			newestStem = stem
		}
	}
	var plan Plan
	for _, e := range all {
		if strings.TrimSuffix(e.name, ".log") == newestStem || now.Sub(e.when) < age {
			continue
		}
		path := filepath.Join(p.LogsDir, e.name)
		plan.Paths = append(plan.Paths, path)
		plan.Bytes += pathSize(path)
	}
	return plan
}

// pathSize is the size of a file, or of a folder's files.
func pathSize(path string) int64 {
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		return info.Size()
	}
	return DirSize(path)
}

// DeleteOldBuildLogs removes what OldBuildLogs lists and records it in the
// activity log. It returns what it removed.
func DeleteOldBuildLogs(p config.Paths, now time.Time, age time.Duration) (Plan, error) {
	plan := OldBuildLogs(p, now, age)
	var done Plan
	for _, path := range plan.Paths {
		size := pathSize(path)
		if err := os.RemoveAll(path); err != nil {
			return done, err
		}
		done.Paths = append(done.Paths, path)
		done.Bytes += size
	}
	if len(done.Paths) > 0 {
		_ = actionlog.Record(p.ToolLog, "storage delete old build logs", "ok", done.Paths)
	}
	return done, nil
}
