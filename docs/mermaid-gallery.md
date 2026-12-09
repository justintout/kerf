# Kerf Mermaid Gallery

Every diagram below is parsed, laid out, and drawn directly on the GPU in pure Go with zero WebViews or headless browsers. Press `3` for Split view to edit any block live.

## 1. Flowchart (Subgraphs & Cylinders)

```mermaid
flowchart LR
    CLI[kerf CLI] --> Router{--reuse?}
    subgraph storage [Local Runtime]
        Cfg[(config.toml)]
        Sock[(IPC Socket)]
    end
    Router -->|Yes| Sock
    Router -->|No| Cfg --> GPU([GPU Frame 1])
```

## 2. Sequence Diagram (`alt`, `Note`, Self-Loop)

```mermaid
sequenceDiagram
    participant A as Agent
    participant K as Kerf
    participant H as Human
    Note over A,K: Streams before EOF
    A->>K: kerf plan.md --review
    K->>K: Layout Frame 1
    alt approved
        H-->>K: Approve (exit 0)
        K-->>A: JSON approved=true
    else changes requested
        H-->>K: Inline notes (exit 10)
        K-->>A: JSON comments[]
    end
```

## 3. State Diagram

```mermaid
stateDiagram-v2
    direction LR
    [*] --> Idle
    Idle --> Parsing : open file
    Parsing --> Styled : render
    Styled --> Editing : press 2 or 3
    Editing --> Styled : Cmd+S
    Styled --> [*] : quit
```

## 4. Pie Chart

```mermaid
pie title First-Paint Breakdown (ms, macOS)
    "OS Window + GPU Init" : 93
    "Frame 1 Layout + Submit" : 20
    "Go Init + Embedded Fonts" : 15
    "Read + Goldmark IR" : 1
```

## 5. Entity-Relationship Diagram

```mermaid
erDiagram
    WORKSPACE ||--o{ DOCUMENT : opens
    DOCUMENT ||--|{ BLOCK : parses_into
    DOCUMENT }o..o{ IMAGE : embeds
    WORKSPACE {
        string root PK
        int active_tab
    }
    DOCUMENT {
        string path PK
        bool dirty
        timestamp modified_at
    }
    BLOCK {
        int id PK
        string kind
        int start_line
    }
    IMAGE {
        string src PK
        int width
        int height
    }
```

## 6. Class Diagram

```mermaid
classDiagram
    direction LR
    class LayoutEngine {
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
    class ScheduleLayout {
        -chartWidth float32
        +ComputeLayout(d) Layout
    }
    LayoutEngine <|.. GraphLayout : flowchart / state
    LayoutEngine <|.. CardLayout : er / class
    LayoutEngine <|.. ScheduleLayout : gantt / timeline
```

## 7. Gantt Chart

```mermaid
gantt
    title Release Schedule
    dateFormat YYYY-MM-DD
    section Core
    Parser & Block IR :done, p1, 2026-01-01, 4d
    Gio GPU Renderer  :active, r1, after p1, 5d
    section Diagrams & Ship
    9 Mermaid Types   :crit, m1, after r1, 4d
    Signed Release    :milestone, after m1, 0d
```

## 8. Timeline

```mermaid
timeline
    title Kerf Milestones
    section Foundation
    Week 1 : Goldmark IR : Gio GPU pipeline
    Week 2 : 6 Themes & TOML : Live file watch
    section Ecosystem
    Week 3 : Agent --review : Embedded skill
    Week 4 : Live editing : 9 Mermaid types
```

## 9. Git Graph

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
