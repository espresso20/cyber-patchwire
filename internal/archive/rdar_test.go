package archive

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// fixtureFiles are the inputs that testdata/sample.archive was written from
// by tool/cp2077/archive.py write_archive, timestamp 123.
func fixtureFiles() []File {
	return []File{
		{Key: `base\a\one.bk2`, Data: append([]byte("KB2j"), bytes.Repeat([]byte{1}, 5000)...)},
		{Key: `base\a\two.bk2`, Data: []byte("xyz")},
		{Key: "base/b/three.bk2", Data: []byte("hello archive")},
	}
}

const fixtureTimestamp = 123

func TestFNV1aKnownPathMatchesMacIndex(t *testing.T) {
	// Found in basegame_5_video.archive on game 2.5.0.
	if got := FNV1a64(`base\movies\fluff\q001_boxinggame.bk2`); got != 0x769B3B05FBD857F7 {
		t.Errorf("hash = %#x", got)
	}
}

func TestFNV1aNormalisesCaseAndSlashes(t *testing.T) {
	if FNV1a64("Base/Movies/Fluff/Q001_BoxingGame.BK2") != FNV1a64(`base\movies\fluff\q001_boxinggame.bk2`) {
		t.Error("case and slashes are not normalised")
	}
}

func TestCRC64CheckValue(t *testing.T) {
	// CRC-64/XZ check value.
	if got := CRC64([]byte("123456789")); got != 0x995DC9BBDF1939FA {
		t.Errorf("crc = %#x", got)
	}
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.archive")
	files := fixtureFiles()
	arc, err := WriteArchive(path, files, 123)
	if err != nil {
		t.Fatal(err)
	}
	if !arc.CRCOK() {
		t.Error("crc mismatch after write")
	}
	if len(arc.Records) != len(files) {
		t.Fatalf("records = %d", len(arc.Records))
	}
	for _, f := range files {
		h := FNV1a64(f.Key)
		got, err := arc.ReadRaw(h)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, f.Data) {
			t.Errorf("data mismatch for %q", f.Key)
		}
		segs, err := arc.SegmentsOf(h)
		if err != nil {
			t.Fatal(err)
		}
		if len(segs) != 1 || segs[0].ZSize != segs[0].Size {
			t.Errorf("segments of %q = %+v", f.Key, segs)
		}
		if arc.Records[h].Timestamp != 123 {
			t.Errorf("timestamp = %d", arc.Records[h].Timestamp)
		}
	}
}

func TestLayoutFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.archive")
	arc, err := WriteArchive(path, []File{{Key: `base\x.bk2`, Data: bytes.Repeat([]byte{'a'}, 10)}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(raw))%4096 != 0 {
		t.Errorf("size %d not 4096-aligned", len(raw))
	}
	if arc.FileSize != uint64(len(raw)) {
		t.Errorf("file size field = %d, file is %d", arc.FileSize, len(raw))
	}
	if arc.IndexPos%4096 != 0 {
		t.Errorf("index pos %d not aligned", arc.IndexPos)
	}
	if arc.Version != 12 {
		t.Errorf("version = %d", arc.Version)
	}
	if string(raw[:4]) != "RDAR" {
		t.Errorf("magic = %q", raw[:4])
	}
	if !bytes.Equal(raw[40:172], make([]byte, 132)) {
		t.Error("header padding is not zero")
	}
	if binary.LittleEndian.Uint32(raw[arc.IndexPos:]) != 8 || binary.LittleEndian.Uint32(raw[arc.IndexPos+4:]) != arc.IndexSize-8 {
		t.Error("index head does not match")
	}
	if arc.Segments[0].Offset != 172 {
		t.Errorf("first segment at %d", arc.Segments[0].Offset)
	}
}

func TestCRCDetectsCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.archive")
	arc, err := WriteArchive(path, []File{{Key: `base\x.bk2`, Data: bytes.Repeat([]byte{'a'}, 10)}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte{0xff}, int64(arc.IndexPos)+40); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := ReadArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.CRCOK() {
		t.Error("corruption not detected")
	}
}

func TestNotAnArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.archive")
	if err := os.WriteFile(path, bytes.Repeat([]byte("NOPE"), 20), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadArchive(path); err == nil {
		t.Error("no error for a non-archive")
	}
}

func TestRecordsSortedByHash(t *testing.T) {
	var files []File
	for _, name := range []string{"0", "1", "2", "3", "4", "5", "6", "7"} {
		files = append(files, File{Key: `base\` + name + `.bk2`, Data: []byte("d" + name)})
	}
	arc, err := WriteArchive(filepath.Join(t.TempDir(), "t.archive"), files, 0)
	if err != nil {
		t.Fatal(err)
	}
	hs := arc.Order
	if len(hs) != len(files) || !sort.SliceIsSorted(hs, func(i, j int) bool { return hs[i] < hs[j] }) {
		t.Error("index records are not sorted by name hash")
	}
}

func TestMissingRecordIsAnError(t *testing.T) {
	arc, err := WriteArchive(filepath.Join(t.TempDir(), "t.archive"), fixtureFiles(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := arc.ReadRaw(FNV1a64("base/none.bk2")); err == nil {
		t.Error("no error for a missing file")
	}
}

// TestWriterMatchesPythonFixture writes the same inputs as the Python fixture
// and compares the bytes.
func TestWriterMatchesPythonFixture(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "sample.archive"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sample.archive")
	arc, err := WriteArchive(path, fixtureFiles(), fixtureTimestamp)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Go writer output differs from the Python fixture (%d vs %d bytes)", len(got), len(want))
	}
	if !arc.CRCOK() {
		t.Error("crc mismatch")
	}
}

// TestReaderReadsPythonFixture reads the Python-written fixture and checks
// the file contents.
func TestReaderReadsPythonFixture(t *testing.T) {
	arc, err := ReadArchive(filepath.Join("testdata", "sample.archive"))
	if err != nil {
		t.Fatal(err)
	}
	if !arc.CRCOK() {
		t.Error("crc mismatch on the Python fixture")
	}
	for _, f := range fixtureFiles() {
		got, err := arc.ReadRaw(FNV1a64(f.Key))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, f.Data) {
			t.Errorf("data mismatch for %q", f.Key)
		}
	}
}
