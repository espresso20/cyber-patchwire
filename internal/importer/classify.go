package importer

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// archiveSupported says whether .archive mods may be installed. It is false
// until an in-game test shows which folder the unmodified Mac game loads
// loose archives from. Flipping it also needs the build to place the files
// (it only places redscript), so it is not a one-line switch yet.
const archiveSupported = false

// archiveTargetDir is where loose .archive files go, game-relative, once
// archiveSupported is true. The value is a guess until that test is done.
const archiveTargetDir = "archive/pc/mod"

// Kind is what a download is.
type Kind string

// The kinds a download can be classified as. Everything except KindRedscript
// is refused today; KindArchive is refused only while archiveSupported is false.
const (
	KindRedscript  Kind = "redscript"
	KindArchive    Kind = "archive"
	KindMixed      Kind = "mixed" // redscript and .archive files together
	KindCET        Kind = "cet"
	KindRED4ext    Kind = "red4ext"
	KindArchiveXL  Kind = "archivexl"
	KindTweakXL    Kind = "tweakxl"
	KindREDmod     Kind = "redmod"
	KindExecutable Kind = "executable"
	KindUnknown    Kind = "unknown"
)

// blockerOrder is the order refusals are listed in, most specific first. The
// first one present names the report's kind.
var blockerOrder = []Kind{KindRED4ext, KindArchiveXL, KindTweakXL, KindREDmod, KindCET, KindExecutable}

// knownRoots are folder names that are part of a mod layout, so a lone one at
// the top is never treated as a wrapper folder.
var knownRoots = map[string]bool{"r6": true, "archive": true, "bin": true, "red4ext": true, "mods": true, "engine": true}

var (
	ignoreExt = map[string]bool{
		".txt": true, ".md": true, ".markdown": true, ".rtf": true, ".pdf": true, ".nfo": true, ".url": true,
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".bmp": true, ".ico": true, ".svg": true,
	}
	ignoreStem = []string{"readme", "license", "licence", "copying", "changelog"}

	commentRE      = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	codewareRE     = regexp.MustCompile(`\bimport\s+Codeware\b|\bCodeware\.`)
	modSettingsRE  = regexp.MustCompile(`@runtimeProperty\(\s*"ModSettings\.|\bModSettings\b`)
	redmodInfoPath = regexp.MustCompile(`^mods/[^/]+/info\.json$`)
)

// classification is the pure result of looking at a file list.
type classification struct {
	// Wanted maps an archive path to its path after the wrapper strip, for the
	// files that would be installed. It is empty when there are reasons.
	Wanted map[string]string
	// Kind and Reasons are the verdict inputs: no reasons means installable.
	Kind    Kind
	Reasons []string
}

func lower(s string) string { return strings.ToLower(s) }

func ignorable(p string) bool {
	lp := lower(p)
	if lp == "__macosx" || strings.HasPrefix(lp, "__macosx/") {
		return true
	}
	base := path.Base(lp)
	if base == ".ds_store" || base == "thumbs.db" || base == "desktop.ini" || strings.HasPrefix(base, "._") {
		return true
	}
	if ignoreExt[path.Ext(base)] {
		return true
	}
	for _, s := range ignoreStem {
		if strings.HasPrefix(base, s) {
			return true
		}
	}
	return false
}

// stripWrapper removes one top folder when it is the only thing at the root
// (readmes and other ignorable files do not count). It maps each archive path
// to its stripped form.
func stripWrapper(names []string) map[string]string {
	out := make(map[string]string, len(names))
	top := ""
	multi := false
	for _, n := range names {
		if ignorable(n) {
			continue
		}
		first, _, found := strings.Cut(n, "/")
		if !found {
			multi = true
			break
		}
		if top == "" {
			top = first
		} else if lower(top) != lower(first) {
			multi = true
			break
		}
	}
	strip := top != "" && !multi && !knownRoots[lower(top)]
	for _, n := range names {
		out[n] = n
		if strip && len(n) > len(top)+1 && strings.EqualFold(n[:len(top)], top) && n[len(top)] == '/' {
			out[n] = n[len(top)+1:]
		}
	}
	return out
}

// classify sorts the files of an archive. reds holds the text of the .reds
// files by archive path, for the Codeware and Mod Settings scan.
func classify(names []string, reds map[string][]byte) classification {
	stripped := stripWrapper(names)
	c := classification{Wanted: map[string]string{}}

	// REDmod roots: mods/<name>/info.json marks everything under mods/<name>/.
	redmodRoots := map[string]bool{}
	for _, n := range names {
		if p := lower(stripped[n]); redmodInfoPath.MatchString(p) {
			redmodRoots[strings.Join(strings.SplitN(p, "/", 3)[:2], "/")] = true
		}
	}

	blockers := map[Kind][]string{}
	var archives, scripts, unknown []string
	for _, n := range names {
		p := stripped[n]
		if ignorable(p) {
			continue
		}
		lp := lower(p)
		ext := path.Ext(lp)
		parts := strings.Split(lp, "/")
		switch {
		case ext == ".asi" || ext == ".exe" || ext == ".dylib" || ext == ".so" || hasAppBundle(parts) || hasAppBundle(strings.Split(lower(n), "/")):
			blockers[KindExecutable] = append(blockers[KindExecutable], p)
		case ext == ".dll" || parts[0] == "red4ext":
			blockers[KindRED4ext] = append(blockers[KindRED4ext], p)
		case ext == ".lua" || strings.HasPrefix(lp, "bin/x64/plugins/cyber_engine_tweaks/"):
			blockers[KindCET] = append(blockers[KindCET], p)
		case ext == ".xl":
			blockers[KindArchiveXL] = append(blockers[KindArchiveXL], p)
		case strings.HasPrefix(lp, "r6/tweaks/") || ext == ".yaml" || ext == ".yml" || ext == ".tweak":
			blockers[KindTweakXL] = append(blockers[KindTweakXL], p)
		case len(parts) >= 2 && parts[0] == "mods" && redmodRoots[parts[0]+"/"+parts[1]]:
			blockers[KindREDmod] = append(blockers[KindREDmod], p)
		case ext == ".archive" && strings.HasPrefix(lp, archiveTargetDir+"/"):
			archives = append(archives, n)
		case ext == ".reds" && strings.HasPrefix(lp, "r6/scripts/") && len(parts) > 2:
			scripts = append(scripts, n)
		default:
			unknown = append(unknown, p)
		}
	}

	needs := map[string]bool{}
	for _, n := range scripts {
		src := commentRE.ReplaceAllString(string(reds[n]), "")
		if codewareRE.MatchString(src) {
			needs["codeware"] = true
		}
		if modSettingsRE.MatchString(src) {
			needs["modsettings"] = true
		}
	}

	var present []Kind
	for _, k := range blockerOrder {
		if len(blockers[k]) > 0 {
			present = append(present, k)
			c.Reasons = append(c.Reasons, blockerReason(k, blockers[k]))
		}
	}
	if needs["codeware"] {
		c.Reasons = append(c.Reasons, "Needs Codeware, which isn't available on the unmodified Mac game.")
	}
	if needs["modsettings"] {
		c.Reasons = append(c.Reasons, "Needs Mod Settings, which isn't available on the unmodified Mac game.")
	}
	if len(archives) > 0 && !archiveSupported {
		c.Reasons = append(c.Reasons, "Archive mods aren't supported yet.")
	}
	if len(unknown) > 0 {
		c.Reasons = append(c.Reasons, "Unrecognised layout: "+examples(unknown)+" isn't something PatchWire installs.")
	}
	if len(scripts) == 0 && len(archives) == 0 && len(c.Reasons) == 0 {
		c.Reasons = append(c.Reasons, "Unrecognised layout: no .reds files under r6/scripts/ were found.")
	}

	switch {
	case len(present) > 0:
		c.Kind = present[0]
	case len(scripts) > 0 && len(archives) > 0:
		c.Kind = KindMixed
	case len(scripts) > 0:
		c.Kind = KindRedscript
	case len(archives) > 0:
		c.Kind = KindArchive
	default:
		c.Kind = KindUnknown
	}

	if len(c.Reasons) == 0 {
		for _, n := range append(scripts, archives...) {
			c.Wanted[n] = stripped[n]
		}
	}
	return c
}

func hasAppBundle(parts []string) bool {
	for _, p := range parts[:len(parts)-1] {
		if strings.HasSuffix(p, ".app") {
			return true
		}
	}
	return false
}

func blockerReason(k Kind, files []string) string {
	where := " (" + examples(files) + ")"
	switch k {
	case KindRED4ext:
		return "Needs RED4ext or ships a Windows plugin (.dll). That can't run on the unmodified Mac game" + where + "."
	case KindArchiveXL:
		return "Needs ArchiveXL (.xl files), which isn't available on the unmodified Mac game" + where + "."
	case KindTweakXL:
		return "Needs TweakXL (tweak files), which isn't available on the unmodified Mac game" + where + "."
	case KindREDmod:
		return "This is a REDmod package (mods/<name>/info.json). REDmod isn't available on the Mac game" + where + "."
	case KindCET:
		return "Needs Cyber Engine Tweaks (Lua scripts), which isn't available on the unmodified Mac game" + where + "."
	case KindExecutable:
		return "Contains executable code (.asi, .exe, .dylib, .so or an app bundle). PatchWire doesn't install that" + where + "."
	}
	return fmt.Sprintf("Can't install %s files.", k)
}

// examples names up to three files, with a count for the rest.
func examples(files []string) string {
	sorted := append([]string(nil), files...)
	sort.Strings(sorted)
	if len(sorted) <= 3 {
		return strings.Join(sorted, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(sorted[:3], ", "), len(sorted)-3)
}
