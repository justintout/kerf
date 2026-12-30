//go:build !darwin && !windows

package update

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func installDownloadedAsset(tmpDir, assetPath, exePath, assetName string) (targetPath string, canceled bool, err error) {
	if !strings.HasSuffix(strings.ToLower(assetName), ".tar.gz") {
		return "", false, fmt.Errorf("unsupported Linux update asset %q", assetName)
	}
	extracted := filepath.Join(tmpDir, "kerf")
	if err := extractTarGzBinary(assetPath, "kerf", extracted); err != nil {
		return "", false, err
	}
	if err := replaceFileAtomic(extracted, exePath, 0o755); err != nil {
		return "", false, err
	}
	return exePath, false, nil
}

// Relaunch starts the updated kerf binary in a fresh process.
func Relaunch(targetPath string) error {
	if targetPath == "" {
		return errors.New("missing relaunch target path")
	}
	return exec.Command(targetPath).Start()
}

// CleanupStaleFiles is a no-op on Unix platforms.
func CleanupStaleFiles() {}
