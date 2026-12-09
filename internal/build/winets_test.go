package build

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

func TestAlignForProton(t *testing.T) {
	dir := t.TempDir()
	p := config.Paths{Platform: config.Linux, ScriptCache: filepath.Join(dir, "final.redscripts")}
	if err := os.WriteFile(p.ScriptCache, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	odd := time.Unix(1796859763, 891160110)
	_ = os.Chtimes(p.ScriptCache, odd, odd)
	if err := alignForProton(p); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(p.ScriptCache)
	if got := info.ModTime().UnixNano(); got%100 != 0 || got != odd.UnixNano()-10 {
		t.Fatalf("mtime %d", got)
	}
	ts, _ := os.ReadFile(p.ScriptCache + ".ts")
	if len(ts) != 16 || binary.LittleEndian.Uint64(ts[:8]) != uint64(info.ModTime().UnixNano()) || binary.LittleEndian.Uint64(ts[8:]) != 0 {
		t.Fatalf("ts %v", ts)
	}
	mac := config.Paths{Platform: config.Mac, ScriptCache: filepath.Join(dir, "none")}
	if err := alignForProton(mac); err != nil {
		t.Fatal("mac should do nothing")
	}
}
