package config

import (
	"image/color"
	"math"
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

func TestBuiltinThemesWCAGAA(t *testing.T) {
	relLum := func(c color.NRGBA) float64 {
		lin := func(v uint8) float64 {
			x := float64(v) / 255.0
			if x <= 0.03928 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	}
	contrast := func(a, b color.NRGBA) float64 {
		l1, l2 := relLum(a), relLum(b)
		if l1 < l2 {
			l1, l2 = l2, l1
		}
		return (l1 + 0.05) / (l2 + 0.05)
	}
	blend := func(fg, bg color.NRGBA, alpha uint8) color.NRGBA {
		a := float64(alpha) / 255.0
		return color.NRGBA{
			R: uint8(math.Round(float64(fg.R)*a + float64(bg.R)*(1-a))),
			G: uint8(math.Round(float64(fg.G)*a + float64(bg.G)*(1-a))),
			B: uint8(math.Round(float64(fg.B)*a + float64(bg.B)*(1-a))),
			A: 0xff,
		}
	}

	for _, name := range BuiltinThemeNames {
		th, ok := BuiltinTheme(name)
		if !ok {
			t.Fatalf("missing builtin theme %q", name)
		}
		tonalBg := blend(th.Accent, th.BgSubtle, 46)
		pairs := []struct {
			label string
			fg    color.NRGBA
			bg    color.NRGBA
		}{
			{"Fg/Bg", th.Fg, th.Bg},
			{"FgHeading/Bg", th.FgHeading, th.Bg},
			{"FgMuted/Bg", th.FgMuted, th.Bg},
			{"FgMuted/BgElevated", th.FgMuted, th.BgElevated},
			{"Accent/Bg", th.Accent, th.Bg},
			{"AccentFg/Accent", th.AccentFg, th.Accent},
			{"FgHeading/TonalPill", th.FgHeading, tonalBg},
		}
		for _, p := range pairs {
			if ratio := contrast(p.fg, p.bg); ratio < 4.5 {
				t.Errorf("theme %q pair %s contrast %.2f < 4.50 (WCAG AA)", name, p.label, ratio)
			}
		}
	}
}
