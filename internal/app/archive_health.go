package app

import (
	"github.com/espresso20/cyber-patchwire/internal/archive"
)

// ArchiveHealth is what PatchWire reads from one .archive file of a downloaded
// mod: how many resources it holds, and whether its stored CRC matches.
type ArchiveHealth struct {
	Name      string `json:"name"`
	Resources int    `json:"resources"`
	CRCOK     bool   `json:"crc_ok"`
}

// ArchiveHealth reads the header and index of each .archive file that the
// downloaded mod id ships. A file that cannot be read has no resources and
// fails the CRC check.
func (a *App) ArchiveHealth(id string) ([]ArchiveHealth, error) {
	cat, err := a.be.Catalog()
	if err != nil {
		return nil, err
	}
	for _, m := range cat.Mods {
		if m.Name != id || !m.Downloaded {
			continue
		}
		out := []ArchiveHealth{}
		for _, f := range m.Archives {
			h := ArchiveHealth{Name: f.Name}
			if arc, err := archive.ReadArchive(f.Path); err == nil {
				h.Resources = len(arc.Records)
				h.CRCOK = arc.CRCOK()
			}
			out = append(out, h)
		}
		return out, nil
	}
	return nil, userErrorf("There is no downloaded mod called %s.", id)
}
