package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

// ViewMode controls how the active document is displayed.
type ViewMode string

const (
	ModeStyled ViewMode = "styled"
	ModeRaw    ViewMode = "raw"
	ModeSplit  ViewMode = "split"
)

// ChromeMode controls the density of surrounding UI chrome.
type ChromeMode string

const (
	ChromeFull    ChromeMode = "full"
	ChromeMinimal ChromeMode = "minimal"
	ChromeZen     ChromeMode = "zen"
)

// Config holds all customizable settings loaded from config.toml and CLI overrides.
type Config struct {
	Theme          string         `toml:"theme"`
	ThemeOverrides ThemeOverrides `toml:"theme_overrides"`
	Typography     Typography     `toml:"typography"`
	Layout         Layout         `toml:"layout"`
	Behavior       Behavior       `toml:"behavior"`
	Window         Window         `toml:"window"`
	Mermaid        Mermaid        `toml:"mermaid"`
}

// Typography controls fonts, sizing, and prose rhythm.
type Typography struct {
	BodyFont      string  `toml:"body_font"`       // Optional font family name (e.g. "Inter")
	MonoFont      string  `toml:"mono_font"`       // Optional monospace family name (e.g. "Fira Code")
	BodyFontPath  string  `toml:"body_font_path"`  // Optional TTF/OTF/TTC file, directory, or glob (supports ~)
	MonoFontPath  string  `toml:"mono_font_path"`  // Optional monospace TTF/OTF/TTC file, directory, or glob (supports ~)
	FontSize      float32 `toml:"font_size"`       // Base body size in sp (default 15)
	CodeFontSize  float32 `toml:"code_font_size"`  // Monospace size in sp (default 13.5)
	LineHeight    float32 `toml:"line_height"`     // Line height multiplier (default 1.55)
	HeadingScale  float32 `toml:"heading_scale"`   // Scale factor for headings (default 1.0)
	MaxProseWidth int     `toml:"max_prose_width"` // Max readable prose column width in dp (default 820)
}

// Layout controls panels, chrome, and spacing.
type Layout struct {
	DefaultMode    ViewMode   `toml:"default_mode"`    // styled | raw | split
	Chrome         ChromeMode `toml:"chrome"`          // full | minimal | zen
	ShowStatusBar  bool       `toml:"show_status_bar"` // Show bottom 22dp status bar
	ShowLineNums   bool       `toml:"show_line_nums"`  // Show line numbers in raw & code blocks
	ShowOutline    bool       `toml:"show_outline"`    // Open TOC outline drawer by default
	ShowFileDrawer bool       `toml:"show_file_drawer"`
	DrawerWidth    int        `toml:"drawer_width"`  // File drawer width in dp
	OutlineWidth   int        `toml:"outline_width"` // TOC outline width in dp
	ContentPadding int        `toml:"content_padding"`
}

// Behavior controls runtime ergonomics.
type Behavior struct {
	Watch        bool `toml:"watch"`          // Auto-reload open files on change
	ReuseWindow  bool `toml:"reuse_window"`   // Send CLI launches to existing window via IPC
	QuitOnEsc    bool `toml:"quit_on_esc"`    // Allow Esc (when no overlay open) to close window
	VimKeys      bool `toml:"vim_keys"`       // Enable j/k/g/G/d/u navigation
	SyncSplit    bool `toml:"sync_split"`     // Sync scroll position between Styled and Raw in Split mode
	OpenLinksExt bool `toml:"open_links_ext"` // Open http/https links in system browser
}

// Window controls initial window geometry.
type Window struct {
	Width   int  `toml:"width"`
	Height  int  `toml:"height"`
	TopMost bool `toml:"top_most"`
}

// Mermaid controls diagram rendering options.
type Mermaid struct {
	Enabled     bool   `toml:"enabled"`
	ExternalCmd string `toml:"external_cmd"` // Optional fallback e.g. "mmdc" for unsupported diagram types
}

// Default returns the built-in utilitarian default configuration.
func Default() Config {
	return Config{
		Theme: "obsidian-ink",
		Typography: Typography{
			FontSize:      15,
			CodeFontSize:  13.5,
			LineHeight:    1.55,
			HeadingScale:  1.0,
			MaxProseWidth: 820,
		},
		Layout: Layout{
			DefaultMode:    ModeStyled,
			Chrome:         ChromeFull,
			ShowStatusBar:  true,
			ShowLineNums:   true,
			ShowOutline:    false,
			ShowFileDrawer: false,
			DrawerWidth:    220,
			OutlineWidth:   220,
			ContentPadding: 28,
		},
		Behavior: Behavior{
			Watch:        true,
			ReuseWindow:  false,
			QuitOnEsc:    false,
			VimKeys:      true,
			SyncSplit:    true,
			OpenLinksExt: true,
		},
		Window: Window{
			Width:   1020,
			Height:  760,
			TopMost: false,
		},
		Mermaid: Mermaid{
			Enabled: true,
		},
	}
}

// DefaultPath returns the OS-standard config file path for kerf.
func DefaultPath() string {
	if env := os.Getenv("KERF_CONFIG"); env != "" {
		return env
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "kerf", "config.toml")
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		if runtime.GOOS == "linux" {
			return filepath.Join(dir, "kerf", "config.toml")
		}
		return filepath.Join(dir, "kerf", "config.toml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "kerf", "config.toml")
}

// Load reads config from path, merging on top of defaults.
// If path does not exist, Default() is returned with nil error so cold start never fails.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		path = DefaultPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return cfg, err
	}
	cfg.Normalize()
	return cfg, nil
}

// Normalize clamps out-of-range values so invalid user configs stay usable.
func (c *Config) Normalize() {
	if c.Typography.FontSize < 9 {
		c.Typography.FontSize = 9
	} else if c.Typography.FontSize > 48 {
		c.Typography.FontSize = 48
	}
	if c.Typography.CodeFontSize < 8 {
		c.Typography.CodeFontSize = 8
	} else if c.Typography.CodeFontSize > 42 {
		c.Typography.CodeFontSize = 42
	}
	if c.Typography.LineHeight < 1.1 {
		c.Typography.LineHeight = 1.1
	} else if c.Typography.LineHeight > 2.5 {
		c.Typography.LineHeight = 2.5
	}
	if c.Typography.HeadingScale < 0.6 {
		c.Typography.HeadingScale = 0.6
	} else if c.Typography.HeadingScale > 2.0 {
		c.Typography.HeadingScale = 2.0
	}
	if c.Typography.MaxProseWidth < 360 {
		c.Typography.MaxProseWidth = 360
	}
	if c.Layout.DrawerWidth < 140 {
		c.Layout.DrawerWidth = 140
	}
	if c.Layout.OutlineWidth < 140 {
		c.Layout.OutlineWidth = 140
	}
	if c.Layout.ContentPadding < 8 {
		c.Layout.ContentPadding = 8
	}
	if c.Window.Width < 360 {
		c.Window.Width = 360
	}
	if c.Window.Height < 240 {
		c.Window.Height = 240
	}
	switch ViewMode(strings.ToLower(string(c.Layout.DefaultMode))) {
	case ModeStyled, ModeRaw, ModeSplit:
		c.Layout.DefaultMode = ViewMode(strings.ToLower(string(c.Layout.DefaultMode)))
	default:
		c.Layout.DefaultMode = ModeStyled
	}
	switch ChromeMode(strings.ToLower(string(c.Layout.Chrome))) {
	case ChromeFull, ChromeMinimal, ChromeZen:
		c.Layout.Chrome = ChromeMode(strings.ToLower(string(c.Layout.Chrome)))
	default:
		c.Layout.Chrome = ChromeFull
	}
}

// ActiveTheme returns the resolved Theme with user overrides applied.
func (c Config) ActiveTheme() Theme {
	return ResolveTheme(c.Theme, c.ThemeOverrides)
}

// MarshalTOML renders a clean, documented TOML representation of the config.
func (c Config) MarshalTOML() string {
	var buf bytes.Buffer
	buf.WriteString("# kerf configuration (~/.config/kerf/config.toml)\n")
	buf.WriteString("# Built-in themes: obsidian-ink, paper, tokyo-night, catppuccin-mocha, github-light, gruvbox-dark\n\n")
	_ = toml.NewEncoder(&buf).Encode(c)
	return buf.String()
}
