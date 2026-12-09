package build

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"unicode/utf16"
)

// ExeProductVersion returns the ProductVersion string from a Windows
// executable's version resource ("2.51" for Cyberpunk2077.exe), or "" when it
// cannot be read. Only the resource section is read, not the whole file.
func ExeProductVersion(path string) string {
	f, err := pe.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	sec := f.Section(".rsrc")
	if sec == nil {
		return ""
	}
	data, err := sec.Data()
	if err != nil {
		return ""
	}
	return productVersion(data)
}

// productVersion finds the "ProductVersion" String entry of a VS_VERSIONINFO
// block in data. An entry is wLength, wValueLength, wType (uint16 each), the
// key as NUL-terminated UTF-16LE, padding to a 32-bit boundary, then the value
// as NUL-terminated UTF-16LE.
func productVersion(data []byte) string {
	key := utf16le("ProductVersion\x00")
	from := 0
	for {
		i := bytes.Index(data[from:], key)
		if i < 0 {
			return ""
		}
		i += from
		from = i + 1
		start := i - 6
		if start < 0 || start%4 != 0 {
			continue
		}
		valueLen := int(binary.LittleEndian.Uint16(data[start+2:]))
		if binary.LittleEndian.Uint16(data[start+4:]) != 1 || valueLen == 0 {
			continue // wType 1 is text
		}
		pos := i + len(key)
		for (pos-start)%4 != 0 {
			pos++
		}
		var units []uint16
		for n := 0; n < valueLen && pos+1 < len(data); n, pos = n+1, pos+2 {
			u := binary.LittleEndian.Uint16(data[pos:])
			if u == 0 {
				break
			}
			units = append(units, u)
		}
		if len(units) > 0 {
			return string(utf16.Decode(units))
		}
	}
}

func utf16le(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[2*i:], u)
	}
	return out
}
