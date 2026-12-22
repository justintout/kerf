---
name: kerf
description: Open rendered Markdown documents, diagrams, and interactive review gates on the user's screen with the `kerf` desktop app. Use when presenting a plan, spec, architecture doc, Mermaid diagram, or report for the user to read or approve, or when streaming long Markdown output live.
---

# Showing and Reviewing Markdown with kerf

`kerf` is a fast native Markdown viewer (with GFM, syntax highlighting, local images, and native GPU Mermaid diagrams: `flowchart`, `sequenceDiagram`, `stateDiagram`, `pie`, `erDiagram`, `classDiagram`, `gantt`, `timeline`, and `gitGraph`) built for humans and coding agents.

Flags can appear before or after positional arguments. Run `kerf --help-json` for the full machine-readable flag schema.

## Check that it works

```bash
kerf --version
```

If `kerf` is not on `PATH` on macOS, try `/Applications/Kerf.app/Contents/MacOS/kerf --version` and let the user know they can choose **Kerf -> Install CLI Command…** inside the app (or run `sudo ln -sf /Applications/Kerf.app/Contents/MacOS/kerf /usr/local/bin/kerf`). On Linux and Windows (including WSL), open the app menu (`☰`) or Command Palette (`Ctrl+K`) and choose **Install CLI Command…** to install `kerf` to `~/.local/bin/kerf` or `%LOCALAPPDATA%\Programs\kerf` (updating user `PATH` for PowerShell, Command Prompt, and WSL, plus a Start Menu shortcut on Windows).

## Open a document for the user to read

A normal `kerf` invocation stays open until the user closes the window unless `--reuse` hands off to an existing instance. When you only want to display a file and keep working, use `--reuse` or launch it in the background.

```bash
# Single file (reuses an existing kerf window in ~15ms if one is open)
kerf README.md --reuse

# Multiple files as tabs, or a whole folder with the file drawer
kerf plan.md spec.md
kerf ./docs/

# Jump straight to a heading or line while watching for your edits
kerf plan.md --watch --mode=split --anchor=#architecture
kerf notes.md --line=42
```

For an ephemeral report or summary without creating a file on disk, pipe Markdown over stdin:

```bash
cat report.md | kerf - --title="Build Report" --chrome=minimal --quit-on-esc
```

Useful display flags:

- `--mode=styled|raw|split` chooses the initial view.
- `--chrome=full|minimal|zen` controls UI chrome density (`minimal` or `zen` works well for popups).
- `--topmost --width=760 --height=620` opens a compact floating window.
- `--outline` or `--files` opens the table of contents or file drawer on launch.
- `--quit-on-esc` lets the user dismiss the popup with Escape.

## Stream live Markdown

Pipe incremental Markdown with `--follow` to open on Frame 1 before EOF and auto-scroll as content arrives:

```bash
stream-markdown | kerf - --follow --title="Live Output" --chrome=minimal
```

## Human-in-the-loop review (`--review`)

Use `--review` when you want the user to inspect a plan or spec, optionally attach inline comments to specific blocks, and return an explicit Approve or Request Changes decision. `--review` always opens its own window and blocks until the user finishes.

```bash
kerf plan.md --review --review-out /tmp/review.json
```

Piped stdin works too:

```bash
cat plan.md | kerf - --title="Migration Plan" --review
```

`kerf` writes JSON to stdout (and to `--review-out` if provided) and exits with a deterministic code:

| Exit Code | Decision | What to do |
| :--- | :--- | :--- |
| `0` | `approved` | Proceed with the plan. |
| `10` | `changes_requested` | Read `comments[]`, address each item, and re-verify. |
| `20` | `dismissed` | The user closed the window without deciding. Ask before proceeding. |
| `1` | error | Read stderr (file or runtime error). |
| `2` | usage error | Fix the flags (`kerf --help-json` lists valid options). |

Review JSON shape:

```json
{
  "decision": "changes_requested",
  "approved": false,
  "file": "plan.md",
  "comments": [
    {
      "block_id": 7,
      "start_line": 41,
      "end_line": 44,
      "excerpt": "Roll out directly to 100% of traffic",
      "comment": "Gate behind a 10% canary first."
    }
  ]
}
```

Each entry in `comments` gives the 1-based `start_line` and `end_line` in the source Markdown plus a short `excerpt`, so you can locate and edit the exact section.

## Keep the skill current

`kerf skill` prints the skill bundled inside the installed binary.
