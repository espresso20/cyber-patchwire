package nexus

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MaxDownloadBytes caps one mod download. It matches importer.MaxTotalBytes,
// the most an archive may unpack to.
const MaxDownloadBytes = 2 << 30

// DownloadTimeout bounds one whole download.
const DownloadTimeout = 30 * time.Minute

// ErrNeedsPremium is what a free account gets when it asks for a download link.
var ErrNeedsPremium = userError("Nexus Mods only gives download links to apps for Premium accounts. Download the file from the mod's page instead, then add it with: patchwire add <file>")

// DownloadLinks asks Nexus for the download addresses of one file. Only
// Premium accounts get them.
func (c *Client) DownloadLinks(ctx context.Context, key string, modID, fileID int) ([]string, error) {
	_, body, err := c.get(ctx, fmt.Sprintf("/v1/games/%s/mods/%d/files/%d/download_link.json", c.game(), modID, fileID), key)
	if errors.Is(err, ErrBadKey) {
		return nil, ErrNeedsPremium
	}
	if err != nil {
		return nil, err
	}
	var v []struct {
		URI string `json:"URI"`
	}
	if err := json.Unmarshal(body, &v); err != nil || len(v) == 0 {
		return nil, userError("Nexus Mods sent no download link for this file")
	}
	out := make([]string, 0, len(v))
	for _, l := range v {
		if l.URI != "" {
			out = append(out, l.URI)
		}
	}
	return out, nil
}

// downloadAllowed says whether a download link may be fetched: https on a
// Nexus CDN host, or the test server's own host.
func (c *Client) downloadAllowed(u *url.URL) bool {
	if c.Base != "" {
		if b, err := url.Parse(c.Base); err == nil && b.Host == u.Host {
			return true
		}
	}
	host := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && u.User == nil &&
		(strings.HasSuffix(host, ".nexus-cdn.com") || strings.HasSuffix(host, ".nexusmods.com"))
}

// fetch downloads link into w, at most limit bytes. It sends no key: the link
// itself carries the permission. Redirects must stay on allowed hosts.
func (c *Client) fetch(ctx context.Context, link string, w io.Writer, limit int64) (int64, error) {
	u, err := url.Parse(link)
	if err != nil || !c.downloadAllowed(u) {
		return 0, userError("Nexus Mods gave a download address PatchWire does not trust")
	}
	client := &http.Client{
		Transport: c.http().Transport,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 5 || !c.downloadAllowed(r.URL) {
				return errors.New("redirected to an address PatchWire does not trust")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, errors.New("could not build the download request")
	}
	req.Header.Set("User-Agent", "PatchWire/"+c.AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return 0, userError("the download took longer than 30 minutes")
		}
		if errors.Is(err, context.Canceled) {
			return 0, context.Canceled
		}
		return 0, errors.New("the download from Nexus Mods failed. Check your connection")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("the Nexus download server answered with status %d", resp.StatusCode)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return n, errors.New("the download from Nexus Mods broke off. Try again")
	}
	if n > limit {
		return n, fmt.Errorf("the file is larger than %d MB, more than PatchWire downloads", limit>>20)
	}
	return n, nil
}

// PickFile chooses the file to install. With fileID set it is that file.
// Otherwise it is the file Nexus marks primary, or the only main file; when
// there is no single choice, the error lists the choices.
func PickFile(files []File, fileID int) (File, error) {
	if fileID > 0 {
		for _, f := range files {
			if f.ID == fileID {
				return f, nil
			}
		}
		return File{}, userError(fmt.Sprintf("This mod has no file %d", fileID))
	}
	current, _ := pickFiles(files, len(files))
	if len(current) == 0 {
		return File{}, userError("This mod has no current files on Nexus Mods")
	}
	var mains []File
	for _, f := range current {
		if f.Primary {
			return f, nil
		}
		if f.Category == "MAIN" {
			mains = append(mains, f)
		}
	}
	switch {
	case len(mains) == 1:
		return mains[0], nil
	case len(current) == 1:
		return current[0], nil
	}
	return File{}, &ChoiceError{Files: current}
}

// ChoiceError says a mod has several files and none is the obvious one.
type ChoiceError struct{ Files []File }

func (e *ChoiceError) Error() string {
	return "This mod has several files. Pick one with --file <id>"
}

// SafeFileName is name with any folder part removed, or a made-up name when
// nothing usable is left.
func SafeFileName(name string, modID, fileID int) string {
	base := filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	if base == "." || base == "/" || base == ".." || strings.HasPrefix(base, ".") || strings.ContainsRune(base, 0) {
		return fmt.Sprintf("nexus-%d-%d.zip", modID, fileID)
	}
	return base
}

// Download fetches file f of mod modID into dir and returns its path. The
// bytes are checked against the size and sha256 that Nexus publishes, when it
// publishes them. A failed download leaves nothing behind.
func (s *Service) Download(ctx context.Context, modID int, f File, dir string) (string, error) {
	key, err := s.key()
	if err != nil {
		return "", err
	}
	if f.SizeBytes > MaxDownloadBytes {
		return "", fmt.Errorf("%s is %d MB, more than PatchWire downloads", f.Name, f.SizeBytes>>20)
	}
	links, err := s.Client.DownloadLinks(ctx, key, modID, f.ID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, DownloadTimeout)
	defer cancel()
	var lastErr error
	for i, link := range links {
		if i == 2 { // the first two mirrors are enough; more only slows a failure down
			break
		}
		path, err := s.downloadOnce(ctx, link, f, dir, modID)
		if err == nil {
			s.record("nexus download", fmt.Sprintf("%d/%d %s", modID, f.ID, filepath.Base(path)))
			return path, nil
		}
		if errors.Is(err, context.Canceled) {
			return "", err
		}
		lastErr = err
	}
	return "", lastErr
}

func (s *Service) downloadOnce(ctx context.Context, link string, f File, dir string, modID int) (string, error) {
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	h := sha256.New()
	n, err := s.Client.fetch(ctx, link, io.MultiWriter(tmp, h), MaxDownloadBytes)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	if f.SizeBytes > 0 && n != f.SizeBytes {
		return "", fmt.Errorf("the download is %d bytes, but Nexus says the file is %d", n, f.SizeBytes)
	}
	if got := hex.EncodeToString(h.Sum(nil)); f.SHA256 != "" && got != f.SHA256 {
		return "", errors.New("the download does not match the checksum Nexus publishes, so PatchWire threw it away")
	}
	dest := filepath.Join(dir, SafeFileName(f.FileName, modID, f.ID))
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return "", err
	}
	return dest, nil
}

// ModFiles reads a mod's name and files with the stored key.
func (s *Service) ModFiles(ctx context.Context, modID int) (ModInfo, []File, error) {
	key, err := s.key()
	if err != nil {
		return ModInfo{}, nil, err
	}
	info, err := s.Client.Mod(ctx, key, modID)
	if err != nil {
		return ModInfo{}, nil, err
	}
	files, err := s.Client.Files(ctx, key, modID)
	if err != nil {
		return ModInfo{}, nil, err
	}
	if info.Name == "" {
		info.Name = "Mod " + strconv.Itoa(modID)
	}
	return info, files, nil
}

// Browse reads one of Lists with the stored key.
func (s *Service) Browse(ctx context.Context, list string) ([]ModSummary, error) {
	path, ok := Lists[list]
	if !ok {
		return nil, fmt.Errorf("no list called %q. Use trending, latest or updated", list)
	}
	key, err := s.key()
	if err != nil {
		return nil, err
	}
	return s.Client.List(ctx, key, path)
}

// PickFiles is a mod's current files (no old versions or archived ones), main
// files first, newest first.
func PickFiles(files []File) []File {
	picked, _ := pickFiles(files, len(files))
	return picked
}
