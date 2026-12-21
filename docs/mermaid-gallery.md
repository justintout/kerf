# Kerf Mermaid Gallery

Every diagram below is rendered natively on the GPU with zero WebViews or headless browsers. Press `3` for Split view to edit any block live.

## 1. Flowchart (Subgraphs & Cylinders)

```mermaid
flowchart LR
    Client[Web / CLI] --> GW{API Gateway}
    subgraph backend [Storage]
        Cache[(Redis)]
        DB[(Postgres)]
    end
    GW -->|Hit| Cache
    GW -->|Miss| API[Orders API] --> DB
```

## 2. Sequence Diagram (`alt`, `Note`, Self-Loop)

```mermaid
sequenceDiagram
    participant A as Agent
    participant K as Kerf
    participant H as Human
    Note over A,K: Streams before EOF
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

## 3. State Diagram

```mermaid
stateDiagram-v2
    direction LR
    [*] --> Idle
    Idle --> Open : open file
    Open --> Styled : render
    Styled --> Editing : press 2 or 3
    Editing --> Styled : Cmd+S
    Styled --> [*] : quit
```

## 4. Pie Chart

```mermaid
pie title First-Paint Breakdown (ms)
    "Window & GPU Init" : 93
    "Layout & Draw" : 20
    "Runtime & Fonts" : 15
    "Read & Parse" : 1
```

## 5. Entity-Relationship Diagram

```mermaid
erDiagram
    CUSTOMER ||--o{ ORDER : places
    ORDER ||--|{ LINE_ITEM : contains
    PRODUCT ||--o{ LINE_ITEM : referenced_by
    CUSTOMER {
        uuid id PK
        string email UK
    }
    ORDER {
        uuid id PK
        string status
        timestamp created_at
    }
    LINE_ITEM {
        uuid id PK
        int quantity
        int unit_cents
    }
    PRODUCT {
        uuid id PK
        string sku UK
    }
```

## 6. Class Diagram

```mermaid
classDiagram
    direction LR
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
    class MemoryCache {
        -maxBytes int
        +Read(key)
    }
    Storage <|.. LocalDisk : local
    Storage <|.. ObjectStore : cloud
    Storage <|.. MemoryCache : cache
```

## 7. Gantt Chart

```mermaid
gantt
    title Release Schedule
    dateFormat YYYY-MM-DD
    section Backend
    API Design    :done, p1, 2026-01-01, 4d
    Service Build :active, r1, after p1, 5d
    section Rollout
    Load Testing  :crit, m1, after r1, 4d
    Launch        :milestone, after m1, 0d
```

## 8. Timeline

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

## 9. Git Graph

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
