// Command compat-check checks compat/mods.json the way a reviewer would before
// merging an entry: schema, dates, unique Nexus ids, allowed statuses and plain
// text fields. Run it from the repository root: go run ./tools/compat-check [file].
package main

import (
	"fmt"
	"os"

	"github.com/espresso20/cyber-patchwire/internal/compat"
)

// check reads path and returns the number of entries, or the problems found.
func check(path string) (int, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the file the reviewer named
	if err != nil {
		return 0, err
	}
	l, err := compat.Parse(data, true)
	if err != nil {
		return 0, err
	}
	return len(l.Mods), nil
}

func main() {
	path := "compat/mods.json"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	n, err := check(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s:\n%v\n", path, err)
		os.Exit(1)
	}
	fmt.Printf("%s: %d entries, all valid\n", path, n)
}
