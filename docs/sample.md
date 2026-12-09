# kerf Showcase

> [!TIP]
> Press `1` (Styled), `2` (Raw), `3` (Split), `o` (Outline), `t` (Cycle Theme), or `Ctrl/Cmd+K` (Command Palette).

**kerf** is a GPU-accelerated, immediate-mode Markdown viewer written in Go with [Gio](https://gioui.org). It supports **bold**, *italic*, ~~strikethrough~~, `inline code`, and [clickable anchors](#mermaid-diagrams).

## Performance Targets

| Stage | Target | Strategy |
| :--- | :---: | ---: |
| Cold Start (First Paint) | **~150ms** | Embedded fonts, zero webview, virtualized blocks |
| Warm Reuse (`--reuse`) | **~15ms** | Local Unix socket / authenticated Windows IPC |
| Parse (200-line doc) | **< 0.5ms** | Goldmark -> Source-Mapped Block IR |
| Syntax Highlighting | **0ms Frame 1** | Async Chroma tokenizer + theme-independent roles |

## Checklist & Future Editor Path

- [x] Full GFM (headings, tables, alerts, task lists, links)
- [x] Styled / Raw / Split modes with `SourceRange` sync scrolling
- [x] Native GPU Mermaid vector diagrams (flowchart, sequence, state, pie)
- [x] Local image decoding (PNG / JPEG / GIF / WebP)
- [x] TOML config with live hot-reload
- [x] Editable `widget.Editor` buffer with undo/redo & save

## Code Highlighting

```go
package main

import "fmt"

// Render greets the reader in sub-millisecond time.
func main() {
    budgetMs := 150
    fmt.Printf("kerf first paint budget: ~%dms\n", budgetMs)
}
```

## Alerts & Blockquotes

> [!IMPORTANT]
> Every rendered `doc.Block` stores its exact raw byte `SourceRange{Start, End}`, enabling exact Styled <-> Raw sync today and seamless inline editing tomorrow.

> [!WARNING]
> Avoid running debug `go run` when benchmarking startup speed — use `make build` (`-ldflags="-s -w"`).

## Mermaid Diagrams

### Architecture Flowchart

```mermaid
flowchart LR
    CLI[CLI / Agent] --> IPC{Running?}
    IPC -->|Yes + --reuse| Warm([~15ms Tab Open])
    IPC -->|No| Cold[Gio Window]
    Cold --> IR[Goldmark Block IR] --> GPU([GPU First Paint])
```

### Agent Invocation Sequence

```mermaid
sequenceDiagram
    participant A as AI Agent
    participant E as Kerf
    participant U as User
    A->>E: kerf plan.md --watch --chrome=minimal
    E-->>U: Instant Styled Paint
    A->>E: Writes update to plan.md
    E-->>U: Auto-Reload (<50ms debounce)
```

### Cold Startup Budget

```mermaid
pie title First-Paint Breakdown (ms, macOS)
    "OS Window + GPU Init" : 93
    "Frame 1 Layout + Submit" : 20
    "Go Init + Embedded Fonts" : 15
    "Read + Goldmark IR" : 1
```

### Subgraphs & Database Cylinders

```mermaid
flowchart LR
    CLI[kerf CLI] --> Router{--reuse?}
    subgraph storage [Local State]
        Cfg[(config.toml)]
        Sock[(IPC Socket)]
    end
    Router -->|Yes| Sock
    Router -->|No| Cfg
```

### Sequence Blocks & Notes

```mermaid
sequenceDiagram
    participant A as Agent
    participant K as Kerf
    participant H as Human
    Note over A,K: Opens before EOF
    A->>K: kerf plan.md --review
    K->>K: Layout GPU Frame 1
    alt approved
        H-->>K: Approve (exit 0)
        K-->>A: JSON approved=true
    else changes requested
        H-->>K: Inline notes (exit 10)
        K-->>A: JSON comments[]
    end
```

### Entity-Relationship Diagram

```mermaid
erDiagram
    WORKSPACE ||--o{ DOCUMENT : opens
    DOCUMENT ||--|{ BLOCK : contains
    WORKSPACE {
        string root PK
        int active_tab
    }
    DOCUMENT {
        string path PK
        bool dirty
    }
    BLOCK {
        int id PK
        string kind
        int start_line
    }
```

### Class Diagram

```mermaid
classDiagram
    class Renderer {
        <<interface>>
        +ComputeLayout(d) Layout
    }
    class GraphLayout {
        -gapX float32
        +ComputeLayout(d) Layout
    }
    class CardLayout {
        -cardWidth float32
        +ComputeLayout(d) Layout
    }
    Renderer <|.. GraphLayout : flowchart / state
    Renderer <|.. CardLayout : er / class
```

### Gantt Schedule

```mermaid
gantt
    title Release Schedule
    dateFormat YYYY-MM-DD
    section Core
    Parser & IR      :done, p1, 2026-01-01, 4d
    GPU Renderer     :active, r1, after p1, 5d
    section Polish
    Mermaid Diagrams :crit, m1, after r1, 4d
    Ship v1.0        :milestone, after m1, 0d
```

### Timeline

```mermaid
timeline
    title Kerf Milestones
    section Foundation
    Week 1 : Goldmark IR : Gio GPU pipeline
    Week 2 : Themes & TOML : Live file watch
    section Ecosystem
    Week 3 : Review mode : Agent skill
    Week 4 : 9 Mermaid types : Native editing
```

### Git Graph

```mermaid
gitGraph
    commit id: "init"
    branch feature/mermaid
    commit id: "er-class"
    commit id: "gantt-tl" tag: "v0.2"
    checkout main
    commit id: "perf-gate"
    merge feature/mermaid id: "merge"
    commit id: "release" type: HIGHLIGHT tag: "v1.0"
```

---

*End of showcase.*
