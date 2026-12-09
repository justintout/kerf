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
