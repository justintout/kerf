package config

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
)

// Theme defines every color token used across the UI, markdown renderer,
// syntax highlighter, and native Mermaid renderer.
type Theme struct {
	Name   string
	IsDark bool

	// Core surfaces
	Bg         color.NRGBA // Main document background
	BgElevated color.NRGBA // Chrome bars, panels, drawers
	BgSubtle   color.NRGBA // Code blocks, table zebra rows, pills
	BgHover    color.NRGBA // Hover highlight for buttons/rows
	BgSelected color.NRGBA // Active tab, selected drawer item, search match
	Border     color.NRGBA // Hairline dividers and frames

	// Typography
	Fg       color.NRGBA // Primary prose text
	FgMuted  color.NRGBA // Metadata, line numbers, secondary labels
	FgHeading color.NRGBA // Heading text
	Accent   color.NRGBA // Primary brand/link/active accent
	AccentFg color.NRGBA // Text rendered on top of Accent

	// Semantic / Alerts / Status
	Info    color.NRGBA
	Tip     color.NRGBA
	Note    color.NRGBA
	Warning color.NRGBA
	Caution color.NRGBA

	// Syntax highlighting palette
	SynKeyword  color.NRGBA
	SynString   color.NRGBA
	SynComment  color.NRGBA
	SynNumber   color.NRGBA
	SynFunction color.NRGBA
	SynType     color.NRGBA
	SynOperator color.NRGBA
	SynTag      color.NRGBA
	SynAttr     color.NRGBA
}

// ThemeOverrides allows users to override any theme token with hex strings in config.toml.
type ThemeOverrides struct {
	Bg          string `toml:"bg"`
	BgElevated  string `toml:"bg_elevated"`
	BgSubtle    string `toml:"bg_subtle"`
	BgHover     string `toml:"bg_hover"`
	BgSelected  string `toml:"bg_selected"`
	Border      string `toml:"border"`
	Fg          string `toml:"fg"`
	FgMuted     string `toml:"fg_muted"`
	FgHeading   string `toml:"fg_heading"`
	Accent      string `toml:"accent"`
	AccentFg    string `toml:"accent_fg"`
	Info        string `toml:"info"`
	Tip         string `toml:"tip"`
	Note        string `toml:"note"`
	Warning     string `toml:"warning"`
	Caution     string `toml:"caution"`
	SynKeyword  string `toml:"syn_keyword"`
	SynString   string `toml:"syn_string"`
	SynComment  string `toml:"syn_comment"`
	SynNumber   string `toml:"syn_number"`
	SynFunction string `toml:"syn_function"`
	SynType     string `toml:"syn_type"`
	SynOperator string `toml:"syn_operator"`
	SynTag      string `toml:"syn_tag"`
	SynAttr     string `toml:"syn_attr"`
}

// BuiltinThemeNames lists all built-in theme names in deterministic order.
var BuiltinThemeNames = []string{
	"obsidian-ink",
	"paper",
	"tokyo-night",
	"catppuccin-mocha",
	"github-light",
	"gruvbox-dark",
}

// BuiltinTheme returns a built-in theme by name (case-insensitive).
// Aliases "dark" -> "obsidian-ink" and "light" -> "paper" are supported.
func BuiltinTheme(name string) (Theme, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "dark", "obsidian-ink":
		return themeObsidianInk(), true
	case "light", "paper":
		return themePaper(), true
	case "tokyo-night", "tokyonight":
		return themeTokyoNight(), true
	case "catppuccin-mocha", "catppuccin":
		return themeCatppuccinMocha(), true
	case "github-light", "github":
		return themeGitHubLight(), true
	case "gruvbox-dark", "gruvbox":
		return themeGruvboxDark(), true
	default:
		return themeObsidianInk(), false
	}
}

// ResolveTheme resolves the active theme with optional hex overrides applied.
func ResolveTheme(name string, overrides ThemeOverrides) Theme {
	t, _ := BuiltinTheme(name)
	applyHex(&t.Bg, overrides.Bg)
	applyHex(&t.BgElevated, overrides.BgElevated)
	applyHex(&t.BgSubtle, overrides.BgSubtle)
	applyHex(&t.BgHover, overrides.BgHover)
	applyHex(&t.BgSelected, overrides.BgSelected)
	applyHex(&t.Border, overrides.Border)
	applyHex(&t.Fg, overrides.Fg)
	applyHex(&t.FgMuted, overrides.FgMuted)
	applyHex(&t.FgHeading, overrides.FgHeading)
	applyHex(&t.Accent, overrides.Accent)
	applyHex(&t.AccentFg, overrides.AccentFg)
	applyHex(&t.Info, overrides.Info)
	applyHex(&t.Tip, overrides.Tip)
	applyHex(&t.Note, overrides.Note)
	applyHex(&t.Warning, overrides.Warning)
	applyHex(&t.Caution, overrides.Caution)
	applyHex(&t.SynKeyword, overrides.SynKeyword)
	applyHex(&t.SynString, overrides.SynString)
	applyHex(&t.SynComment, overrides.SynComment)
	applyHex(&t.SynNumber, overrides.SynNumber)
	applyHex(&t.SynFunction, overrides.SynFunction)
	applyHex(&t.SynType, overrides.SynType)
	applyHex(&t.SynOperator, overrides.SynOperator)
	applyHex(&t.SynTag, overrides.SynTag)
	applyHex(&t.SynAttr, overrides.SynAttr)
	return t
}

func applyHex(dst *color.NRGBA, hex string) {
	if hex == "" {
		return
	}
	if c, err := ParseHexColor(hex); err == nil {
		*dst = c
	}
}

// ParseHexColor parses #RGB, #RRGGBB, or #RRGGBBAA into color.NRGBA.
func ParseHexColor(s string) (color.NRGBA, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 3:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2], 'F', 'F'})
	case 6:
		s += "FF"
	case 8:
	default:
		return color.NRGBA{}, fmt.Errorf("invalid hex color %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return color.NRGBA{
		R: uint8(v >> 24),
		G: uint8(v >> 16),
		B: uint8(v >> 8),
		A: uint8(v),
	}, nil
}

// WithAlpha returns a copy of c with a replaced alpha channel.
func WithAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

func rgb(r, g, b uint8) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: 0xFF}
}

func themeObsidianInk() Theme {
	return Theme{
		Name:        "obsidian-ink",
		IsDark:      true,
		Bg:          rgb(16, 18, 22),
		BgElevated:  rgb(22, 25, 31),
		BgSubtle:    rgb(27, 31, 39),
		BgHover:     rgb(36, 41, 52),
		BgSelected:  rgb(42, 54, 76),
		Border:      rgb(46, 52, 64),
		Fg:          rgb(226, 232, 240),
		FgMuted:     rgb(138, 148, 166),
		FgHeading:   rgb(248, 250, 252),
		Accent:      rgb(96, 165, 250),
		AccentFg:    rgb(15, 23, 42),
		Info:        rgb(56, 189, 248),
		Tip:         rgb(52, 211, 153),
		Note:        rgb(167, 139, 250),
		Warning:     rgb(251, 191, 36),
		Caution:     rgb(248, 113, 113),
		SynKeyword:  rgb(192, 132, 252),
		SynString:   rgb(134, 239, 172),
		SynComment:  rgb(113, 124, 142),
		SynNumber:   rgb(251, 191, 36),
		SynFunction: rgb(96, 165, 250),
		SynType:     rgb(45, 212, 191),
		SynOperator: rgb(148, 163, 184),
		SynTag:      rgb(248, 113, 113),
		SynAttr:     rgb(253, 186, 116),
	}
}

func themePaper() Theme {
	return Theme{
		Name:        "paper",
		IsDark:      false,
		Bg:          rgb(250, 249, 246),
		BgElevated:  rgb(243, 241, 236),
		BgSubtle:    rgb(236, 233, 226),
		BgHover:     rgb(226, 222, 213),
		BgSelected:  rgb(214, 226, 245),
		Border:      rgb(214, 210, 200),
		Fg:          rgb(28, 30, 34),
		FgMuted:     rgb(107, 112, 122),
		FgHeading:   rgb(15, 17, 21),
		Accent:      rgb(37, 99, 235),
		AccentFg:    rgb(255, 255, 255),
		Info:        rgb(2, 132, 199),
		Tip:         rgb(5, 150, 105),
		Note:        rgb(124, 58, 237),
		Warning:     rgb(217, 119, 6),
		Caution:     rgb(220, 38, 38),
		SynKeyword:  rgb(147, 51, 234),
		SynString:   rgb(21, 128, 61),
		SynComment:  rgb(120, 125, 135),
		SynNumber:   rgb(180, 83, 9),
		SynFunction: rgb(29, 78, 216),
		SynType:     rgb(15, 118, 110),
		SynOperator: rgb(71, 85, 105),
		SynTag:      rgb(185, 28, 28),
		SynAttr:     rgb(194, 65, 12),
	}
}

func themeTokyoNight() Theme {
	return Theme{
		Name:        "tokyo-night",
		IsDark:      true,
		Bg:          rgb(26, 27, 38),
		BgElevated:  rgb(31, 35, 53),
		BgSubtle:    rgb(36, 40, 59),
		BgHover:     rgb(47, 53, 77),
		BgSelected:  rgb(51, 70, 124),
		Border:      rgb(59, 66, 97),
		Fg:          rgb(192, 202, 245),
		FgMuted:     rgb(120, 132, 172),
		FgHeading:   rgb(224, 232, 255),
		Accent:      rgb(122, 162, 247),
		AccentFg:    rgb(21, 22, 30),
		Info:        rgb(125, 207, 255),
		Tip:         rgb(158, 206, 106),
		Note:        rgb(187, 154, 247),
		Warning:     rgb(224, 175, 104),
		Caution:     rgb(247, 118, 142),
		SynKeyword:  rgb(187, 154, 247),
		SynString:   rgb(158, 206, 106),
		SynComment:  rgb(86, 95, 137),
		SynNumber:   rgb(255, 158, 100),
		SynFunction: rgb(122, 162, 247),
		SynType:     rgb(42, 195, 222),
		SynOperator: rgb(137, 221, 255),
		SynTag:      rgb(247, 118, 142),
		SynAttr:     rgb(224, 175, 104),
	}
}

func themeCatppuccinMocha() Theme {
	return Theme{
		Name:        "catppuccin-mocha",
		IsDark:      true,
		Bg:          rgb(30, 30, 46),
		BgElevated:  rgb(24, 24, 37),
		BgSubtle:    rgb(49, 50, 68),
		BgHover:     rgb(69, 71, 90),
		BgSelected:  rgb(88, 91, 112),
		Border:      rgb(69, 71, 90),
		Fg:          rgb(205, 214, 244),
		FgMuted:     rgb(147, 153, 178),
		FgHeading:   rgb(245, 224, 220),
		Accent:      rgb(137, 180, 250),
		AccentFg:    rgb(17, 17, 27),
		Info:        rgb(137, 220, 235),
		Tip:         rgb(166, 227, 161),
		Note:        rgb(203, 166, 247),
		Warning:     rgb(249, 226, 175),
		Caution:     rgb(243, 139, 168),
		SynKeyword:  rgb(203, 166, 247),
		SynString:   rgb(166, 227, 161),
		SynComment:  rgb(108, 112, 134),
		SynNumber:   rgb(250, 179, 135),
		SynFunction: rgb(137, 180, 250),
		SynType:     rgb(249, 226, 175),
		SynOperator: rgb(137, 220, 235),
		SynTag:      rgb(243, 139, 168),
		SynAttr:     rgb(245, 194, 231),
	}
}

func themeGitHubLight() Theme {
	return Theme{
		Name:        "github-light",
		IsDark:      false,
		Bg:          rgb(255, 255, 255),
		BgElevated:  rgb(246, 248, 250),
		BgSubtle:    rgb(240, 243, 246),
		BgHover:     rgb(234, 238, 242),
		BgSelected:  rgb(221, 244, 255),
		Border:      rgb(208, 215, 222),
		Fg:          rgb(31, 35, 40),
		FgMuted:     rgb(101, 109, 118),
		FgHeading:   rgb(13, 17, 23),
		Accent:      rgb(9, 105, 218),
		AccentFg:    rgb(255, 255, 255),
		Info:        rgb(9, 105, 218),
		Tip:         rgb(26, 127, 55),
		Note:        rgb(130, 80, 223),
		Warning:     rgb(154, 103, 0),
		Caution:     rgb(207, 34, 46),
		SynKeyword:  rgb(207, 34, 46),
		SynString:   rgb(10, 48, 105),
		SynComment:  rgb(110, 119, 129),
		SynNumber:   rgb(5, 80, 174),
		SynFunction: rgb(130, 80, 223),
		SynType:     rgb(149, 56, 0),
		SynOperator: rgb(36, 41, 47),
		SynTag:      rgb(17, 99, 41),
		SynAttr:     rgb(5, 80, 174),
	}
}

func themeGruvboxDark() Theme {
	return Theme{
		Name:        "gruvbox-dark",
		IsDark:      true,
		Bg:          rgb(40, 40, 40),
		BgElevated:  rgb(50, 48, 47),
		BgSubtle:    rgb(60, 56, 54),
		BgHover:     rgb(80, 73, 69),
		BgSelected:  rgb(102, 92, 84),
		Border:      rgb(80, 73, 69),
		Fg:          rgb(235, 219, 178),
		FgMuted:     rgb(168, 153, 132),
		FgHeading:   rgb(251, 241, 199),
		Accent:      rgb(250, 189, 47),
		AccentFg:    rgb(40, 40, 40),
		Info:        rgb(131, 165, 152),
		Tip:         rgb(184, 187, 38),
		Note:        rgb(211, 134, 155),
		Warning:     rgb(250, 189, 47),
		Caution:     rgb(251, 73, 52),
		SynKeyword:  rgb(251, 73, 52),
		SynString:   rgb(184, 187, 38),
		SynComment:  rgb(146, 131, 116),
		SynNumber:   rgb(211, 134, 155),
		SynFunction: rgb(142, 192, 124),
		SynType:     rgb(250, 189, 47),
		SynOperator: rgb(254, 128, 25),
		SynTag:      rgb(131, 165, 152),
		SynAttr:     rgb(250, 189, 47),
	}
}
