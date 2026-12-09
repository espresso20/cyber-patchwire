package build

import (
	"encoding/binary"
	"testing"
)

// stringEntry builds one VS_VERSIONINFO String entry at a 4-aligned offset.
func stringEntry(key, value string) []byte {
	k := utf16le(key + "\x00")
	v := utf16le(value + "\x00")
	b := make([]byte, 6, 64)
	b = append(b, k...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	b = append(b, v...)
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], uint16(len(v)/2))
	binary.LittleEndian.PutUint16(b[4:], 1)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func TestProductVersionIsReadFromTheVersionResource(t *testing.T) {
	data := append([]byte{0, 0, 0, 0}, stringEntry("FileVersion", "3.0.5832351")...)
	data = append(data, stringEntry("ProductVersion", "2.51")...)
	if got := productVersion(data); got != "2.51" {
		t.Fatalf("productVersion = %q, want 2.51", got)
	}
}

func TestProductVersionMissingIsEmpty(t *testing.T) {
	if got := productVersion(stringEntry("FileVersion", "1.0")); got != "" {
		t.Fatalf("productVersion = %q, want empty", got)
	}
	if got := ExeProductVersion("/does/not/exist.exe"); got != "" {
		t.Fatalf("ExeProductVersion = %q, want empty", got)
	}
}
