package modarchive

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/espresso20/cyber-patchwire/internal/archive"
	"github.com/espresso20/cyber-patchwire/internal/config"
	"github.com/espresso20/cyber-patchwire/internal/mods"
)

// The winner rule. When two archives in the mod folder hold the same
// resource, the game uses one of them. The RED4 modding wiki and the Mod
// Organizer 2 notes say the archive that loads first wins and that archives
// load in ASCII order of file name, capital letters before lowercase. Nobody
// has tested this on the Mac game, so every prediction says so until
// RuleVerified is true. See scratchpad/archive-order-research.md.
const (
	// RuleFirstWins is true when the archive that sorts first wins.
	RuleFirstWins = true
	// RuleVerified is set once the rule has been confirmed in the Mac game.
	RuleVerified = false
)

// Party is one side of an overlap: a downloaded mod, or a file the player put
// in the archive folder.
type Party struct {
	ID        string `json:"id"`        // slug of the mod, "" for an unmanaged file
	Label     string `json:"label"`     // "Mod title" or "your file name.archive"
	Unmanaged bool   `json:"unmanaged"` // a file PatchWire did not place
}

// Overlap is a pair of parties that hold the same resources.
type Overlap struct {
	A, B   Party
	Shared int // number of resources both hold
	// Winner is "a" or "b" by the rule, "" when it is not known (the rule is
	// unset, or the pair splits: A wins some resources and B others).
	Winner string
	// Message is the sentence for Doctor and the CLI.
	Message string
}

// OverlapReport is the result of Overlaps.
type OverlapReport struct {
	Overlaps []Overlap
	// Notes are files that could not be read and were skipped.
	Notes []string
	// Checked is the number of archive files read.
	Checked int
	// CacheHits is how many of those came from the hash cache.
	CacheHits int
	// Verified is RuleVerified when the report was made.
	Verified bool
}

type ovSource struct {
	party  Party
	hashes map[uint64]string // resource hash -> file name that holds it and sorts first
}

// Overlaps lists the pairs of archive sources that hold the same resources.
// Sources are the enabled downloaded mods (read from their stored copies, not
// the game folder) and the unmanaged .archive files in the game's archive
// folder, which are only read. Nothing is written except the hash cache in
// <state>/archive-index.
func Overlaps(p config.Paths, enabled []mods.Mod) (OverlapReport, error) {
	rep := OverlapReport{Verified: RuleVerified}
	cacheDir := filepath.Join(p.StateDir, "archive-index")

	unmanaged := Unmanaged(p)
	taken := map[string]bool{}
	for _, name := range unmanaged {
		taken[strings.ToLower(name)] = true
	}

	var sources []*ovSource
	add := func(party Party, name, path, sum string) {
		hashes, hit, err := readHashes(cacheDir, path, sum)
		if err != nil {
			rep.Notes = append(rep.Notes, fmt.Sprintf("Skipped %s: %s", name, err.Error()))
			return
		}
		rep.Checked++
		if hit {
			rep.CacheHits++
		}
		var src *ovSource
		for _, s := range sources {
			if s.party == party {
				src = s
				break
			}
		}
		if src == nil {
			src = &ovSource{party: party, hashes: map[uint64]string{}}
			sources = append(sources, src)
		}
		for _, h := range hashes {
			if cur, ok := src.hashes[h]; !ok || firstLoads(name, cur) {
				src.hashes[h] = name
			}
		}
	}

	for _, m := range enabled {
		label := m.Title
		if label == "" {
			label = m.Name
		}
		for _, a := range m.Archives {
			if taken[strings.ToLower(a.Name)] {
				// The build would not place this file: one with the same name is already there.
				continue
			}
			add(Party{ID: m.Name, Label: label}, a.Name, a.Path, a.SHA256)
		}
	}
	for _, name := range unmanaged {
		path := filepath.Join(p.ArchiveDir, name)
		sum, err := Sha256File(path)
		if err != nil {
			rep.Notes = append(rep.Notes, fmt.Sprintf("Skipped %s: %s", name, err.Error()))
			continue
		}
		add(Party{Label: "your file " + name, Unmanaged: true}, name, path, sum)
	}

	type pair struct{ a, b int }
	type tally struct{ shared, aWins int }
	counts := map[pair]*tally{}
	byHash := map[uint64][]int{}
	for i, s := range sources {
		for h := range s.hashes {
			byHash[h] = append(byHash[h], i)
		}
	}
	for h, idx := range byHash {
		for x := 0; x < len(idx); x++ {
			for y := x + 1; y < len(idx); y++ {
				k := pair{idx[x], idx[y]}
				t := counts[k]
				if t == nil {
					t = &tally{}
					counts[k] = t
				}
				t.shared++
				if firstLoads(sources[k.a].hashes[h], sources[k.b].hashes[h]) {
					t.aWins++
				}
			}
		}
	}
	for k, t := range counts {
		o := Overlap{A: sources[k.a].party, B: sources[k.b].party, Shared: t.shared}
		switch {
		case !RuleFirstWins:
		case t.aWins == t.shared:
			o.Winner = "a"
		case t.aWins == 0:
			o.Winner = "b"
		}
		o.Message = overlapMessage(o)
		rep.Overlaps = append(rep.Overlaps, o)
	}
	sort.Slice(rep.Overlaps, func(i, j int) bool {
		x, y := rep.Overlaps[i], rep.Overlaps[j]
		if x.Shared != y.Shared {
			return x.Shared > y.Shared
		}
		return x.A.Label+"\x00"+x.B.Label < y.A.Label+"\x00"+y.B.Label
	})
	sort.Strings(rep.Notes)
	return rep, nil
}

// firstLoads reports whether archive file a sorts before b in the game's
// ASCII order. Names compare as bytes, so "M" sorts before "m".
func firstLoads(a, b string) bool { return a < b }

func overlapMessage(o Overlap) string {
	files := fmt.Sprintf("%d files", o.Shared)
	if o.Shared == 1 {
		files = "1 file"
	}
	msg := fmt.Sprintf("%s and %s both change %s.", capital(o.A.Label), o.B.Label, files)
	var winner string
	switch o.Winner {
	case "a":
		winner = o.A.Label
	case "b":
		winner = o.B.Label
	default:
		return msg + " Which one wins is not known."
	}
	note := "loads first"
	if !RuleVerified {
		note += "; a prediction, not tested on Mac"
	}
	return fmt.Sprintf("%s %s probably wins (%s).", msg, capital(winner), note)
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

const cacheMagic = "PWAI1\x00\x00\x00"

// readHashes returns the resource hashes of the archive at path. A valid
// cache file for sum is used when there is one. The bool is true on a cache hit.
func readHashes(cacheDir, path, sum string) ([]uint64, bool, error) {
	cache := ""
	if len(sum) == 64 && !strings.ContainsAny(sum, "/\\.") {
		cache = filepath.Join(cacheDir, sum+".idx")
		if h, ok := loadCache(cache); ok {
			return h, true, nil
		}
	}
	arc, err := archive.ReadArchive(path)
	if err != nil {
		return nil, false, fmt.Errorf("not a readable archive (%s)", firstLine(err))
	}
	hashes := append([]uint64(nil), arc.Order...)
	if cache != "" {
		storeCache(cacheDir, cache, hashes) // a cache that cannot be written only costs time
	}
	return hashes, false, nil
}

func firstLine(err error) string {
	s, _, _ := strings.Cut(err.Error(), "\n")
	return s
}

func loadCache(path string) ([]uint64, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) < len(cacheMagic)+8 || string(data[:len(cacheMagic)]) != cacheMagic {
		return nil, false
	}
	n := binary.LittleEndian.Uint64(data[len(cacheMagic):])
	body := data[len(cacheMagic)+8:]
	if uint64(len(body)) != n*8 {
		return nil, false
	}
	out := make([]uint64, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint64(body[i*8:])
	}
	return out, true
}

func storeCache(dir, path string, hashes []uint64) {
	buf := make([]byte, 0, len(cacheMagic)+8+8*len(hashes))
	buf = append(buf, cacheMagic...)
	buf = binary.LittleEndian.AppendUint64(buf, uint64(len(hashes)))
	for _, h := range hashes {
		buf = binary.LittleEndian.AppendUint64(buf, h)
	}
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, buf, 0o644) != nil {
		return
	}
	if os.Rename(tmp, path) != nil {
		_ = os.Remove(tmp)
	}
}
