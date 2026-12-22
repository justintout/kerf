package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureConfigFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "kerf", "config.toml")

	got, err := EnsureConfigFile(cfgPath)
	if err != nil {
		t.Fatalf("EnsureConfigFile failed: %v", err)
	}
	if got != cfgPath {
		t.Fatalf("expected %q, got %q", cfgPath, got)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("expected created config file: %v", err)
	}
	if !strings.Contains(string(data), "obsidian-ink") {
		t.Fatalf("expected default theme in created config, got %q", string(data))
	}
}

func TestCLIInstallHelpers(t *testing.T) {
	sep := string(os.PathListSeparator)
	dir := filepath.Join(t.TempDir(), "bin")
	if !pathContainsDir("/usr/bin"+sep+dir+sep+"/bin", dir) {
		t.Fatalf("expected pathContainsDir to match %q", dir)
	}
	if pathContainsDir("/usr/bin"+sep+"/bin", dir) {
		t.Fatalf("did not expect pathContainsDir to match missing %q", dir)
	}
	if got := shellSingleQuote("/Applications/My's App/kerf"); got != `'/Applications/My'\''s App/kerf'` {
		t.Fatalf("unexpected shellSingleQuote: %s", got)
	}
	if got := psSingleQuote(`C:\Users\O'Brien\kerf.exe`); got != `'C:\Users\O''Brien\kerf.exe'` {
		t.Fatalf("unexpected psSingleQuote: %s", got)
	}
}

func TestWSLPathTranslation(t *testing.T) {
	if strings.Contains(WSLLauncherScript, "\r") {
		t.Fatalf("WSLLauncherScript must use LF line endings only")
	}

	cases := []struct {
		name      string
		path      string
		distroEnv string
		cwd       string
		want      string
	}{
		{
			name:      "mnt drive path",
			path:      "/mnt/c/Users/justin/plan.md",
			distroEnv: "",
			cwd:       `C:\Users\justin`,
			want:      `C:\Users\justin\plan.md`,
		},
		{
			name:      "mnt drive root",
			path:      "/mnt/d/",
			distroEnv: "",
			cwd:       `C:\`,
			want:      `D:\`,
		},
		{
			name:      "linux path via WSL_DISTRO_NAME",
			path:      "/home/justin/docs/plan.md",
			distroEnv: "Ubuntu",
			cwd:       `C:\Users\justin`,
			want:      `\\wsl.localhost\Ubuntu\home\justin\docs\plan.md`,
		},
		{
			name:      "linux path via wsl.localhost cwd",
			path:      "/tmp/review.json",
			distroEnv: "",
			cwd:       `\\wsl.localhost\Ubuntu-24.04\home\justin\repo`,
			want:      `\\wsl.localhost\Ubuntu-24.04\tmp\review.json`,
		},
		{
			name:      "linux path via legacy wsl$ cwd",
			path:      "/etc/hosts",
			distroEnv: "",
			cwd:       `\\wsl$\Debian\home\justin`,
			want:      `\\wsl.localhost\Debian\etc\hosts`,
		},
		{
			name:      "forward slash UNC",
			path:      "//wsl.localhost/Ubuntu/home/justin/a.md",
			distroEnv: "",
			cwd:       `C:\`,
			want:      `\\wsl.localhost\Ubuntu\home\justin\a.md`,
		},
		{
			name:      "native windows path untouched",
			path:      `C:\Users\justin\README.md`,
			distroEnv: "Ubuntu",
			cwd:       `\\wsl.localhost\Ubuntu\home\justin`,
			want:      `C:\Users\justin\README.md`,
		},
		{
			name:      "relative path untouched",
			path:      "docs/plan.md",
			distroEnv: "Ubuntu",
			cwd:       `\\wsl.localhost\Ubuntu\home\justin`,
			want:      "docs/plan.md",
		},
		{
			name:      "stdin dash untouched",
			path:      "-",
			distroEnv: "Ubuntu",
			cwd:       `\\wsl.localhost\Ubuntu\home\justin`,
			want:      "-",
		},
		{
			name:      "non-WSL slash path untouched when no distro known",
			path:      "/Users/justin/plan.md",
			distroEnv: "",
			cwd:       `C:\Users\justin`,
			want:      "/Users/justin/plan.md",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := translateWSLPath(tc.path, tc.distroEnv, tc.cwd)
			if got != tc.want {
				t.Fatalf("translateWSLPath(%q, %q, %q) = %q, want %q", tc.path, tc.distroEnv, tc.cwd, got, tc.want)
			}
		})
	}
}
