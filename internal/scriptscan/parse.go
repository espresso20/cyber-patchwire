package scriptscan

import (
	"crypto/sha256"
	"regexp"
	"strings"
	"sync"
)

// declKind is what one declaration in a .reds file does.
type declKind string

const (
	kindReplace declKind = "replace"
	kindWrap    declKind = "wrap"
	kindAdd     declKind = "add"
	kindField   declKind = "field"
	kindDef     declKind = "def"
)

// decl is one declaration the scan cares about.
type decl struct {
	kind declKind
	// target is the key without its kind: "Class.Name" for the annotated
	// kinds, "<module>.Name" (or just "Name" in the default module) for a def.
	target string
	line   int
	// conditional is set when an @if(...) annotation guards the declaration.
	// The compiler may drop it, so it never counts toward a conflict.
	conditional bool
}

// fileInfo is what one file declares.
type fileInfo struct {
	decls []decl
}

// declRE matches one declaration at the top level: its annotations, its
// modifiers, the keyword and the name. Comments and string contents are
// already blanked out when it runs.
var declRE = regexp.MustCompile(`(?s)((?:@\w+\s*(?:\((?:[^()]|\([^()]*\))*\))?\s*)*)` +
	`((?:(?:public|private|protected|final|abstract|native|importonly|static|persistent|cb|exec|quest|const|inline|callback|unsafe)\s+)*)` +
	`(func|class|struct|enum|let|var)\s+(\w+)`)

var (
	annotRE  = regexp.MustCompile(`@(\w+)\s*(?:\(((?:[^()]|\([^()]*\))*)\))?`)
	moduleRE = regexp.MustCompile(`(?m)^[ \t]*module[ \t]+([A-Za-z_][\w.]*)`)
)

var (
	cacheMu sync.Mutex
	cache   = map[[sha256.Size]byte]*fileInfo{}
)

// parse returns what src declares. Results are cached by the hash of src, so
// a file that has not changed is not read again.
func parse(src string) *fileInfo {
	key := sha256.Sum256([]byte(src))
	cacheMu.Lock()
	if fi, ok := cache[key]; ok {
		cacheMu.Unlock()
		return fi
	}
	cacheMu.Unlock()
	fi := parseUncached(src)
	cacheMu.Lock()
	cache[key] = fi
	cacheMu.Unlock()
	return fi
}

func parseUncached(src string) *fileInfo {
	text := clean(src)
	module := ""
	depth := depths(text)
	for _, m := range moduleRE.FindAllStringSubmatchIndex(text, -1) {
		if depth[m[0]] == 0 {
			module = text[m[2]:m[3]]
			break
		}
	}
	fi := &fileInfo{}
	for _, m := range declRE.FindAllStringSubmatchIndex(text, -1) {
		if depth[m[0]] != 0 {
			continue
		}
		annots := text[m[2]:m[3]]
		kw := text[m[6]:m[7]]
		name := text[m[8]:m[9]]
		line := 1 + strings.Count(text[:m[8]], "\n")
		var member declKind
		var class string
		conditional := false
		for _, a := range annotRE.FindAllStringSubmatch(annots, -1) {
			switch a[1] {
			case "if":
				conditional = true
			case "replaceMethod":
				member, class = kindReplace, firstArg(a[2])
			case "wrapMethod":
				member, class = kindWrap, firstArg(a[2])
			case "addMethod":
				member, class = kindAdd, firstArg(a[2])
			case "addField":
				member, class = kindField, firstArg(a[2])
			}
		}
		d := decl{line: line, conditional: conditional}
		switch {
		case member == kindField && (kw == "let" || kw == "var") && class != "":
			d.kind, d.target = kindField, class+"."+name
		case member != "" && member != kindField && kw == "func" && class != "":
			d.kind, d.target = member, class+"."+name
		case member == "" && kw != "let" && kw != "var":
			d.kind, d.target = kindDef, qualify(module, name)
		default:
			continue
		}
		fi.decls = append(fi.decls, d)
	}
	return fi
}

func qualify(module, name string) string {
	if module == "" {
		return name
	}
	return module + "." + name
}

func firstArg(args string) string {
	if i := strings.IndexByte(args, ','); i >= 0 {
		args = args[:i]
	}
	return strings.TrimSpace(args)
}

// depths returns the brace depth in front of each byte of text.
func depths(text string) []int {
	out := make([]int, len(text)+1)
	d := 0
	for i := 0; i < len(text); i++ {
		out[i] = d
		switch text[i] {
		case '{':
			d++
		case '}':
			if d > 0 {
				d--
			}
		}
	}
	out[len(text)] = d
	return out
}

// clean blanks out comments and the contents of string literals. Line breaks
// stay, so line numbers still match the source. Block comments nest.
func clean(src string) string {
	b := []byte(src)
	out := make([]byte, len(b))
	blank := func(i int) {
		if b[i] == '\n' {
			out[i] = '\n'
		} else {
			out[i] = ' '
		}
	}
	for i := 0; i < len(b); {
		switch {
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				blank(i)
				i++
			}
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
			level := 0
			for i < len(b) {
				switch {
				case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
					level++
					blank(i)
					blank(i + 1)
					i += 2
				case b[i] == '*' && i+1 < len(b) && b[i+1] == '/':
					level--
					blank(i)
					blank(i + 1)
					i += 2
				default:
					blank(i)
					i++
				}
				if level == 0 {
					break
				}
			}
		case b[i] == '"':
			out[i] = '"'
			i++
			for i < len(b) && b[i] != '"' {
				if b[i] == '\\' && i+1 < len(b) {
					blank(i)
					i++
				}
				blank(i)
				i++
			}
			if i < len(b) {
				out[i] = '"'
				i++
			}
		default:
			out[i] = b[i]
			i++
		}
	}
	return string(out)
}
