//go:build windows

package update

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func installDownloadedAsset(tmpDir, assetPath, exePath, assetName string) (targetPath string, canceled bool, err error) {
	if !strings.HasSuffix(strings.ToLower(assetName), ".zip") {
		return "", false, fmt.Errorf("unsupported Windows update asset %q", assetName)
	}
	stageDir := filepath.Join(tmpDir, "win")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return "", false, err
	}
	allowed := map[string]bool{
		"kerf.exe": true,
		"kerf.com": true,
		"kerf":     true,
	}
	extracted, err := extractZipFiles(assetPath, stageDir, allowed)
	if err != nil {
		return "", false, err
	}
	if len(extracted) == 0 {
		return "", false, errors.New("release zip does not contain kerf binaries")
	}

	installDir := filepath.Dir(exePath)
	for _, name := range extracted {
		src := filepath.Join(stageDir, name)
		dst := filepath.Join(installDir, name)
		// Only install companion files (like kerf.com or WSL shim) if they already exist
		// or if it's the primary kerf.exe / current executable.
		if !strings.EqualFold(dst, exePath) && !strings.EqualFold(name, "kerf.exe") {
			if _, statErr := os.Stat(dst); os.IsNotExist(statErr) && !strings.EqualFold(name, "kerf.com") {
				continue
			}
		}
		if err := replaceWindowsFile(src, dst); err != nil {
			return "", false, fmt.Errorf("update %s: %w", name, err)
		}
	}

	guiTarget := filepath.Join(installDir, "kerf.exe")
	if _, err := os.Stat(guiTarget); err == nil {
		return guiTarget, false, nil
	}
	return exePath, false, nil
}

// replaceWindowsFile safely swaps a potentially running executable on Windows by
// moving the existing file to <dst>.old before renaming the new binary into place.
func replaceWindowsFile(srcPath, dstPath string) error {
	newPath := dstPath + ".new"
	oldPath := dstPath + ".old"
	_ = os.Remove(newPath)
	_ = os.Remove(oldPath)

	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(newPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		_ = in.Close()
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeOut := out.Close()
	closeIn := in.Close()
	if copyErr != nil {
		_ = os.Remove(newPath)
		return copyErr
	}
	if closeOut != nil {
		_ = os.Remove(newPath)
		return closeOut
	}
	if closeIn != nil {
		_ = os.Remove(newPath)
		return closeIn
	}

	hadExisting := false
	if _, err := os.Stat(dstPath); err == nil {
		hadExisting = true
		if err := os.Rename(dstPath, oldPath); err != nil {
			_ = os.Remove(newPath)
			return err
		}
	}
	if err := os.Rename(newPath, dstPath); err != nil {
		if hadExisting {
			_ = os.Rename(oldPath, dstPath)
		}
		_ = os.Remove(newPath)
		return err
	}
	// Best-effort cleanup; if still locked by the running process, CleanupStaleFiles removes it on next launch.
	_ = os.Remove(oldPath)
	return nil
}

// Relaunch starts the updated kerf executable in a fresh process.
func Relaunch(targetPath string) error {
	if targetPath == "" {
		return errors.New("missing relaunch target path")
	}
	return exec.Command(targetPath).Start()
}

// CleanupStaleFiles removes leftover .old binaries from a prior Windows self-update.
func CleanupStaleFiles() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Dir(exe)
	for _, name := range []string{"kerf.exe.old", "kerf.com.old", "kerf.old"} {
		_ = os.Remove(filepath.Join(dir, name))
	}
}
