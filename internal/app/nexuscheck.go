package app

import (
	"context"

	"github.com/espresso20/cyber-patchwire/internal/nexus"
)

// CheckNexusMod lists a Nexus mod's files and says, for each, whether it would
// install on the Mac game. idOrURL is a mod id or a nexusmods.com mod link.
// Nothing is downloaded. The error is a sentence for the person; without a
// stored key it asks for one in Settings.
func (a *App) CheckNexusMod(idOrURL string) (nexus.ModCheck, error) {
	svc := a.be.Nexus()
	if svc == nil {
		return nexus.ModCheck{}, errNoNexus
	}
	return svc.CheckMod(context.Background(), idOrURL)
}
