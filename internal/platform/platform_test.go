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
