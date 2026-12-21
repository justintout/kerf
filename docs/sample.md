# kerf Showcase

> [!TIP]
> Press `1` (Styled), `2` (Raw), `3` (Split), `o` (Outline), `t` (Theme Picker), or `Ctrl/Cmd+K` (Command Palette).

**kerf** is a fast, native GPU Markdown viewer and live editor. It supports **bold**, *italic*, ~~strikethrough~~, `inline code`, and [clickable anchors](#mermaid-diagrams).

## Performance

| Operation | Typical Time | Notes |
| :--- | :---: | ---: |
| Cold Start (First Paint) | **~150ms** | Native GPU rendering, zero WebView |
| Warm Reuse (`--reuse`) | **~15ms** | Opens a new tab in an existing window |
| Document Parse | **< 0.5ms** | Instant re-layout on every edit |
| Syntax Highlighting | **Non-blocking** | Text paints immediately; colors stream in |

## Features

- [x] Full GFM (headings, tables, alerts, clickable task checkboxes, links)
- [x] Styled, Raw, and Split views with live editing and Save (`Ctrl/Cmd+S`)
- [x] Draggable tabs — reorder in place, drag between windows, or tear off a new window
- [x] 9 native GPU Mermaid diagram types (flowchart, sequence, state, pie, ER, class, Gantt, timeline, gitGraph)
- [x] Local image rendering (PNG, JPEG, animated GIF, WebP)
- [x] Live-reloading `config.toml` (`Ctrl/Cmd+,`) and 6 built-in themes
- [x] Human-in-the-loop `--review` mode with multi-line block notes (`Shift+Enter`)

## Code Highlighting

```go
package main

import "fmt"

func main() {
    fmt.Println("Hello from kerf")
}
```

## Alerts & Blockquotes

> [!IMPORTANT]
> Edit any document directly in **Raw** (`2`) or **Split** (`3`) view, toggle checkboxes in **Styled** view, and save with `Ctrl/Cmd+S`.

> [!WARNING]
> Use `--review` when reviewing plans from coding agents to attach line-anchored notes and emit structured JSON.

## Mermaid Diagrams

### Launch Flow

```mermaid
flowchart LR
    CLI[kerf README.md] --> Check{Window open?}
    Check -->|--reuse| Warm([New Tab ~15ms])
    Check -->|Fresh| Win[Native Window]
    Win --> GPU([GPU Render ~150ms])
```

### Live Watch Sequence

```mermaid
sequenceDiagram
    participant A as AI Agent
    participant K as Kerf
    participant U as User
    A->>K: kerf plan.md --watch --chrome=minimal
    K-->>U: Instant Styled Paint
    A->>K: Writes update to plan.md
    K-->>U: Auto-Reload
```

### Startup Breakdown

```mermaid
pie title First-Paint Breakdown (ms)
    "Window & GPU Init" : 93
    "Layout & Draw" : 20
    "Runtime & Fonts" : 15
    "Read & Parse" : 1
```

### Subgraphs & Database Cylinders

```mermaid
flowchart LR
    Client[Web / CLI] --> GW{API Gateway}
    subgraph backend [Storage]
        Cache[(Redis)]
        DB[(Postgres)]
    end
    GW -->|Hit| Cache
    GW -->|Miss| DB
```

### Sequence Blocks & Notes

```mermaid
sequenceDiagram
    participant A as Agent
    participant K as Kerf
    participant H as Human
    Note over A,K: Opens before EOF
    A->>K: kerf plan.md --review
    K->>K: Render plan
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
    CUSTOMER ||--o{ ORDER : places
    ORDER ||--|{ LINE_ITEM : contains
    CUSTOMER {
        uuid id PK
        string email UK
    }
    ORDER {
        uuid id PK
        string status
    }
    LINE_ITEM {
        uuid id PK
        int quantity
    }
```

### Class Diagram

```mermaid
classDiagram
    class Storage {
        <<interface>>
        +Read(key)
        +Write(key, data)
    }
    class LocalDisk {
        -root string
        +Read(key)
    }
    class ObjectStore {
        -bucket string
        +Read(key)
    }
    Storage <|.. LocalDisk : local
    Storage <|.. ObjectStore : cloud
```

### Gantt Schedule

```mermaid
gantt
    title Release Schedule
    dateFormat YYYY-MM-DD
    section Backend
    API Design       :done, p1, 2026-01-01, 4d
    Service Build    :active, r1, after p1, 5d
    section Rollout
    Load Testing     :crit, m1, after r1, 4d
    Launch           :milestone, after m1, 0d
```

### Timeline

```mermaid
timeline
    title Product Roadmap
    section Core
    Q1 : Auth & Billing : CLI Beta
    Q2 : Team Workspaces : Webhooks
    section Scale
    Q3 : Audit Logs : SSO
    Q4 : Multi-Region : GA
```

### Git Graph

```mermaid
gitGraph
    commit id: "init"
    branch feature/cache
    commit id: "redis"
    commit id: "metrics"
    checkout main
    commit id: "hotfix"
    merge feature/cache id: "merge"
    commit id: "release" type: HIGHLIGHT tag: "v2.4"
```

---

*End of showcase.*
