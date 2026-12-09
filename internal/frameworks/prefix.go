package frameworks

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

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
		out = append(out, f.Title+" will not start: Proton loads its own "+dll+".dll instead of the game's. Fix it in Frameworks, or run: patchwire frameworks fix (with the game closed)")
	}
	return out
}

// FixLoaders sets a native-first DLL override in the prefix's user.reg for
// each framework in the game whose loader DLL has none, so it starts without
// a launch option. It returns the DLLs it set. The first change keeps the
// original as user.reg.patchwire-bak. The game must be closed: Wine writes
// the file when it exits.
func FixLoaders(p config.Paths) ([]string, error) {
	path := PrefixUserReg(p)
	have := regOverrides(path)
	var want []string
	for _, f := range All {
		dll, ok := loaderDLL[f.Name]
		if !ok || !Present(p, f) || strings.HasPrefix(have[dll], "native") {
			continue
		}
		want = append(want, dll)
	}
	if len(want) == 0 {
		return nil, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // the game's own prefix
	if err != nil {
		return nil, fmt.Errorf("the game's Proton prefix has no registry yet (%w): launch the game once from Steam, then try again", err)
	}
	out := setOverrides(string(data), want)
	bak := path + ".patchwire-bak"
	if _, err := os.Stat(bak); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(bak, data, 0o600); err != nil {
			return nil, err
		}
	}
	tmp := path + ".patchwire-tmp"
	if err := os.WriteFile(tmp, []byte(out), 0o644); err != nil {
		return nil, err
	}
	return want, os.Rename(tmp, path)
}

// setOverrides puts "dll"="native,builtin" for each dll in the
// [Software\\Wine\\DllOverrides] section of a user.reg, replacing a line for
// the same dll, and adds the section when it is missing.
func setOverrides(text string, dlls []string) string {
	const header = `[Software\\Wine\\DllOverrides]`
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	lines := strings.Split(text, nl)
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, header+" ") || l == header {
			start = i
			break
		}
	}
	add := make([]string, 0, len(dlls))
	for _, d := range dlls {
		add = append(add, `"`+d+`"="native,builtin"`)
	}
	if start < 0 {
		block := append([]string{"", header + " " + strconv.FormatInt(time.Now().Unix(), 10)}, add...)
		body := strings.TrimRight(text, nl)
		return body + nl + strings.Join(block, nl) + nl
	}
	// The section runs to the next blank line or header.
	end := start + 1
	for end < len(lines) && lines[end] != "" && !strings.HasPrefix(lines[end], "[") {
		end++
	}
	section := []string{}
	drop := map[string]bool{}
	for _, d := range dlls {
		drop[`"`+d+`"`] = true
		drop[`"*`+d+`"`] = true
	}
	for _, l := range lines[start+1 : end] {
		k, _, _ := strings.Cut(l, "=")
		if !drop[strings.ToLower(k)] {
			section = append(section, l)
		}
	}
	section = append(section, add...)
	out := append([]string{}, lines[:start+1]...)
	out = append(out, section...)
	out = append(out, lines[end:]...)
	return strings.Join(out, nl)
}
