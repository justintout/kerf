package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// CLIInstallResult describes the outcome of installing the `kerf` CLI command.
type CLIInstallResult struct {
	Path          string
	Canceled      bool
	NeedsNewShell bool
	NeedsPathHint bool
}

func currentExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved, nil
	}
	return filepath.Abs(exe)
}

func sameExecutablePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ra, err := filepath.EvalSymlinks(a)
	if err != nil {
		ra = filepath.Clean(a)
	}
	rb, err := filepath.EvalSymlinks(b)
	if err != nil {
		rb = filepath.Clean(b)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ra, rb)
	}
	return ra == rb
}

func pathContainsDir(pathEnv, dir string) bool {
	cleanDir := filepath.Clean(dir)
	for _, entry := range filepath.SplitList(pathEnv) {
		if entry == "" {
			continue
		}
		cleanEntry := filepath.Clean(entry)
		if runtime.GOOS == "windows" {
			if strings.EqualFold(cleanEntry, cleanDir) {
				return true
			}
		} else if cleanEntry == cleanDir {
			return true
		}
	}
	return false
}

func lookPathMatchesCurrent(exe string) bool {
	found, err := exec.LookPath("kerf")
	if err != nil {
		return false
	}
	return sameExecutablePath(found, exe)
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
