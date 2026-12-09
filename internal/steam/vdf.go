// Package steam reads Steam's text VDF files: the per-user
// localconfig.vdf (launch options per app) and libraryfolders.vdf (library
// folders, for setup). shortcuts.go reads and writes the binary shortcuts.vdf.
package steam

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// AppID is the Steam app id of Cyberpunk 2077.
const AppID = "1091500"

// tokenRE matches a quoted string or a brace. Group 1 is the string body
// (escapes left as written), group 2 is the brace.
var tokenRE = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|([{}])`)

type token struct {
	str bool
	val string
}

func tokenize(text string) []token {
	matches := tokenRE.FindAllStringSubmatchIndex(text, -1)
	out := make([]token, 0, len(matches))
	for _, m := range matches {
		if m[2] >= 0 {
			out = append(out, token{str: true, val: text[m[2]:m[3]]})
		} else {
			out = append(out, token{str: false, val: text[m[4]:m[5]]})
		}
	}
	return out
}

// stackEntry is one open block. named is false for a "{" with no key before it.
type stackEntry struct {
	name  string
	named bool
}

// visitor receives the open blocks (outermost first) and the key. onBlock is
// called when a block opens under key, after it is pushed. onValue is called
// for a key with a quoted value.
type visitor struct {
	onBlock func(stack []stackEntry, key string)
	onValue func(stack []stackEntry, key, value string)
}

// walk is a plain scan of the token stream, as the Python doctor did it: a
// stack of open block names, and a key counts only with a string or "{" after it.
func walk(text string, v visitor) {
	tokens := tokenize(text)
	var stack []stackEntry
	i := 0
	for i < len(tokens) {
		t := tokens[i]
		if !t.str && t.val == "}" {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			i++
			continue
		}
		if !t.str {
			stack = append(stack, stackEntry{})
			i++
			continue
		}
		var next *token
		if i+1 < len(tokens) {
			next = &tokens[i+1]
		}
		if next != nil && !next.str && next.val == "{" {
			stack = append(stack, stackEntry{name: t.val, named: true})
			v.onBlock(stack, t.val)
			i += 2
			continue
		}
		if next != nil && next.str {
			v.onValue(stack, t.val, next.val)
			i += 2
			continue
		}
		i++
	}
}

// AppLaunchOptions returns the LaunchOptions of one app block in a
// localconfig.vdf. found is false when the block is absent. options is ""
// when the block has no LaunchOptions key.
func AppLaunchOptions(text, appID string) (found bool, options string) {
	walk(text, visitor{
		onBlock: func(stack []stackEntry, key string) {
			// The block counts only when it sits under "apps".
			if key == appID && isApps(stack[:len(stack)-1]) {
				found = true
			}
		},
		onValue: func(stack []stackEntry, key, value string) {
			if key == "LaunchOptions" && len(stack) > 0 && stack[len(stack)-1].named && stack[len(stack)-1].name == appID {
				options = value
			}
		},
	})
	return found, options
}

// isApps reports whether any open block in stack is named "apps". The Python
// check was "apps" in stack[:-1], which is the same test.
func isApps(stack []stackEntry) bool {
	for _, e := range stack {
		if e.named && e.name == "apps" {
			return true
		}
	}
	return false
}

// LibraryPaths returns the library folder paths in a libraryfolders.vdf. It
// reads the current format ("path" keys inside numbered blocks) and the older
// one ("0" "/path" pairs directly under libraryfolders).
func LibraryPaths(text string) []string {
	var paths []string
	walk(text, visitor{
		onBlock: func([]stackEntry, string) {},
		onValue: func(stack []stackEntry, key, value string) {
			if key == "path" && len(stack) > 0 {
				paths = append(paths, value)
				return
			}
			if isDigits(key) && len(stack) == 1 && stack[0].named && strings.EqualFold(stack[0].name, "libraryfolders") {
				paths = append(paths, value)
			}
		},
	})
	return paths
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ReadLibraryFolders reads steamDir/steamapps/libraryfolders.vdf and returns
// the library folders it lists, with the Steam folder itself first. A missing
// file gives an empty list and no error.
func ReadLibraryFolders(steamDir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(steamDir, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	paths := LibraryPaths(string(data))
	seen := map[string]bool{}
	var out []string
	for _, p := range append([]string{steamDir}, paths...) {
		p = strings.TrimRight(p, "/")
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out, nil
}
