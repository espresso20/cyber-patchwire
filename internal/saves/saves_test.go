package saves

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type rig struct {
	t     *testing.T
	s     *Store
	clock time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	root := t.TempDir()
	r := &rig{t: t, clock: time.Date(2026, 11, 29, 10, 0, 0, 0, time.Local)}
	r.s = &Store{
		SavesDir:   filepath.Join(root, "ud", "saves"),
		BackupsDir: filepath.Join(root, "data", "save-backups"),
		Now:        func() time.Time { return r.clock },
		Running:    func() (bool, error) { return false, nil },
	}
	return r
}

func (r *rig) write(rel, body string) {
	r.t.Helper()
	p := filepath.Join(r.s.SavesDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
	// Fixed mtimes keep fingerprints stable between steps.
	when := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(p, when, when); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) fakeSaves() {
	r.write("ManualSave-1/sav.dat", strings.Repeat("alpha", 200))
	r.write("ManualSave-1/metadata.9.json", `{"a":1}`)
	r.write("AutoSave-0/sav.dat", strings.Repeat("beta", 300))
	r.write("steam_autocloud.vdf", "vdf")
}

func (r *rig) tick(d time.Duration) { r.clock = r.clock.Add(d) }

func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files, err := walk(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		data, err := os.ReadFile(f.abs)
		if err != nil {
			t.Fatal(err)
		}
		out[f.rel] = string(data)
	}
	return out
}

func TestCreateWritesZipAndSidecar(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	b, err := r.s.Create(ReasonManual, "  before the heist ")
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "saves-2026-11-29T10-00-00-manual" || b.Label != "before the heist" {
		t.Fatalf("id/label = %q / %q", b.ID, b.Label)
	}
	if b.SaveCount != 2 || strings.Join(b.Saves, ",") != "AutoSave-0,ManualSave-1" {
		t.Fatalf("count/saves = %d %v", b.SaveCount, b.Saves)
	}
	if want := int64(1000 + 1200 + 7 + 3); b.SizeBytes != want {
		t.Fatalf("size = %d, want %d", b.SizeBytes, want)
	}
	zi, err := os.Stat(filepath.Join(r.s.BackupsDir, b.ID+".zip"))
	if err != nil || zi.Size() != b.ZipBytes || b.ZipBytes >= b.SizeBytes {
		t.Fatalf("zip %v, zip bytes %d vs %d", err, b.ZipBytes, b.SizeBytes)
	}
	if _, err := os.Stat(filepath.Join(r.s.BackupsDir, b.ID+".json")); err != nil {
		t.Fatal(err)
	}
	list, err := r.s.List()
	if err != nil || len(list) != 1 || list[0].ID != b.ID || list[0].Fingerprint != b.Fingerprint || list[0].Schema != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	entries, _ := os.ReadDir(r.s.BackupsDir)
	if len(entries) != 2 {
		t.Fatalf("temp files left behind: %v", entries)
	}
}

func TestLabelOnlyForManualAndCapped(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	b, err := r.s.Create(ReasonPreBuild, "ignored")
	if err != nil || b.Label != "" {
		t.Fatalf("pre-build label = %q, %v", b.Label, err)
	}
	if _, err := r.s.Create(ReasonManual, strings.Repeat("x", 61)); err == nil {
		t.Fatal("a 61 character label must be refused")
	}
	if _, err := r.s.Create(ReasonManual, strings.Repeat("x", 60)); err != nil {
		t.Fatal(err)
	}
}

func TestFingerprintChangesWithContent(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	a, err := Fingerprint(r.s.SavesDir)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := Fingerprint(r.s.SavesDir)
	if a != again {
		t.Fatal("fingerprint must be stable")
	}
	r.write("AutoSave-0/sav.dat", strings.Repeat("gamma", 300))
	b, _ := Fingerprint(r.s.SavesDir)
	if a == b {
		t.Fatal("changed file, same fingerprint")
	}
}

func TestBeforeBuildSkipsWhenUnchanged(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	var lines []string
	say := func(l string) { lines = append(lines, l) }
	if err := r.s.BeforeBuild(say); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "Backed up 2 saves (") || !strings.Contains(lines[0], "\u2192") {
		t.Fatalf("first run: %q", lines)
	}
	r.tick(time.Minute)
	lines = nil
	if err := r.s.BeforeBuild(say); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0] != "Saves unchanged since the last backup." {
		t.Fatalf("second run: %q", lines)
	}
	if list, _ := r.s.List(); len(list) != 1 {
		t.Fatalf("unchanged saves made a backup: %d", len(list))
	}
	r.write("AutoSave-0/sav.dat", "new")
	r.tick(time.Minute)
	lines = nil
	if err := r.s.BeforeBuild(say); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.s.List(); len(list) != 2 || !strings.HasPrefix(lines[0], "Backed up") {
		t.Fatalf("changed saves: %d backups, %q", len(list), lines)
	}
}

func TestBeforeBuildComparesWithNewestOfAnyReason(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	if _, err := r.s.Create(ReasonManual, ""); err != nil {
		t.Fatal(err)
	}
	r.tick(time.Minute)
	var lines []string
	if err := r.s.BeforeBuild(func(l string) { lines = append(lines, l) }); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0] != "Saves unchanged since the last backup." {
		t.Fatalf("lines = %q", lines)
	}
}

func TestPruneKeepsFivePreBuildAndAllOthers(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	if _, err := r.s.Create(ReasonManual, "keep me"); err != nil {
		t.Fatal(err)
	}
	r.tick(time.Second)
	if _, err := r.s.Create(ReasonPreRestore, ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		r.tick(time.Minute)
		r.write("AutoSave-0/sav.dat", strings.Repeat("v", i+1))
		if err := r.s.BeforeBuild(nil); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := r.s.List()
	count := map[string]int{}
	for _, b := range list {
		count[b.Reason]++
	}
	if count[ReasonPreBuild] != 5 || count[ReasonManual] != 1 || count[ReasonPreRestore] != 1 {
		t.Fatalf("counts = %v", count)
	}
	files, _ := os.ReadDir(r.s.BackupsDir)
	if len(files) != 14 {
		t.Fatalf("%d files, want 7 backups x 2", len(files))
	}
}

func TestMissingOrEmptySavesSkip(t *testing.T) {
	r := newRig(t)
	var lines []string
	say := func(l string) { lines = append(lines, l) }
	if err := r.s.BeforeBuild(say); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.s.SavesDir, "EmptyDir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := r.s.BeforeBuild(say); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != "No saves to back up." || lines[1] != lines[0] {
		t.Fatalf("lines = %q", lines)
	}
	if _, err := os.Stat(r.s.BackupsDir); err == nil {
		t.Fatal("a skipped backup must not create the backups folder")
	}
	if _, err := r.s.Create(ReasonManual, ""); !errors.Is(err, ErrNoSaves) {
		t.Fatalf("Create on empty = %v", err)
	}
}

func TestBackupFailureStopsBeforeBuild(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	// A file where the backups folder should be makes the backup fail.
	if err := os.MkdirAll(filepath.Dir(r.s.BackupsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.s.BackupsDir, []byte("in the way"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := r.s.BeforeBuild(nil)
	if err == nil || !strings.Contains(err.Error(), "The build was stopped") {
		t.Fatalf("err = %v", err)
	}
}

func TestRestoreReplacesContentExactlyAndMakesPreRestore(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	want := readTree(t, r.s.SavesDir)
	b, err := r.s.Create(ReasonManual, "good")
	if err != nil {
		t.Fatal(err)
	}
	r.write("AutoSave-0/sav.dat", "ruined")
	r.write("ManualSave-9/sav.dat", "extra")
	if err := os.Remove(filepath.Join(r.s.SavesDir, "steam_autocloud.vdf")); err != nil {
		t.Fatal(err)
	}
	ruined := readTree(t, r.s.SavesDir)
	r.tick(time.Minute)
	if _, err := r.s.Restore(b.ID); err != nil {
		t.Fatal(err)
	}
	got := readTree(t, r.s.SavesDir)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("restored tree differs:\n got %v\nwant %v", got, want)
	}
	if fp, _ := Fingerprint(r.s.SavesDir); fp != b.Fingerprint {
		t.Fatal("a restored folder must fingerprint like the backup")
	}
	list, _ := r.s.List()
	if len(list) != 2 || list[0].Reason != ReasonPreRestore {
		t.Fatalf("list = %+v", list)
	}
	// The pre-restore backup holds the ruined state: restore it back.
	r.tick(time.Minute)
	if _, err := r.s.Restore(list[0].ID); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(readTree(t, r.s.SavesDir)) != fmt.Sprint(ruined) {
		t.Fatal("pre-restore backup did not hold the pre-restore state")
	}
	leftovers, _ := filepath.Glob(r.s.SavesDir + ".*")
	hidden, _ := filepath.Glob(filepath.Join(filepath.Dir(r.s.SavesDir), ".saves-restore-*"))
	if len(leftovers)+len(hidden) != 0 {
		t.Fatalf("leftovers: %v %v", leftovers, hidden)
	}
}

func TestRestoreIntoMissingSavesFolder(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	b, _ := r.s.Create(ReasonManual, "")
	if err := os.RemoveAll(r.s.SavesDir); err != nil {
		t.Fatal(err)
	}
	r.tick(time.Minute)
	if _, err := r.s.Restore(b.ID); err != nil {
		t.Fatal(err)
	}
	if len(readTree(t, r.s.SavesDir)) != 4 {
		t.Fatal("saves not restored")
	}
	if list, _ := r.s.List(); len(list) != 1 {
		t.Fatalf("no saves to back up first, but %d backups", len(list))
	}
}

func TestRestoreRollsBackOnSwapFailure(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	b, _ := r.s.Create(ReasonManual, "")
	r.write("AutoSave-0/sav.dat", "current")
	before := readTree(t, r.s.SavesDir)
	calls := 0
	r.s.Rename = func(a, b string) error {
		calls++
		if calls == 2 { // the rename that puts the new folder in
			return errors.New("injected failure")
		}
		return os.Rename(a, b)
	}
	r.tick(time.Minute)
	_, err := r.s.Restore(b.ID)
	if err == nil || !strings.Contains(err.Error(), "old saves were put back") {
		t.Fatalf("err = %v", err)
	}
	if fmt.Sprint(readTree(t, r.s.SavesDir)) != fmt.Sprint(before) {
		t.Fatal("the old saves were not put back")
	}
	hidden, _ := filepath.Glob(filepath.Join(filepath.Dir(r.s.SavesDir), ".saves-restore-*"))
	aside, _ := filepath.Glob(r.s.SavesDir + ".replaced-*")
	if len(hidden)+len(aside) != 0 {
		t.Fatalf("leftovers: %v %v", hidden, aside)
	}
}

func TestRestoreRefusedWhileGameRuns(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	b, _ := r.s.Create(ReasonManual, "")
	r.write("AutoSave-0/sav.dat", "current")
	before := readTree(t, r.s.SavesDir)
	r.s.Running = func() (bool, error) { return true, nil }
	_, err := r.s.Restore(b.ID)
	if !errors.Is(err, ErrGameRunning) || err.Error() != "Quit Cyberpunk 2077 before restoring saves." {
		t.Fatalf("err = %v", err)
	}
	if fmt.Sprint(readTree(t, r.s.SavesDir)) != fmt.Sprint(before) {
		t.Fatal("saves changed")
	}
	if list, _ := r.s.List(); len(list) != 1 {
		t.Fatal("a refused restore must not make a pre-restore backup")
	}
}

func TestAnyCyberpunk(t *testing.T) {
	if !anyCyberpunk("/bin/zsh\n/Users/x/Library/Steam/steamapps/common/Cyberpunk 2077/Cyberpunk2077.app/Contents/MacOS/Cyberpunk2077\n") {
		t.Fatal("game process not seen")
	}
	if anyCyberpunk("/bin/zsh\n/Applications/PatchWire.app/Contents/MacOS/PatchWire\n") {
		t.Fatal("false positive")
	}
}

// plantZip writes a backup whose zip holds the given entry names, with a
// sidecar, so Restore reaches the zip.
func plantZip(t *testing.T, r *rig, names ...string) string {
	t.Helper()
	if err := os.MkdirAll(r.s.BackupsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	id := "saves-2026-01-01T00-00-00-manual"
	f, err := os.Create(filepath.Join(r.s.BackupsDir, id+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("evil"))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	side := `{"schema":1,"created":"2026-01-01T00:00:00Z","reason":"manual","save_count":0,"saves":[],"size_bytes":4,"zip_bytes":4,"fingerprint":"x"}`
	if err := os.WriteFile(filepath.Join(r.s.BackupsDir, id+".json"), []byte(side), 0o644); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestZipSlipEntriesAreRefused(t *testing.T) {
	for _, name := range []string{"../escaped.txt", "AutoSave-0/../../escaped.txt", "/etc/escaped.txt", `..\escaped.txt`, "C:/escaped.txt"} {
		r := newRig(t)
		r.fakeSaves()
		id := plantZip(t, r, "AutoSave-9/sav.dat", name)
		before := readTree(t, r.s.SavesDir)
		_, err := r.s.Restore(id)
		if err == nil || !strings.Contains(err.Error(), "not safe to restore") {
			t.Fatalf("%q: err = %v", name, err)
		}
		if fmt.Sprint(readTree(t, r.s.SavesDir)) != fmt.Sprint(before) {
			t.Fatalf("%q: saves changed", name)
		}
		if list, _ := r.s.List(); len(list) != 1 {
			t.Fatalf("%q: refused restore made a backup", name)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(r.s.SavesDir), "escaped.txt")); err == nil {
			t.Fatalf("%q: file escaped", name)
		}
	}
}

func TestDelete(t *testing.T) {
	r := newRig(t)
	r.fakeSaves()
	b, _ := r.s.Create(ReasonManual, "")
	if err := r.s.Delete(b.ID); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(r.s.BackupsDir)
	if len(entries) != 0 {
		t.Fatalf("left: %v", entries)
	}
	if err := r.s.Delete(b.ID); err == nil {
		t.Fatal("deleting twice must say there is no such backup")
	}
	for _, bad := range []string{"../x", "saves-x", "", "saves-2026-01-01T00-00-00-manual/../../x"} {
		if err := r.s.Delete(bad); err == nil {
			t.Fatalf("id %q accepted", bad)
		}
	}
}

func TestInfo(t *testing.T) {
	r := newRig(t)
	in, err := r.s.Info()
	if err != nil || in.Exists || in.Count != 0 || in.Newest != nil {
		t.Fatalf("missing: %+v, %v", in, err)
	}
	r.fakeSaves()
	b, _ := r.s.Create(ReasonManual, "")
	in, err = r.s.Info()
	if err != nil || !in.Exists || in.Count != 2 || in.SizeBytes != b.SizeBytes || in.BackupCount != 1 || in.Newest == nil {
		t.Fatalf("info: %+v, %v", in, err)
	}
}

func TestFormatBytes(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1500: "1.5 KB", 412_000_000: "412 MB", 180_400_000: "180 MB", 2_500_000_000: "2.5 GB"} {
		if got := FormatBytes(n); got != want {
			t.Errorf("FormatBytes(%d) = %q, want %q", n, got, want)
		}
	}
}
