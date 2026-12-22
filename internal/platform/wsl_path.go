package platform

import (
	"os"
	"runtime"
	"strings"
)

// WSLLauncherScript is the LF-only POSIX wrapper installed alongside kerf.exe
// and kerf.com on Windows so WSL and Git Bash resolve bare `kerf` directly to
// kerf.com while forwarding WSL_DISTRO_NAME for deterministic path translation.
const WSLLauncherScript = "#!/bin/sh\n" +
	"dir=$(CDPATH= cd -- \"$(dirname -- \"$0\")\" && pwd)\n" +
	"case \":${WSLENV:-}:\" in\n" +
	"  *:WSL_DISTRO_NAME:*|*:WSL_DISTRO_NAME/*:*) ;;\n" +
	"  *) export WSLENV=\"${WSLENV:+$WSLENV:}WSL_DISTRO_NAME\" ;;\n" +
	"esac\n" +
	"exec \"$dir/kerf.com\" \"$@\"\n"

// NormalizePath translates WSL/POSIX paths into Windows paths when running on
// Windows. On other operating systems it returns path unchanged.
func NormalizePath(path string) string {
	if runtime.GOOS != "windows" {
		return path
	}
	cwd, _ := os.Getwd()
	return translateWSLPath(path, os.Getenv("WSL_DISTRO_NAME"), cwd)
}

// ExtractWSLDistro returns the WSL distribution name if path is a WSL UNC path
// (e.g. \\wsl.localhost\Ubuntu\home\me or \\wsl$\Debian\tmp), or "" otherwise.
func ExtractWSLDistro(path string) string {
	norm := strings.ReplaceAll(path, "/", `\`)
	lower := strings.ToLower(norm)
	var rest string
	switch {
	case strings.HasPrefix(lower, `\\wsl.localhost\`):
		rest = norm[len(`\\wsl.localhost\`):]
	case strings.HasPrefix(lower, `\\wsl$\`):
		rest = norm[len(`\\wsl$\`):]
	default:
		return ""
	}
	if idx := strings.IndexByte(rest, '\\'); idx >= 0 {
		return rest[:idx]
	}
	return rest
}

func translateWSLPath(path, distroEnv, cwd string) string {
	if path == "" || path == "-" || !strings.HasPrefix(path, "/") {
		return path
	}
	// Forward-slash UNC path (e.g. //wsl.localhost/Ubuntu/...)
	if strings.HasPrefix(path, "//") {
		return strings.ReplaceAll(path, "/", `\`)
	}
	// WSL Windows drive mount: /mnt/<drive> or /mnt/<drive>/...
	if len(path) >= 6 && strings.HasPrefix(path, "/mnt/") {
		drive := path[5]
		isLetter := (drive >= 'a' && drive <= 'z') || (drive >= 'A' && drive <= 'Z')
		if isLetter && (len(path) == 6 || path[6] == '/') {
			upper := strings.ToUpper(string(drive))
			if len(path) == 6 || len(path) == 7 {
				return upper + `:\`
			}
			return upper + `:` + strings.ReplaceAll(path[6:], "/", `\`)
		}
	}
	// Linux-root POSIX path inside WSL: resolve against distro UNC share.
	distro := strings.TrimSpace(distroEnv)
	if distro == "" {
		distro = ExtractWSLDistro(cwd)
	}
	if distro == "" {
		return path
	}
	return `\\wsl.localhost\` + distro + strings.ReplaceAll(path, "/", `\`)
}
