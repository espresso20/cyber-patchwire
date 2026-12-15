package build

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// FrameworkFault is a framework whose own scripts (red4ext/plugins/<name>/
// Scripts) failed to compile. Script mods compile together, so one broken
// framework fails every build until it is removed or fixed.
type FrameworkFault struct {
	Plugin   string `json:"plugin"` // the folder name under red4ext/plugins
	Errors   int    `json:"errors"`
	Sentence string `json:"sentence"`
}

// knownFaults explains framework releases known not to compile with the
// redscript PatchWire installs, by lower-cased plugin folder name.
var knownFaults = map[string]string{
	"codeware": "Codeware 1.21 does not compile with redscript 1.0 yet; it is a known Codeware issue " +
		"(github.com/psiberx/cp2077-codeware/issues/70) waiting on a new Codeware release.",
}

var pluginLocRE = regexp.MustCompile(`red4ext[/\\]plugins[/\\]([^/\\]+)[/\\]`)

// FrameworkFaults finds the compiler errors located in a framework's scripts:
// an [ERROR] line whose own text or "-->" location line names
// red4ext/plugins/<name>/.
func FrameworkFaults(output string) []FrameworkFault {
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	count := map[string]int{}
	for i, l := range lines {
		if !strings.HasPrefix(strings.TrimSpace(l), "[ERROR") {
			continue
		}
		for j := i; j < len(lines) && j <= i+2; j++ {
			if j > i && strings.HasPrefix(strings.TrimSpace(lines[j]), "[") {
				break
			}
			if m := pluginLocRE.FindStringSubmatch(lines[j]); m != nil {
				count[m[1]]++
				break
			}
		}
	}
	names := make([]string, 0, len(count))
	for n := range count {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]FrameworkFault, 0, len(names))
	for _, n := range names {
		s := fmt.Sprintf("%d of the errors are in %s's own scripts (red4ext/plugins/%s), not in your mods.", count[n], n, n)
		if k, ok := knownFaults[strings.ToLower(n)]; ok {
			s += " " + k
		}
		s += fmt.Sprintf(" Remove %s (Frameworks, or move red4ext/plugins/%s out of the game folder) and build again. Mods that need it will not work until a fixed version is out.", n, n)
		out = append(out, FrameworkFault{Plugin: n, Errors: count[n], Sentence: s})
	}
	return out
}
