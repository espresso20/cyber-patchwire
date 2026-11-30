package tui

import (
	"errors"
	"os"
	"os/exec"
	"time"

	"github.com/espresso20/cyber-patchwire/internal/doctor"
	"github.com/espresso20/cyber-patchwire/internal/logview"
)

// LogSources lists the four log sources with their folders and files. It
// writes nothing.
func (r *Real) LogSources() []logview.Source { return logview.Sources(r.P) }

// ReadLog returns a log's lines. It refuses a source or file that is not in
// LogSources.
func (r *Real) ReadLog(source, file string, maxLines int) (logview.Reading, error) {
	return logview.Read(r.P, source, file, maxLines)
}

func (r *Real) reveal(path string) error {
	if r.Reveal != nil {
		return r.Reveal(path)
	}
	return exec.Command("open", "-R", path).Run() //nolint:gosec // fixed command, path from the log lists
}

// RevealLog shows a log file in Finder. With no file it shows the newest one,
// or the source's folder when it holds none.
func (r *Real) RevealLog(source, file string) error {
	path, err := logview.Path(r.P, source, file)
	if err != nil {
		return err
	}
	if path == "" {
		for _, s := range logview.Sources(r.P) {
			if s.ID == source && s.Exists {
				return r.reveal(s.Dir)
			}
		}
		return errors.New("There is no log folder to show yet.")
	}
	return r.reveal(path)
}

// SaveSupportBundle writes the doctor crash bundle under reports/, shows it in
// Finder and returns its path. The bundle holds logs and settings, never saves.
func (r *Real) SaveSupportBundle() (string, error) {
	runner := r.Runner
	if runner == nil {
		runner = doctor.ExecRunner{}
	}
	bundle, err := doctor.SupportBundle(r.P, runner, r.userdata(), time.Now())
	if err != nil {
		return "", err
	}
	// The bundle exists either way, so a failed reveal does not fail the save.
	if _, err := os.Stat(bundle); err == nil {
		_ = r.reveal(bundle)
	}
	return bundle, nil
}
