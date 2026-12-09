package frameworks

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// The DLLs the game must load from its own folder for a framework to start:
// Cyber Engine Tweaks loads through version.dll, RED4ext through winmm.dll.
// Wine uses its own copies unless told otherwise, so each needs a DLL override
// set to native.
var loaderDLL = map[string]string{"cet": "version", "red4ext": "winmm"}

// LaunchOverride is the Steam launch option that sets both overrides for the
// game alone.
const LaunchOverride = `WINEDLLOVERRIDES="winmm,version=n,b" %command%`

// PrefixUserReg is the Proton prefix's user.reg, where winecfg and
// protontricks store DLL overrides.
func PrefixUserReg(p config.Paths) string {
	// ProtonUser is <pfx>/drive_c/users/steamuser.
	return filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(p.ProtonUser))), "user.reg")
}

// regOverrides reads the [Software\\Wine\\DllOverrides] section of user.reg:
// dll name, lower-cased, to its value.
func regOverrides(userReg string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(userReg) //nolint:gosec // the game's own prefix
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()
	line := regexp.MustCompile(`^"\*?([^"]+)"="([^"]*)"`)
	in := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		t := sc.Text()
		if strings.HasPrefix(t, "[") {
			in = strings.HasPrefix(t, `[Software\\Wine\\DllOverrides]`)
			continue
		}
		if m := line.FindStringSubmatch(t); in && m != nil {
			out[strings.ToLower(m[1])] = m[2]
		}
	}
	return out
}

// launchOverrides reads the dll names a WINEDLLOVERRIDES launch option sets
// to native first ("winmm,version=n,b" gives winmm and version).
func launchOverrides(options string) map[string]bool {
	out := map[string]bool{}
	m := regexp.MustCompile(`WINEDLLOVERRIDES=["']?([^"' ]+)`).FindStringSubmatch(options)
	if m == nil {
		return out
	}
	for _, group := range strings.Split(m[1], ";") {
		names, mode, ok := strings.Cut(group, "=")
		if !ok || !strings.HasPrefix(mode, "n") {
			continue
		}
		for _, n := range strings.Split(names, ",") {
			out[strings.ToLower(strings.TrimSpace(n))] = true
		}
	}
	return out
}

// LoaderProblems lists, for each framework in the game, a sentence when its
// loader DLL has no native override in the prefix or in the launch options.
// launchOptions is the game's Steam launch options ("" when unknown).
func LoaderProblems(p config.Paths, launchOptions string) []string {
	reg := regOverrides(PrefixUserReg(p))
	launch := launchOverrides(launchOptions)
	var out []string
	for _, f := range All {
		dll, ok := loaderDLL[f.Name]
		if !ok || !Present(p, f) {
			continue
		}
		if launch[dll] || strings.HasPrefix(reg[dll], "native") {
			continue
		}
		out = append(out, f.Title+" will not start: Wine loads its own "+dll+".dll. Set the game's Steam launch options to: "+LaunchOverride)
	}
	return out
}
