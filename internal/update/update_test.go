package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompareVersionsAndAssetSelection(t *testing.T) {
	cases := []struct {
		a, b   string
		want   int
		wantOK bool
	}{
		{"2026.12.2", "v2026.12.10", -1, true},
		{"2026.12.3", "2026.12.3", 0, true},
		{"2027.1.1", "2026.12.99", 1, true},
		{"dev", "2026.12.3", 0, false},
	}
	for _, tc := range cases {
		got, ok := CompareVersions(tc.a, tc.b)
		if got != tc.want || ok != tc.wantOK {
			t.Fatalf("CompareVersions(%q, %q) = (%d, %v), want (%d, %v)", tc.a, tc.b, got, ok, tc.want, tc.wantOK)
		}
	}

	if bundle, ok := MacAppBundlePath("/Applications/Kerf.app/Contents/MacOS/kerf"); !ok || bundle != "/Applications/Kerf.app" {
		t.Fatalf("MacAppBundlePath app bundle = (%q, %v)", bundle, ok)
	}
	if _, ok := MacAppBundlePath("/usr/local/bin/kerf"); ok {
		t.Fatal("expected standalone binary not to be treated as macOS app bundle")
	}

	assets := []Asset{
		{Name: "Kerf-2026.12.4.dmg"},
		{Name: "Kerf.dmg"},
		{Name: "kerf-2026.12.4-macos-universal.tar.gz"},
		{Name: "kerf-2026.12.4-linux-amd64.tar.gz"},
		{Name: "kerf-2026.12.4-linux-amd64-wayland.tar.gz"},
		{Name: "kerf-2026.12.4-windows-amd64.zip"},
		{Name: "kerf-2026.12.4-windows-arm64.zip"},
		{Name: "checksums.txt"},
	}

	sel, chk := SelectAsset(assets, "v2026.12.4", "darwin", "arm64", "", true)
	if sel == nil || sel.Name != "Kerf-2026.12.4.dmg" || chk == nil || chk.Name != "checksums.txt" {
		t.Fatalf("macOS bundle selection = (%v, %v)", sel, chk)
	}
	sel, _ = SelectAsset(assets, "2026.12.4", "darwin", "arm64", "", false)
	if sel == nil || sel.Name != "kerf-2026.12.4-macos-universal.tar.gz" {
		t.Fatalf("macOS standalone selection = %v", sel)
	}
	sel, _ = SelectAsset(assets, "2026.12.4", "linux", "amd64", "wayland", false)
	if sel == nil || sel.Name != "kerf-2026.12.4-linux-amd64-wayland.tar.gz" {
		t.Fatalf("linux wayland selection = %v", sel)
	}
	sel, _ = SelectAsset(assets, "2026.12.4", "linux", "amd64", "", false)
	if sel == nil || sel.Name != "kerf-2026.12.4-linux-amd64.tar.gz" {
		t.Fatalf("linux default selection = %v", sel)
	}
	sel, _ = SelectAsset(assets, "2026.12.4", "windows", "arm64", "", false)
	if sel == nil || sel.Name != "kerf-2026.12.4-windows-arm64.zip" {
		t.Fatalf("windows arm64 selection = %v", sel)
	}
}

func makeTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{
		Name: name,
		Mode: 0o755,
		Size: int64(len(content)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("tar header: %v", err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatalf("tar write: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func TestCheckAndInstallReleaseWithChecksum(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tar.gz standalone install test runs on unix")
	}

	newPayload := []byte("#!/bin/sh\necho kerf-2026.12.4\n")
	assetName := "kerf-2026.12.4-linux-amd64.tar.gz"
	if runtime.GOOS == "darwin" {
		assetName = "kerf-2026.12.4-macos-universal.tar.gz"
	}
	archiveBytes := makeTarGz(t, "kerf", newPayload)
	sum := sha256.Sum256(archiveBytes)
	validChecksum := hex.EncodeToString(sum[:]) + "  " + assetName + "\n"
	badChecksum := strings.Repeat("0", 64) + "  " + assetName + "\n"

	serveBadChecksum := false
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/justintout/kerf/releases/latest":
			rel := Release{
				TagName: "v2026.12.4",
				Name:    "Kerf 2026.12.4",
				Body:    "## Changes\n- Added URL support\n- Added updater\n",
				HTMLURL: "https://github.com/justintout/kerf/releases/tag/v2026.12.4",
				Assets: []Asset{
					{Name: assetName, URL: srv.URL + "/assets/" + assetName, Size: int64(len(archiveBytes))},
					{Name: "checksums.txt", URL: srv.URL + "/assets/checksums.txt", Size: int64(len(validChecksum))},
				},
			}
			_ = json.NewEncoder(w).Encode(rel)
		case "/assets/" + assetName:
			_, _ = w.Write(archiveBytes)
		case "/assets/checksums.txt":
			if serveBadChecksum {
				_, _ = w.Write([]byte(badChecksum))
			} else {
				_, _ = w.Write([]byte(validChecksum))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	fakeExe := filepath.Join(dir, "kerf")
	if err := os.WriteFile(fakeExe, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("write fakeExe: %v", err)
	}

	client := &Client{
		HTTPClient: srv.Client(),
		APIBase:    srv.URL,
		Owner:      "justintout",
		Repo:       "kerf",
		GOOS:       runtime.GOOS,
		GOARCH:     "amd64",
		ExePath:    fakeExe,
	}

	// Already up-to-date check
	upToDate, err := client.Check(context.Background(), "2026.12.4")
	if err != nil {
		t.Fatalf("Check up-to-date: %v", err)
	}
	if upToDate.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false when already at 2026.12.4")
	}

	// Older version check
	check, err := client.Check(context.Background(), "2026.12.3")
	if err != nil {
		t.Fatalf("Check older: %v", err)
	}
	if !check.UpdateAvailable || check.Asset == nil || check.Asset.Name != assetName {
		t.Fatalf("unexpected CheckResult: %+v", check)
	}

	// Checksum mismatch must fail without touching fakeExe.
	serveBadChecksum = true
	if _, err := client.Install(context.Background(), check, nil); err == nil {
		t.Fatal("expected checksum mismatch error")
	}
	gotBefore, _ := os.ReadFile(fakeExe)
	if string(gotBefore) != "old-binary" {
		t.Fatalf("binary modified despite checksum mismatch: %q", string(gotBefore))
	}

	// Valid checksum installs and replaces fakeExe atomically.
	serveBadChecksum = false
	var sawDone bool
	inst, err := client.Install(context.Background(), check, func(p Progress) {
		if p.Stage == "done" {
			sawDone = true
		}
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if !inst.NeedsRestart || inst.NewVersion != "2026.12.4" || !sawDone {
		t.Fatalf("unexpected InstallResult: %+v sawDone=%v", inst, sawDone)
	}
	gotAfter, err := os.ReadFile(fakeExe)
	if err != nil {
		t.Fatalf("read updated exe: %v", err)
	}
	if !bytes.Equal(gotAfter, newPayload) {
		t.Fatalf("updated binary mismatch: got %q, want %q", string(gotAfter), string(newPayload))
	}
}

func TestExtractZipFilesFiltersTraversal(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "win.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(f)
	entries := map[string]string{
		"kerf.exe":       "gui-bin",
		"kerf.com":       "cli-bin",
		"kerf":           "#!/bin/sh\n",
		"../escaped.exe": "bad",
		"README.md":      "ignored",
	}
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	_ = f.Close()

	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir out: %v", err)
	}
	extracted, err := extractZipFiles(zipPath, outDir, map[string]bool{
		"kerf.exe": true,
		"kerf.com": true,
		"kerf":     true,
	})
	if err != nil {
		t.Fatalf("extractZipFiles: %v", err)
	}
	if len(extracted) != 3 {
		t.Fatalf("expected 3 extracted files, got %v", extracted)
	}
	if _, err := os.Stat(filepath.Join(dir, "escaped.exe")); !os.IsNotExist(err) {
		t.Fatal("path traversal entry should have been skipped")
	}
}
