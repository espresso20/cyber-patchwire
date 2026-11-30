package app

import (
	"time"

	"github.com/espresso20/cyber-patchwire/internal/logview"
	"github.com/espresso20/cyber-patchwire/internal/saves"
)

// LogFileInfo is one file in a log source.
type LogFileInfo struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"` // RFC 3339
}

// LogSourceInfo is one tab of the Logs screen.
type LogSourceInfo struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Dir    string `json:"dir"` // with the home folder written as ~
	Exists bool   `json:"exists"`
	// Files is newest first.
	Files []LogFileInfo `json:"files"`
}

// LogFact is one value from a crash report's header.
type LogFact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// LogReading is the visible part of one log.
type LogReading struct {
	Name  string    `json:"name"`
	Path  string    `json:"path"`
	Lines []LogLine `json:"lines"`
	// Cut says the file has more lines than Lines holds.
	Cut   bool      `json:"cut"`
	Total int       `json:"total"`
	Facts []LogFact `json:"facts"`
}

// LogSources lists the four log sources with their files. It writes nothing.
func (a *App) LogSources() []LogSourceInfo {
	src := a.be.LogSources()
	out := make([]LogSourceInfo, 0, len(src))
	for _, s := range src {
		info := LogSourceInfo{ID: s.ID, Title: s.Title, Dir: saves.Tilde(s.Dir), Exists: s.Exists, Files: []LogFileInfo{}}
		for _, f := range s.Files {
			info.Files = append(info.Files, LogFileInfo{Name: f.Name, Size: f.Size, Modified: f.Modified.Format(time.RFC3339)})
		}
		out = append(out, info)
	}
	return out
}

// ReadLog returns a log's lines: the last maxLines for a log, the first
// maxLines for a crash report, all of them when maxLines is 0. An empty file
// reads the newest one. A name that is not one of the listed files is refused.
func (a *App) ReadLog(source, file string, maxLines int) (LogReading, error) {
	r, err := a.be.ReadLog(source, file, maxLines)
	if err != nil {
		return LogReading{}, err
	}
	out := LogReading{
		Name: r.Name, Path: saves.Tilde(r.Path), Cut: r.Cut, Total: r.Total,
		Lines: make([]LogLine, 0, len(r.Lines)), Facts: []LogFact{},
	}
	for _, l := range r.Lines {
		out.Lines = append(out.Lines, LogLine{Level: l.Level, Text: l.Text})
	}
	for _, f := range r.Facts {
		out.Facts = append(out.Facts, LogFact{Label: f.Label, Value: f.Value})
	}
	return out, nil
}

// RevealLog shows a log file in Finder.
func (a *App) RevealLog(source, file string) error { return a.be.RevealLog(source, file) }

// SaveSupportBundle writes a support bundle under reports/, shows it in Finder
// and returns its path.
func (a *App) SaveSupportBundle() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.gone {
		return "", ErrUninstalled
	}
	path, err := a.be.SaveSupportBundle()
	if err != nil {
		return "", err
	}
	return saves.Tilde(path), nil
}

func (u unavailable) LogSources() []logview.Source { return nil }
func (u unavailable) ReadLog(string, string, int) (logview.Reading, error) {
	return logview.Reading{}, u.err
}
func (u unavailable) RevealLog(string, string) error     { return u.err }
func (u unavailable) SaveSupportBundle() (string, error) { return "", u.err }
