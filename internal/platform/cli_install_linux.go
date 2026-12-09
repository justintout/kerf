//go:build !darwin && !windows

package platform

import (
	"os"
	"path/filepath"
)

func linuxCLIBinDir() (string, error) {
	if dir := os.Getenv("XDG_BIN_HOME"); dir != "" {
		return filepath.Clean(dir), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// IsCLIInstalled reports whether `kerf` on PATH (or ~/.local/bin/kerf) points to this binary.
func IsCLIInstalled() bool {
	exe, err := currentExecutable()
	if err != nil {
		return false
	}
	if lookPathMatchesCurrent(exe) {
		return true
	}
	binDir, err := linuxCLIBinDir()
	if err != nil {
		return false
	}
	return sameExecutablePath(filepath.Join(binDir, "kerf"), exe)
}

// InstallCLI symlinks the running binary into $XDG_BIN_HOME/kerf (default ~/.local/bin/kerf).
func InstallCLI() (CLIInstallResult, error) {
	exe, err := currentExecutable()
	if err != nil {
		return CLIInstallResult{}, err
	}
	binDir, err := linuxCLIBinDir()
	if err != nil {
		return CLIInstallResult{}, err
	}
	target := filepath.Join(binDir, "kerf")
	if !sameExecutablePath(target, exe) {
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			return CLIInstallResult{}, err
		}
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return CLIInstallResult{}, err
		}
		if err := os.Symlink(exe, target); err != nil {
			return CLIInstallResult{}, err
		}
	}
	return CLIInstallResult{
		Path:          target,
		NeedsPathHint: !pathContainsDir(os.Getenv("PATH"), binDir),
	}, nil
}
