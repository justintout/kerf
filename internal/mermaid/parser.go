package mermaid

import (
	"fmt"
	"strconv"
	"strings"
)

// DiagramKind identifies the parsed Mermaid diagram type.
type DiagramKind uint8

const (
	KindUnknown DiagramKind = iota
	KindFlowchart
	KindSequence
	KindState
	KindPie
)

// Direction controls flowchart/state layout orientation.
type Direction uint8

const (
	DirTD Direction = iota // Top-to-bottom (default)
	DirLR                  // Left-to-right
	DirBT                  // Bottom-to-top
	DirRL                  // Right-to-left
)

// NodeShape defines visual geometry for flowchart/state nodes.
type NodeShape uint8

const (
	ShapeRect NodeShape = iota
	ShapeRounded
	ShapeStadium
	ShapeDiamond
	ShapeCircle
	ShapeStartEnd
)

// EdgeStyle defines line stroke and arrowhead styling.
type EdgeStyle uint8

const (
	EdgeSolidArrow EdgeStyle = iota
	EdgeSolidLine
	EdgeDashedArrow
	EdgeThickArrow
)

// GraphNode represents a node in a flowchart or state diagram.
type GraphNode struct {
	ID       string
	Label    string
	Shape    NodeShape
	Subgraph string
}

// GraphEdge represents a directed or undirected connection between two nodes.
type GraphEdge struct {
	From  string
	To    string
	Label string
	Style EdgeStyle
}

// SeqMessage represents a message between two participants in a sequence diagram.
type SeqMessage struct {
	From   string
	To     string
	Label  string
	Dashed bool
}

// PieSlice represents a single slice in a Mermaid pie chart.
type PieSlice struct {
	Label string
	Value float64
}

// Diagram is the parsed AST for a Mermaid block.
type Diagram struct {
	Kind      DiagramKind
	Direction Direction
	Title     string

	// Flowchart / State
	Nodes       []*GraphNode
	NodeByID    map[string]*GraphNode
	Edges       []GraphEdge
	Subgraphs   []string

	// Sequence
	Participants []string
	ParticipantLabel map[string]string
	Messages     []SeqMessage

	// Pie
	Slices []PieSlice
}

// Parse parses a Mermaid source block into a Diagram AST.
func Parse(src string) (*Diagram, error) {
	lines := cleanLines(src)
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty mermaid diagram")
	}
	header := lines[0]
	lower := strings.ToLower(header)

	switch {
	case strings.HasPrefix(lower, "flowchart") || strings.HasPrefix(lower, "graph"):
		return parseFlowchart(lines)
	case strings.HasPrefix(lower, "sequencediagram"):
		return parseSequence(lines[1:])
	case strings.HasPrefix(lower, "statediagram"):
		return parseState(lines[1:])
	case strings.HasPrefix(lower, "pie"):
		return parsePie(lines)
	default:
		return &Diagram{Kind: KindUnknown}, fmt.Errorf("unsupported mermaid diagram type: %s", header)
	}
}

func cleanLines(src string) []string {
	var out []string
	for _, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") {
			continue
		}
		// Strip trailing inline comments
		if idx := strings.Index(line, "%%"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
			if line == "" {
				continue
			}
		}
		out = append(out, line)
	}
	return out
}

func parseFlowchart(lines []string) (*Diagram, error) {
	d := &Diagram{
		Kind:      KindFlowchart,
		Direction: DirTD,
		NodeByID:  make(map[string]*GraphNode),
	}
	hdrFields := strings.Fields(lines[0])
	if len(hdrFields) >= 2 {
		switch strings.ToUpper(strings.TrimSuffix(hdrFields[1], ";")) {
		case "LR":
			d.Direction = DirLR
		case "RL":
			d.Direction = DirRL
		case "BT":
			d.Direction = DirBT
		default:
			d.Direction = DirTD
		}
	}

	var subgraphStack []string
	for _, line := range lines[1:] {
		line = strings.TrimSuffix(line, ";")
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "classdef ") || strings.HasPrefix(low, "class ") ||
			strings.HasPrefix(low, "style ") || strings.HasPrefix(low, "linkstyle ") ||
			strings.HasPrefix(low, "click ") {
			continue
		}
		if strings.HasPrefix(low, "subgraph ") {
			sg := strings.TrimSpace(line[len("subgraph "):])
			sg = strings.Trim(sg, `"'`)
			subgraphStack = append(subgraphStack, sg)
			d.Subgraphs = append(d.Subgraphs, sg)
			continue
		}
		if low == "end" {
			if len(subgraphStack) > 0 {
				subgraphStack = subgraphStack[:len(subgraphStack)-1]
			}
			continue
		}
		curSub := ""
		if len(subgraphStack) > 0 {
			curSub = subgraphStack[len(subgraphStack)-1]
		}

		// Parse chained edges on a single line (e.g. A[Start] --> B{Check} -->|Yes| C[Done])
		parseFlowLine(d, line, curSub)
	}
	if len(d.Nodes) == 0 {
		return nil, fmt.Errorf("no flowchart nodes found")
	}
	return d, nil
}

type edgeToken struct {
	sep   string
	style EdgeStyle
}

var edgeTokens = []edgeToken{
	{"-.->", EdgeDashedArrow},
	{"==>", EdgeThickArrow},
	{"<-->", EdgeSolidArrow},
	{"-->", EdgeSolidArrow},
	{"---", EdgeSolidLine},
	{"->", EdgeSolidArrow},
}

func parseFlowLine(d *Diagram, line, subgraph string) {
	rest := strings.TrimSpace(line)
	var prevID string

	for rest != "" {
		// Find the earliest edge operator outside quotes/brackets
		pos, tok := findNextEdgeOp(rest)
		if pos < 0 {
			// Single node declaration or tail of chain
			id := ensureNodeExpr(d, rest, subgraph)
			_ = id
			break
		}

		leftExpr := strings.TrimSpace(rest[:pos])
		afterOp := strings.TrimSpace(rest[pos+len(tok.sep):])

		// Handle "-- label -->" inline label style if leftExpr ends with "-- label"
		label := ""
		if strings.HasPrefix(afterOp, "|") {
			if endPipe := strings.Index(afterOp[1:], "|"); endPipe >= 0 {
				label = strings.TrimSpace(afterOp[1 : 1+endPipe])
				afterOp = strings.TrimSpace(afterOp[2+endPipe:])
			}
		} else if idx := strings.LastIndex(leftExpr, " -- "); idx > 0 {
			label = strings.TrimSpace(leftExpr[idx+4:])
			leftExpr = strings.TrimSpace(leftExpr[:idx])
		}

		fromID := prevID
		if leftExpr != "" {
			fromID = ensureNodeExpr(d, leftExpr, subgraph)
		}

		// Find where the right-hand node expression ends (either next edge op or end of line)
		nextPos, _ := findNextEdgeOp(afterOp)
		var rightExpr string
		if nextPos >= 0 {
			rightExpr = strings.TrimSpace(afterOp[:nextPos])
			// Check if rightExpr contains trailing " -- label" for next arrow
			if idx := strings.LastIndex(rightExpr, " -- "); idx > 0 {
				rightOnly := strings.TrimSpace(rightExpr[:idx])
				toID := ensureNodeExpr(d, rightOnly, subgraph)
				if fromID != "" && toID != "" {
					d.Edges = append(d.Edges, GraphEdge{
						From:  fromID,
						To:    toID,
						Label: sanitizeLabel(label),
						Style: tok.style,
					})
				}
				prevID = toID
				rest = strings.TrimSpace(afterOp[idx:])
				continue
			}
			rest = strings.TrimSpace(afterOp[nextPos:])
		} else {
			rightExpr = afterOp
			rest = ""
		}

		toID := ensureNodeExpr(d, rightExpr, subgraph)
		if fromID != "" && toID != "" {
			d.Edges = append(d.Edges, GraphEdge{
				From:  fromID,
				To:    toID,
				Label: sanitizeLabel(label),
				Style: tok.style,
			})
		}
		prevID = toID
	}
}

func findNextEdgeOp(s string) (int, edgeToken) {
	inQuote := false
	bracketDepth := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		switch ch {
		case '[', '(', '{':
			bracketDepth++
		case ']', ')', '}':
			if bracketDepth > 0 {
				bracketDepth--
			}
		}
		if bracketDepth > 0 {
			continue
		}
		for _, tok := range edgeTokens {
			if strings.HasPrefix(s[i:], tok.sep) {
				return i, tok
			}
		}
	}
	return -1, edgeToken{}
}

func ensureNodeExpr(d *Diagram, expr, subgraph string) string {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return ""
	}
	id, label, shape, hasExplicitLabel := parseNodeExpr(expr)
	if id == "" {
		return ""
	}
	if existing, ok := d.NodeByID[id]; ok {
		if hasExplicitLabel {
			existing.Label = label
			existing.Shape = shape
		}
		if existing.Subgraph == "" && subgraph != "" {
			existing.Subgraph = subgraph
		}
		return id
	}
	node := &GraphNode{
		ID:       id,
		Label:    label,
		Shape:    shape,
		Subgraph: subgraph,
	}
	d.Nodes = append(d.Nodes, node)
	d.NodeByID[id] = node
	return id
}

func parseNodeExpr(expr string) (id, label string, shape NodeShape, explicit bool) {
	// Strip optional Mermaid class suffix (e.g. A[Hi]:::cls)
	if idx := strings.Index(expr, ":::"); idx >= 0 {
		expr = strings.TrimSpace(expr[:idx])
	}
	openIdx := strings.IndexAny(expr, "[({")
	if openIdx < 0 {
		cleanID := strings.TrimSpace(expr)
		return cleanID, cleanID, ShapeRect, false
	}
	id = strings.TrimSpace(expr[:openIdx])
	rest := strings.TrimSpace(expr[openIdx:])
	shape = ShapeRect

	switch {
	case strings.HasPrefix(rest, "([") && strings.HasSuffix(rest, "])"):
		shape = ShapeStadium
		label = rest[2 : len(rest)-2]
	case strings.HasPrefix(rest, "((") && strings.HasSuffix(rest, "))"):
		shape = ShapeCircle
		label = rest[2 : len(rest)-2]
	case strings.HasPrefix(rest, "[(") && strings.HasSuffix(rest, ")]"):
		shape = ShapeStadium
		label = rest[2 : len(rest)-2]
	case strings.HasPrefix(rest, "{{") && strings.HasSuffix(rest, "}}"):
		shape = ShapeDiamond
		label = rest[2 : len(rest)-2]
	case strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]"):
		shape = ShapeRect
		label = rest[1 : len(rest)-1]
	case strings.HasPrefix(rest, "(") && strings.HasSuffix(rest, ")"):
		shape = ShapeRounded
		label = rest[1 : len(rest)-1]
	case strings.HasPrefix(rest, "{") && strings.HasSuffix(rest, "}"):
		shape = ShapeDiamond
		label = rest[1 : len(rest)-1]
	default:
		label = rest
	}
	label = sanitizeLabel(label)
	if label == "" {
		label = id
	}
	return id, label, shape, true
}

func sanitizeLabel(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = strings.ReplaceAll(s, "<br>", "\n")
	return s
}

func parseSequence(lines []string) (*Diagram, error) {
	d := &Diagram{
		Kind:             KindSequence,
		ParticipantLabel: make(map[string]string),
	}
	addParticipant := func(id, label string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, exists := d.ParticipantLabel[id]; !exists {
			d.Participants = append(d.Participants, id)
		}
		if label != "" {
			d.ParticipantLabel[id] = sanitizeLabel(label)
		} else if d.ParticipantLabel[id] == "" {
			d.ParticipantLabel[id] = id
		}
	}

	seqArrows := []struct {
		op     string
		dashed bool
	}{
		{"-->>", true},
		{"->>", false},
		{"-->", true},
		{"->", false},
		{"--x", true},
		{"-x", false},
	}

	for _, line := range lines {
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "participant ") || strings.HasPrefix(low, "actor ") {
			rest := strings.TrimSpace(line[strings.IndexByte(line, ' ')+1:])
			if idx := strings.Index(strings.ToLower(rest), " as "); idx > 0 {
				addParticipant(rest[:idx], rest[idx+4:])
			} else {
				addParticipant(rest, rest)
			}
			continue
		}
		if strings.HasPrefix(low, "note ") || strings.HasPrefix(low, "loop ") ||
			strings.HasPrefix(low, "alt ") || strings.HasPrefix(low, "else") ||
			low == "end" || strings.HasPrefix(low, "activate ") || strings.HasPrefix(low, "deactivate ") {
			continue
		}
		for _, arr := range seqArrows {
			if idx := strings.Index(line, arr.op); idx > 0 {
				from := strings.TrimSpace(line[:idx])
				right := strings.TrimSpace(line[idx+len(arr.op):])
				to := right
				msg := ""
				if colon := strings.IndexByte(right, ':'); colon >= 0 {
					to = strings.TrimSpace(right[:colon])
					msg = sanitizeLabel(right[colon+1:])
				}
				to = strings.TrimLeft(to, "+-")
				addParticipant(from, "")
				addParticipant(to, "")
				d.Messages = append(d.Messages, SeqMessage{
					From:   from,
					To:     to,
					Label:  msg,
					Dashed: arr.dashed,
				})
				break
			}
		}
	}
	if len(d.Participants) == 0 {
		return nil, fmt.Errorf("no sequence participants found")
	}
	return d, nil
}

func parseState(lines []string) (*Diagram, error) {
	d := &Diagram{
		Kind:      KindState,
		Direction: DirTD,
		NodeByID:  make(map[string]*GraphNode),
	}
	starCount := 0
	resolveState := func(raw string, isFrom bool) string {
		s := strings.TrimSpace(raw)
		if s == "[*]" {
			starCount++
			id := fmt.Sprintf("__star_%d", starCount)
			if isFrom {
				id = "__start"
			} else {
				id = "__end"
			}
			if _, ok := d.NodeByID[id]; !ok {
				n := &GraphNode{ID: id, Label: "", Shape: ShapeStartEnd}
				d.Nodes = append(d.Nodes, n)
				d.NodeByID[id] = n
			}
			return id
		}
		if _, ok := d.NodeByID[s]; !ok {
			n := &GraphNode{ID: s, Label: s, Shape: ShapeRounded}
			d.Nodes = append(d.Nodes, n)
			d.NodeByID[s] = n
		}
		return s
	}

	for _, line := range lines {
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "direction ") {
			dir := strings.ToUpper(strings.TrimSpace(line[len("direction "):]))
			if dir == "LR" {
				d.Direction = DirLR
			}
			continue
		}
		if idx := strings.Index(line, "-->"); idx > 0 {
			left := strings.TrimSpace(line[:idx])
			right := strings.TrimSpace(line[idx+3:])
			label := ""
			if colon := strings.IndexByte(right, ':'); colon >= 0 {
				label = sanitizeLabel(right[colon+1:])
				right = strings.TrimSpace(right[:colon])
			}
			from := resolveState(left, true)
			to := resolveState(right, false)
			d.Edges = append(d.Edges, GraphEdge{
				From:  from,
				To:    to,
				Label: label,
				Style: EdgeSolidArrow,
			})
		}
	}
	if len(d.Nodes) == 0 {
		return nil, fmt.Errorf("no states found")
	}
	return d, nil
}

func parsePie(lines []string) (*Diagram, error) {
	d := &Diagram{Kind: KindPie}
	hdr := strings.TrimSpace(lines[0])
	if idx := strings.Index(strings.ToLower(hdr), "title "); idx >= 0 {
		d.Title = sanitizeLabel(hdr[idx+6:])
	}
	for _, line := range lines[1:] {
		if strings.HasPrefix(strings.ToLower(line), "title ") {
			d.Title = sanitizeLabel(line[6:])
			continue
		}
		colon := strings.LastIndexByte(line, ':')
		if colon < 0 {
			continue
		}
		lbl := sanitizeLabel(line[:colon])
		valStr := strings.TrimSpace(line[colon+1:])
		v, err := strconv.ParseFloat(valStr, 64)
		if err != nil || v <= 0 {
			continue
		}
		d.Slices = append(d.Slices, PieSlice{Label: lbl, Value: v})
	}
	if len(d.Slices) == 0 {
		return nil, fmt.Errorf("no pie slices found")
	}
	return d, nil
}
