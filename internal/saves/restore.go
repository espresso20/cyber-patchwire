package saves

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Restore replaces the whole save folder with backup id. The order is: refuse
// while the game runs, check the zip, back up the current saves as pre-restore,
// extract beside the save folder, check the file count, then swap. A failed
// swap puts the old folder back.
func (s *Store) Restore(id string) (Backup, error) {
	b, err := s.find(id)
	if err != nil {
		return Backup{}, err
	}
	running := s.Running
	if running == nil {
		running = DefaultRunning
	}
	up, err := running()
	if err != nil {
		return Backup{}, userErrorf("Could not check whether Cyberpunk 2077 is running: %w", err)
	}
	if up {
		return Backup{}, ErrGameRunning
	}

	zr, err := zip.OpenReader(filepath.Join(s.BackupsDir, b.ID+".zip"))
	if err != nil {
		return Backup{}, userErrorf("Could not open the backup: %w", err)
	}
	defer func() { _ = zr.Close() }()
	entries, err := checkEntries(zr.File)
	if err != nil {
		return Backup{}, err
	}

	if len(entries) == 0 {
		return Backup{}, userErrorf("The backup holds no files, so it was not restored.")
	}

	if _, err := s.Create(ReasonPreRestore, ""); err != nil && !errors.Is(err, ErrNoSaves) {
		return Backup{}, userErrorf("Could not back up your current saves first: %w. Nothing was changed.", err)
	}

	parent := filepath.Dir(s.SavesDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Backup{}, err
	}
	tmp, err := os.MkdirTemp(parent, ".saves-restore-")
	if err != nil {
		return Backup{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := os.Chmod(tmp, 0o755); err != nil {
		return Backup{}, err
	}
	if err := extract(entries, tmp); err != nil {
		return Backup{}, userErrorf("Could not unpack the backup: %w. Your saves were not changed.", err)
	}
	got, err := walk(tmp)
	if err != nil {
		return Backup{}, err
	}
	if len(got) != len(entries) {
		return Backup{}, userErrorf("The backup unpacked %d files, expected %d. Your saves were not changed.", len(got), len(entries))
	}

	aside := ""
	if _, err := os.Stat(s.SavesDir); err == nil {
		aside = fmt.Sprintf("%s.replaced-%s", s.SavesDir, s.now().Format(idTimeLayout))
		for i := 2; exists(aside); i++ {
			aside = fmt.Sprintf("%s.replaced-%s-%d", s.SavesDir, s.now().Format(idTimeLayout), i)
		}
		if err := s.rename(s.SavesDir, aside); err != nil {
			return Backup{}, userErrorf("Could not move your current saves aside: %w. Nothing was changed.", err)
		}
	}
	if err := s.rename(tmp, s.SavesDir); err != nil {
		if aside != "" {
			if rerr := s.rename(aside, s.SavesDir); rerr != nil {
				return Backup{}, userErrorf("Restore failed (%w) and your old saves could not be put back. They are in %s.", err, aside)
			}
		}
		return Backup{}, userErrorf("Could not put the restored saves in place: %w. Your old saves were put back.", err)
	}
	if aside != "" {
		_ = os.RemoveAll(aside)
	}
	return b, nil
}

// checkSaveName rejects a save name that could point outside the save folder.
func checkSaveName(name string) error {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") || strings.HasPrefix(name, ".") {
		return userErrorf("%q is not a save name.", name)
	}
	return nil
}

// RestoreOne replaces the save folder saveName with its copy in backup backupID.
// No other save folder is touched. It returns the pre-restore backup of the
// current copy, or a zero Backup when there was no current copy. The order is:
// refuse while the game runs, check the entries for that save, back up the
// current saves, unpack the save beside the save folder, then swap it in.
func (s *Store) RestoreOne(backupID, saveName string) (Backup, error) {
	if err := checkSaveName(saveName); err != nil {
		return Backup{}, err
	}
	b, err := s.find(backupID)
	if err != nil {
		return Backup{}, err
	}
	running := s.Running
	if running == nil {
		running = DefaultRunning
	}
	up, err := running()
	if err != nil {
		return Backup{}, userErrorf("Could not check whether Cyberpunk 2077 is running: %w", err)
	}
	if up {
		return Backup{}, ErrGameRunning
	}

	zr, err := zip.OpenReader(filepath.Join(s.BackupsDir, b.ID+".zip"))
	if err != nil {
		return Backup{}, userErrorf("Could not open the backup: %w", err)
	}
	defer func() { _ = zr.Close() }()

	noSave := userErrorf("That backup has no save called %s.", saveName)
	var picked []*zip.File
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, saveName+"/") {
			picked = append(picked, f)
		}
	}
	if len(picked) == 0 {
		return Backup{}, noSave
	}
	entries, err := checkEntries(picked)
	if err != nil {
		return Backup{}, err
	}
	if len(entries) == 0 {
		return Backup{}, noSave
	}

	live := filepath.Join(s.SavesDir, saveName)
	var pre Backup
	if exists(live) {
		pre, err = s.Create(ReasonPreRestore, saveName)
		if err != nil && !errors.Is(err, ErrNoSaves) {
			return Backup{}, userErrorf("Could not back up your current saves first: %w. Nothing was changed.", err)
		}
	}

	parent := filepath.Dir(s.SavesDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Backup{}, err
	}
	tmp, err := os.MkdirTemp(parent, ".saves-restore-")
	if err != nil {
		return Backup{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := os.Chmod(tmp, 0o755); err != nil {
		return Backup{}, err
	}
	if err := extract(entries, tmp); err != nil {
		return Backup{}, userErrorf("Could not unpack the backup: %w. Your saves were not changed.", err)
	}
	got, err := walk(tmp)
	if err != nil {
		return Backup{}, err
	}
	if len(got) != len(entries) {
		return Backup{}, userErrorf("The backup unpacked %d files, expected %d. Your saves were not changed.", len(got), len(entries))
	}

	if err := os.MkdirAll(s.SavesDir, 0o755); err != nil {
		return Backup{}, err
	}
	aside := ""
	if exists(live) {
		stamp := s.now().Format(idTimeLayout)
		aside = filepath.Join(parent, fmt.Sprintf("%s.replaced-%s", saveName, stamp))
		for i := 2; exists(aside); i++ {
			aside = filepath.Join(parent, fmt.Sprintf("%s.replaced-%s-%d", saveName, stamp, i))
		}
		if err := s.rename(live, aside); err != nil {
			return Backup{}, userErrorf("Could not move your current %s aside: %w. Nothing was changed.", saveName, err)
		}
	}
	if err := s.rename(filepath.Join(tmp, saveName), live); err != nil {
		if aside != "" {
			if rerr := s.rename(aside, live); rerr != nil {
				return Backup{}, userErrorf("Restore failed (%w) and your old %s could not be put back. It is in %s.", err, saveName, aside)
			}
		}
		return Backup{}, userErrorf("Could not put the restored %s in place: %w. Your old save was put back.", saveName, err)
	}
	if aside != "" {
		_ = os.RemoveAll(aside)
	}
	return pre, nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// checkEntries returns the regular files in the zip, after checking every
// name. Any unsafe name rejects the whole backup.
func checkEntries(files []*zip.File) ([]*zip.File, error) {
	var out []*zip.File
	for _, f := range files {
		name, err := cleanName(f.Name)
		if err != nil {
			return nil, userErrorf("The backup is not safe to restore: %w.", err)
		}
		if f.Mode()&fs.ModeSymlink != 0 {
			return nil, userErrorf("The backup is not safe to restore: %q is a link.", f.Name)
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		if name == "." || name == "" {
			return nil, userErrorf("The backup is not safe to restore: %q is not a file name.", f.Name)
		}
		out = append(out, f)
	}
	return out, nil
}

// extract writes the checked entries under dest. Each target must stay inside
// dest, and a file may not be longer than its header says.
func extract(files []*zip.File, dest string) error {
	root, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	for _, f := range files {
		name, err := cleanName(f.Name)
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(name))
		if rel, err := filepath.Rel(root, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%q would land outside the save folder", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := writeEntry(f, target); err != nil {
			return err
		}
	}
	return nil
}

func writeEntry(f *zip.File, target string) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	mode := f.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) //nolint:gosec // target checked to sit inside the temp folder
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, int64(f.UncompressedSize64)+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if uint64(n) != f.UncompressedSize64 {
		return fmt.Errorf("%q is not the size the backup says", f.Name)
	}
	return os.Chtimes(target, f.Modified, f.Modified)
}
