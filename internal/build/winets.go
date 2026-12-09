package build

import (
	"encoding/binary"
	"os"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// windowsTick is the precision of a Windows file time.
const windowsTick = 100 * time.Nanosecond

// alignForProton makes a cache PatchWire compiled count as redscript's own
// when the game compiles again at startup. redscript keeps the cache's
// modification time, in nanoseconds, in final.redscripts.ts, and treats a
// cache whose time differs as someone else's: it copies it to the backup and
// compiles every mod a second time on top of it. Linux keeps the time to the
// nanosecond, but the game's redscript reads it through Proton in 100 ns
// steps, so the two never match. This rounds the cache's time down to a
// whole step and writes that time to the .ts file, which both then read the
// same. Only for the Windows game on Linux.
func alignForProton(p config.Paths) error {
	if p.Platform != config.Linux {
		return nil
	}
	info, err := os.Stat(p.ScriptCache)
	if err != nil {
		return err
	}
	t := info.ModTime().Truncate(windowsTick)
	if err := os.Chtimes(p.ScriptCache, t, t); err != nil {
		return err
	}
	var buf [16]byte // a little-endian u128 of nanoseconds since 1970
	binary.LittleEndian.PutUint64(buf[:8], uint64(t.UnixNano()))
	return os.WriteFile(p.ScriptCache+".ts", buf[:], 0o644)
}
