# kerf

**Fast, GPU-accelerated, OS-agnostic Markdown viewer and live editor built in Go ([Gio](https://gioui.org)).**

Designed for humans and AI agents: renders GitHub Flavored Markdown, syntax-highlighted code, local images, and 9 native GPU Mermaid diagram types without Electron or a WebView. Switch cleanly between **Styled**, **Raw**, and **Split** views, edit and save in place, stream piped stdin live, or run human-in-the-loop `--review` gates that return structured JSON.

- Interactive workbench & docs: [kerf.justintout.com](https://kerf.justintout.com)
- Downloads (signed & notarized macOS Universal DMG, Windows ZIPs, Linux tarballs): [GitHub Releases](https://github.com/justintout/kerf/releases/latest)
- Mermaid showcase: [docs/mermaid-gallery.md](docs/mermaid-gallery.md)

---

## Install

Download the latest release for your OS from [GitHub Releases](https://github.com/justintout/kerf/releases/latest):

- **macOS (Universal arm64 + x86_64)**: Open `Kerf.dmg`, drag `Kerf.app` to `Applications`, then choose **Kerf -> Install CLI Command…** inside the app to link `kerf` on `PATH`. Signed with Developer ID and notarized by Apple.
- **Windows (amd64 & arm64)**: Extract the ZIP, launch `kerf.exe`, and choose **Menu -> Install CLI Command…** to install into `%LOCALAPPDATA%\Programs\kerf`, add it to user `PATH`, and create a Start Menu shortcut (no admin required).
- **Linux (Wayland + X11, or Wayland-only)**: Extract the tarball, launch `kerf`, and choose **Menu -> Install CLI Command…** to link `~/.local/bin/kerf`.

---

## Highlights

- **Native GPU pipeline (~150ms cold start)**: Immediate-mode Gio rendering (Metal on macOS, Win32/D3D on Windows, Wayland/Vulkan/GLES on Linux). Embedded Go fonts skip the ~200ms+ OS font-directory scan, virtualized block layout keeps 500 KB+ files fast, and Chroma highlighting + image decoding run asynchronously off Frame 1.
- **Warm `~15ms` reuse (`--reuse`)**: Opens an independent window by default, or sends files to an existing window over a Unix socket (macOS/Linux) or authenticated loopback IPC (Windows, ~2ms socket round-trip) when `--reuse` or `behavior.reuse_window = true` is set.
- **Live Markdown & `config.toml` editing**: Edit directly in **Raw** or **Split** mode with atomic Save (`Ctrl/Cmd+S`) and Save As (`Ctrl/Cmd+Shift+S`). Press `Ctrl/Cmd+,` to edit `config.toml` natively in a tab with live hot-reload on save and inline TOML error reporting.
- **9 native pure-Go Mermaid diagram types**: Stdlib-only parser, layout engine, and GPU vector renderer for `flowchart` (subgraphs and `[(DB)]` cylinders), `sequenceDiagram` (`alt`/`opt`/`loop`/`par`, `Note`, self-loops), `stateDiagram-v2`, `pie`, `erDiagram` (PK/FK/UK cards and crow's-foot cardinality), `classDiagram`, `gantt`, `timeline`, and `gitGraph`.
- **Full GFM + interactive checkboxes + local images**: Headings, tables, GitHub alerts, clickable task checkboxes that surgically flip `[ ]` ↔ `[x]` on disk, Chroma 250+ language highlighting with Copy, PNG/JPEG/GIF/WebP images, and local/web link handling.
- **Agent-first CLI, live streaming & `--review` gates**: Pipe stdin directly (`cat report.md | kerf -`), stream growing output before EOF (`--follow`), pop human-in-the-loop reviews with line-anchored block notes returning JSON and deterministic exit codes (`0` approved, `10` changes requested, `20` dismissed), and export the bundled agent skill via `kerf skill`.
- **Accessible by default**: All 6 built-in themes (`obsidian-ink`, `paper`, `tokyo-night`, `catppuccin-mocha`, `github-light`, `gruvbox-dark`) pass WCAG 2.1 AA contrast (`>= 4.5:1`), interactive controls publish native OS accessibility semantics (VoiceOver, Windows UIA, Linux AT-SPI), and every menu, overlay, and tab is keyboard-navigable.

---

## Agent & CLI Usage

Flags can appear anywhere on the command line (before or after filenames).

```bash
# Single file, multiple tabs, or a directory (opens file drawer)
kerf README.md
kerf plan.md spec.md notes.md
kerf ./docs/

# Pipe ephemeral Markdown from stdin (or stream live before EOF)
cat report.md | kerf - --title="Build Report" --chrome=minimal --quit-on-esc
llm-stream | kerf - --follow --title="Live Output"

# Human-in-the-loop agent review (exits 0 approved, 10 changes_requested, 20 dismissed)
kerf plan.md --review --review-out review.json

# Watch a file in Split mode and jump straight to a heading
kerf plan.md --watch --mode=split --anchor=#architecture

# Reuse an existing window (~15ms), or launch a compact floating popup
kerf summary.md --reuse --topmost --width=760 --height=620

# Machine-readable CLI manifest & bundled coding-agent skill
kerf --help-json
kerf skill > ~/.claude/skills/kerf/SKILL.md

# Generate starter config.toml
kerf --print-default-config > ~/.config/kerf/config.toml
```

### Flags Reference

| Flag | Values / Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `--mode` | `styled \| raw \| split` | `styled` | Initial view mode |
| `--chrome` | `full \| minimal \| zen` | `full` | UI chrome density |
| `--theme` | 6 built-in themes (`dark` / `light` aliases) | `obsidian-ink` | Color theme |
| `--title` | `string` | filename | Custom window title & stdin tab name |
| `--anchor` | `string` | — | Jump to heading anchor slug (e.g. `#api`) |
| `--line` | `int` | `0` | Jump to 1-based line number |
| `--width` / `--height` | `int` | `1020` / `760` | Initial window geometry in dp |
| `--watch` / `--no-watch` | `bool` | `true` | Live reload open files on disk change |
| `--follow` | `bool` | `false` | Auto-scroll as stdin streams or files grow |
| `--review` | `bool` | `false` | Human-in-the-loop review with inline block notes -> JSON |
| `--review-out` | `path` | — | Write `--review` JSON to a file in addition to stdout |
| `--reuse` / `--new-window` | `bool` | `false` | Open in existing instance via local IPC (~15ms) |
| `--ipc-addr` | `string` | auto | Override IPC socket/endpoint address for `--reuse` |
| `--topmost` | `bool` | `false` | Float window always-on-top |
| `--outline` / `--files` | `bool` | `false` | Open TOC outline / file drawer on launch |
| `--quit-on-esc` | `bool` | `false` | Dismiss window immediately on `Esc` |
| `--config` | `path` | OS config dir | Custom `config.toml` path |
| `--help-json` | `bool` | — | Emit JSON flag schema for coding agents |
| `--print-default-config` | `bool` | — | Print default TOML configuration and exit |
| `--version` | `bool` | — | Print version and exit |

Subcommand: `kerf skill` prints the embedded [skills/kerf/SKILL.md](skills/kerf/SKILL.md) for coding agents.

---

## Keybindings

| Key | Action |
| :--- | :--- |
| `Ctrl/Cmd+O` / `Ctrl/Cmd+Shift+O` | Open Markdown file(s) / Open folder |
| `Ctrl/Cmd+S` / `Ctrl/Cmd+Shift+S` | Save edits / Save As (Raw & Split views) |
| `Ctrl/Cmd+,` | Edit `config.toml` directly in kerf (hot-reloads on save) |
| `Ctrl/Cmd+K` or `Ctrl/Cmd+P` | Command Palette (actions, themes, headings, files) |
| `1` / `2` / `3` (`r` cycles) | Switch **Styled** / **Raw** / **Split** view |
| `Ctrl/Cmd+Shift+[` / `]` or `Ctrl+Tab` | Previous / next open tab |
| `f` or `Ctrl/Cmd+B` / `o` / `z` | Toggle File Drawer / TOC Outline / Chrome (`Full` → `Minimal` → `Zen`) |
| `/` or `Ctrl/Cmd+F` | In-document search (`n` / `N` step matches, `Esc` close) |
| `j` / `k` / `d` / `u` / `g` / `G` | Scroll down / up / half-page / top / bottom |
| `t` | Open Theme Picker popover (arrow keys + Enter) |
| `+` / `-` / `0` | Zoom font size in / out / reset |
| `Ctrl/Cmd+A` / `Ctrl/Cmd+C` | Select all / copy text (Styled view) |
| `L` | Toggle live follow auto-scroll |
| `R` or `Ctrl/Cmd+R` | Reload active document |
| `Ctrl/Cmd+W` | Close active tab (or window if last tab) |
| `q` (or `Esc` with `--quit-on-esc`) | Dismiss window |
| `?` | Show or hide keyboard shortcuts modal |

---

## Customization (`config.toml`)

Press `Ctrl/Cmd+,` inside kerf to create and edit `config.toml` with live reload, or edit it directly at:

- **Linux**: `$XDG_CONFIG_HOME/kerf/config.toml` or `~/.config/kerf/config.toml`
- **macOS**: `~/Library/Application Support/kerf/config.toml`
- **Windows**: `%APPDATA%\kerf\config.toml`

Override the path with `--config` or `KERF_CONFIG`.

```toml
theme = "tokyo-night"

[theme_overrides]
accent = "#7aa2f7"
bg = "#161822"

[typography]
# body_font = "Inter"
# mono_font = "Fira Code"
# Or point directly at a .ttf/.otf/.ttc file, directory, or glob (supports ~):
# body_font_path = "~/Fonts/Inter/"
# mono_font_path = "~/Fonts/FiraCode-*.ttf"
font_size = 15
code_font_size = 13.5
line_height = 1.55
heading_scale = 1.0
max_prose_width = 820

[layout]
default_mode = "styled"
chrome = "full"
show_status_bar = true
show_line_nums = true

[behavior]
watch = true
reuse_window = false
quit_on_esc = false
vim_keys = true
sync_split = true
open_links_ext = true
```

---

## Building & Testing from Source

### Linux (Wayland + X11)
Install Gio's C development headers once:
```bash
# Debian / Ubuntu
sudo apt install gcc pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
  libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev \
  libxcursor-dev libvulkan-dev

# Fedora
sudo dnf install gcc pkg-config wayland-devel libX11-devel \
  libxkbcommon-x11-devel mesa-libGLES-devel mesa-libEGL-devel \
  libXcursor-devel vulkan-headers
```
Then build:
```bash
make build           # Wayland + X11
make build-wayland   # Pure Wayland-only (-tags nox11)
```
Install `packaging/linux/kerf.desktop` into `~/.local/share/applications/` for desktop file associations.

### macOS
```bash
make build-macos
```
Produces `dist/Kerf.app` with `packaging/macos/Info.plist` for native Cocoa menus, `.md` file associations, and zero-bounce launch.

### Windows (Pure Go, Zero CGO)
Builds natively on Windows or cross-compiles from Linux/macOS:
```bash
make build-windows
# Or on Windows PowerShell (embeds app icon):
.\packaging\windows\build-win.ps1
```

### Tests & Performance Budgets
```bash
make test           # Core unit tests (pure Go, no graphics headers needed)
make test-ui        # Headless UI usability, truncation, keyboard & pointer tests
make test-all       # Core + UI usability suites
make bench          # Parse, Mermaid layout, and Chroma microbenchmarks
make perf-headless  # CI performance budget gate (parse, Mermaid, embedded fonts)
make perf           # Full desktop budget check (binary size, Frame 1 cold start, --reuse IPC)
```

---

## Architecture

```text
cmd/kerf/           Thin entrypoint (CLI, stdin, IPC handoff, main-goroutine app.Events)
internal/cli/        Self-contained flags, kerf skill, and --help-json agent manifest
internal/config/     TOML config, 6 WCAG AA themes, hex overrides, custom font resolution
internal/doc/        Source-of-truth Buffer + Goldmark -> Source-Mapped Block IR + atomic Save
internal/highlight/  Async Chroma tokenizer with theme-independent semantic roles
internal/mermaid/    Pure-Go stdlib-only parser & layout for 9 Mermaid diagram types
internal/platform/   OS file/folder dialogs, macOS NSMenu, cross-platform in-app CLI installer
internal/watch/      Debounced fsnotify watcher (atomic-save safe)
internal/ipc/        Unix socket (Linux/macOS) & authenticated loopback IPC (Windows)
internal/ui/         Gio immediate-mode GPU UI, Mermaid renderers, semantic a11y, usability tests
skills/              Embedded SKILL.md distributed via `kerf skill`
scripts/perf.go      Repeatable headless & desktop performance budget runner
docs/                GitHub Pages workbench, CLI reference, Mermaid gallery, release guide
```
