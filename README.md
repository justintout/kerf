# kerf

**Instant, GPU-accelerated, OS-agnostic Markdown viewer built in Go ([Gio](https://gioui.org)).**

Designed for humans and AI agents: opens before you notice an app is launching, renders rich GFM + syntax highlighting + local images + native GPU Mermaid diagrams, switches cleanly between **Styled**, **Raw**, and **Split** views, and is architected from day one to evolve into a full editor.

---

## Highlights

- **Sub-half-bounce startup**: True immediate-mode GPU pipeline (Metal on macOS, Win32/D3D on Windows, native Wayland/Vulkan/GLES on Linux). Zero Electron/WebView overhead, embedded fonts (no OS font-scan stall), virtualized block layout, and async Chroma highlighting & image decoding so Frame 1 paints immediately.
- **Warm `~15ms` reuse (`--reuse`)**: Hybrid launch model — opens an independent window by default, or routes directly to an existing window over a Unix socket / authenticated Windows loopback IPC (~2ms socket round-trip) when `--reuse` (or `behavior.reuse_window = true`) is set.
- **Agent-first CLI & Human-in-the-Loop Review (`--review`)**: Pop a rendered plan/spec for review, attach inline line-anchored block notes, and return structured JSON (`approved` exit `0` / `changes_requested` exit `10` / `dismissed` exit `20`) straight back to the calling agent.
- **Live Streaming (`--follow` + incremental stdin)**: Pipe an LLM stream or growing log straight into `kerf - --follow` — opens on Frame 1 before EOF and re-renders live as chunks arrive (including Mermaid diagrams!).
- **Full GFM + Interactive Checkboxes + Native Mermaid + Local Images**: Headings, tables, GitHub alerts, clickable task checkboxes that surgically flip `[ ]` ↔ `[x]` on disk, Chroma 250+ language highlighting with Copy, PNG/JPEG/GIF/WebP images, local + web link handling, and stdlib-only GPU vector Mermaid diagrams (`flowchart` with subgraphs & cylinders, `sequenceDiagram` with `alt`/`loop`/`note`, `stateDiagram`, `pie`, `erDiagram`, `classDiagram`, `gantt`, `timeline`, `gitGraph`).
- **Heavy TOML customization with live hot-reload**: 6 built-in themes (`obsidian-ink`, `paper`, `tokyo-night`, `catppuccin-mocha`, `github-light`, `gruvbox-dark`), per-token hex overrides, custom TTF/OTF fonts, typography rhythm, and layout controls.
- **Editor-ready modular core**: `internal/doc` keeps raw source bytes in an indexed `Buffer` and stamps every `doc.Block` with exact `SourceRange{Start, End}` byte offsets. Raw mode already runs on Gio's `widget.Editor` (`ReadOnly: true`).

---

## Agent & CLI Usage

```bash
# Single file
kerf README.md

# Multiple files (opens as tabs)
kerf plan.md spec.md notes.md

# Directory (opens file drawer + auto-opens README.md)
kerf ./docs/

# Stdin piping (great for AI agents popping ephemeral reports)
cat report.md | kerf - --title="Build Report" --chrome=minimal --quit-on-esc

# Live-watch a file being edited in Split mode, jumping straight to a section
kerf plan.md --watch --mode=split --anchor=#architecture

# Reuse an existing window in ~15ms, or launch a compact always-on-top popup
kerf summary.md --reuse --topmost --width=760 --height=620

# Machine-readable CLI manifest & bundled agent skill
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
| `--theme` | `obsidian-ink \| paper \| tokyo-night \| catppuccin-mocha \| github-light \| gruvbox-dark` | `obsidian-ink` | Color theme (`dark` / `light` aliases supported) |
| `--title` | `string` | filename | Custom window title & stdin tab name |
| `--anchor` | `string` | — | Jump to heading anchor slug (e.g. `#api`) |
| `--line` | `int` | `0` | Jump to 1-based line number |
| `--width` / `--height` | `int` | `1020` / `760` | Initial window geometry in dp |
| `--watch` / `--no-watch` | `bool` | `true` | Live reload open files on disk change |
| `--reuse` / `--new-window` | `bool` | `false` | Open in existing instance via IPC (~15ms) |
| `--topmost` | `bool` | `false` | Float window always-on-top |
| `--outline` / `--files` | `bool` | `false` | Open TOC outline / file drawer on launch |
| `--quit-on-esc` | `bool` | `false` | Dismiss window immediately on `Esc` |
| `--config` | `path` | OS config dir | Custom `config.toml` path |
| `--help-json` | `bool` | — | Emit JSON flag schema for agents |
| `--print-default-config` | `bool` | — | Print default TOML configuration |

---

## Keybindings

| Key | Action |
| :--- | :--- |
| `Ctrl/Cmd+O` / `Ctrl/Cmd+Shift+O` | Open Markdown File(s) / Open Folder (native OS dialog) |
| `Ctrl/Cmd+S` / `Ctrl/Cmd+Shift+S` | Save edits / Save As (live editable in Raw & Split views) |
| `Ctrl/Cmd+,` | Edit `config.toml` directly in kerf (live hot-reloads on save) |
| `Ctrl/Cmd+K` or `Ctrl/Cmd+P` | Open Command Palette (actions, themes, headings, files) |
| `1` / `2` / `3` (`r` cycles) | Switch **Styled** / **Raw** / **Split** view |
| `f` / `o` / `z` | Toggle File Drawer / TOC Outline / Chrome (`Full` → `Minimal` → `Zen`) |
| `/` or `Ctrl/Cmd+F` | In-document search (`n` / `N` step matches, `Esc` close) |
| `j` / `k` / `d` / `u` / `g` / `G` | Scroll down / up / half-page / top / bottom |
| `t` | Open Theme Picker popover (with swatches + keyboard selection) |
| `+` / `-` / `0` | Zoom font size in / out / reset |
| `R` or `Ctrl/Cmd+R` | Reload active document |
| `Ctrl/Cmd+W` | Close active tab (or window if last tab) |
| `q` (or `Esc` with `--quit-on-esc`) | Dismiss window |
| `?` | Show keyboard shortcuts modal |

---

## Customization (`config.toml`)

Config path (auto-reloaded on save):
- **Linux**: `$XDG_CONFIG_HOME/kerf/config.toml` or `~/.config/kerf/config.toml`
- **macOS**: `~/Library/Application Support/kerf/config.toml`
- **Windows**: `%APPDATA%\kerf\config.toml`

Override path via `--config` or `KERF_CONFIG`.

```toml
theme = "tokyo-night"

[theme_overrides]
accent = "#7aa2f7"
bg = "#161822"

[typography]
# body_font = "Inter"
# mono_font = "Fira Code"
# Or point directly at a .ttf/.otf file, folder, or glob (supports ~):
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
```

---

## Building for Linux (Wayland), macOS, and Windows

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
make build-wayland   # Pure Wayland-only (--tags nox11)
```
Install `packaging/linux/kerf.desktop` into `~/.local/share/applications/` for desktop file associations.

### macOS (Zero-Bounce `.app` Bundle + CLI)
```bash
make build-macos
```
Open `Kerf.app` and choose **Kerf -> Install CLI Command…** (or run `sudo ln -sf "$(pwd)/dist/Kerf.app/Contents/MacOS/kerf" /usr/local/bin/kerf`). On Linux and Windows, **Menu -> Install CLI Command…** installs `kerf` into `~/.local/bin/kerf` or `%LOCALAPPDATA%\Programs\kerf` (updating user `PATH`).
Packaging inside `Kerf.app` with `packaging/macos/Info.plist` registers native Cocoa lifecycle + `.md` file associations and eliminates macOS CLI dock-bounce delays.

### Windows (Pure Go, Zero CGO)
Builds natively on Windows OR cross-compiles straight from Linux/macOS:
```bash
make build-windows
# Or on Windows PowerShell:
.\packaging\windows\build-win.ps1
```

---

## Architecture (Viewer Today → Editor Tomorrow)

```text
cmd/kerf/           Thin entrypoint (CLI, stdin, IPC handoff, app.Main)
internal/cli/        Self-contained flags & --help-json agent manifest
internal/config/     TOML config, 6 themes, hex overrides, normalization
internal/doc/        Source-of-truth Buffer + Goldmark -> Source-Mapped Block IR + Workspace
internal/highlight/  Async Chroma tokenizer with theme-independent semantic roles
internal/mermaid/    Pure-Go stdlib-only Mermaid parser + graph/sequence/state/pie layout
internal/platform/   OS-native file/folder dialogs (Win32/Cocoa/Wayland Portal) + macOS NSMenu
internal/watch/      Debounced fsnotify watcher (atomic-save safe)
internal/ipc/        Unix socket (Linux/macOS) & authenticated loopback IPC (Windows)
internal/ui/         Gio immediate-mode GPU UI (Styled, Raw, Split, Drawers, Palette, Search)
```
