// Package bundled holds the mods that ship inside the patchwire binary, one
// folder per mod id. Installed mode copies them out of FS; dev mode reads this
// folder from the repo instead, so editing a mod needs no rebuild.
package bundled

import "embed"

// FS is every file under mods/<id>/. embed.go itself is in it too; callers
// look at directories only.
//
//go:embed all:*
var FS embed.FS
