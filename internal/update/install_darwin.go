//go:build darwin

package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func installDownloadedAsset(tmpDir, assetPath, exePath, assetName string) (targetPath string, canceled bool, err error) {
	if bundlePath, isBundle := MacAppBundlePath(exePath); isBundle && strings.HasSuffix(strings.ToLower(assetName), ".dmg") {
		canceled, err = installMacDMGBundle(tmpDir, assetPath, bundlePath)
		return bundlePath, canceled, err
	}
	if strings.HasSuffix(strings.ToLower(assetName), ".tar.gz") {
		extracted := filepath.Join(tmpDir, "kerf")
		if err := extractTarGzBinary(assetPath, "kerf", extracted); err != nil {
			return "", false, err
		}
		if err := replaceFileAtomic(extracted, exePath, 0o755); err != nil {
			if os.IsPermission(err) {
				canceled, elevErr := replaceBinaryElevatedDarwin(extracted, exePath)
				return exePath, canceled, elevErr
			}
			return "", false, err
		}
		return exePath, false, nil
	}
	return "", false, fmt.Errorf("unsupported macOS update asset %q", assetName)
}

func installMacDMGBundle(tmpDir, dmgPath, bundlePath string) (canceled bool, err error) {
	mountDir := filepath.Join(tmpDir, "mnt")
	if err := os.MkdirAll(mountDir, 0o755); err != nil {
		return false, err
	}
	attach := exec.Command("hdiutil", "attach", "-nobrowse", "-readonly", "-mountpoint", mountDir, dmgPath)
	if out, err := attach.CombinedOutput(); err != nil {
		return false, fmt.Errorf("mount DMG: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	unmounted := false
	detach := func() {
		if unmounted {
			return
		}
		unmounted = true
		_ = exec.Command("hdiutil", "detach", "-force", mountDir).Run()
	}
	defer detach()

	srcApp := filepath.Join(mountDir, "Kerf.app")
	if info, err := os.Stat(srcApp); err != nil || !info.IsDir() {
		return false, errors.New("mounted DMG does not contain Kerf.app")
	}

	stagedApp := filepath.Join(tmpDir, "Kerf.app")
	if out, err := exec.Command("ditto", srcApp, stagedApp).CombinedOutput(); err != nil {
		return false, fmt.Errorf("stage Kerf.app: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	detach()

	parent := filepath.Dir(bundlePath)
	base := filepath.Base(bundlePath)
	pid := os.Getpid()
	newPath := filepath.Join(parent, fmt.Sprintf(".%s.new-%d", base, pid))
	oldPath := filepath.Join(parent, fmt.Sprintf(".%s.old-%d", base, pid))

	if err := swapAppBundleDirect(stagedApp, bundlePath, newPath, oldPath); err == nil {
		return false, nil
	} else if !isPermissionError(err) {
		return false, err
	}

	return swapAppBundleElevatedDarwin(stagedApp, bundlePath, newPath, oldPath)
}

func swapAppBundleDirect(stagedApp, bundlePath, newPath, oldPath string) error {
	_ = os.RemoveAll(newPath)
	_ = os.RemoveAll(oldPath)

	// Probe write access in parent directory before copying with ditto.
	probe, err := os.CreateTemp(filepath.Dir(bundlePath), ".kerf-probe-*")
	if err != nil {
		return err
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)

	if out, err := exec.Command("ditto", stagedApp, newPath).CombinedOutput(); err != nil {
		_ = os.RemoveAll(newPath)
		return fmt.Errorf("copy app bundle: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	if err := os.Rename(bundlePath, oldPath); err != nil {
		_ = os.RemoveAll(newPath)
		return err
	}
	if err := os.Rename(newPath, bundlePath); err != nil {
		_ = os.Rename(oldPath, bundlePath)
		_ = os.RemoveAll(newPath)
		return err
	}
	_ = os.RemoveAll(oldPath)
	return nil
}

func swapAppBundleElevatedDarwin(stagedApp, bundlePath, newPath, oldPath string) (bool, error) {
	shellCmd := fmt.Sprintf(
		"rm -rf %s %s && ditto %s %s && mv %s %s && (mv %s %s || (mv %s %s; rm -rf %s; exit 1)) && rm -rf %s",
		shellSingleQuote(newPath), shellSingleQuote(oldPath),
		shellSingleQuote(stagedApp), shellSingleQuote(newPath),
		shellSingleQuote(bundlePath), shellSingleQuote(oldPath),
		shellSingleQuote(newPath), shellSingleQuote(bundlePath),
		shellSingleQuote(oldPath), shellSingleQuote(bundlePath), shellSingleQuote(newPath),
		shellSingleQuote(oldPath),
	)
	return runElevatedDarwin(shellCmd)
}

func replaceBinaryElevatedDarwin(srcPath, dstPath string) (bool, error) {
	tmpDst := fmt.Sprintf("%s.new-%d", dstPath, os.Getpid())
	shellCmd := fmt.Sprintf(
		"cp %s %s && chmod 755 %s && mv -f %s %s",
		shellSingleQuote(srcPath), shellSingleQuote(tmpDst),
		shellSingleQuote(tmpDst),
		shellSingleQuote(tmpDst), shellSingleQuote(dstPath),
	)
	return runElevatedDarwin(shellCmd)
}

func runElevatedDarwin(shellCmd string) (bool, error) {
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(shellCmd)
	script := fmt.Sprintf(`do shell script "%s" with administrator privileges`, escaped)
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "(-128)") || strings.Contains(strings.ToLower(msg), "user canceled") {
			return true, nil
		}
		if msg != "" {
			return false, errors.New(msg)
		}
		return false, err
	}
	return false, nil
}

func isPermissionError(err error) bool {
	if os.IsPermission(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "permission denied") || strings.Contains(msg, "operation not permitted")
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Relaunch starts the updated Kerf app or binary in a fresh process.
func Relaunch(targetPath string) error {
	if targetPath == "" {
		return errors.New("missing relaunch target path")
	}
	if strings.HasSuffix(strings.ToLower(targetPath), ".app") {
		return exec.Command("open", "-n", targetPath).Start()
	}
	cmd := exec.Command(targetPath)
	return cmd.Start()
}

// CleanupStaleFiles is a no-op on macOS.
func CleanupStaleFiles() {}
