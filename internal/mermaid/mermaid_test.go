package mermaid

import "testing"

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
