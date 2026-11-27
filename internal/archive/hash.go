// Package archive reads and writes RDAR archives, the container the game's
// .archive files use. It is a port of tool/cp2077/archive.py. The reader
// seeks: it reads the header, the index and the segments of one file, never
// the whole archive.
package archive

import "strings"

const (
	fnvOffset uint64 = 0xCBF29CE484222325
	fnvPrime  uint64 = 0x100000001B3
	crcPoly   uint64 = 0xC96C5795D7870F42
)

var crcTable = buildCRCTable()

func buildCRCTable() [256]uint64 {
	var table [256]uint64
	for i := range table {
		c := uint64(i)
		for range 8 {
			if c&1 == 1 {
				c = (c >> 1) ^ crcPoly
			} else {
				c >>= 1
			}
		}
		table[i] = c
	}
	return table
}

// FNV1a64 hashes a depot path: FNV-1a 64 over the lowercased path with
// forward slashes turned into backslashes.
func FNV1a64(path string) uint64 {
	h := fnvOffset
	for _, b := range []byte(strings.ReplaceAll(strings.ToLower(path), "/", `\`)) {
		h = (h ^ uint64(b)) * fnvPrime
	}
	return h
}

// CRC64 is CRC-64/XZ (reflected, ECMA polynomial variant used by RDAR).
func CRC64(data []byte) uint64 {
	c := ^uint64(0)
	for _, b := range data {
		c = (c >> 8) ^ crcTable[(c^uint64(b))&0xFF]
	}
	return c ^ ^uint64(0)
}
