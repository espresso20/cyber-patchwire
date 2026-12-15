//go:build linux

package gamepad

import (
	"reflect"
	"testing"
)

func TestTranslateButtonsHatAndSticks(t *testing.T) {
	d := &device{min: map[uint16]int32{absX: -32768, absY: -32768, absRY: -32768}, max: map[uint16]int32{absX: 32767, absY: 32767, absRY: 32767}}
	st := &stickState{}
	steps := []struct {
		typ, code uint16
		val       int32
		want      []Event
	}{
		{evKey, btnSouth, 1, []Event{{Button: A, Down: true}}},
		{evKey, btnSouth, 2, nil},
		{evKey, btnSouth, 0, []Event{{Button: A}}},
		{evKey, btnWest, 1, []Event{{Button: Y, Down: true}}},
		{evAbs, absHat0Y, 1, []Event{{Button: Down, Down: true}}},
		{evAbs, absHat0Y, -1, []Event{{Button: Down}, {Button: Up, Down: true}}},
		{evAbs, absHat0Y, 0, []Event{{Button: Up}}},
		{evAbs, absX, 30000, []Event{{Button: Right, Down: true}}},
		{evAbs, absX, 31000, nil},
		{evAbs, absX, 100, []Event{{Button: Right}}},
		{evAbs, absRY, 32767, []Event{{Button: Scroll, Value: 1}}},
		{evAbs, absRY, 0, []Event{{Button: Scroll}}},
		{evKey, 0x999, 1, nil},
	}
	for i, s := range steps {
		got := d.translate(st, s.typ, s.code, s.val)
		if len(got) == 0 && len(s.want) == 0 {
			continue
		}
		for j := range got {
			if got[j].Button == Scroll {
				got[j].Value = float64(int(got[j].Value*100+0.5)) / 100
			}
		}
		if !reflect.DeepEqual(got, s.want) {
			t.Errorf("step %d: got %v, want %v", i, got, s.want)
		}
	}
}

func TestIgnoredParsesSteamList(t *testing.T) {
	got := ignored("0x28de/0x11ff, 0x045e/0x028e,bad")
	if !got[[2]uint16{0x28de, 0x11ff}] || !got[[2]uint16{0x045e, 0x028e}] || len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}
