package importer

import (
	_ "embed"
	"regexp"
	"strings"
	"sync"
)

//go:embed codeware_types.txt
var codewareTypesText string

var (
	codewareTypesOnce sync.Once
	codewareTypes     map[string]bool

	// typeUseRE finds names in type positions: after ":", "<", "new",
	// "extends" or "as", and before a static call (Name.Method(). Plain words
	// such as a variable called Point are not types and do not count.
	typeUseRE  = regexp.MustCompile(`(?::\s*|<\s*|\bnew\s+|\bextends\s+|\bas\s+)([A-Za-z_]\w*)|\b([A-Z]\w*)\.\w+\s*\(`)
	typeDeclRE = regexp.MustCompile(`\b(?:class|struct|enum)\s+(\w+)`)
	stringRE   = regexp.MustCompile(`"(?:\\.|[^"\\])*"`)
)

func loadCodewareTypes() {
	codewareTypes = map[string]bool{}
	for _, l := range strings.Split(codewareTypesText, "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "#") {
			codewareTypes[l] = true
		}
	}
}

// codewareTypesUsed lists the types src (comments already removed) uses that
// only Codeware declares. A mod that uses any of them does not compile
// without Codeware, even when it never imports Codeware by name. Types the
// script declares itself are not counted.
func codewareTypesUsed(src string) []string {
	codewareTypesOnce.Do(loadCodewareTypes)
	src = stringRE.ReplaceAllString(src, `""`)
	own := map[string]bool{}
	for _, m := range typeDeclRE.FindAllStringSubmatch(src, -1) {
		own[m[1]] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range typeUseRE.FindAllStringSubmatch(src, -1) {
		name := m[1] + m[2]
		if codewareTypes[name] && !own[name] && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}
