//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const macCLITarget = "/usr/local/bin/kerf"

// IsCLIInstalled reports whether `kerf` on PATH (or /usr/local/bin/kerf) points to this app.
func IsCLIInstalled() bool {
	exe, err := currentExecutable()
	if err != nil {
		return false
	}
	return sameExecutablePath(macCLITarget, exe) || lookPathMatchesCurrent(exe)
}

// InstallCLI symlinks /usr/local/bin/kerf to the running app binary.
// If /usr/local/bin is root-owned, macOS prompts for administrator privileges.
func InstallCLI() (CLIInstallResult, error) {
	exe, err := currentExecutable()
	if err != nil {
		return CLIInstallResult{}, err
	}
	if sameExecutablePath(macCLITarget, exe) {
		return CLIInstallResult{Path: macCLITarget}, nil
	}

	if err := tryDirectSymlink(exe, macCLITarget); err == nil {
		return CLIInstallResult{Path: macCLITarget}, nil
	} else if !os.IsPermission(err) {
		return CLIInstallResult{}, err
	}

	shellCmd := fmt.Sprintf("mkdir -p /usr/local/bin && ln -sf %s %s", shellSingleQuote(exe), shellSingleQuote(macCLITarget))
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(shellCmd)
	script := fmt.Sprintf(`do shell script "%s" with administrator privileges`, escaped)

	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "(-128)") || strings.Contains(strings.ToLower(msg), "user canceled") {
			return CLIInstallResult{Canceled: true}, nil
		}
		if msg != "" {
			return CLIInstallResult{}, errors.New(msg)
		}
		return CLIInstallResult{}, err
	}
	return CLIInstallResult{Path: macCLITarget}, nil
}

func tryDirectSymlink(exe, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Symlink(exe, target)
}
