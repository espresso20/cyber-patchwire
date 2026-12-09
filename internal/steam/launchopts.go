package steam

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SkipStartScreen is the launch option that skips the game's "press any
// key" screen.
const SkipStartScreen = "-skipStartScreen"

// LauncherSkip is the launch option that starts the game without CD
// Projekt's launcher window (REDprelauncher).
const LauncherSkip = "--launcher-skip"

// HasFlag reports whether the launch options pass flag to the game: as a
// word after %command%, or anywhere when there is no %command%.
func HasFlag(options, flag string) bool {
	if _, after, ok := strings.Cut(options, "%command%"); ok {
		options = after
	}
	for _, w := range strings.Fields(options) {
		if w == flag {
			return true
		}
	}
	return false
}

// WithFlag returns options with flag added or removed, keeping the rest as
// the user wrote it. A flag is added at the end, after %command% when there
// is one. Options left as only "%command%" become "".
func WithFlag(options, flag string, on bool) string {
	if HasFlag(options, flag) == on {
		return options
	}
	if on {
		return strings.TrimSpace(strings.TrimSpace(options) + " " + flag)
	}
	before, after, cmd := strings.Cut(options, "%command%")
	if !cmd {
		before, after = "", options
	}
	words := strings.Fields(after)
	kept := words[:0]
	for _, w := range words {
		if w != flag {
			kept = append(kept, w)
		}
	}
	out := strings.Join(kept, " ")
	if cmd {
		out = strings.TrimSpace(strings.TrimSpace(before) + " %command% " + out)
		if out == "%command%" {
			return ""
		}
	}
	return out
}

// ErrNoAppBlock means localconfig.vdf has no settings block for the game:
// Steam writes one once the game is in the library and has been opened.
var ErrNoAppBlock = errors.New("steam has no settings for Cyberpunk 2077 yet: launch it once from Steam, then try again")

// open is one open block while editing: its key ("" for a bare brace) and
// the offset just after its "{".
type open struct {
	name  string
	brace int
}

var tokenIdxRE = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|([{}])`)

// SetAppLaunchOptions returns the localconfig.vdf text with the LaunchOptions
// of appID (under Software > Valve > Steam > apps) set to options, as Steam
// shows them: quotes in options are escaped here. The rest of the text is
// kept byte for byte.
func SetAppLaunchOptions(text, appID, options string) (string, error) {
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(options)
	m := tokenIdxRE.FindAllStringSubmatchIndex(text, -1)
	var stack []open
	inApp := -1 // stack depth of the app block, -1 when not in it
	for i := 0; i < len(m); i++ {
		t := m[i]
		if t[4] >= 0 { // brace
			if text[t[4]] == '}' {
				if len(stack) > 0 {
					if inApp == len(stack) {
						// End of the app block with no LaunchOptions: add one
						// before the closing brace, indented like it.
						lineStart := strings.LastIndex(text[:t[4]], "\n") + 1
						indent := text[lineStart:t[4]]
						if strings.TrimSpace(indent) != "" {
							indent = ""
						}
						ins := indent + "\t\"LaunchOptions\"\t\t\"" + esc + "\"\n"
						return text[:lineStart] + ins + text[lineStart:], nil
					}
					stack = stack[:len(stack)-1]
				}
				continue
			}
			stack = append(stack, open{brace: t[5]})
			continue
		}
		key := text[t[2]:t[3]]
		if i+1 >= len(m) {
			break
		}
		n := m[i+1]
		if n[4] >= 0 && text[n[4]] == '{' {
			stack = append(stack, open{name: key, brace: n[5]})
			if key == appID && isSteamApps(stack[:len(stack)-1]) {
				inApp = len(stack)
			}
			i++
			continue
		}
		if n[2] >= 0 {
			if inApp == len(stack) && strings.EqualFold(key, "LaunchOptions") {
				return text[:n[2]] + esc + text[n[3]:], nil
			}
			i++
		}
	}
	return "", ErrNoAppBlock
}

// isSteamApps reports whether the open blocks end in Software > Valve >
// Steam > apps, names compared as Steam does, without case.
func isSteamApps(stack []open) bool {
	want := []string{"software", "valve", "steam", "apps"}
	if len(stack) < len(want) {
		return false
	}
	tail := stack[len(stack)-len(want):]
	for i, w := range want {
		if !strings.EqualFold(tail[i].name, w) {
			return false
		}
	}
	return true
}

// LocalConfigs lists every account's localconfig.vdf under userdata.
func LocalConfigs(userdata string) []string {
	files, _ := filepath.Glob(filepath.Join(userdata, "*", "config", "localconfig.vdf"))
	return files
}

// ReadLaunchOptions returns the game's launch options in one
// localconfig.vdf, unescaped.
func ReadLaunchOptions(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // Steam's own config
	if err != nil {
		return "", err
	}
	_, raw := AppLaunchOptions(string(data), AppID)
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(raw), nil
}

// WriteLaunchOptions sets the game's launch options in one localconfig.vdf.
// The first change keeps the original as localconfig.vdf.patchwire-bak. Steam
// must be closed: it writes the file when it exits.
func WriteLaunchOptions(path, options string) error {
	data, err := os.ReadFile(path) //nolint:gosec // Steam's own config
	if err != nil {
		return err
	}
	out, err := SetAppLaunchOptions(string(data), AppID, options)
	if err != nil {
		return err
	}
	if out == string(data) {
		return nil
	}
	bak := path + ".patchwire-bak"
	if _, err := os.Stat(bak); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(bak, data, 0o600); err != nil {
			return err
		}
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp := path + ".patchwire-tmp"
	if err := os.WriteFile(tmp, []byte(out), st.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
