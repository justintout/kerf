package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultRepoOwner = "justintout"
	DefaultRepoName  = "kerf"
	DefaultAPIBase   = "https://api.github.com"

	maxReleaseJSONBytes = 4 << 20   // 4 MiB
	maxChecksumBytes    = 1 << 20   // 1 MiB
	maxDownloadBytes    = 256 << 20 // 256 MiB
)

// Asset represents a downloadable file attached to a GitHub Release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// Release describes a published GitHub Release.
type Release struct {
	TagName     string    `json:"tag_name"`
	Version     string    `json:"-"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []Asset   `json:"assets"`
}

// CheckResult is the outcome of querying GitHub Releases for the latest version.
type CheckResult struct {
	CurrentVersion  string
	LatestVersion   string
	Release         Release
	UpdateAvailable bool
	IsDev           bool
	Asset           *Asset
	ChecksumAsset   *Asset
}

// Progress reports incremental status during update downloads and installation.
type Progress struct {
	Stage      string // "checking", "downloading", "verifying", "installing", "done"
	BytesDone  int64
	BytesTotal int64
}

// InstallResult describes the outcome of installing an update.
type InstallResult struct {
	PreviousVersion string
	NewVersion      string
	TargetPath      string
	NeedsRestart    bool
	Canceled        bool
}

// Client checks GitHub Releases and installs updates for the running kerf binary.
type Client struct {
	HTTPClient *http.Client
	APIBase    string
	Owner      string
	Repo       string
	GOOS       string
	GOARCH     string
	Variant    string
	ExePath    string
}

// DefaultClient returns a Client configured for github.com/justintout/kerf.
func DefaultClient() *Client {
	apiBase := strings.TrimRight(os.Getenv("KERF_UPDATE_API_URL"), "/")
	if apiBase == "" {
		apiBase = DefaultAPIBase
	}
	return &Client{
		HTTPClient: &http.Client{Timeout: 5 * time.Minute},
		APIBase:    apiBase,
		Owner:      DefaultRepoOwner,
		Repo:       DefaultRepoName,
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
		Variant:    buildVariant,
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

func (c *Client) apiBase() string {
	if c.APIBase != "" {
		return strings.TrimRight(c.APIBase, "/")
	}
	return DefaultAPIBase
}

func (c *Client) owner() string {
	if c.Owner != "" {
		return c.Owner
	}
	return DefaultRepoOwner
}

func (c *Client) repo() string {
	if c.Repo != "" {
		return c.Repo
	}
	return DefaultRepoName
}

func (c *Client) goos() string {
	if c.GOOS != "" {
		return c.GOOS
	}
	return runtime.GOOS
}

func (c *Client) goarch() string {
	if c.GOARCH != "" {
		return c.GOARCH
	}
	return runtime.GOARCH
}

func (c *Client) resolvedExePath() (string, error) {
	if c.ExePath != "" {
		return c.ExePath, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved, nil
	}
	return filepath.Abs(exe)
}

// MacAppBundlePath returns the enclosing *.app bundle directory if exePath lives at
// <AppName>.app/Contents/MacOS/<binary>.
func MacAppBundlePath(exePath string) (string, bool) {
	clean := filepath.Clean(exePath)
	macOSDir := filepath.Dir(clean)
	if filepath.Base(macOSDir) != "MacOS" {
		return "", false
	}
	contentsDir := filepath.Dir(macOSDir)
	if filepath.Base(contentsDir) != "Contents" {
		return "", false
	}
	appDir := filepath.Dir(contentsDir)
	if !strings.HasSuffix(strings.ToLower(filepath.Base(appDir)), ".app") {
		return "", false
	}
	return appDir, true
}

// CompareVersions compares two dot-separated numeric version strings (e.g. "2026.12.2" vs "v2026.12.10").
// Returns (-1, true) if a < b, (0, true) if a == b, (1, true) if a > b, or (0, false) if either is non-numeric.
func CompareVersions(a, b string) (int, bool) {
	pa, ok := parseVersionParts(a)
	if !ok {
		return 0, false
	}
	pb, ok := parseVersionParts(b)
	if !ok {
		return 0, false
	}
	n := max(len(pa), len(pb))
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va < vb {
			return -1, true
		}
		if va > vb {
			return 1, true
		}
	}
	return 0, true
}

func parseVersionParts(raw string) ([]int, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if s == "" {
		return nil, false
	}
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	segs := strings.Split(s, ".")
	if len(segs) == 0 {
		return nil, false
	}
	out := make([]int, len(segs))
	for i, seg := range segs {
		if seg == "" {
			return nil, false
		}
		n, err := strconv.Atoi(seg)
		if err != nil || n < 0 {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

// SelectAsset chooses the matching release asset and checksums.txt for the target platform.
func SelectAsset(assets []Asset, version, goos, goarch, variant string, isMacAppBundle bool) (*Asset, *Asset) {
	v := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(version), "v"), "V")

	var checksum *Asset
	byName := make(map[string]*Asset, len(assets))
	for i := range assets {
		a := &assets[i]
		byName[a.Name] = a
		if a.Name == "checksums.txt" {
			checksum = a
		}
	}

	var candidates []string
	switch goos {
	case "darwin":
		if isMacAppBundle {
			candidates = []string{
				fmt.Sprintf("Kerf-%s.dmg", v),
				"Kerf.dmg",
			}
		} else {
			candidates = []string{
				fmt.Sprintf("kerf-%s-macos-universal.tar.gz", v),
				"kerf-macos-universal.tar.gz",
			}
		}
	case "linux":
		if variant == "wayland" {
			candidates = []string{
				fmt.Sprintf("kerf-%s-linux-%s-wayland.tar.gz", v, goarch),
				fmt.Sprintf("kerf-%s-linux-%s.tar.gz", v, goarch),
				fmt.Sprintf("kerf-linux-%s.tar.gz", goarch),
			}
		} else {
			candidates = []string{
				fmt.Sprintf("kerf-%s-linux-%s.tar.gz", v, goarch),
				fmt.Sprintf("kerf-linux-%s.tar.gz", goarch),
			}
		}
	case "windows":
		candidates = []string{
			fmt.Sprintf("kerf-%s-windows-%s.zip", v, goarch),
			fmt.Sprintf("kerf-windows-%s.zip", goarch),
		}
	}

	for _, name := range candidates {
		if a, ok := byName[name]; ok {
			return a, checksum
		}
	}
	return nil, checksum
}

// ParseChecksums parses sha256sum-formatted lines into a filename -> lowercase hex digest map.
func ParseChecksums(r io.Reader) (map[string]string, error) {
	out := make(map[string]string)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = filepath.Base(name)
		out[name] = sum
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Check queries GitHub Releases for the latest release and compares it against currentVersion.
func (c *Client) Check(ctx context.Context, currentVersion string) (CheckResult, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", c.apiBase(), c.owner(), c.repo())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return CheckResult{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "kerf/"+currentVersion)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return CheckResult{}, fmt.Errorf("check for updates: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return CheckResult{}, errors.New("no published GitHub releases found")
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return CheckResult{}, fmt.Errorf("GitHub API rate limit reached (HTTP %d); try again shortly", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CheckResult{}, fmt.Errorf("GitHub API returned HTTP %s", resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseJSONBytes+1))
	if err != nil {
		return CheckResult{}, err
	}
	if len(data) > maxReleaseJSONBytes {
		return CheckResult{}, errors.New("GitHub release metadata too large")
	}

	var rel Release
	if err := json.Unmarshal(data, &rel); err != nil {
		return CheckResult{}, fmt.Errorf("parse release metadata: %w", err)
	}
	rel.Version = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v"), "V")
	if rel.Version == "" {
		return CheckResult{}, errors.New("latest release has no tag_name")
	}

	res := CheckResult{
		CurrentVersion: strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(currentVersion), "v"), "V"),
		LatestVersion:  rel.Version,
		Release:        rel,
	}
	if cmp, ok := CompareVersions(currentVersion, rel.Version); ok {
		res.UpdateAvailable = cmp < 0
	} else {
		res.IsDev = true
		res.UpdateAvailable = true
	}

	isMacBundle := false
	if c.goos() == "darwin" {
		if exe, err := c.resolvedExePath(); err == nil {
			_, isMacBundle = MacAppBundlePath(exe)
		}
	}
	res.Asset, res.ChecksumAsset = SelectAsset(rel.Assets, rel.Version, c.goos(), c.goarch(), c.Variant, isMacBundle)
	return res, nil
}

// Install downloads, verifies (SHA-256), and installs the release described by check.
func (c *Client) Install(ctx context.Context, check CheckResult, onProgress func(Progress)) (InstallResult, error) {
	if check.Asset == nil {
		return InstallResult{}, fmt.Errorf("no prebuilt release asset for %s/%s (see %s)", c.goos(), c.goarch(), check.Release.HTMLURL)
	}
	exePath, err := c.resolvedExePath()
	if err != nil {
		return InstallResult{}, fmt.Errorf("locate current executable: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "kerf-update-*")
	if err != nil {
		return InstallResult{}, err
	}
	defer os.RemoveAll(tmpDir)

	report := func(stage string, done, total int64) {
		if onProgress != nil {
			onProgress(Progress{Stage: stage, BytesDone: done, BytesTotal: total})
		}
	}

	assetPath := filepath.Join(tmpDir, filepath.Base(check.Asset.Name))
	report("downloading", 0, check.Asset.Size)
	actualSHA, err := c.downloadAndHash(ctx, check.Asset.URL, assetPath, check.Asset.Size, func(done, total int64) {
		report("downloading", done, total)
	})
	if err != nil {
		return InstallResult{}, fmt.Errorf("download %s: %w", check.Asset.Name, err)
	}

	if check.ChecksumAsset != nil {
		report("verifying", 0, 0)
		expectedSHA, err := c.fetchExpectedChecksum(ctx, check.ChecksumAsset.URL, check.Asset.Name)
		if err != nil {
			return InstallResult{}, fmt.Errorf("verify checksum: %w", err)
		}
		if !strings.EqualFold(actualSHA, expectedSHA) {
			return InstallResult{}, fmt.Errorf("checksum mismatch for %s (got %s, want %s)", check.Asset.Name, actualSHA, expectedSHA)
		}
	}

	report("installing", 0, 0)
	targetPath, canceled, err := installDownloadedAsset(tmpDir, assetPath, exePath, check.Asset.Name)
	if err != nil {
		return InstallResult{}, err
	}
	if canceled {
		return InstallResult{
			PreviousVersion: check.CurrentVersion,
			NewVersion:      check.LatestVersion,
			Canceled:        true,
		}, nil
	}

	report("done", check.Asset.Size, check.Asset.Size)
	return InstallResult{
		PreviousVersion: check.CurrentVersion,
		NewVersion:      check.LatestVersion,
		TargetPath:      targetPath,
		NeedsRestart:    true,
	}, nil
}

func (c *Client) downloadAndHash(ctx context.Context, rawURL, dstPath string, expectedSize int64, onProgress func(done, total int64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "kerf")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %s", resp.Status)
	}

	total := resp.ContentLength
	if total <= 0 {
		total = expectedSize
	}

	f, err := os.Create(dstPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	mw := io.MultiWriter(f, h)
	buf := make([]byte, 32*1024)
	var written int64
	lastReport := time.Now()
	limited := io.LimitReader(resp.Body, maxDownloadBytes+1)
	for {
		n, rerr := limited.Read(buf)
		if n > 0 {
			if _, werr := mw.Write(buf[:n]); werr != nil {
				return "", werr
			}
			written += int64(n)
			if written > maxDownloadBytes {
				return "", fmt.Errorf("download exceeds %d MB limit", maxDownloadBytes>>20)
			}
			if onProgress != nil && time.Since(lastReport) >= 80*time.Millisecond {
				onProgress(written, total)
				lastReport = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if onProgress != nil {
		onProgress(written, total)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (c *Client) fetchExpectedChecksum(ctx context.Context, checksumURL, assetName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "kerf")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %s", resp.Status)
	}
	sums, err := ParseChecksums(io.LimitReader(resp.Body, maxChecksumBytes))
	if err != nil {
		return "", err
	}
	sum, ok := sums[filepath.Base(assetName)]
	if !ok {
		return "", fmt.Errorf("no checksum entry for %s in checksums.txt", assetName)
	}
	return sum, nil
}
