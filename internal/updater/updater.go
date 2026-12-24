// Package updater checks GitHub Releases for new versions, downloads the
// platform-appropriate artifact, verifies its SHA-256 checksum, and prepares
// it for in-place replacement of the running binary.
package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"path/filepath"
	"runtime"
	"strings"
	"time"

	"cursorbridge/internal/appdir"
	"cursorbridge/internal/debuglog"
)

const (
	githubRepo   = "lijinhan/CursorBridge"
	checkTimeout = 15 * time.Second
)

// UpdateInfo describes an available update returned by Check.
type UpdateInfo struct {
	HasUpdate    bool   `json:"hasUpdate"`
	CurrentTag   string `json:"currentTag"`
	LatestTag    string `json:"latestTag"`
	DownloadURL  string `json:"downloadURL,omitempty"`
	Filename     string `json:"filename,omitempty"`
	FileSize     int64  `json:"fileSize,omitempty"`
	SHA256URL    string `json:"sha256URL,omitempty"`
	BlocksURL    string `json:"-"`
	ChangelogURL string `json:"changelogURL,omitempty"`
}

// DownloadProgress is emitted periodically during a download so the UI can
// render a progress bar.
type DownloadProgress struct {
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
	Percent    int    `json:"percent"`
	Path       string `json:"path"`
}

// githubRelease is the subset of the GitHub API response we care about.
type githubRelease struct {
	TagName string        `json:"tag_name"`
	HTMLURL string        `json:"html_url"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// platformSuffix returns the asset filename suffix for the current OS/arch.
// This must match the naming convention in .github/workflows/release.yml.
func platformSuffix() string {
	if runtime.GOOS == "darwin" {
		return "-macos-universal"
	}
	return "-" + runtime.GOOS + "-" + runtime.GOARCH
}

// assetName returns the expected asset filename for the current platform.
func assetName(version string) string {
	suffix := platformSuffix()
	switch runtime.GOOS {
	case "windows":
		return fmt.Sprintf("CursorBridge-%s%s.zip", version, suffix)
	case "darwin":
		return fmt.Sprintf("CursorBridge-%s%s.zip", version, suffix)
	default:
		return fmt.Sprintf("CursorBridge-%s%s.tar.gz", version, suffix)
	}
}

// sha256AssetName returns the expected SHA-256 checksum asset filename.
func sha256AssetName(version string) string {
	return assetName(version) + ".sha256"
}

// parseSemver extracts [major, minor, patch] from a tag like "v1.2.3".
func parseSemver(tag string) (int, int, int) {
	s := strings.TrimPrefix(tag, "v")
	s = strings.SplitN(s, "-", 2)[0]
	parts := strings.SplitN(s, ".", 3)
	maj, min, pat := 0, 0, 0
	if len(parts) >= 1 {
		fmt.Sscanf(parts[0], "%d", &maj)
	}
	if len(parts) >= 2 {
		fmt.Sscanf(parts[1], "%d", &min)
	}
	if len(parts) >= 3 {
		fmt.Sscanf(parts[2], "%d", &pat)
	}
	return maj, min, pat
}

// isNewer returns true if remote tag is strictly newer than local tag.
func isNewer(remote, local string) bool {
	rm, rn, rp := parseSemver(remote)
	lm, ln, lp := parseSemver(local)
	if rm != lm {
		return rm > lm
	}
	if rn != ln {
		return rn > ln
	}
	return rp > lp
}

// Check queries the GitHub Releases API and returns update info.
// Returns UpdateInfo with HasUpdate=false if already on the latest version.
func Check(ctx context.Context, currentTag string) (UpdateInfo, error) {
	info := UpdateInfo{
		CurrentTag: currentTag,
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", githubRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return info, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return info, fmt.Errorf("github api: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return info, nil
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return info, fmt.Errorf("github returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return info, fmt.Errorf("decode release: %w", err)
	}

	info.LatestTag = release.TagName
	info.ChangelogURL = release.HTMLURL

	if !isNewer(release.TagName, currentTag) {
		return info, nil
	}

	version := strings.TrimPrefix(release.TagName, "v")
	targetName := assetName(version)
	shaName := sha256AssetName(version)

	for _, a := range release.Assets {
		if a.Name == targetName {
			info.DownloadURL = a.BrowserDownloadURL
			info.Filename = a.Name
			info.FileSize = a.Size
		}
		if a.Name == targetName+".blocks.json" {
			info.BlocksURL = a.BrowserDownloadURL
		}
		if a.Name == shaName {
			info.SHA256URL = a.BrowserDownloadURL
		}
	}

	if info.DownloadURL == "" {
		return info, fmt.Errorf("no matching asset found for %s", targetName)
	}

	if info.SHA256URL == "" {
		return info, fmt.Errorf("missing checksum for %s", targetName)
	}
	info.HasUpdate = true
	return info, nil
}

// Download fetches the update archive to the app's config directory and
// verifies the SHA-256 checksum. The onProgress callback is called
// periodically with download progress.
func Download(ctx context.Context, info UpdateInfo, onProgress func(DownloadProgress)) (string, error) {
	if info.SHA256URL == "" {
		return "", fmt.Errorf("missing SHA-256 URL")
	}
	if info.DownloadURL == "" {
		return "", fmt.Errorf("no download URL")
	}

	cfgDir, err := appdir.ConfigDir()
	if err != nil {
		return "", fmt.Errorf("config dir: %w", err)
	}
	updatesDir := filepath.Join(cfgDir, "updates")
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		return "", fmt.Errorf("create updates dir: %w", err)
	}

	if !filepath.IsLocal(info.Filename) || filepath.Base(info.Filename) != info.Filename {
		return "", fmt.Errorf("invalid asset filename")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	archivePath := filepath.Join(updatesDir, info.Filename)
	base := assetName(filepath.Base(strings.TrimPrefix(info.CurrentTag, "v")))
	if err := assemble(ctx, info, filepath.Join(updatesDir, base), archivePath, onProgress); err != nil {
		if err := downloadFile(ctx, info.DownloadURL, archivePath, info.FileSize, onProgress); err != nil {
			os.Remove(archivePath)
			return "", fmt.Errorf("download: %w", err)
		}
	}

	if err := verifyChecksum(ctx, archivePath, info.SHA256URL); err != nil {
		os.Remove(archivePath)
		return "", fmt.Errorf("checksum: %w", err)
	}

	debuglog.Printf("[UPDATER] download complete: %s", archivePath)
	return archivePath, nil
}

// downloadFile downloads url to destPath, calling onProgress periodically.
func downloadFile(ctx context.Context, url, destPath string, size int64, onProgress func(DownloadProgress)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http %d", resp.StatusCode)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()

	if size <= 0 {
		size = resp.ContentLength
	}

	buf := make([]byte, 32*1024)
	var downloaded int64
	lastReport := time.Now()

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := f.Write(buf[:n]); writeErr != nil {
				return writeErr
			}
			downloaded += int64(n)
			if onProgress != nil && time.Since(lastReport) > 200*time.Millisecond {
				pct := 0
				if size > 0 {
					pct = int(downloaded * 100 / size)
				}
				onProgress(DownloadProgress{
					Downloaded: downloaded,
					Total:      size,
					Percent:    pct,
					Path:       destPath,
				})
				lastReport = time.Now()
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return readErr
		}
	}

	if onProgress != nil {
		pct := 100
		if size > 0 && downloaded < size {
			pct = int(downloaded * 100 / size)
		}
		onProgress(DownloadProgress{
			Downloaded: downloaded,
			Total:      size,
			Percent:    pct,
			Path:       destPath,
		})
	}

	return nil
}

// verifyChecksum downloads the .sha256 file and compares it against the
// actual hash of the local archive.
func verifyChecksum(ctx context.Context, archivePath, sha256URL string) error {
	if sha256URL == "" {
		return fmt.Errorf("missing SHA-256 URL")
	}

	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sha256URL, nil)
	if err != nil {
		return fmt.Errorf("sha256 request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("sha256 download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sha256 http %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 256))
	if err != nil {
		return fmt.Errorf("sha256 read: %w", err)
	}

	// Format: "hash  filename" or just "hash"
	parts := strings.Fields(strings.TrimSpace(string(body)))
	if len(parts) == 0 {
		return fmt.Errorf("empty sha256 file")
	}
	expectedHash := strings.ToLower(parts[0])

	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actualHash := hex.EncodeToString(h.Sum(nil))

	if actualHash != expectedHash {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", expectedHash, actualHash)
	}

	debuglog.Printf("[UPDATER] SHA-256 verified: %s", actualHash[:16]+"…")
	return nil
}

// PrepareInstall rechecks the cached file immediately before extraction.
func PrepareInstall(archivePath, checksumURL string) (string, error) {
	if err := verifyChecksum(context.Background(), archivePath, checksumURL); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(filepath.Dir(archivePath), "extract-")
	if err != nil {
		return "", err
	}
	if strings.HasSuffix(archivePath, ".zip") {
		err = extractZip(archivePath, dir)
	} else {
		err = extractTarGz(archivePath, dir)
	}
	name := "CursorBridge"
	switch runtime.GOOS {
	case "windows":
		name += ".exe"
	case "darwin":
		name += ".app"
	}
	target := filepath.Join(dir, name)
	if err == nil {
		st, e := os.Stat(target)
		if e != nil {
			err = e
		} else if (runtime.GOOS == "darwin") != st.IsDir() {
			err = fmt.Errorf("unexpected release layout")
		}
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return target, nil
}
