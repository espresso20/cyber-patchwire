package importer

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/gamefiles"
)

// archiveSupported says whether .archive mods may be installed. The unmodified
// Mac game loads them from archiveTargetDir (tested in game on 2026-11-29).
const archiveSupported = true

// archiveTargetDir is where loose .archive files go, game-relative:
// archive/Mac/mod for the Mac game, archive/pc/mod for the Windows game on
// Linux. The folder is not in a stock install; the build creates it.
func archiveTargetDir() string {
	if config.Host == config.Linux {
		return "archive/pc/mod"
	}
	return "archive/Mac/mod"
}

// frameworksAllowed says whether mods that need Cyber Engine Tweaks, RED4ext,
// ArchiveXL, TweakXL, Codeware or Mod Settings can be installed. They run on
// the Windows game under Proton (Linux), never on the Mac game.
func frameworksAllowed() bool { return config.Host == config.Linux }

// archiveSourceDirs are the folders a mod may ship its .archive files in:
// the Windows layout, the Mac layout, and (no folder at all) the root. All of
// them map to archiveTargetDir, flat. Subfolders are not accepted.
var archiveSourceDirs = []string{"archive/pc/mod/", "archive/mac/mod/"}

// archiveFileName reports whether lowercased path lp is a .archive file in one
// of the accepted layouts.
func archiveFileName(lp string) bool {
	if !strings.HasSuffix(lp, ".archive") {
		return false
	}
	if !strings.Contains(lp, "/") {
		return true
	}
	for _, d := range archiveSourceDirs {
		if rest, ok := strings.CutPrefix(lp, d); ok && rest != "" && !strings.Contains(rest, "/") {
			return true
		}
	}
	return false
}

// Kind is what a download is.
type Kind string

// The kinds a download can be classified as. Redscript, archive and mixed
// downloads can be installed; the rest are refused.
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
	// Requires names the frameworks an installable mod needs, sorted (Linux
	// only): cet, red4ext, archivexl, tweakxl, codeware, mod_settings.
	Requires []string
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
	// loose are framework files that go to their own game path (Linux only),
	// with the framework each needs.
	loose := map[string]string{}
	frameworkFile := func(n, framework string) bool {
		if !frameworksAllowed() {
			return false
		}
		if dest := looseDest(stripped[n]); dest != "" && gamefiles.Allowed(dest) {
			loose[n] = framework
			return true
		}
		return false
	}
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
			if !frameworkFile(n, "red4ext") {
				blockers[KindRED4ext] = append(blockers[KindRED4ext], p)
			}
		case ext == ".lua" || strings.HasPrefix(lp, "bin/x64/plugins/cyber_engine_tweaks/"):
			if !frameworkFile(n, "cet") {
				blockers[KindCET] = append(blockers[KindCET], p)
			}
		case ext == ".xl":
			if !frameworkFile(n, "archivexl") {
				blockers[KindArchiveXL] = append(blockers[KindArchiveXL], p)
			}
		case strings.HasPrefix(lp, "r6/tweaks/") || ext == ".yaml" || ext == ".yml" || ext == ".tweak":
			if !frameworkFile(n, "tweakxl") {
				blockers[KindTweakXL] = append(blockers[KindTweakXL], p)
			}
		case len(parts) >= 2 && parts[0] == "mods" && redmodRoots[parts[0]+"/"+parts[1]]:
			blockers[KindREDmod] = append(blockers[KindREDmod], p)
		case archiveFileName(lp):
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
		if codewareRE.MatchString(src) || len(codewareTypesUsed(src)) > 0 {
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
	requires := map[string]bool{}
	for _, fw := range loose {
		requires[fw] = true
	}
	switch {
	case frameworksAllowed():
		if needs["codeware"] {
			requires["codeware"] = true
		}
		if needs["modsettings"] {
			requires["mod_settings"] = true
		}
	default:
		if needs["codeware"] {
			c.Reasons = append(c.Reasons, "Needs Codeware, which isn't available on the unmodified Mac game.")
		}
		if needs["modsettings"] {
			c.Reasons = append(c.Reasons, "Needs Mod Settings, which isn't available on the unmodified Mac game.")
		}
	}
	if len(archives) > 0 && !archiveSupported {
		c.Reasons = append(c.Reasons, "Archive mods aren't supported yet.")
	}
	if dup := duplicateArchive(archives, stripped); dup != "" {
		c.Reasons = append(c.Reasons, "Two archive files would both be installed as "+dup+".")
	}
	if len(unknown) > 0 {
		c.Reasons = append(c.Reasons, "PatchWire doesn't recognise these files: "+examples(unknown)+".")
	}
	if len(scripts) == 0 && len(archives) == 0 && len(loose) == 0 && len(c.Reasons) == 0 {
		c.Reasons = append(c.Reasons, "Unrecognised layout: no .reds files under r6/scripts/ were found.")
	}

	switch {
	case len(present) > 0:
		c.Kind = present[0]
	case len(loose) > 0:
		c.Kind = looseKind(loose)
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
		for n := range loose {
			c.Wanted[n] = stripped[n]
		}
		for fw := range requires {
			c.Requires = append(c.Requires, fw)
		}
		sort.Strings(c.Requires)
	}
	return c
}

// looseDest is the game path of a framework file, from its path in the
// download after the wrapper strip. An .xl file goes flat into the archive
// folder next to the .archive files; everything else keeps its path. "" means
// it has no place.
func looseDest(p string) string {
	lp := lower(p)
	if strings.HasSuffix(lp, ".xl") {
		if archiveFileName(strings.TrimSuffix(lp, ".xl") + ".archive") {
			return path.Join(archiveTargetDir(), path.Base(p))
		}
		return ""
	}
	return p
}

// looseKind names a framework-only download by its most specific framework.
func looseKind(loose map[string]string) Kind {
	has := map[string]bool{}
	for _, fw := range loose {
		has[fw] = true
	}
	for _, k := range []struct {
		fw   string
		kind Kind
	}{{"red4ext", KindRED4ext}, {"archivexl", KindArchiveXL}, {"tweakxl", KindTweakXL}, {"cet", KindCET}} {
		if has[k.fw] {
			return k.kind
		}
	}
	return KindUnknown
}

// cyberpunkRoots are the folders a Cyberpunk 2077 mod installs into, after the
// wrapper strip, lowercased with the slash.
var cyberpunkRoots = []string{"r6/", "archive/", "bin/x64/", "red4ext/", "mods/", "engine/"}

// cyberpunkRootFiles are the file types a mod may ship loose at the root.
var cyberpunkRootFiles = map[string]bool{".reds": true, ".archive": true, ".xl": true, ".lua": true, ".yaml": true, ".tweak": true}

// otherGameReason is the one reason for an archive with no Cyberpunk path.
const otherGameReason = "This doesn't look like a Cyberpunk 2077 mod."

// looksLikeCyberpunk reports whether any file in the archive, after the
// wrapper strip, is under a Cyberpunk root or is a bare file of a mod type at
// the top.
func looksLikeCyberpunk(names []string) bool {
	for _, p := range stripWrapper(names) {
		lp := lower(p)
		for _, root := range cyberpunkRoots {
			if strings.HasPrefix(lp, root) {
				return true
			}
		}
		if !strings.Contains(lp, "/") && cyberpunkRootFiles[path.Ext(lp)] {
			return true
		}
	}
	return false
}

// duplicateArchive returns a file name that two archives would both install
// as (the game's folder is case-insensitive), or "".
func duplicateArchive(archives []string, stripped map[string]string) string {
	seen := map[string]bool{}
	for _, n := range archives {
		base := path.Base(stripped[n])
		if seen[lower(base)] {
			return base
		}
		seen[lower(base)] = true
	}
	return ""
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
