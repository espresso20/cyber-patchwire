package nexus

import (
	"strconv"
	"strings"
)

// Normalize trims a version and drops a leading v.
func Normalize(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 1 && (v[0] == 'v' || v[0] == 'V') && v[1] >= '0' && v[1] <= '9' {
		v = v[1:]
	}
	return strings.TrimSpace(v)
}

// parse reads a dotted run of numbers such as 1.2.3. A pre-release or build
// suffix (-beta, +5) makes it unparseable, so those fall back to "differs".
func parse(v string) ([]int, bool) {
	if v == "" {
		return nil, false
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return nil, false
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// IsNewer says whether latest should be shown as an update over installed.
// Both are normalised first. When both parse as dotted numbers, latest must be
// greater (1.0 equals 1.0.0). Otherwise any difference counts. An empty latest
// is never an update, and neither is an empty installed version: PatchWire
// cannot tell what the player has.
func IsNewer(installed, latest string) bool {
	installed, latest = Normalize(installed), Normalize(latest)
	if latest == "" || installed == "" || installed == latest {
		return false
	}
	a, aok := parse(installed)
	b, bok := parse(latest)
	if !aok || !bok {
		return true
	}
	for i := 0; i < max(len(a), len(b)); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if y != x {
			return y > x
		}
	}
	return false
}
