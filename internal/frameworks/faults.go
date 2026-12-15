package frameworks

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/config"
)

// Fault is a framework release whose own scripts failed to compile in this
// game, so PatchWire took it out again.
type Fault struct {
	Version string    `json:"version"`
	At      time.Time `json:"at"`
}

func faultsPath(p config.Paths) string { return filepath.Join(p.StateDir, "framework-faults.json") }

// Faults lists the frameworks whose last tried release failed to compile, by
// framework name. A missing or unreadable file is no faults.
func Faults(p config.Paths) map[string]Fault {
	out := map[string]Fault{}
	data, err := os.ReadFile(faultsPath(p))
	if err != nil {
		return out
	}
	if json.Unmarshal(data, &out) != nil {
		return map[string]Fault{}
	}
	return out
}

// MarkFault records that version of the framework called name failed to
// compile.
func MarkFault(p config.Paths, name, version string, at time.Time) error {
	all := Faults(p)
	all[name] = Fault{Version: version, At: at.UTC()}
	return saveFaults(p, all)
}

// ClearFault forgets a fault, once a release of the framework compiles.
func ClearFault(p config.Paths, name string) error {
	all := Faults(p)
	if _, ok := all[name]; !ok {
		return nil
	}
	delete(all, name)
	return saveFaults(p, all)
}

func saveFaults(p config.Paths, all map[string]Fault) error {
	if len(all) == 0 {
		err := os.Remove(faultsPath(p))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.StateDir, 0o755); err != nil {
		return err
	}
	tmp := faultsPath(p) + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, faultsPath(p))
}

// PluginFolder is the folder under red4ext/plugins that holds f, such as
// "Codeware", or "" for a framework that is not a RED4ext plugin.
func (f Framework) PluginFolder() string {
	rest, ok := strings.CutPrefix(f.Marker, "red4ext/plugins/")
	if !ok {
		return ""
	}
	folder, _, _ := strings.Cut(rest, "/")
	return folder
}
