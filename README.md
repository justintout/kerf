# kerf

**Fast, GPU-accelerated, OS-agnostic Markdown viewer and live editor built in Go ([Gio](https://gioui.org)).**

Designed for humans and AI agents: renders GitHub Flavored Markdown, syntax-highlighted code, local images, and 9 native GPU Mermaid diagram types without Electron or a WebView. Switch cleanly between **Styled**, **Raw**, and **Split** views, edit and save in place, stream piped stdin live, or run human-in-the-loop `--review` gates that return structured JSON.

- Docs & interactive workbench: [kerf.justintout.com](https://kerf.justintout.com)
- Downloads: [GitHub Releases](https://github.com/justintout/kerf/releases/latest)

---

## Install

Download the latest release for your OS from [GitHub Releases](https://github.com/justintout/kerf/releases/latest):

- **macOS (Universal arm64 + x86_64)**: Open `Kerf.dmg`, drag `Kerf.app` to `Applications`, then choose **Kerf -> Install CLI Command…** (or press `Cmd+K`) to link `kerf` on `PATH`. Signed with Developer ID and notarized by Apple.
- **Windows (amd64 & arm64)**: Extract the ZIP, launch `kerf.exe`, and open the app menu (`☰`) or Command Palette (`Ctrl+K`) -> **Install CLI Command…** to install into `%LOCALAPPDATA%\Programs\kerf`, add it to user `PATH` (for PowerShell, Command Prompt, and WSL), and create a Start Menu shortcut (no admin required).
- **Linux (Wayland + X11, or Wayland-only)**: Extract the tarball, launch `kerf`, and open `☰` or `Ctrl+K` -> **Install CLI Command…** to link `~/.local/bin/kerf`.

Or let your coding agent install `kerf` and configure its skill for you — copy the prompt on [kerf.justintout.com/agents.html](https://kerf.justintout.com/agents.html).

---

## Highlights

- **Native GPU speed (~150ms cold start, ~15ms `--reuse`)**: Immediate-mode Gio rendering on Metal (macOS), Direct3D (Windows), and Wayland/Vulkan/GLES (Linux) with zero Electron or WebView overhead. Pass `--reuse` to open files in an existing window over local IPC.
- **Full GFM, syntax highlighting & local images**: Headings, tables, GitHub alerts, clickable task checkboxes that flip `[ ]` ↔ `[x]` on disk, async Chroma highlighting for 250+ languages with Copy, PNG/JPEG/animated GIF/WebP images, and local/web links.
- **Live editing, draggable tabs & in-app config**: Edit Markdown directly in **Raw** or **Split** view with atomic Save (`Ctrl/Cmd+S`) and Save As (`Ctrl/Cmd+Shift+S`). Drag tabs to reorder them in place, move them between windows, or tear them off into a new window (`Ctrl/Cmd+N`). Press `Ctrl/Cmd+,` to edit `config.toml` directly in a tab with live hot-reload and status-bar TOML error feedback.
- **9 native pure-Go Mermaid diagram types**: Renders `flowchart`, `sequenceDiagram`, `stateDiagram-v2`, `pie`, `erDiagram`, `classDiagram`, `gantt`, `timeline`, and `gitGraph` directly on the GPU with zero headless browser ([mermaid-gallery.md](docs/mermaid-gallery.md)).
- **Agent-first CLI, live streaming & `--review` gates**: Pipe Markdown from stdin, stream growing output live before EOF (`--follow`), run human-in-the-loop reviews with wrapping multi-line block notes (`Shift+Enter` for newlines, `Enter` to save) returning JSON and exit codes (`0` approved, `10` changes requested, `20` dismissed), and export the bundled skill with `kerf skill`.
- **Accessible by default**: 6 built-in themes meeting WCAG 2.1 AA contrast (`>= 4.5:1`), native OS accessibility semantics (VoiceOver, Windows UIA, Linux AT-SPI), and full keyboard navigation across tabs, menus, and overlays.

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

# Print default config.toml (or press Ctrl/Cmd+, inside kerf to create and edit it)
kerf --print-default-config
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
| `Ctrl/Cmd+N` | Open a new window |
| `Ctrl/Cmd+O` / `Ctrl/Cmd+Shift+O` | Open Markdown file(s) / Open folder |
| `Ctrl/Cmd+S` / `Ctrl/Cmd+Shift+S` | Save edits / Save As (Raw & Split views) |
| `Ctrl/Cmd+,` | Edit `config.toml` directly in kerf (hot-reloads on save) |
| `Ctrl/Cmd+K` or `Ctrl/Cmd+P` | Command Palette (actions, themes, headings, files) |
| `1` / `2` / `3` (`Ctrl/Cmd+1/2/3`, `r` cycles) | Switch **Styled** / **Raw** / **Split** view |
| `Ctrl/Cmd+Shift+[` / `]` or `Ctrl(+Shift)+Tab` | Previous / next open tab |
| Drag tab | Reorder tabs, move between windows, or tear off a new window |
| `f` or `Ctrl/Cmd+B` / `o` / `z` | Toggle File Drawer / TOC Outline / Chrome (`Full` → `Minimal` → `Zen`) |
| `/` or `Ctrl/Cmd+F` | In-document search (`n` / `N` step matches, `Esc` close) |
| `j` / `k` / `d` / `u` / `g` / `G` | Scroll down / up / half-page / top / bottom |
| `t` | Open Theme Picker popover (arrow keys + Enter) |
| `+` / `-` / `0` | Zoom font size in / out / reset |
| `Ctrl/Cmd+A` / `Ctrl/Cmd+C` | Select all / copy text (Styled view) |
| `Shift+Enter` / `Enter` | Insert newline / save note inside `--review` note editors |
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
Builds `kerf.exe` (GUI), `kerf.com` (console CLI), and the `kerf` launcher (for WSL and Git Bash) natively on Windows or cross-compiled from Linux/macOS:
```bash
make build-windows
# Or on Windows PowerShell (embeds app icon):
.\packaging\windows\build-win.ps1
```

### Testing
```bash
make test-all   # Core unit tests + headless UI usability suite
make perf       # Desktop performance budget check (cold start, --reuse, binary size)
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
docs/                GitHub Pages workbench, CLI reference, Mermaid gallery, release guide
```
