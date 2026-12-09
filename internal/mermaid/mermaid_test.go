package mermaid

import (
	"os"
	"strings"
	"testing"
)

func TestParseAndLayoutFlowchart(t *testing.T) {
	src := `flowchart LR
    A[CLI Input] --> B{Cached?}
    B -->|Yes| C([Instant Paint])
    B -->|No| D[Parse Goldmark] --> C`

	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if d.Kind != KindFlowchart || d.Direction != DirLR {
		t.Fatalf("unexpected header: kind=%v dir=%v", d.Kind, d.Direction)
	}
	if len(d.Nodes) != 4 {
		t.Fatalf("expected 4 nodes, got %d", len(d.Nodes))
	}
	if len(d.Edges) != 4 {
		t.Fatalf("expected 4 edges, got %d", len(d.Edges))
	}
	l := ComputeLayout(d)
	if l.Width <= 0 || l.Height <= 0 || len(l.Nodes) != 4 {
		t.Fatalf("bad layout: %+v", l)
	}
}

func TestParseAndLayoutSequence(t *testing.T) {
	src := `sequenceDiagram
    participant A as Agent
    participant E as Kerf
    A->>E: kerf plan.md --reuse
    E-->>A: 2ms OK`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(d.Participants) != 2 || len(d.Messages) != 2 {
		t.Fatalf("unexpected sequence parse: %+v", d)
	}
	l := ComputeLayout(d)
	if len(l.Lifelines) != 2 || len(l.Edges) != 2 {
		t.Fatalf("unexpected sequence layout: %+v", l)
	}
}

func TestParseAndLayoutStateAndPie(t *testing.T) {
	stateSrc := `stateDiagram-v2
    [*] --> Idle
    Idle --> Reading : open
    Reading --> [*]`
	sd, err := Parse(stateSrc)
	if err != nil {
		t.Fatalf("state parse failed: %v", err)
	}
	if sl := ComputeLayout(sd); len(sl.Nodes) < 3 {
		t.Fatalf("expected >=3 state nodes, got %d", len(sl.Nodes))
	}

	pieSrc := `pie title Startup Budget
    "Go Init" : 12
    "Parse" : 3
    "GPU Paint" : 15`
	pd, err := Parse(pieSrc)
	if err != nil {
		t.Fatalf("pie parse failed: %v", err)
	}
	pl := ComputeLayout(pd)
	if len(pl.PieSlices) != 3 || pl.Title != "Startup Budget" {
		t.Fatalf("unexpected pie layout: %+v", pl)
	}
}

func TestFlowchartSubgraphAndCylinder(t *testing.T) {
	src := `flowchart LR
    subgraph storage [Persistence Layer]
        DB[(Postgres)]
        Cache[(Redis)]
    end
    API[Gateway] --> DB
    API --> Cache`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if d.NodeByID["DB"].Shape != ShapeCylinder {
		t.Fatalf("expected ShapeCylinder for DB, got %v", d.NodeByID["DB"].Shape)
	}
	l := ComputeLayout(d)
	if len(l.Subgraphs) != 1 || l.Subgraphs[0].Label != "Persistence Layer" {
		t.Fatalf("unexpected subgraphs: %+v", l.Subgraphs)
	}
}

func TestSequenceBlocksNotesAndSelfLoop(t *testing.T) {
	src := `sequenceDiagram
    participant C as Client
    participant S as Server
    Note over C,S: TLS Handshake
    C->>S: POST /jobs
    S->>S: validate()
    alt valid
        S-->>C: 202 Accepted
    else invalid
        S-->>C: 400 Bad Request
    end`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	l := ComputeLayout(d)
	if len(l.SeqBlocks) != 1 || len(l.SeqBlocks[0].Dividers) != 1 {
		t.Fatalf("unexpected seq blocks: %+v", l.SeqBlocks)
	}
	if len(l.SeqNotes) != 1 {
		t.Fatalf("expected 1 seq note, got %d", len(l.SeqNotes))
	}
	hasSelf := false
	for _, e := range l.Edges {
		if e.SelfLoop {
			hasSelf = true
		}
	}
	if !hasSelf {
		t.Fatalf("expected self-loop edge in sequence diagram")
	}
}

func TestERAndClassDiagrams(t *testing.T) {
	erSrc := `erDiagram
    USER ||--o{ ORDER : places
    ORDER }|..|{ LINE_ITEM : contains
    USER {
        int id PK
        string email UK
    }`
	ed, err := Parse(erSrc)
	if err != nil {
		t.Fatalf("ER parse failed: %v", err)
	}
	el := ComputeLayout(ed)
	if len(el.Cards) != 3 || len(el.Edges) != 2 {
		t.Fatalf("unexpected ER layout: cards=%d edges=%d", len(el.Cards), len(el.Edges))
	}
	if el.Edges[0].StartMarker != MarkerCrowOne || el.Edges[0].EndMarker != MarkerCrowZeroMany {
		t.Fatalf("unexpected ER markers: %+v", el.Edges[0])
	}

	clsSrc := `classDiagram
    class Renderer {
        <<interface>>
        +Render(doc) error
    }
    class GioRenderer {
        -scale float32
        +Render(doc) error
    }
    Renderer <|.. GioRenderer : implements`
	cd, err := Parse(clsSrc)
	if err != nil {
		t.Fatalf("Class parse failed: %v", err)
	}
	cl := ComputeLayout(cd)
	if len(cl.Cards) != 2 || cl.Cards[0].Stereotype != "<<interface>>" || len(cl.Edges) != 1 {
		t.Fatalf("unexpected Class layout: %+v", cl)
	}
	if cl.Edges[0].StartMarker != MarkerTriangleHollow {
		t.Fatalf("expected hollow triangle marker, got %v", cl.Edges[0].StartMarker)
	}
}

func TestGanttTimelineAndGitGraph(t *testing.T) {
	ganttSrc := `gantt
    title Release Plan
    dateFormat YYYY-MM-DD
    section Core
    Parser       :done, p1, 2026-01-01, 4d
    GPU Renderer :active, r1, after p1, 5d
    Ship v1      :milestone, after r1, 0d`
	gd, err := Parse(ganttSrc)
	if err != nil {
		t.Fatalf("Gantt parse failed: %v", err)
	}
	gl := ComputeLayout(gd)
	if len(gl.GanttRows) != 3 || len(gl.GanttTicks) == 0 || gl.GanttRows[2].Status != "milestone" {
		t.Fatalf("unexpected Gantt layout: rows=%d ticks=%d", len(gl.GanttRows), len(gl.GanttTicks))
	}

	tlSrc := `timeline
    title Roadmap
    section Q1
    Jan : Core parser : GPU paint
        : CLI flags
    Feb : Native Mermaid`
	td, err := Parse(tlSrc)
	if err != nil {
		t.Fatalf("Timeline parse failed: %v", err)
	}
	tl := ComputeLayout(td)
	if len(tl.TimelineCols) != 2 || len(tl.TimelineCols[0].Events) != 3 {
		t.Fatalf("unexpected Timeline layout: %+v", tl.TimelineCols)
	}

	gitSrc := `gitGraph
    commit id: "init"
    branch feature/mermaid
    commit id: "er-class"
    commit id: "gantt" tag: "v0.2"
    checkout main
    merge feature/mermaid id: "merge-all"
    commit id: "ship" type: HIGHLIGHT`
	ggd, err := Parse(gitSrc)
	if err != nil {
		t.Fatalf("GitGraph parse failed: %v", err)
	}
	ggl := ComputeLayout(ggd)
	if len(ggl.GitLanes) != 2 || len(ggl.GitCommits) != 5 || len(ggl.GitLinks) < 5 {
		t.Fatalf("unexpected GitGraph layout: lanes=%d commits=%d links=%d", len(ggl.GitLanes), len(ggl.GitCommits), len(ggl.GitLinks))
	}
}

func TestMermaidGalleryFile(t *testing.T) {
	raw, err := os.ReadFile("../../docs/mermaid-gallery.md")
	if err != nil {
		t.Fatalf("read mermaid-gallery.md: %v", err)
	}
	parts := strings.Split(string(raw), "```mermaid\n")
	if len(parts)-1 != 9 {
		t.Fatalf("expected 9 mermaid blocks in gallery, got %d", len(parts)-1)
	}
	seenKinds := make(map[DiagramKind]bool)
	for i, part := range parts[1:] {
		end := strings.Index(part, "\n```")
		if end < 0 {
			t.Fatalf("unterminated mermaid block #%d", i+1)
		}
		d, err := Parse(part[:end])
		if err != nil {
			t.Fatalf("gallery block #%d parse error: %v", i+1, err)
		}
		l := ComputeLayout(d)
		if l == nil || l.Width <= 0 || l.Height <= 0 {
			t.Fatalf("gallery block #%d produced empty layout", i+1)
		}
		seenKinds[d.Kind] = true
	}
	if len(seenKinds) != 9 {
		t.Fatalf("expected 9 distinct diagram kinds, got %d", len(seenKinds))
	}
}

func BenchmarkParseAndLayout(b *testing.B) {
	cases := map[string]string{
		"flowchart": "flowchart LR\n  A[CLI Input] --> B{Cached?}\n  B -->|Yes| C([Instant Paint])\n  B -->|No| D[(DB)] --> C",
		"sequence":  "sequenceDiagram\n  participant A as Agent\n  participant E as Kerf\n  A->>E: kerf plan.md --reuse\n  E-->>A: 2ms OK",
		"state":     "stateDiagram-v2\n  [*] --> Idle\n  Idle --> Reading : open\n  Reading --> [*]",
		"pie":       "pie title Startup\n  \"Window\" : 93\n  \"Paint\" : 20\n  \"Go\" : 15",
		"er":        "erDiagram\n  USER ||--o{ ORDER : places\n  USER {\n    int id PK\n    string email UK\n  }",
		"class":     "classDiagram\n  class A {\n    +int x\n    +Run()\n  }\n  A <|-- B",
		"gantt":     "gantt\n  section Build\n  Parse :done, p1, 2026-01-01, 3d\n  Paint :active, after p1, 4d",
		"timeline":  "timeline\n  2025 : Alpha : Beta\n  2026 : Release",
		"gitGraph":  "gitGraph\n  commit\n  branch dev\n  commit\n  checkout main\n  merge dev",
	}
	for name, src := range cases {
		b.Run(name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				d, err := Parse(src)
				if err != nil {
					b.Fatal(err)
				}
				_ = ComputeLayout(d)
			}
		})
	}
}
