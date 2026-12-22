//go:build windows

package platform

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func windowsCLIDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(base, "Programs", "kerf"), nil
}

// IsCLIInstalled reports whether kerf's Windows CLI binaries (kerf.exe,
// kerf.com, and the extensionless WSL launcher) are installed and on PATH.
func IsCLIInstalled() bool {
	dir, err := windowsCLIDir()
	if err != nil {
		return false
	}
	for _, name := range []string{"kerf.exe", "kerf.com", "kerf"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	userPath, _ := readUserEnvPath()
	return pathContainsDir(userPath, dir) || pathContainsDir(os.Getenv("PATH"), dir)
}

// InstallCLI installs kerf.exe (GUI), kerf.com (console CLI), and the
// extensionless POSIX `kerf` launcher (for WSL / Git Bash) into
// %LOCALAPPDATA%\Programs\kerf, adds that folder to the current user's PATH,
// and creates a Start Menu shortcut without requiring administrator privileges.
func InstallCLI() (CLIInstallResult, error) {
	exe, err := currentExecutable()
	if err != nil {
		return CLIInstallResult{}, err
	}
	srcDir := filepath.Dir(exe)
	srcExe := filepath.Join(srcDir, "kerf.exe")
	srcCom := filepath.Join(srcDir, "kerf.com")
	if _, err := os.Stat(srcExe); err != nil {
		return CLIInstallResult{}, fmt.Errorf("kerf.exe not found in %s: %w", srcDir, err)
	}
	if _, err := os.Stat(srcCom); err != nil {
		return CLIInstallResult{}, fmt.Errorf("kerf.com not found in %s: %w", srcDir, err)
	}

	dir, err := windowsCLIDir()
	if err != nil {
		return CLIInstallResult{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CLIInstallResult{}, err
	}

	targetExe := filepath.Join(dir, "kerf.exe")
	if !sameExecutablePath(srcExe, targetExe) {
		if err := copyFileAtomic(srcExe, targetExe); err != nil {
			return CLIInstallResult{}, err
		}
	}
	targetCom := filepath.Join(dir, "kerf.com")
	if !sameExecutablePath(srcCom, targetCom) {
		if err := copyFileAtomic(srcCom, targetCom); err != nil {
			return CLIInstallResult{}, err
		}
	}
	targetShim := filepath.Join(dir, "kerf")
	if err := writeFileAtomic(targetShim, []byte(WSLLauncherScript), 0o755); err != nil {
		return CLIInstallResult{}, err
	}

	addedPath, err := ensureUserEnvPath(dir)
	if err != nil {
		return CLIInstallResult{}, err
	}
	if addedPath {
		broadcastEnvChange()
	}
	// Best-effort Start Menu shortcut targeting the GUI binary so no console flashes.
	_ = createStartMenuShortcut(targetExe)
	return CLIInstallResult{
		Path:          targetCom,
		NeedsNewShell: addedPath,
	}, nil
}

func createStartMenuShortcut(target string) error {
	script := fmt.Sprintf(
		`$ws = New-Object -ComObject WScript.Shell; `+
			`$lnk = Join-Path ([Environment]::GetFolderPath('Programs')) 'Kerf.lnk'; `+
			`$sc = $ws.CreateShortcut($lnk); `+
			`$sc.TargetPath = %s; `+
			`$sc.WorkingDirectory = $env:USERPROFILE; `+
			`$sc.IconLocation = %s; `+
			`$sc.Description = 'Fast native GPU Markdown viewer'; `+
			`$sc.Save()`,
		psSingleQuote(target),
		psSingleQuote(target+",0"),
	)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), "kerf-install-*.exe")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), "kerf-install-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func readUserEnvPath() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	val, _, err := k.GetStringValue("Path")
	if err == registry.ErrNotExist {
		return "", nil
	}
	return val, err
}

func ensureUserEnvPath(dir string) (bool, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()

	cur, valType, err := k.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return false, err
	}
	if pathContainsDir(cur, dir) {
		return false, nil
	}

	next := dir
	if trimmed := strings.TrimRight(cur, ";"); trimmed != "" {
		next = trimmed + ";" + dir
	}
	if valType == registry.EXPAND_SZ {
		return true, k.SetExpandStringValue("Path", next)
	}
	return true, k.SetStringValue("Path", next)
}

func broadcastEnvChange() {
	user32 := windows.NewLazySystemDLL("user32.dll")
	proc := user32.NewProc("SendMessageTimeoutW")
	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001A
		smtoAbortIfHung = 0x0002
	)
	var result uintptr
	_, _, _ = proc.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		1000,
		uintptr(unsafe.Pointer(&result)),
	)
}
