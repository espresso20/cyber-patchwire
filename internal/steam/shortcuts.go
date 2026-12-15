package steam

import (
	"bytes"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Binary VDF, the format of userdata/<user>/config/shortcuts.vdf: each field
// is a type byte, a NUL-ended key and a value. A map ends with typeEnd.
const (
	typeMap    = 0x00
	typeString = 0x01
	typeInt    = 0x02
	typeEnd    = 0x08
)

// Node is one binary VDF field. Fields keep their order, so a file read and
// written back is unchanged apart from what was edited.
type Node struct {
	Type byte
	Key  string
	Str  string
	Int  uint32
	Kids []*Node
}

// Get returns the child with the key, compared without case as Steam does.
func (n *Node) Get(key string) *Node {
	for _, k := range n.Kids {
		if strings.EqualFold(k.Key, key) {
			return k
		}
	}
	return nil
}

func (n *Node) set(key string, typ byte, s string, i uint32) {
	if k := n.Get(key); k != nil {
		k.Type, k.Str, k.Int = typ, s, i
		return
	}
	n.Kids = append(n.Kids, &Node{Type: typ, Key: key, Str: s, Int: i})
}

// SetString sets a string field, adding it when missing.
func (n *Node) SetString(key, v string) { n.set(key, typeString, v, 0) }

// SetInt sets a 32-bit field, adding it when missing.
func (n *Node) SetInt(key string, v uint32) { n.set(key, typeInt, "", v) }

// ParseBinary reads a binary VDF document into a root map.
func ParseBinary(data []byte) (*Node, error) {
	root := &Node{Type: typeMap}
	r := bytes.NewReader(data)
	if err := readMap(r, root, 0); err != nil {
		return nil, err
	}
	return root, nil
}

func readCString(r *bytes.Reader) (string, error) {
	var b []byte
	for {
		c, err := r.ReadByte()
		if err != nil {
			return "", errors.New("binary vdf: unterminated string")
		}
		if c == 0 {
			return string(b), nil
		}
		b = append(b, c)
	}
}

func readMap(r *bytes.Reader, m *Node, depth int) error {
	if depth > 16 {
		return errors.New("binary vdf: nested too deep")
	}
	for {
		t, err := r.ReadByte()
		if err != nil {
			if depth == 0 {
				return nil // a file may end without the root's end mark
			}
			return errors.New("binary vdf: truncated")
		}
		if t == typeEnd {
			return nil
		}
		key, err := readCString(r)
		if err != nil {
			return err
		}
		n := &Node{Type: t, Key: key}
		switch t {
		case typeMap:
			if err := readMap(r, n, depth+1); err != nil {
				return err
			}
		case typeString:
			if n.Str, err = readCString(r); err != nil {
				return err
			}
		case typeInt:
			if err := binary.Read(r, binary.LittleEndian, &n.Int); err != nil {
				return errors.New("binary vdf: truncated number")
			}
		default:
			return fmt.Errorf("binary vdf: unknown field type %#x for %q", t, key)
		}
		m.Kids = append(m.Kids, n)
	}
}

// MarshalBinary writes a root map back as binary VDF.
func (n *Node) MarshalBinary() []byte {
	var b bytes.Buffer
	writeKids(&b, n)
	b.WriteByte(typeEnd)
	return b.Bytes()
}

func writeKids(b *bytes.Buffer, m *Node) {
	for _, k := range m.Kids {
		b.WriteByte(k.Type)
		b.WriteString(k.Key)
		b.WriteByte(0)
		switch k.Type {
		case typeMap:
			writeKids(b, k)
			b.WriteByte(typeEnd)
		case typeString:
			b.WriteString(k.Str)
			b.WriteByte(0)
		case typeInt:
			_ = binary.Write(b, binary.LittleEndian, k.Int)
		}
	}
}

// Shortcut is a non-Steam game entry.
type Shortcut struct {
	Name          string
	Exe           string // absolute path, without quotes
	StartDir      string
	Icon          string
	LaunchOptions string
}

// ShortcutID is the id Steam gives a non-Steam shortcut, as Steam and other
// tools compute it: the CRC32 of the quoted exe and the name, high bit set.
// The library art files are named after it.
func ShortcutID(exe, name string) uint32 {
	return crc32.ChecksumIEEE([]byte(quote(exe)+name)) | 0x80000000
}

func quote(p string) string { return `"` + p + `"` }

// AddShortcut adds s to the shortcuts.vdf at path, or updates the entry that
// already runs the same program, and returns the entry's id. A copy of the
// old file is kept beside it as shortcuts.vdf.patchwire-bak.
func AddShortcut(path string, s Shortcut) (id uint32, added bool, err error) {
	root := &Node{Type: typeMap}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if root, err = ParseBinary(data); err != nil {
			return 0, false, fmt.Errorf("read %s: %w", path, err)
		}
		if err := os.WriteFile(path+".patchwire-bak", data, 0o644); err != nil {
			return 0, false, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return 0, false, err
	}
	list := root.Get("shortcuts")
	if list == nil {
		list = &Node{Type: typeMap, Key: "shortcuts"}
		root.Kids = append(root.Kids, list)
	}
	var entry *Node
	for _, e := range list.Kids {
		if x := e.Get("Exe"); e.Type == typeMap && x != nil && strings.Trim(x.Str, `"`) == s.Exe {
			entry = e
			break
		}
	}
	if entry == nil {
		added = true
		entry = &Node{Type: typeMap, Key: strconv.Itoa(len(list.Kids))}
		list.Kids = append(list.Kids, entry)
		id = ShortcutID(s.Exe, s.Name)
		entry.SetInt("appid", id)
	} else if a := entry.Get("appid"); a != nil && a.Type == typeInt {
		id = a.Int
	} else {
		id = ShortcutID(s.Exe, s.Name)
		entry.SetInt("appid", id)
	}
	entry.SetString("AppName", s.Name)
	entry.SetString("Exe", quote(s.Exe))
	entry.SetString("StartDir", quote(s.StartDir))
	entry.SetString("icon", s.Icon)
	entry.SetString("LaunchOptions", s.LaunchOptions)
	if added {
		entry.SetString("ShortcutPath", "")
		entry.SetInt("IsHidden", 0)
		entry.SetInt("AllowDesktopConfig", 1)
		entry.SetInt("AllowOverlay", 1)
		entry.SetInt("OpenVR", 0)
		entry.SetInt("Devkit", 0)
		entry.SetString("DevkitGameID", "")
		entry.SetInt("DevkitOverrideAppID", 0)
		entry.SetInt("LastPlayTime", 0)
		entry.SetString("FlatpakAppID", "")
		entry.Kids = append(entry.Kids, &Node{Type: typeMap, Key: "tags"})
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, false, err
	}
	tmp := path + ".patchwire-tmp"
	if err := os.WriteFile(tmp, root.MarshalBinary(), 0o644); err != nil {
		return 0, false, err
	}
	return id, added, os.Rename(tmp, path)
}

//go:embed art/*.png
var art embed.FS

// artFiles maps the embedded art to Steam's grid file names for an id.
var artFiles = []struct{ src, suffix string }{
	{"capsule.png", "p.png"},
	{"wide.png", ".png"},
	{"hero.png", "_hero.png"},
	{"logo.png", "_logo.png"},
}

// WriteArt puts PatchWire's library art in the user's grid folder for the
// shortcut id, and the icon at iconPath. Art the user picked is replaced.
func WriteArt(configDir string, id uint32, iconPath string) error {
	grid := filepath.Join(configDir, "grid")
	if err := os.MkdirAll(grid, 0o755); err != nil {
		return err
	}
	for _, f := range artFiles {
		data, err := art.ReadFile("art/" + f.src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(grid, strconv.FormatUint(uint64(id), 10)+f.suffix), data, 0o644); err != nil {
			return err
		}
	}
	if iconPath == "" {
		return nil
	}
	data, err := art.ReadFile("art/icon.png")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(iconPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(iconPath, data, 0o644)
}

// UserConfigDirs lists userdata/<user>/config for each Steam account that
// has signed in on this machine.
func UserConfigDirs(userdata string) []string {
	entries, err := os.ReadDir(userdata)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if _, err := strconv.ParseUint(e.Name(), 10, 32); err != nil || e.Name() == "0" || !e.IsDir() {
			continue
		}
		dir := filepath.Join(userdata, e.Name(), "config")
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			out = append(out, dir)
		}
	}
	return out
}
