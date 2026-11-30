// Package compat holds the works-on-Mac list as the build embeds it. The
// reading, checking and merging of the list is in internal/compat.
package compat

import _ "embed"

// ModsJSON is compat/mods.json as it was when the program was built.
//
//go:embed mods.json
var ModsJSON []byte
