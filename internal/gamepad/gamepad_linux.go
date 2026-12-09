//go:build linux

package gamepad

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Linux input constants (linux/input-event-codes.h).
const (
	evKey = 0x01
	evAbs = 0x03

	btnSouth  = 0x130 // A
	btnEast   = 0x131 // B
	btnNorth  = 0x133 // X on Xbox-layout pads (BTN_X)
	btnWest   = 0x134 // Y on Xbox-layout pads (BTN_Y)
	btnTL     = 0x136
	btnTR     = 0x137
	btnSelect = 0x13a
	btnStart  = 0x13b
	btnDUp    = 0x220
	btnDDown  = 0x221
	btnDLeft  = 0x222
	btnDRight = 0x223

	absX     = 0x00
	absY     = 0x01
	absRY    = 0x04
	absHat0X = 0x10
	absHat0Y = 0x11
)

var buttons = map[uint16]string{
	btnSouth: A, btnEast: B, btnNorth: X, btnWest: Y,
	btnTL: LB, btnTR: RB, btnSelect: View, btnStart: Start,
	btnDUp: Up, btnDDown: Down, btnDLeft: Left, btnDRight: Right,
}

// ioctl request numbers: _IOC(READ, 'E', nr, size).
func eviocRead(nr, size uintptr) uintptr { return 2<<30 | size<<16 | 'E'<<8 | nr }

func ioctl(fd uintptr, req uintptr, buf unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(buf)); e != 0 {
		return e
	}
	return nil
}

// device is an open controller.
type device struct {
	f    *os.File
	path string
	// ranges of the sticks, for scaling to -1..1.
	min, max map[uint16]int32
}

// isGamepad reports whether the device has the A button.
func isGamepad(f *os.File) bool {
	var bits [96]byte // KEY_MAX/8 + 1
	if ioctl(f.Fd(), eviocRead(0x20+evKey, uintptr(len(bits))), unsafe.Pointer(&bits[0])) != nil {
		return false
	}
	return bits[btnSouth/8]&(1<<(btnSouth%8)) != 0
}

// ids reads the device's vendor and product.
func ids(f *os.File) (vendor, product uint16) {
	var id [4]uint16 // bustype, vendor, product, version
	if ioctl(f.Fd(), eviocRead(0x02, 8), unsafe.Pointer(&id[0])) != nil {
		return 0, 0
	}
	return id[1], id[2]
}

func absRange(f *os.File, code uint16) (int32, int32, bool) {
	var info [6]int32 // value, minimum, maximum, fuzz, flat, resolution
	if ioctl(f.Fd(), eviocRead(0x40+uintptr(code), 24), unsafe.Pointer(&info[0])) != nil || info[2] <= info[1] {
		return 0, 0, false
	}
	return info[1], info[2], true
}

// ignored parses SDL_GAMECONTROLLER_IGNORE_DEVICES, which Steam sets for a
// game it runs so the game reads only Steam's own virtual controller and not
// the physical one as well. Entries are 0xVVVV/0xPPPP.
func ignored(env string) map[[2]uint16]bool {
	out := map[[2]uint16]bool{}
	for _, part := range strings.Split(env, ",") {
		v, p, ok := strings.Cut(strings.TrimSpace(part), "/")
		if !ok {
			continue
		}
		vv, err1 := strconv.ParseUint(strings.TrimPrefix(v, "0x"), 16, 16)
		pp, err2 := strconv.ParseUint(strings.TrimPrefix(p, "0x"), 16, 16)
		if err1 == nil && err2 == nil {
			out[[2]uint16{uint16(vv), uint16(pp)}] = true
		}
	}
	return out
}

// Watch reads every controller until ctx ends, and new ones as they are
// plugged in, and calls send for each change. paused is asked before each
// event; while it returns true events are dropped (the game is in front).
func Watch(ctx context.Context, send func(Event), paused func() bool) {
	skip := ignored(os.Getenv("SDL_GAMECONTROLLER_IGNORE_DEVICES"))
	var mu sync.Mutex
	open := map[string]bool{}
	scan := func() {
		paths, _ := filepath.Glob("/dev/input/event*")
		for _, p := range paths {
			mu.Lock()
			seen := open[p]
			mu.Unlock()
			if seen {
				continue
			}
			f, err := os.Open(p)
			if err != nil {
				continue
			}
			if !isGamepad(f) {
				_ = f.Close()
				continue
			}
			if v, pr := ids(f); skip[[2]uint16{v, pr}] {
				_ = f.Close()
				continue
			}
			d := &device{f: f, path: p, min: map[uint16]int32{}, max: map[uint16]int32{}}
			for _, c := range []uint16{absX, absY, absRY} {
				if lo, hi, ok := absRange(f, c); ok {
					d.min[c], d.max[c] = lo, hi
				}
			}
			mu.Lock()
			open[p] = true
			mu.Unlock()
			go func() {
				d.read(ctx, send, paused)
				mu.Lock()
				delete(open, p)
				mu.Unlock()
			}()
		}
	}
	scan()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			scan()
		}
	}
}

// axis scales a stick value to -1..1.
func (d *device) axis(code uint16, v int32) float64 {
	lo, ok := d.min[code]
	if !ok {
		lo, d.max[code] = -32768, 32767
	}
	hi := d.max[code]
	return (float64(v-lo)/float64(hi-lo))*2 - 1
}

func (d *device) read(ctx context.Context, send func(Event), paused func() bool) {
	go func() { <-ctx.Done(); _ = d.f.Close() }()
	defer func() { _ = d.f.Close() }()
	st := &stickState{}
	buf := make([]byte, 24*64)
	for {
		n, err := d.f.Read(buf)
		if err != nil {
			return
		}
		for off := 0; off+24 <= n; off += 24 {
			typ := binary.LittleEndian.Uint16(buf[off+16:])
			code := binary.LittleEndian.Uint16(buf[off+18:])
			val := int32(binary.LittleEndian.Uint32(buf[off+20:]))
			for _, ev := range d.translate(st, typ, code, val) {
				if !paused() {
					send(ev)
				}
			}
		}
	}
}

// stickState remembers which directions the D-pad hat and the left stick
// hold, so a release is sent once.
type stickState struct {
	hatX, hatY     int32
	stickX, stickY int // -1, 0, 1
	scroll         float64
}

const deadzone = 0.5

func dirEvents(old, now int, neg, pos string) []Event {
	if old == now {
		return nil
	}
	var out []Event
	if old < 0 {
		out = append(out, Event{Button: neg})
	} else if old > 0 {
		out = append(out, Event{Button: pos})
	}
	if now < 0 {
		out = append(out, Event{Button: neg, Down: true})
	} else if now > 0 {
		out = append(out, Event{Button: pos, Down: true})
	}
	return out
}

func sign(v float64) int {
	switch {
	case v < -deadzone:
		return -1
	case v > deadzone:
		return 1
	}
	return 0
}

func (d *device) translate(st *stickState, typ, code uint16, val int32) []Event {
	switch typ {
	case evKey:
		name, ok := buttons[code]
		if !ok || val == 2 { // 2 is autorepeat; the page repeats on its own
			return nil
		}
		return []Event{{Button: name, Down: val != 0}}
	case evAbs:
		switch code {
		case absHat0X:
			old := st.hatX
			st.hatX = val
			return dirEvents(int(clamp(old)), int(clamp(val)), Left, Right)
		case absHat0Y:
			old := st.hatY
			st.hatY = val
			return dirEvents(int(clamp(old)), int(clamp(val)), Up, Down)
		case absX:
			now := sign(d.axis(code, val))
			old := st.stickX
			st.stickX = now
			return dirEvents(old, now, Left, Right)
		case absY:
			now := sign(d.axis(code, val))
			old := st.stickY
			st.stickY = now
			return dirEvents(old, now, Up, Down)
		case absRY:
			v := d.axis(code, val)
			if v > -0.2 && v < 0.2 {
				v = 0
			}
			if v == st.scroll || (v != 0 && st.scroll != 0 && abs(v-st.scroll) < 0.1) {
				return nil
			}
			st.scroll = v
			return []Event{{Button: Scroll, Value: v}}
		}
	}
	return nil
}

func clamp(v int32) int32 {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// String is for logs.
func (e Event) String() string { return fmt.Sprintf("%s %v %.2f", e.Button, e.Down, e.Value) }
