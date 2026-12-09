package steam

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A shortcuts.vdf as Steam writes it, with one shortcut.
func sampleVDF() []byte {
	root := &Node{Type: typeMap}
	list := &Node{Type: typeMap, Key: "shortcuts"}
	e := &Node{Type: typeMap, Key: "0"}
	e.SetInt("appid", 0x91849540)
	e.SetString("appname", "bazzite-updater")
	e.SetString("Exe", `"/usr/bin/bazzite-updater"`)
	e.SetInt("LastPlayTime", 1796762965)
	e.Kids = append(e.Kids, &Node{Type: typeMap, Key: "tags"})
	list.Kids = append(list.Kids, e)
	root.Kids = append(root.Kids, list)
	return root.MarshalBinary()
}

func TestBinaryRoundTrip(t *testing.T) {
	data := sampleVDF()
	root, err := ParseBinary(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := root.MarshalBinary(); !bytes.Equal(got, data) {
		t.Fatalf("round trip changed the file:\n%q\n%q", data, got)
	}
	if _, err := ParseBinary([]byte("\x00shortcuts\x00\x010\x00abc")); err == nil {
		t.Fatal("truncated file parsed")
	}
}

func TestAddShortcutKeepsOthersAndUpdatesInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "shortcuts.vdf")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, sampleVDF(), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Shortcut{Name: "PatchWire", Exe: "/home/u/.local/bin/patchwire-app", StartDir: "/home/u", Icon: "/home/u/icon.png"}
	id, added, err := AddShortcut(path, s)
	if err != nil || !added {
		t.Fatalf("AddShortcut = %v, %v", added, err)
	}
	if id != ShortcutID(s.Exe, s.Name) || id&0x80000000 == 0 {
		t.Fatalf("id = %d", id)
	}
	s.LaunchOptions = "X=1 %command%"
	id2, added, err := AddShortcut(path, s)
	if err != nil || added || id2 != id {
		t.Fatalf("second add = %d, %v, %v", id2, added, err)
	}
	data, _ := os.ReadFile(path)
	root, err := ParseBinary(data)
	if err != nil {
		t.Fatal(err)
	}
	list := root.Get("shortcuts")
	if len(list.Kids) != 2 || list.Kids[0].Get("appname").Str != "bazzite-updater" {
		t.Fatalf("entries = %d", len(list.Kids))
	}
	e := list.Kids[1]
	if e.Key != "1" || e.Get("Exe").Str != `"/home/u/.local/bin/patchwire-app"` || e.Get("LaunchOptions").Str != "X=1 %command%" {
		t.Fatalf("entry = %+v", e)
	}
	if _, err := os.Stat(path + ".patchwire-bak"); err != nil {
		t.Fatal("no backup")
	}
}

func TestAddShortcutCreatesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shortcuts.vdf")
	id, added, err := AddShortcut(path, Shortcut{Name: "PatchWire", Exe: "/x/patchwire-app", StartDir: "/x"})
	if err != nil || !added {
		t.Fatal(err)
	}
	if err := WriteArt(dir, id, filepath.Join(dir, "icons", "patchwire.png")); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Join(dir, "grid"))
	names := []string{}
	for _, e := range ents {
		names = append(names, e.Name())
	}
	if len(names) != 4 || !strings.HasSuffix(strings.Join(names, ","), "p.png") {
		t.Fatalf("grid = %v", names)
	}
}

func TestUserConfigDirs(t *testing.T) {
	ud := t.TempDir()
	for _, d := range []string{"45597214/config", "0/config", "ac/config", "123/other"} {
		_ = os.MkdirAll(filepath.Join(ud, d), 0o755)
	}
	got := UserConfigDirs(ud)
	if len(got) != 1 || !strings.HasSuffix(got[0], "45597214/config") {
		t.Fatalf("got %v", got)
	}
}
