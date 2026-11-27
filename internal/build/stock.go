package build

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"howett.net/plist"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/state"
)

// StockError is a stock-cache problem that needs the user to act.
type StockError struct {
	Msg string
}

func (e *StockError) Error() string { return e.Msg }

func stockErrorf(format string, args ...any) error {
	return &StockError{Msg: fmt.Sprintf(format, args...)}
}

// Sha256File returns the hex SHA-256 of a file.
func Sha256File(path string) (string, error) {
	f, err := os.Open(path)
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

// sha256OrEmpty returns the hash of a file, or "" when the file is missing.
func sha256OrEmpty(path string) (string, error) {
	if !isFile(path) {
		return "", nil
	}
	return Sha256File(path)
}

// GameVersion returns CFBundleShortVersionString from the app's Info.plist,
// or "" when it cannot be read.
func GameVersion(p config.Paths) string {
	data, err := os.ReadFile(p.InfoPlist)
	if err != nil {
		return ""
	}
	var info map[string]any
	if _, err := plist.Unmarshal(data, &info); err != nil {
		return ""
	}
	v, _ := info["CFBundleShortVersionString"].(string)
	return v
}

// readShaFile returns the hash from a shasum-format file ("<hex>  <path>").
func readShaFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

func writeShaFile(p config.Paths, digest string) error {
	return os.WriteFile(p.StockSHAFile, []byte(digest+"  "+p.StockBackup+"\n"), 0o644)
}

// stockHash is the recorded stock hash, or the hash of the backup file.
func stockHash(p config.Paths, st *state.State) (string, error) {
	if rec := st.StockSHA256(); rec != "" {
		return rec, nil
	}
	return sha256OrEmpty(p.StockBackup)
}

// CacheKind classifies the live cache: missing, stock, last build or unknown.
// It also returns the live cache hash ("" when missing).
func CacheKind(p config.Paths, st *state.State) (string, string, error) {
	current, err := sha256OrEmpty(p.ScriptCache)
	if err != nil {
		return "", "", err
	}
	if current == "" {
		return "missing", "", nil
	}
	stock, err := stockHash(p, st)
	if err != nil {
		return "", "", err
	}
	if current == stock {
		return "stock", current, nil
	}
	last, err := st.LastBuild()
	if err != nil {
		return "", "", err
	}
	if last != nil && last.CacheSHA256 != nil && current == *last.CacheSHA256 {
		return "last build", current, nil
	}
	return "unknown", current, nil
}

// redscriptBuildSuspected is true when the live cache looks like a redscript
// build rather than the game's own file: this tool built it, or scc wrote it
// after the .bk copy was made.
func redscriptBuildSuspected(p config.Paths, current, lastBuilt string) (bool, error) {
	if lastBuilt != "" && current == lastBuilt {
		return true, nil
	}
	bk, err := os.Stat(p.ScriptCacheBK)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	cache, err := os.Stat(p.ScriptCache)
	if err != nil {
		return false, err
	}
	return bk.ModTime().After(cache.ModTime()), nil
}

// copyPreservingTime copies src to dst and keeps the source's modification time.
func copyPreservingTime(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

// writeStock copies the live cache to the stock backup, writes its .sha256
// and records the stock hash and version in state.
func writeStock(p config.Paths, st *state.State, current, version string) error {
	if err := os.MkdirAll(p.BackupsDir, 0o755); err != nil {
		return err
	}
	if err := copyPreservingTime(p.ScriptCache, p.StockBackup); err != nil {
		return err
	}
	if err := writeShaFile(p, current); err != nil {
		return err
	}
	st.SetStock(current, version)
	return nil
}

// moveAside renames the stock backup and its .sha256 to
// stock.<old_version>[.sha256]. It returns the new backup path.
func moveAside(p config.Paths, st *state.State) (string, error) {
	oldVersion := st.StockGameVersion()
	if oldVersion == "" {
		oldVersion = "unknown"
	}
	oldCopy := filepath.Join(p.BackupsDir, "final.redscripts.stock."+oldVersion)
	oldSha := oldCopy + ".sha256"
	for _, target := range []string{oldCopy, oldSha} {
		if _, err := os.Stat(target); err == nil {
			return "", stockErrorf("cannot move the old backup: %s already exists", target)
		}
	}
	if err := os.Rename(p.StockBackup, oldCopy); err != nil {
		return "", err
	}
	if isFile(p.StockSHAFile) {
		if err := os.Rename(p.StockSHAFile, oldSha); err != nil {
			return "", err
		}
	}
	return oldCopy, nil
}

// adoptBackupRecord records an existing stock backup that state does not know
// about. A .sha256 that disagrees with the backup is an error.
func adoptBackupRecord(p config.Paths, st *state.State, notify func(string)) error {
	digest, err := Sha256File(p.StockBackup)
	if err != nil {
		return err
	}
	recorded := readShaFile(p.StockSHAFile)
	if recorded != "" && recorded != digest {
		return stockErrorf(
			"stock backup does not match %s. Backup sha256 %s, file says %s. Nothing was recorded. Check %s before running build again.",
			filepath.Base(p.StockSHAFile), digest, recorded, p.StockBackup,
		)
	}
	version := GameVersion(p)
	st.SetStock(digest, version)
	notify(fmt.Sprintf("Recorded existing stock backup %s (sha256 %s, game version %s).", p.StockBackup, digest[:12], unknownIfEmpty(version)))
	return nil
}

func unknownIfEmpty(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}

// EnsureStock creates or checks the stock backup and updates st (the caller
// saves it). The rules follow the Python cache module:
//  1. No stock in state but a backup exists: record the backup.
//  2. Game version differs from the recorded one: a game update. Move the old
//     backup aside and take the live cache as the new stock. Refused when the
//     live cache looks like a redscript build.
//  3. Same version, and the live cache matches neither the stock nor the last
//     build: a foreign build. Print a notice and leave the backup alone.
func EnsureStock(p config.Paths, st *state.State, notify func(string)) error {
	version := GameVersion(p)
	last, err := st.LastBuild()
	if err != nil {
		return err
	}
	builtHash := ""
	if last != nil && last.CacheSHA256 != nil {
		builtHash = *last.CacheSHA256
	}

	if !isFile(p.ScriptCache) {
		if isFile(p.StockBackup) {
			return adoptBackupRecord(p, st, notify)
		}
		return stockErrorf("script cache is missing and no stock backup exists: %s", p.ScriptCache)
	}

	current, err := Sha256File(p.ScriptCache)
	if err != nil {
		return err
	}

	if !isFile(p.StockBackup) {
		if builtHash != "" && current == builtHash {
			return stockErrorf("no stock backup, and the live cache is a cache this tool built. Restore the game files with Steam (Verify integrity), then run build again.")
		}
		if err := os.MkdirAll(p.BackupsDir, 0o755); err != nil {
			return err
		}
		if err := writeStock(p, st, current, version); err != nil {
			return err
		}
		notify(fmt.Sprintf("Stock cache backed up to %s (game version %s).", p.StockBackup, unknownIfEmpty(version)))
		return nil
	}

	if st.StockSHA256() == "" {
		if err := adoptBackupRecord(p, st, notify); err != nil {
			return err
		}
	}

	stockVersion := st.StockGameVersion()
	if version != stockVersion {
		suspected, err := redscriptBuildSuspected(p, current, builtHash)
		if err != nil {
			return err
		}
		if suspected {
			return stockErrorf(
				"the game version changed (%s to %s), but the live cache looks like a redscript build, not the game's own file. Verify game files in Steam, then run build again.",
				unknownIfEmpty(stockVersion), unknownIfEmpty(version),
			)
		}
		oldCopy, err := moveAside(p, st)
		if err != nil {
			return err
		}
		if err := writeStock(p, st, current, version); err != nil {
			return err
		}
		notify(fmt.Sprintf(
			"Game update detected (%s to %s). Old stock backup kept as %s; new stock backup taken from the live cache.",
			unknownIfEmpty(stockVersion), unknownIfEmpty(version), filepath.Base(oldCopy),
		))
		return nil
	}

	if current == st.StockSHA256() || (builtHash != "" && current == builtHash) {
		return nil
	}
	notify("Notice: the live cache matches neither the stock backup nor the last build. Treating it as a foreign or manual build. The stock backup was not changed.")
	return nil
}

// AdoptLiveAsStock backs up the live cache as the new stock, for a hotfix
// that kept the game version. The caller confirms with the user first.
func AdoptLiveAsStock(p config.Paths, st *state.State, notify func(string)) error {
	if !isFile(p.ScriptCache) {
		return stockErrorf("script cache is missing, nothing to adopt: %s", p.ScriptCache)
	}
	current, err := Sha256File(p.ScriptCache)
	if err != nil {
		return err
	}
	builtHash := ""
	last, err := st.LastBuild()
	if err != nil {
		return err
	}
	if last != nil && last.CacheSHA256 != nil {
		builtHash = *last.CacheSHA256
	}
	suspected, err := redscriptBuildSuspected(p, current, builtHash)
	if err != nil {
		return err
	}
	if suspected {
		return stockErrorf("the live cache looks like a redscript build, not the game's own file. Refusing to adopt it as stock. Verify game files in Steam, then run build again.")
	}
	version := GameVersion(p)
	if isFile(p.StockBackup) {
		oldCopy, err := moveAside(p, st)
		if err != nil {
			return err
		}
		notify(fmt.Sprintf("Old stock backup kept as %s.", filepath.Base(oldCopy)))
	}
	if err := writeStock(p, st, current, version); err != nil {
		return err
	}
	notify(fmt.Sprintf("Live cache adopted as stock (sha256 %s, game version %s).", current[:12], unknownIfEmpty(version)))
	return nil
}

// RestoreStock copies the stock backup over the live cache and verifies the
// result. The .bk file is never used as a source.
func RestoreStock(p config.Paths, st *state.State) error {
	if !isFile(p.StockBackup) {
		return stockErrorf("stock backup is missing: %s", p.StockBackup)
	}
	expected, err := stockHash(p, st)
	if err != nil {
		return err
	}
	backupHash, err := Sha256File(p.StockBackup)
	if err != nil {
		return err
	}
	if expected != "" && backupHash != expected {
		return stockErrorf("stock backup does not match its recorded hash: %s", p.StockBackup)
	}
	if err := os.MkdirAll(filepath.Dir(p.ScriptCache), 0o755); err != nil {
		return err
	}
	if err := copyPreservingTime(p.StockBackup, p.ScriptCache); err != nil {
		return err
	}
	restored, err := Sha256File(p.ScriptCache)
	if err != nil {
		return err
	}
	if restored != backupHash {
		return stockErrorf("restored cache does not match the stock backup: %s", p.ScriptCache)
	}
	return nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
