package importer

// PathVerdict is whether a list of archive paths would install on the Mac game.
type PathVerdict struct {
	// OK is true when the importer would accept the files.
	OK bool
	// Kind is archive, redscript or mixed when OK. When not OK it names the
	// first blocker (for example archivexl), or unknown.
	Kind Kind
	// Reasons are the importer's own refusal sentences. Empty when OK.
	Reasons []string
	// OtherGame is true when the paths look like a mod for another game.
	OtherGame bool
}

// ClassifyPaths judges a list of paths inside one downloaded archive with the
// same rules the importer uses on a real archive. Nothing is read from disk.
//
// It has no file contents, so it cannot see a .reds script that needs
// Codeware or Mod Settings. Those conflicts only show up when the archive is
// added.
func ClassifyPaths(paths []string) PathVerdict {
	c := classify(paths, nil)
	v := PathVerdict{OK: len(c.Reasons) == 0, Kind: c.Kind, Reasons: c.Reasons}
	if !v.OK && !looksLikeCyberpunk(paths) {
		v.OtherGame = true
		v.Reasons = []string{otherGameReason}
	}
	return v
}
