package importer

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// The pure-Go libraries only read 7z and rar, and no archiver is installed on
// the build machine, so these helpers write the two formats by hand: 7z with
// one stored (Copy) folder and a plain header, rar5 with stored files. Every
// byte layout below follows the public format notes (7zFormat.txt, the RAR 5.0
// technical note).

// ---- 7z ----

type sevenEnt struct {
	name string
	body string
	attr uint32 // 0 means no attribute record for this entry
}

func num7z(v uint64) []byte {
	if v < 0x80 {
		return []byte{byte(v)}
	}
	b := make([]byte, 9)
	b[0] = 0xFF
	binary.LittleEndian.PutUint64(b[1:], v)
	return b
}

func mk7z(t *testing.T, dir, filename string, ents ...sevenEnt) string {
	t.Helper()
	var packed bytes.Buffer
	for _, e := range ents {
		packed.WriteString(e.body)
	}
	var h bytes.Buffer
	h.WriteByte(0x01) // Header
	h.WriteByte(0x04) // MainStreamsInfo
	// PackInfo
	h.WriteByte(0x06)
	h.Write(num7z(0))
	h.Write(num7z(1))
	h.WriteByte(0x09)
	h.Write(num7z(uint64(packed.Len())))
	h.WriteByte(0x00)
	// UnPackInfo: one folder, one Copy coder
	h.WriteByte(0x07)
	h.WriteByte(0x0B)
	h.Write(num7z(1))
	h.WriteByte(0x00) // not external
	h.Write(num7z(1)) // one coder
	h.WriteByte(0x01) // id size 1, simple, no properties
	h.WriteByte(0x00) // Copy
	h.WriteByte(0x0C)
	h.Write(num7z(uint64(packed.Len())))
	h.WriteByte(0x00)
	// SubStreamsInfo: the files inside the folder
	h.WriteByte(0x08)
	h.WriteByte(0x0D)
	h.Write(num7z(uint64(len(ents))))
	if len(ents) > 1 {
		h.WriteByte(0x09)
		for _, e := range ents[:len(ents)-1] {
			h.Write(num7z(uint64(len(e.body))))
		}
	}
	h.WriteByte(0x0A) // digests
	h.WriteByte(0x01) // all defined
	for _, e := range ents {
		_ = binary.Write(&h, binary.LittleEndian, crc32.ChecksumIEEE([]byte(e.body)))
	}
	h.WriteByte(0x00) // end SubStreamsInfo
	h.WriteByte(0x00) // end StreamsInfo
	// FilesInfo
	h.WriteByte(0x05)
	h.Write(num7z(uint64(len(ents))))
	var names bytes.Buffer
	names.WriteByte(0x00) // not external
	for _, e := range ents {
		for _, u := range utf16.Encode([]rune(e.name)) {
			_ = binary.Write(&names, binary.LittleEndian, u)
		}
		names.Write([]byte{0, 0})
	}
	h.WriteByte(0x11)
	h.Write(num7z(uint64(names.Len())))
	h.Write(names.Bytes())
	var attrs bytes.Buffer
	attrs.WriteByte(0x01) // all defined
	attrs.WriteByte(0x00) // not external
	hasAttr := false
	for _, e := range ents {
		a := e.attr
		if a != 0 {
			hasAttr = true
		}
		_ = binary.Write(&attrs, binary.LittleEndian, a)
	}
	if hasAttr {
		h.WriteByte(0x15)
		h.Write(num7z(uint64(attrs.Len())))
		h.Write(attrs.Bytes())
	}
	h.WriteByte(0x00) // end FilesInfo
	h.WriteByte(0x00) // end Header

	start := make([]byte, 20)
	binary.LittleEndian.PutUint64(start[0:], uint64(packed.Len()))
	binary.LittleEndian.PutUint64(start[8:], uint64(h.Len()))
	binary.LittleEndian.PutUint32(start[16:], crc32.ChecksumIEEE(h.Bytes()))
	var out bytes.Buffer
	out.Write([]byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C, 0, 4})
	_ = binary.Write(&out, binary.LittleEndian, crc32.ChecksumIEEE(start))
	out.Write(start)
	out.Write(packed.Bytes())
	out.Write(h.Bytes())
	p := filepath.Join(dir, filename)
	if err := os.WriteFile(p, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// unixSymlinkAttr is the attribute word 7-Zip writes for a Unix symlink.
const unixSymlinkAttr = 0x8000 | (0o120777 << 16)

// ---- rar5 ----

type rarEnt struct {
	name    string
	body    string
	symlink string // when set the entry is a symlink to this target
}

func vint(v uint64) []byte {
	var b []byte
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// rarBlock frames header content (type onwards) with its size and CRC.
func rarBlock(content []byte) []byte {
	size := vint(uint64(len(content)))
	crcData := append(append([]byte{}, size...), content...)
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, crc32.ChecksumIEEE(crcData))
	out.Write(crcData)
	return out.Bytes()
}

func mkRar5(t *testing.T, dir, filename string, ents ...rarEnt) string {
	t.Helper()
	var out bytes.Buffer
	out.Write([]byte{'R', 'a', 'r', '!', 0x1A, 0x07, 0x01, 0x00})
	out.Write(rarBlock(append(append(vint(1), vint(0)...), vint(0)...))) // main header: type, flags, archive flags
	for _, e := range ents {
		var extra []byte
		body := e.body
		flags := uint64(0x02) // data area
		if e.symlink != "" {
			rec := append(append(append(vint(5), vint(1)...), vint(0)...), append(vint(uint64(len(e.symlink))), e.symlink...)...)
			extra = append(vint(uint64(len(rec))), rec...)
			flags |= 0x01 // extra area
			body = ""
		}
		var c bytes.Buffer
		c.Write(vint(2)) // file header
		c.Write(vint(flags))
		if len(extra) > 0 {
			c.Write(vint(uint64(len(extra))))
		}
		c.Write(vint(uint64(len(body)))) // data size
		c.Write(vint(0x04))              // file flags: CRC present
		c.Write(vint(uint64(len(body)))) // unpacked size
		c.Write(vint(0))                 // attributes
		_ = binary.Write(&c, binary.LittleEndian, crc32.ChecksumIEEE([]byte(body)))
		c.Write(vint(0)) // compression: version 0, store
		c.Write(vint(1)) // host OS: unix
		c.Write(vint(uint64(len(e.name))))
		c.WriteString(e.name)
		c.Write(extra)
		out.Write(rarBlock(c.Bytes()))
		out.WriteString(body)
	}
	out.Write(rarBlock(append(append(vint(5), vint(0)...), vint(0)...))) // end of archive: type, flags, end flags
	p := filepath.Join(dir, filename)
	if err := os.WriteFile(p, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// ---- tests ----

func TestSevenZipRoundTrip(t *testing.T) {
	e := newEnv(t)
	p := mk7z(t, e.dl, "Seven Mod-41-1-0-1700000000.7z",
		sevenEnt{name: "Seven/r6/scripts/Seven/a.reds", body: goodReds},
		sevenEnt{name: "Seven/r6/scripts/Seven/b.reds", body: goodReds + "// b\n"},
		sevenEnt{name: "Seven/readme.txt", body: "hi"},
	)
	r, err := e.im.Inspect(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Verdict != VerdictOK || len(r.Files) != 2 || r.Files[0].Path != "r6/scripts/Seven/a.reds" {
		t.Fatalf("%s %+v %s", r.Verdict, r.Files, joined(r))
	}
	m, err := e.im.Install(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(e.p.DownloadedDir, "seven-mod", "r6", "scripts", "Seven", "b.reds"))
	if err != nil || string(got) != goodReds+"// b\n" || len(m.Files) != 2 {
		t.Fatalf("stored: %v %q %+v", err, got, m)
	}
}

func TestSevenZipRefusesAndGuards(t *testing.T) {
	cases := []struct {
		name string
		ents []sevenEnt
		want string
	}{
		{"cet", []sevenEnt{{name: "bin/x64/plugins/cyber_engine_tweaks/mods/m/init.lua", body: "x"}}, "Cyber Engine Tweaks"},
		{"dot dot", []sevenEnt{{name: "r6/scripts/M/m.reds", body: goodReds}, {name: "../evil.reds", body: "x"}}, "climbs out"},
		{"absolute", []sevenEnt{{name: "/evil.reds", body: "x"}}, "absolute"},
		{"symlink", []sevenEnt{{name: "r6/scripts/M/m.reds", body: goodReds}, {name: "r6/scripts/M/l.reds", body: "/etc/passwd", attr: unixSymlinkAttr}}, "symbolic link"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			p := mk7z(t, e.dl, "X-1-1-0-1700000000.7z", c.ents...)
			r, err := e.im.Inspect(p)
			if err != nil || r.Verdict != VerdictRefused || !strings.Contains(joined(r), c.want) {
				t.Fatalf("%v %s %s", err, r.Verdict, joined(r))
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(e.dl), "evil.reds")); err == nil {
				t.Fatal("something escaped")
			}
		})
	}
}

func TestRarRoundTrip(t *testing.T) {
	e := newEnv(t)
	p := mkRar5(t, e.dl, "Rar Mod-42-2-1-1700000000.rar",
		rarEnt{name: "Rar/r6/scripts/Rar/a.reds", body: goodReds},
		rarEnt{name: "Rar/license.txt", body: "mit"},
	)
	r, err := e.im.Inspect(p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Verdict != VerdictOK || r.Version != "2.1" || len(r.Files) != 1 || r.Files[0].Path != "r6/scripts/Rar/a.reds" {
		t.Fatalf("%s %+v %s", r.Verdict, r.Files, joined(r))
	}
	if _, err := e.im.Install(p); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(e.p.DownloadedDir, "rar-mod", "r6", "scripts", "Rar", "a.reds"))
	if err != nil || string(got) != goodReds {
		t.Fatalf("stored: %v %q", err, got)
	}
}

func TestRarRefusesAndGuards(t *testing.T) {
	cases := []struct {
		name string
		ents []rarEnt
		want string
	}{
		{"red4ext", []rarEnt{{name: "red4ext/plugins/M/M.dll", body: "MZ"}}, "RED4ext"},
		{"dot dot", []rarEnt{{name: "../evil.reds", body: "x"}}, "climbs out"},
		{"absolute", []rarEnt{{name: "/evil.reds", body: "x"}}, "absolute"},
		{"symlink", []rarEnt{{name: "r6/scripts/M/m.reds", body: goodReds}, {name: "r6/scripts/M/l.reds", symlink: "/etc/passwd"}}, "link"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			p := mkRar5(t, e.dl, "X-1-1-0-1700000000.rar", c.ents...)
			r, err := e.im.Inspect(p)
			if err != nil || r.Verdict != VerdictRefused || !strings.Contains(joined(r), c.want) {
				t.Fatalf("%v %s %s", err, r.Verdict, joined(r))
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(e.dl), "evil.reds")); err == nil {
				t.Fatal("something escaped")
			}
		})
	}
}
