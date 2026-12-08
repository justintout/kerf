package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseHexColor(t *testing.T) {
	c, err := ParseHexColor("#ff8800")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.R != 255 || c.G != 136 || c.B != 0 || c.A != 255 {
		t.Fatalf("unexpected color: %+v", c)
	}

	short, err := ParseHexColor("#0f8")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if short.R != 0 || short.G != 255 || short.B != 136 || short.A != 255 {
		t.Fatalf("unexpected short color: %+v", short)
	}

	alpha, err := ParseHexColor("#11223380")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if alpha.A != 0x80 {
		t.Fatalf("expected alpha 0x80, got %x", alpha.A)
	}
}

func TestLoadAndOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	raw := `
theme = "tokyo-night"

[theme_overrides]
accent = "#ff0055"

[typography]
font_size = 17
max_prose_width = 900

[layout]
default_mode = "split"
chrome = "minimal"

[behavior]
reuse_window = true
`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Theme != "tokyo-night" {
		t.Fatalf("expected tokyo-night, got %q", cfg.Theme)
	}
	if cfg.Layout.DefaultMode != ModeSplit || cfg.Layout.Chrome != ChromeMinimal {
		t.Fatalf("unexpected layout: %+v", cfg.Layout)
	}
	if !cfg.Behavior.ReuseWindow {
		t.Fatalf("expected reuse_window=true")
	}
	th := cfg.ActiveTheme()
	if th.Accent.R != 0xff || th.Accent.G != 0x00 || th.Accent.B != 0x55 {
		t.Fatalf("theme override did not apply: %+v", th.Accent)
	}
}

func TestLoadMissingReturnsDefault(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("expected nil error for missing config, got %v", err)
	}
	if cfg.Theme != "obsidian-ink" || cfg.Typography.FontSize != 15 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}
