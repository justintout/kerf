package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/justintout/kerf/internal/config"
)

// Version is set at build time via -ldflags="-X github.com/justintout/kerf/internal/cli.Version=...".
// Releases use monthly CalVer (YYYY.M.N, e.g. 2026.12.1, tagged as v2026.12.1).
var Version = "dev"

// Options holds parsed launch flags and positional inputs.
type Options struct {
	Inputs []string

	Mode               string
	Chrome             string
	Theme              string
	Title              string
	Anchor             string
	Line               int
	Width              int
	Height             int
	ConfigPath         string
	IPCAddr            string
	Watch              OptionalBool
	Follow             OptionalBool
	Review             bool
	ReviewOut          string
	Reuse              OptionalBool
	TopMost            OptionalBool
	Outline            OptionalBool
	Files              OptionalBool
	QuitOnEsc          OptionalBool
	ShowHelp           bool
	ShowHelpJSON       bool
	ShowVersion        bool
	PrintDefaultConfig bool
	PrintSkill         bool
	RunUpdate          bool
	CheckUpdateOnly    bool
}

// OptionalBool tracks whether a boolean CLI flag was explicitly provided.
type OptionalBool struct {
	Set bool
	Val bool
}

// Schema is emitted by --help-json for AI agents and automation tools.
type Schema struct {
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Description string          `json:"description"`
	Usage       string          `json:"usage"`
	Positionals string          `json:"positionals"`
	Flags       []FlagSchema    `json:"flags"`
	Examples    []ExampleSchema `json:"examples"`
}

// FlagSchema documents a single CLI flag in machine-readable form.
type FlagSchema struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Default     string   `json:"default,omitempty"`
	Values      []string `json:"values,omitempty"`
	Description string   `json:"description"`
}

// ExampleSchema pairs an example invocation with its purpose.
type ExampleSchema struct {
	Command string `json:"command"`
	Purpose string `json:"purpose"`
}

// Parse parses argv cleanly without mutating global flag.CommandLine.
func Parse(args []string, errOut io.Writer) (Options, error) {
	var opts Options
	if len(args) == 1 && args[0] == "skill" {
		opts.PrintSkill = true
		return opts, nil
	}
	if len(args) >= 1 && args[0] == "update" {
		ufs := flag.NewFlagSet("kerf update", flag.ContinueOnError)
		if errOut != nil {
			ufs.SetOutput(errOut)
		}
		var showHelp bool
		ufs.BoolVar(&opts.CheckUpdateOnly, "check", false, "Check for a newer release without installing")
		ufs.BoolVar(&showHelp, "help", false, "Show CLI usage")
		ufs.BoolVar(&showHelp, "h", false, "Show CLI usage")
		if err := ufs.Parse(args[1:]); err != nil {
			return opts, err
		}
		if showHelp {
			opts.ShowHelp = true
			return opts, nil
		}
		if ufs.NArg() > 0 {
			return opts, fmt.Errorf("unexpected arguments to update: %s", strings.Join(ufs.Args(), " "))
		}
		opts.RunUpdate = true
		return opts, nil
	}
	fs := flag.NewFlagSet("kerf", flag.ContinueOnError)
	if errOut != nil {
		fs.SetOutput(errOut)
	}

	var (
		watchFlag     bool
		noWatchFlag   bool
		followFlag    bool
		reuseFlag     bool
		newWinFlag    bool
		topMostFlag   bool
		outlineFlag   bool
		filesFlag     bool
		quitOnEscFlag bool
	)

	fs.StringVar(&opts.Mode, "mode", "", "Initial view mode: styled, raw, or split")
	fs.StringVar(&opts.Chrome, "chrome", "", "UI chrome density: full, minimal, or zen")
	fs.StringVar(&opts.Theme, "theme", "", "Theme name ("+strings.Join(config.BuiltinThemeNames, ", ")+")")
	fs.StringVar(&opts.Title, "title", "", "Custom window title (and virtual tab name for stdin)")
	fs.StringVar(&opts.Anchor, "anchor", "", "Jump directly to heading anchor (e.g. #api-design)")
	fs.IntVar(&opts.Line, "line", 0, "Jump directly to 1-based source line number")
	fs.IntVar(&opts.Width, "width", 0, "Initial window width in dp")
	fs.IntVar(&opts.Height, "height", 0, "Initial window height in dp")
	fs.StringVar(&opts.ConfigPath, "config", "", "Path to custom config.toml")
	fs.StringVar(&opts.IPCAddr, "ipc-addr", "", "Override IPC socket/endpoint address for --reuse")
	fs.BoolVar(&watchFlag, "watch", false, "Watch files for live reload on disk changes")
	fs.BoolVar(&noWatchFlag, "no-watch", false, "Disable live reload file watching")
	fs.BoolVar(&followFlag, "follow", false, "Auto-scroll to bottom as stdin streams or watched files grow")
	fs.BoolVar(&opts.Review, "review", false, "Agent human-in-the-loop review mode (Approve / Request Changes + inline block notes -> JSON)")
	fs.StringVar(&opts.ReviewOut, "review-out", "", "Optional file path to write --review JSON output (in addition to stdout)")
	fs.BoolVar(&reuseFlag, "reuse", false, "Open in an existing running kerf window via local IPC (~15ms)")
	fs.BoolVar(&newWinFlag, "new-window", false, "Force opening a fresh independent window")
	fs.BoolVar(&topMostFlag, "topmost", false, "Keep window floating above other windows")
	fs.BoolVar(&outlineFlag, "outline", false, "Open TOC outline panel on launch")
	fs.BoolVar(&filesFlag, "files", false, "Open file drawer panel on launch")
	fs.BoolVar(&quitOnEscFlag, "quit-on-esc", false, "Allow pressing Esc (when no overlay is open) to dismiss window")
	fs.BoolVar(&opts.PrintDefaultConfig, "print-default-config", false, "Print default config.toml to stdout and exit")
	fs.BoolVar(&opts.ShowHelp, "help", false, "Show human-readable CLI usage")
	fs.BoolVar(&opts.ShowHelp, "h", false, "Show human-readable CLI usage")
	fs.BoolVar(&opts.ShowHelpJSON, "help-json", false, "Emit machine-readable CLI schema JSON for AI agents")
	fs.BoolVar(&opts.ShowVersion, "version", false, "Print kerf version and exit")

	if err := fs.Parse(reorderArgs(args, fs)); err != nil {
		return opts, err
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	if visited["watch"] {
		opts.Watch = OptionalBool{Set: true, Val: watchFlag}
	}
	if visited["no-watch"] && noWatchFlag {
		opts.Watch = OptionalBool{Set: true, Val: false}
	}
	if visited["follow"] {
		opts.Follow = OptionalBool{Set: true, Val: followFlag}
	}
	if visited["reuse"] {
		opts.Reuse = OptionalBool{Set: true, Val: reuseFlag}
	}
	if visited["new-window"] && newWinFlag {
		opts.Reuse = OptionalBool{Set: true, Val: false}
	}
	if visited["topmost"] {
		opts.TopMost = OptionalBool{Set: true, Val: topMostFlag}
	}
	if visited["outline"] {
		opts.Outline = OptionalBool{Set: true, Val: outlineFlag}
	}
	if visited["files"] {
		opts.Files = OptionalBool{Set: true, Val: filesFlag}
	}
	if visited["quit-on-esc"] {
		opts.QuitOnEsc = OptionalBool{Set: true, Val: quitOnEscFlag}
	}

	opts.Inputs = fs.Args()

	if opts.Mode != "" {
		switch config.ViewMode(strings.ToLower(opts.Mode)) {
		case config.ModeStyled, config.ModeRaw, config.ModeSplit:
			opts.Mode = strings.ToLower(opts.Mode)
		default:
			return opts, fmt.Errorf("invalid --mode %q (expected styled, raw, or split)", opts.Mode)
		}
	}
	if opts.Chrome != "" {
		switch config.ChromeMode(strings.ToLower(opts.Chrome)) {
		case config.ChromeFull, config.ChromeMinimal, config.ChromeZen:
			opts.Chrome = strings.ToLower(opts.Chrome)
		default:
			return opts, fmt.Errorf("invalid --chrome %q (expected full, minimal, or zen)", opts.Chrome)
		}
	}

	return opts, nil
}

// ApplyToConfig overlays explicit CLI flags onto the loaded TOML configuration.
func (o Options) ApplyToConfig(cfg *config.Config) {
	if o.Mode != "" {
		cfg.Layout.DefaultMode = config.ViewMode(o.Mode)
	}
	if o.Chrome != "" {
		cfg.Layout.Chrome = config.ChromeMode(o.Chrome)
	}
	if o.Theme != "" {
		cfg.Theme = o.Theme
	}
	if o.Width > 0 {
		cfg.Window.Width = o.Width
	}
	if o.Height > 0 {
		cfg.Window.Height = o.Height
	}
	if o.Watch.Set {
		cfg.Behavior.Watch = o.Watch.Val
	}
	if o.Reuse.Set {
		cfg.Behavior.ReuseWindow = o.Reuse.Val
	}
	if o.TopMost.Set {
		cfg.Window.TopMost = o.TopMost.Val
	}
	if o.Outline.Set {
		cfg.Layout.ShowOutline = o.Outline.Val
	}
	if o.Files.Set {
		cfg.Layout.ShowFileDrawer = o.Files.Val
	}
	if o.QuitOnEsc.Set {
		cfg.Behavior.QuitOnEsc = o.QuitOnEsc.Val
	}
	cfg.Normalize()
}

// BuildSchema builds the machine-readable CLI manifest for --help-json.
func BuildSchema() Schema {
	return Schema{
		Name:        "kerf",
		Version:     Version,
		Description: "Instant, GPU-accelerated, OS-agnostic Markdown viewer built in Go (Gio). Designed for humans and AI agents.",
		Usage:       "kerf [flags] [file.md | directory | url | - ...]  |  kerf update [--check]  |  kerf skill",
		Positionals: "Zero or more markdown files, directories (auto-indexed in file drawer), HTTP(S) URLs to markdown files, or '-' to read markdown from stdin.",
		Flags: []FlagSchema{
			{Name: "--mode", Type: "enum", Default: "styled", Values: []string{"styled", "raw", "split"}, Description: "Initial document rendering mode"},
			{Name: "--chrome", Type: "enum", Default: "full", Values: []string{"full", "minimal", "zen"}, Description: "Window chrome density (minimal/zen ideal for agent popups)"},
			{Name: "--theme", Type: "enum", Default: "obsidian-ink", Values: config.BuiltinThemeNames, Description: "Color theme (aliases: dark, light)"},
			{Name: "--title", Type: "string", Description: "Custom window title and stdin tab name"},
			{Name: "--anchor", Type: "string", Description: "Jump immediately to a heading anchor slug (e.g. #benchmarks)"},
			{Name: "--line", Type: "int", Default: "0", Description: "Jump immediately to a 1-based line number"},
			{Name: "--width", Type: "int", Default: "1020", Description: "Initial window width in dp"},
			{Name: "--height", Type: "int", Default: "760", Description: "Initial window height in dp"},
			{Name: "--watch", Type: "bool", Default: "true", Description: "Live-reload open files on disk modifications"},
			{Name: "--no-watch", Type: "bool", Default: "false", Description: "Disable live file watching"},
			{Name: "--follow", Type: "bool", Default: "false", Description: "Auto-scroll to latest block as stdin streams or watched files grow"},
			{Name: "--review", Type: "bool", Default: "false", Description: "Agent review mode: inline block notes + Approve (exit 0) / Request Changes (exit 10) / Dismiss (exit 20) emitting JSON"},
			{Name: "--review-out", Type: "path", Description: "Write --review JSON result to this file in addition to stdout"},
			{Name: "--reuse", Type: "bool", Default: "false", Description: "Reuse an existing kerf window over local IPC (~15ms)"},
			{Name: "--ipc-addr", Type: "string", Default: "auto", Description: "Override IPC socket/endpoint address for --reuse"},
			{Name: "--new-window", Type: "bool", Default: "false", Description: "Force a new independent window even if reuse_window=true in config"},
			{Name: "--topmost", Type: "bool", Default: "false", Description: "Keep window floating always-on-top"},
			{Name: "--outline", Type: "bool", Default: "false", Description: "Open Table of Contents sidebar on launch"},
			{Name: "--files", Type: "bool", Default: "false", Description: "Open file drawer sidebar on launch"},
			{Name: "--quit-on-esc", Type: "bool", Default: "false", Description: "Dismiss window immediately on Escape"},
			{Name: "--config", Type: "path", Default: config.DefaultPath(), Description: "Path to custom TOML configuration file"},
			{Name: "--print-default-config", Type: "bool", Description: "Print default config.toml to stdout and exit"},
			{Name: "--help-json", Type: "bool", Description: "Print this JSON CLI manifest and exit"},
			{Name: "--version", Type: "bool", Description: "Print version and exit"},
		},
		Examples: []ExampleSchema{
			{Command: "kerf README.md", Purpose: "Open a single markdown file instantly"},
			{Command: "kerf https://raw.githubusercontent.com/justintout/kerf/main/README.md", Purpose: "Open a remote markdown file directly from an HTTP(S) URL"},
			{Command: "kerf plan.md spec.md notes.md", Purpose: "Open multiple markdown files as tabs"},
			{Command: "kerf ./docs/", Purpose: "Open a directory with the file drawer populated"},
			{Command: "cat report.md | kerf - --title=\"Test Report\" --chrome=minimal --quit-on-esc", Purpose: "Pop a focused ephemeral report view from stdin"},
			{Command: "llm-stream | kerf - --follow --title=\"Live Stream\"", Purpose: "Stream live Markdown incrementally as tokens arrive with auto-follow"},
			{Command: "kerf plan.md --review --review-out=/tmp/review.json", Purpose: "Human-in-the-loop agent review returning structured JSON decision + inline line-anchored comments"},
			{Command: "kerf plan.md --watch --mode=split --anchor=#architecture", Purpose: "Live-watch a file being edited by an agent in split view"},
			{Command: "kerf summary.md --reuse --topmost --width=760 --height=620", Purpose: "Pop into an existing window in ~15ms or launch a compact floating window"},
			{Command: "kerf update --check", Purpose: "Check GitHub Releases for a newer version of kerf"},
			{Command: "kerf update", Purpose: "Download, verify, and install the latest kerf release from GitHub"},
			{Command: "kerf skill", Purpose: "Print the bundled SKILL.md for coding agents"},
		},
	}
}

// PrintHelp writes concise, scannable CLI documentation to w.
func PrintHelp(w io.Writer) {
	s := BuildSchema()
	fmt.Fprintf(w, "%s %s — %s\n\n", s.Name, s.Version, s.Description)
	fmt.Fprintf(w, "USAGE:\n  %s\n\n", s.Usage)
	fmt.Fprintf(w, "ARGUMENTS:\n  %s\n\n", s.Positionals)
	fmt.Fprintf(w, "FLAGS:\n")
	for _, f := range s.Flags {
		extra := ""
		if len(f.Values) > 0 {
			extra = " [" + strings.Join(f.Values, "|") + "]"
		}
		if f.Default != "" {
			extra += fmt.Sprintf(" (default: %s)", f.Default)
		}
		fmt.Fprintf(w, "  %-22s %s%s\n", f.Name, f.Description, extra)
	}
	fmt.Fprintf(w, "\nEXAMPLES:\n")
	for _, ex := range s.Examples {
		fmt.Fprintf(w, "  %s\n      %s\n", ex.Command, ex.Purpose)
	}
	fmt.Fprintf(w, "\nKEYBINDINGS:\n")
	fmt.Fprintf(w, "  Ctrl/Cmd+K   Command Palette (actions, themes, headings, files)\n")
	fmt.Fprintf(w, "  1 / 2 / 3    Switch Styled / Raw / Split mode (r cycles)\n")
	fmt.Fprintf(w, "  f / o / z    Toggle File Drawer / TOC Outline / Chrome (Full/Minimal/Zen)\n")
	fmt.Fprintf(w, "  / or Ctrl+F  Find in document (n / N next / prev match)\n")
	fmt.Fprintf(w, "  j / k / g /G Scroll down / up / top / bottom (d/u half-page)\n")
	fmt.Fprintf(w, "  t            Open theme picker    +/- / 0  Zoom font size\n")
	fmt.Fprintf(w, "  Ctrl/Cmd+S   Save edits (Shift+S for Save As)\n")
	fmt.Fprintf(w, "  ?            Show keyboard shortcuts\n")
}

// PrintHelpJSON writes the machine-readable CLI schema to w.
func PrintHelpJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(BuildSchema())
}

// reorderArgs lifts flags that appear after positional arguments so both
// `kerf --review file.md` and `kerf file.md --review` work identically.
// Anything after `--` is kept strictly positional.
func reorderArgs(args []string, fs *flag.FlagSet) []string {
	type boolFlagger interface{ IsBoolFlag() bool }
	isBoolFlag := func(name string) bool {
		f := fs.Lookup(name)
		if f == nil {
			return false
		}
		bf, ok := f.Value.(boolFlagger)
		return ok && bf.IsBoolFlag()
	}

	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			if !strings.Contains(a, "=") {
				name := strings.TrimLeft(a, "-")
				if !isBoolFlag(name) && i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}
