package profiles

import "github.com/espresso20/cyber-patchwire/internal/importer"

// Most tests here install a download and then build with it, as the player
// does after switching it on. Installs start off for real; importer tests
// check that default themselves.
func init() { importer.InstallEnabled = true }
