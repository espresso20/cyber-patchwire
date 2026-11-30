// Package version holds the version PatchWire was built as. make app, make
// build and make release set both variables with -ldflags -X.
package version

import (
	"strconv"
	"strings"
)

// Version is the clean semver ("1.2.3") of a build made from a vX.Y.Z tag, or
// the git describe text of any other build, or "dev" when nothing set it. Only
// a clean semver counts as a release build.
var Version = "dev"

// TeamID is the Apple Team ID of the signing identity. Only make release sets
// it, so only a release build can check that a download came from the same
// publisher.
var TeamID = ""

// Semver is a plain major.minor.patch version.
type Semver struct{ Major, Minor, Patch int }

// String is "1.2.3".
func (s Semver) String() string {
	return strconv.Itoa(s.Major) + "." + strconv.Itoa(s.Minor) + "." + strconv.Itoa(s.Patch)
}

// Compare is -1, 0 or 1 when s is older than, the same as, or newer than o.
func (s Semver) Compare(o Semver) int {
	for _, p := range [][2]int{{s.Major, o.Major}, {s.Minor, o.Minor}, {s.Patch, o.Patch}} {
		if p[0] < p[1] {
			return -1
		}
		if p[0] > p[1] {
			return 1
		}
	}
	return 0
}

// Parse reads "1.2.3". It accepts nothing else: no v, no suffix, no leading
// zeros, so a pre-release string or a git describe text is never a version.
func Parse(s string) (Semver, bool) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Semver{}, false
	}
	var n [3]int
	for i, p := range parts {
		if p == "" || len(p) > 6 || (len(p) > 1 && p[0] == '0') {
			return Semver{}, false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return Semver{}, false
			}
		}
		n[i], _ = strconv.Atoi(p)
	}
	return Semver{n[0], n[1], n[2]}, true
}

// ParseTag reads a release tag, "v1.2.3".
func ParseTag(tag string) (Semver, bool) {
	if !strings.HasPrefix(tag, "v") {
		return Semver{}, false
	}
	return Parse(tag[1:])
}

// Current is the running build's version. ok is false for a development build.
func Current() (Semver, bool) { return Parse(Version) }

// IsDev is true for any build that is not a clean release.
func IsDev() bool {
	_, ok := Current()
	return !ok
}
