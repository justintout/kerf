package mermaid

import (
	"math"
	"strings"
)

// Pt is a 2D floating-point coordinate in diagram space (dp).
type Pt struct {
	X, Y float32
}

// Rect is an axis-aligned rectangle in diagram space (dp).
type Rect struct {
	X, Y, W, H float32
}

// Center returns the midpoint of the rectangle.
func (r Rect) Center() Pt {
	return Pt{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

// EdgeEndMarker defines UML / ER crow's-foot endpoint glyphs on edges.
type EdgeEndMarker uint8

const (
	MarkerNone EdgeEndMarker = iota
	MarkerArrow
	MarkerTriangleHollow // Inheritance / realization
	MarkerDiamondFilled  // Composition
	MarkerDiamondHollow  // Aggregation
	MarkerCrowOne        // ER: ||
	MarkerCrowZeroOne    // ER: o| / |o
	MarkerCrowMany       // ER: }| / |{
	MarkerCrowZeroMany   // ER: }o / o{
)

// PlacedSubgraph is a bounding box around grouped flowchart nodes.
type PlacedSubgraph struct {
	Label string
	Rect  Rect
}

// PlacedSeqNote is a positioned note box in a sequence diagram.
type PlacedSeqNote struct {
	Rect Rect
	Text string
}

// PlacedSeqDivider is a horizontal else/and line inside a sequence block.
type PlacedSeqDivider struct {
	Y     float32
	Label string
}

// PlacedSeqBlock is an alt/opt/loop/par frame in a sequence diagram.
type PlacedSeqBlock struct {
	Kind     string
	Label    string
	Rect     Rect
	Dividers []PlacedSeqDivider
}

// PlacedCard is a multi-section box used for erDiagram entities and classDiagram classes.
type PlacedCard struct {
	ID         string
	Title      string
	Stereotype string // e.g. <<interface>>
	Sections   [][]CardRow
	Rect       Rect
	HeaderH    float32
}

// CardRow is one line inside a PlacedCard section.
type CardRow struct {
	Left  string // type or visibility+signature
	Right string // name
	Badge string // PK, FK, UK
}

// PlacedGanttTick is a vertical grid line & date label in a Gantt chart.
type PlacedGanttTick struct {
	X     float32
	Label string
}

// PlacedGanttRow is a single task or milestone row in a Gantt chart.
type PlacedGanttRow struct {
	Label     string
	Section   string
	Bar       Rect
	Status    string // "", "done", "active", "crit", "milestone"
	RowY      float32
	RowH      float32
	SecIndex  int
	FirstInSec bool
}

// PlacedTimelineCol is a period column in a timeline diagram.
type PlacedTimelineCol struct {
	Section   string
	SecIndex  int
	Period    string
	AxisPt    Pt
	PeriodBox Rect
	Events    []PlacedTimelineEvent
}

// PlacedTimelineEvent is one event card under a timeline period.
type PlacedTimelineEvent struct {
	Rect Rect
	Text string
}

// PlacedGitLane is one horizontal branch track in a gitGraph.
type PlacedGitLane struct {
	Name       string
	Y          float32
	StartX     float32
	EndX       float32
	ColorIndex int
	LabelBox   Rect
}

// PlacedGitCommit is one commit dot on a gitGraph lane.
type PlacedGitCommit struct {
	ID         string
	Tag        string
	Type       string // NORMAL, REVERSE, HIGHLIGHT
	Pos        Pt
	ColorIndex int
}

// PlacedGitLink connects a parent commit to a child commit (branch fork or merge).
type PlacedGitLink struct {
	From       Pt
	To         Pt
	ColorIndex int
	IsMerge    bool
}

// PlacedNode is a laid-out node ready for GPU vector rendering.
type PlacedNode struct {
	ID    string
	Label string
	Shape NodeShape
	Rect  Rect
}

// PlacedEdge is a laid-out connector arrow with optional label.
type PlacedEdge struct {
	From        Pt
	To          Pt
	Mid         Pt
	Label       string
	Style       EdgeStyle
	Arrow       bool
	BackRef     bool // Curved arc if edge points backward or self-loops
	SelfLoop    bool
	StartMarker EdgeEndMarker
	EndMarker   EdgeEndMarker
}

// PlacedLifeline is a vertical sequence diagram lifeline.
type PlacedLifeline struct {
	ID    string
	Label string
	Box   Rect
	X     float32
	TopY  float32
	BotY  float32
}

// PlacedPieSlice is a computed angular wedge for a pie chart.
type PlacedPieSlice struct {
	Label      string
	Value      float64
	Percent    float64
	StartAngle float64 // Radians
	EndAngle   float64 // Radians
	ColorIndex int
}

// Layout holds all vector geometry needed to render a Mermaid diagram cleanly.
type Layout struct {
	Kind      DiagramKind
	Title     string
	Width     float32
	Height    float32
	Subgraphs []PlacedSubgraph
	Nodes     []PlacedNode
	Cards     []PlacedCard
	Edges     []PlacedEdge
	Lifelines []PlacedLifeline
	SeqBlocks []PlacedSeqBlock
	SeqNotes  []PlacedSeqNote
	PieCenter Pt
	PieRadius float32
	PieSlices []PlacedPieSlice

	// Gantt
	GanttHeaderY float32
	GanttChartX  float32
	GanttTicks   []PlacedGanttTick
	GanttRows    []PlacedGanttRow

	// Timeline
	TimelineAxisY float32
	TimelineCols  []PlacedTimelineCol

	// GitGraph
	GitLanes   []PlacedGitLane
	GitCommits []PlacedGitCommit
	GitLinks   []PlacedGitLink
}

// ComputeLayout computes deterministic vector geometry for Diagram d.
func ComputeLayout(d *Diagram) *Layout {
	if d == nil {
		return nil
	}
	switch d.Kind {
	case KindFlowchart, KindState:
		return layoutGraph(d)
	case KindSequence:
		return layoutSequence(d)
	case KindPie:
		return layoutPie(d)
	case KindER:
		return layoutER(d)
	case KindClass:
		return layoutClass(d)
	case KindGantt:
		return layoutGantt(d)
	case KindTimeline:
		return layoutTimeline(d)
	case KindGitGraph:
		return layoutGitGraph(d)
	default:
		return nil
	}
}

func measureLabel(label string, shape NodeShape) (float32, float32) {
	if shape == ShapeStartEnd {
		return 22, 22
	}
	lines := strings.Split(label, "\n")
	maxChars := 0
	for _, l := range lines {
		if len([]rune(l)) > maxChars {
			maxChars = len([]rune(l))
		}
	}
	w := float32(maxChars)*7.8 + 28
	if w < 78 {
		w = 78
	}
	if w > 240 {
		w = 240
	}
	h := float32(len(lines))*18 + 18
	if h < 38 {
		h = 38
	}
	if shape == ShapeDiamond {
		w += 24
		h += 18
	}
	if shape == ShapeCylinder {
		h += 14
	}
	if shape == ShapeCircle {
		size := float32(math.Max(float64(w), float64(h)))
		if size > 96 {
			size = 96
		}
		return size, size
	}
	return w, h
}

func layoutGraph(d *Diagram) *Layout {
	// Assign topological layers via BFS/longest-path with cycle guard.
	inDeg := make(map[string]int, len(d.Nodes))
	adj := make(map[string][]string, len(d.Nodes))
	for _, n := range d.Nodes {
		inDeg[n.ID] = 0
	}
	for _, e := range d.Edges {
		if e.From == e.To {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		inDeg[e.To]++
	}

	layer := make(map[string]int, len(d.Nodes))
	var queue []string
	for _, n := range d.Nodes {
		if inDeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	if len(queue) == 0 && len(d.Nodes) > 0 {
		queue = append(queue, d.Nodes[0].ID)
	}

	visited := make(map[string]int)
	maxLayer := 0
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, v := range adj[u] {
			if visited[v] > len(d.Nodes) {
				continue // Break cycles safely
			}
			visited[v]++
			if layer[u]+1 > layer[v] {
				layer[v] = layer[u] + 1
				if layer[v] > maxLayer {
					maxLayer = layer[v]
				}
				queue = append(queue, v)
			}
		}
	}

	// Group nodes per layer preserving input order.
	layers := make([][]*GraphNode, maxLayer+1)
	for _, n := range d.Nodes {
		l := layer[n.ID]
		layers[l] = append(layers[l], n)
	}
	if d.Direction == DirBT || d.Direction == DirRL {
		for i, j := 0, len(layers)-1; i < j; i, j = i+1, j-1 {
			layers[i], layers[j] = layers[j], layers[i]
		}
	}

	const (
		pad    float32 = 24
		gapX   float32 = 46
		gapY   float32 = 48
	)

	horizontal := d.Direction == DirLR || d.Direction == DirRL

	// Measure each node and compute layer spans.
	sizes := make(map[string]Pt, len(d.Nodes))
	layerMain := make([]float32, len(layers))
	layerCross := make([]float32, len(layers))
	var maxCross float32

	for li, grp := range layers {
		var mainMax, crossSum float32
		for idx, n := range grp {
			w, h := measureLabel(n.Label, n.Shape)
			sizes[n.ID] = Pt{X: w, Y: h}
			if horizontal {
				if w > mainMax {
					mainMax = w
				}
				crossSum += h
				if idx > 0 {
					crossSum += gapY * 0.65
				}
			} else {
				if h > mainMax {
					mainMax = h
				}
				crossSum += w
				if idx > 0 {
					crossSum += gapX * 0.75
				}
			}
		}
		layerMain[li] = mainMax
		layerCross[li] = crossSum
		if crossSum > maxCross {
			maxCross = crossSum
		}
	}

	out := &Layout{
		Kind:  d.Kind,
		Title: d.Title,
	}
	placedByID := make(map[string]Rect, len(d.Nodes))

	mainCursor := pad
	for li, grp := range layers {
		crossOffset := pad + (maxCross-layerCross[li])/2
		for _, n := range grp {
			sz := sizes[n.ID]
			var r Rect
			if horizontal {
				r = Rect{
					X: mainCursor + (layerMain[li]-sz.X)/2,
					Y: crossOffset,
					W: sz.X,
					H: sz.Y,
				}
				crossOffset += sz.Y + gapY*0.65
			} else {
				r = Rect{
					X: crossOffset,
					Y: mainCursor + (layerMain[li]-sz.Y)/2,
					W: sz.X,
					H: sz.Y,
				}
				crossOffset += sz.X + gapX*0.75
			}
			placedByID[n.ID] = r
			out.Nodes = append(out.Nodes, PlacedNode{
				ID:    n.ID,
				Label: n.Label,
				Shape: n.Shape,
				Rect:  r,
			})
		}
		if horizontal {
			mainCursor += layerMain[li] + gapX*1.3
		} else {
			mainCursor += layerMain[li] + gapY
		}
	}

	if horizontal {
		out.Width = mainCursor - gapX*1.3 + pad
		out.Height = maxCross + pad*2
	} else {
		out.Width = maxCross + pad*2
		out.Height = mainCursor - gapY + pad
	}

	// Compute subgraph bounding boxes around their member nodes.
	if len(d.Subgraphs) > 0 {
		seen := make(map[string]bool, len(d.Subgraphs))
		const (
			sgPadX   float32 = 14
			sgPadTop float32 = 26
			sgPadBot float32 = 14
		)
		var minX, minY float32 = pad, pad
		var maxX, maxY float32 = out.Width - pad, out.Height - pad
		for _, sg := range d.Subgraphs {
			if seen[sg] {
				continue
			}
			seen[sg] = true
			first := true
			var x0, y0, x1, y1 float32
			for _, n := range d.Nodes {
				if n.Subgraph != sg {
					continue
				}
				r, ok := placedByID[n.ID]
				if !ok {
					continue
				}
				if first {
					x0, y0, x1, y1 = r.X, r.Y, r.X+r.W, r.Y+r.H
					first = false
				} else {
					if r.X < x0 {
						x0 = r.X
					}
					if r.Y < y0 {
						y0 = r.Y
					}
					if r.X+r.W > x1 {
						x1 = r.X + r.W
					}
					if r.Y+r.H > y1 {
						y1 = r.Y + r.H
					}
				}
			}
			if first {
				continue
			}
			sgr := Rect{
				X: x0 - sgPadX,
				Y: y0 - sgPadTop,
				W: (x1 - x0) + sgPadX*2,
				H: (y1 - y0) + sgPadTop + sgPadBot,
			}
			if sgr.X < minX {
				minX = sgr.X
			}
			if sgr.Y < minY {
				minY = sgr.Y
			}
			if sgr.X+sgr.W > maxX {
				maxX = sgr.X + sgr.W
			}
			if sgr.Y+sgr.H > maxY {
				maxY = sgr.Y + sgr.H
			}
			out.Subgraphs = append(out.Subgraphs, PlacedSubgraph{Label: sg, Rect: sgr})
		}
		// Shift everything if a subgraph header expanded past the left/top margin.
		dx := pad - minX
		if dx < 0 {
			dx = 0
		}
		dy := pad - minY
		if dy < 0 {
			dy = 0
		}
		if dx > 0 || dy > 0 {
			for i := range out.Subgraphs {
				out.Subgraphs[i].Rect.X += dx
				out.Subgraphs[i].Rect.Y += dy
			}
			for i := range out.Nodes {
				out.Nodes[i].Rect.X += dx
				out.Nodes[i].Rect.Y += dy
				placedByID[out.Nodes[i].ID] = out.Nodes[i].Rect
			}
		}
		if w := maxX + dx + pad; w > out.Width {
			out.Width = w
		}
		if h := maxY + dy + pad; h > out.Height {
			out.Height = h
		}
	}

	for _, e := range d.Edges {
		fromR, ok1 := placedByID[e.From]
		toR, ok2 := placedByID[e.To]
		if !ok1 || !ok2 {
			continue
		}
		pFrom, pTo, back := connectRects(fromR, toR, horizontal)
		mid := Pt{X: (pFrom.X + pTo.X) / 2, Y: (pFrom.Y + pTo.Y) / 2}
		out.Edges = append(out.Edges, PlacedEdge{
			From:    pFrom,
			To:      pTo,
			Mid:     mid,
			Label:   e.Label,
			Style:   e.Style,
			Arrow:   e.Style != EdgeSolidLine,
			BackRef: back,
		})
	}
	return out
}

func connectRects(a, b Rect, horizontal bool) (Pt, Pt, bool) {
	ac := a.Center()
	bc := b.Center()
	if horizontal {
		if bc.X >= ac.X {
			return Pt{X: a.X + a.W, Y: ac.Y}, Pt{X: b.X, Y: bc.Y}, false
		}
		return Pt{X: a.X, Y: ac.Y}, Pt{X: b.X + b.W, Y: bc.Y}, true
	}
	if bc.Y >= ac.Y {
		return Pt{X: ac.X, Y: a.Y + a.H}, Pt{X: bc.X, Y: b.Y}, false
	}
	return Pt{X: ac.X, Y: a.Y}, Pt{X: bc.X, Y: b.Y + b.H}, true
}

func layoutSequence(d *Diagram) *Layout {
	const (
		pad       float32 = 24
		boxH      float32 = 34
		colGap    float32 = 48
		rowStep   float32 = 44
		topMargin float32 = 26
	)

	rowCount := d.SeqRowCount
	if rowCount < len(d.Messages) {
		rowCount = len(d.Messages)
	}
	if rowCount == 0 {
		rowCount = 1
	}

	out := &Layout{Kind: KindSequence, Title: d.Title}
	xByID := make(map[string]float32, len(d.Participants))
	xCursor := pad
	if len(d.SeqBlocks) > 0 {
		xCursor += 18 // Room for alt/loop frame left border
	}

	// Extra vertical margin if blocks exist so headers don't crowd lifelines.
	startY := pad + boxH + topMargin + 16
	if len(d.SeqBlocks) > 0 {
		startY += 12
	}
	botY := startY + float32(rowCount)*rowStep + 14

	for _, id := range d.Participants {
		lbl := d.ParticipantLabel[id]
		if lbl == "" {
			lbl = id
		}
		w, _ := measureLabel(lbl, ShapeRect)
		if w < 96 {
			w = 96
		}
		box := Rect{X: xCursor, Y: pad, W: w, H: boxH}
		cx := xCursor + w/2
		xByID[id] = cx
		out.Lifelines = append(out.Lifelines, PlacedLifeline{
			ID:    id,
			Label: lbl,
			Box:   box,
			X:     cx,
			TopY:  pad + boxH,
			BotY:  botY,
		})
		xCursor += w + colGap
	}

	rowY := func(r int) float32 {
		return startY + float32(r)*rowStep
	}

	minX := pad
	maxX := xCursor - colGap + pad
	if len(d.SeqBlocks) > 0 {
		maxX += 18
	}

	// Place alt/opt/loop/par blocks spanning participant columns.
	if len(out.Lifelines) > 0 {
		leftX := out.Lifelines[0].Box.X - 14
		lastLL := out.Lifelines[len(out.Lifelines)-1]
		rightX := lastLL.Box.X + lastLL.Box.W + 14
		for _, blk := range d.SeqBlocks {
			y0 := rowY(blk.StartRow) - 24
			y1 := rowY(blk.EndRow) + 22
			var divs []PlacedSeqDivider
			for _, dv := range blk.Dividers {
				divs = append(divs, PlacedSeqDivider{
					Y:     rowY(dv.Row) - 20,
					Label: dv.Label,
				})
			}
			out.SeqBlocks = append(out.SeqBlocks, PlacedSeqBlock{
				Kind:     blk.Kind,
				Label:    blk.Label,
				Rect:     Rect{X: leftX, Y: y0, W: rightX - leftX, H: y1 - y0},
				Dividers: divs,
			})
		}
	}

	// Place messages.
	for i, m := range d.Messages {
		fx, ok1 := xByID[m.From]
		tx, ok2 := xByID[m.To]
		if !ok1 || !ok2 {
			continue
		}
		rIdx := m.Row
		if rIdx == 0 && i > 0 && d.SeqRowCount == 0 {
			rIdx = i
		}
		y := rowY(rIdx)
		style := EdgeSolidArrow
		if m.Dashed {
			style = EdgeDashedArrow
		}
		selfLoop := m.From == m.To
		midX := (fx + tx) / 2
		if selfLoop {
			midX = fx + 44
			if fx+90 > maxX {
				maxX = fx + 90
			}
		}
		out.Edges = append(out.Edges, PlacedEdge{
			From:     Pt{X: fx, Y: y},
			To:       Pt{X: tx, Y: y},
			Mid:      Pt{X: midX, Y: y - 10},
			Label:    m.Label,
			Style:    style,
			Arrow:    true,
			SelfLoop: selfLoop,
		})
	}

	// Place sequence notes.
	for _, n := range d.SeqNotes {
		fx, ok := xByID[n.From]
		if !ok {
			continue
		}
		nw, nh := measureLabel(n.Text, ShapeRect)
		if nw < 104 {
			nw = 104
		}
		if nh > 34 {
			nh = 34
		}
		y := rowY(n.Row) - nh/2
		var rx float32
		switch n.Position {
		case "left":
			rx = fx - nw - 14
		case "right":
			rx = fx + 14
		default: // "over"
			if tx, ok2 := xByID[n.To]; ok2 && n.To != "" {
				lo, hi := fx, tx
				if lo > hi {
					lo, hi = hi, lo
				}
				span := hi - lo + 40
				if span > nw {
					nw = span
				}
				rx = (lo+hi)/2 - nw/2
			} else {
				rx = fx - nw/2
			}
		}
		if rx < minX {
			minX = rx
		}
		if rx+nw+pad > maxX {
			maxX = rx + nw + pad
		}
		out.SeqNotes = append(out.SeqNotes, PlacedSeqNote{
			Rect: Rect{X: rx, Y: y, W: nw, H: nh},
			Text: n.Text,
		})
	}

	// Shift right if a left-of note extended past left padding.
	if minX < pad {
		dx := pad - minX
		for i := range out.Lifelines {
			out.Lifelines[i].Box.X += dx
			out.Lifelines[i].X += dx
		}
		for i := range out.Edges {
			out.Edges[i].From.X += dx
			out.Edges[i].To.X += dx
			out.Edges[i].Mid.X += dx
		}
		for i := range out.SeqBlocks {
			out.SeqBlocks[i].Rect.X += dx
		}
		for i := range out.SeqNotes {
			out.SeqNotes[i].Rect.X += dx
		}
		maxX += dx
	}

	out.Width = maxX
	out.Height = botY + pad
	return out
}

func layoutPie(d *Diagram) *Layout {
	var total float64
	for _, s := range d.Slices {
		total += s.Value
	}
	if total <= 0 {
		total = 1
	}

	const radius float32 = 84
	out := &Layout{
		Kind:      KindPie,
		Title:     d.Title,
		PieCenter: Pt{X: 112, Y: 112},
		PieRadius: radius,
		Width:     420,
		Height:    224,
	}
	angle := -math.Pi / 2
	for i, s := range d.Slices {
		frac := s.Value / total
		sweep := frac * 2 * math.Pi
		out.PieSlices = append(out.PieSlices, PlacedPieSlice{
			Label:      s.Label,
			Value:      s.Value,
			Percent:    frac * 100,
			StartAngle: angle,
			EndAngle:   angle + sweep,
			ColorIndex: i,
		})
		angle += sweep
	}
	return out
}
