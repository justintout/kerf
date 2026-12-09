package mermaid

import (
	"fmt"
	"strings"
)

// ERAttribute is one column/field inside an erDiagram entity.
type ERAttribute struct {
	Type string
	Name string
	Key  string // PK, FK, UK, or ""
}

// EREntity is an entity table in an erDiagram.
type EREntity struct {
	Name  string
	Attrs []ERAttribute
}

// ERRelation connects two entities with crow's-foot cardinality.
type ERRelation struct {
	From      string
	To        string
	Label     string
	FromCard  EdgeEndMarker
	ToCard    EdgeEndMarker
	Dashed    bool
}

// ClassNode is a UML class/interface card in a classDiagram.
type ClassNode struct {
	Name       string
	Stereotype string
	Fields     []string
	Methods    []string
}

// ClassRelation connects two classes with UML arrow/diamond markers.
type ClassRelation struct {
	From        string
	To          string
	Label       string
	StartMarker EdgeEndMarker
	EndMarker   EdgeEndMarker
	Dashed      bool
}

func parseER(lines []string) (*Diagram, error) {
	d := &Diagram{
		Kind:      KindER,
		Direction: DirLR,
		EntityMap: make(map[string]*EREntity),
	}
	ensureEntity := func(name string) *EREntity {
		name = strings.Trim(strings.TrimSpace(name), `"'`)
		if name == "" {
			return nil
		}
		if e, ok := d.EntityMap[name]; ok {
			return e
		}
		e := &EREntity{Name: name}
		d.Entities = append(d.Entities, e)
		d.EntityMap[name] = e
		return e
	}

	var curEntity *EREntity
	for _, line := range lines {
		low := strings.ToLower(line)
		if curEntity != nil {
			if line == "}" {
				curEntity = nil
				continue
			}
			// Strip optional quoted comment at end of attribute line.
			attrLine := line
			if q := strings.IndexByte(attrLine, '"'); q >= 0 {
				attrLine = strings.TrimSpace(attrLine[:q])
			}
			fields := strings.Fields(attrLine)
			if len(fields) >= 2 {
				key := ""
				if len(fields) >= 3 {
					k := strings.ToUpper(strings.Trim(fields[2], ","))
					if k == "PK" || k == "FK" || k == "UK" {
						key = k
					}
				}
				curEntity.Attrs = append(curEntity.Attrs, ERAttribute{
					Type: fields[0],
					Name: fields[1],
					Key:  key,
				})
			}
			continue
		}

		if strings.HasPrefix(low, "direction ") {
			d.Direction = parseDir(line[len("direction "):], DirLR)
			continue
		}
		if strings.HasPrefix(low, "title ") || strings.HasPrefix(low, "title:") {
			d.Title = sanitizeLabel(strings.TrimPrefix(line[len("title"):], ":"))
			continue
		}

		// Entity block start: `USER {`
		if strings.HasSuffix(line, "{") && !strings.Contains(line, "--") && !strings.Contains(line, "..") {
			name := strings.TrimSpace(strings.TrimSuffix(line, "{"))
			curEntity = ensureEntity(name)
			continue
		}

		// Relationship line: `USER ||--o{ ORDER : places`
		if rel, ok := parseERRelation(line); ok {
			ensureEntity(rel.From)
			ensureEntity(rel.To)
			d.EREdges = append(d.EREdges, rel)
			continue
		}
	}

	if len(d.Entities) == 0 {
		return nil, fmt.Errorf("no erDiagram entities found")
	}
	return d, nil
}

func parseERRelation(line string) (ERRelation, bool) {
	mainPart := line
	label := ""
	if colon := strings.IndexByte(line, ':'); colon >= 0 {
		mainPart = strings.TrimSpace(line[:colon])
		label = sanitizeLabel(line[colon+1:])
	}

	// Find identifying (`--`) or non-identifying (`..`) connector.
	sepIdx := -1
	dashed := false
	if idx := strings.Index(mainPart, "--"); idx >= 2 {
		sepIdx = idx
	} else if idx := strings.Index(mainPart, ".."); idx >= 2 {
		sepIdx = idx
		dashed = true
	}
	if sepIdx < 2 || sepIdx+4 > len(mainPart) {
		return ERRelation{}, false
	}

	leftCardStr := mainPart[sepIdx-2 : sepIdx]
	rightCardStr := mainPart[sepIdx+2 : sepIdx+4]
	fromCard, ok1 := parseERCard(leftCardStr)
	toCard, ok2 := parseERCard(rightCardStr)
	if !ok1 || !ok2 {
		return ERRelation{}, false
	}

	from := strings.Trim(strings.TrimSpace(mainPart[:sepIdx-2]), `"'`)
	to := strings.Trim(strings.TrimSpace(mainPart[sepIdx+4:]), `"'`)
	if from == "" || to == "" {
		return ERRelation{}, false
	}
	return ERRelation{
		From:     from,
		To:       to,
		Label:    label,
		FromCard: fromCard,
		ToCard:   toCard,
		Dashed:   dashed,
	}, true
}

func parseERCard(s string) (EdgeEndMarker, bool) {
	switch s {
	case "||":
		return MarkerCrowOne, true
	case "|o", "o|":
		return MarkerCrowZeroOne, true
	case "}|", "|{":
		return MarkerCrowMany, true
	case "}o", "o{":
		return MarkerCrowZeroMany, true
	default:
		return MarkerNone, false
	}
}

func parseClass(lines []string) (*Diagram, error) {
	d := &Diagram{
		Kind:      KindClass,
		Direction: DirTD,
		ClassMap:  make(map[string]*ClassNode),
	}
	ensureClass := func(name string) *ClassNode {
		name = strings.Trim(strings.TrimSpace(name), "`\"'")
		if name == "" {
			return nil
		}
		if c, ok := d.ClassMap[name]; ok {
			return c
		}
		c := &ClassNode{Name: name}
		d.Classes = append(d.Classes, c)
		d.ClassMap[name] = c
		return c
	}

	addMember := func(c *ClassNode, raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		if strings.HasPrefix(raw, "<<") && strings.HasSuffix(raw, ">>") {
			c.Stereotype = raw
			return
		}
		if strings.Contains(raw, "(") {
			c.Methods = append(c.Methods, raw)
		} else {
			c.Fields = append(c.Fields, raw)
		}
	}

	var curClass *ClassNode
	for _, line := range lines {
		low := strings.ToLower(line)
		if curClass != nil {
			if line == "}" {
				curClass = nil
				continue
			}
			addMember(curClass, line)
			continue
		}

		if strings.HasPrefix(low, "direction ") {
			d.Direction = parseDir(line[len("direction "):], DirTD)
			continue
		}
		if strings.HasPrefix(low, "title ") || strings.HasPrefix(low, "title:") {
			d.Title = sanitizeLabel(strings.TrimPrefix(line[len("title"):], ":"))
			continue
		}
		if strings.HasPrefix(low, "note ") || strings.HasPrefix(low, "namespace ") || line == "}" {
			continue
		}

		// Standalone stereotype: `<<interface>> Reader`
		if strings.HasPrefix(line, "<<") {
			if closeIdx := strings.Index(line, ">>"); closeIdx > 0 {
				stereo := line[:closeIdx+2]
				name := strings.TrimSpace(line[closeIdx+2:])
				if c := ensureClass(name); c != nil {
					c.Stereotype = stereo
				}
				continue
			}
		}

		// Class declaration: `class Foo {` or `class Foo`
		if strings.HasPrefix(low, "class ") {
			rest := strings.TrimSpace(line[len("class "):])
			openBrace := strings.HasSuffix(rest, "{")
			if openBrace {
				rest = strings.TrimSpace(strings.TrimSuffix(rest, "{"))
			}
			// Ignore generic alias/label brackets after class name if present.
			if sp := strings.IndexByte(rest, ' '); sp > 0 {
				rest = strings.TrimSpace(rest[:sp])
			}
			c := ensureClass(rest)
			if openBrace {
				curClass = c
			}
			continue
		}

		// Relationship line (check before single-line member `Class : member`).
		if rel, ok := parseClassRelation(line); ok {
			ensureClass(rel.From)
			ensureClass(rel.To)
			d.ClassEdges = append(d.ClassEdges, rel)
			continue
		}

		// Single-line member: `Animal : +int age`
		if colon := strings.IndexByte(line, ':'); colon > 0 {
			name := strings.TrimSpace(line[:colon])
			member := strings.TrimSpace(line[colon+1:])
			if !strings.Contains(name, " ") {
				if c := ensureClass(name); c != nil {
					addMember(c, member)
				}
			}
		}
	}

	if len(d.Classes) == 0 {
		return nil, fmt.Errorf("no classDiagram classes found")
	}
	return d, nil
}

type classRelOp struct {
	op          string
	startMarker EdgeEndMarker
	endMarker   EdgeEndMarker
	dashed      bool
}

var classRelOps = []classRelOp{
	{"<|--", MarkerTriangleHollow, MarkerNone, false},
	{"--|>", MarkerNone, MarkerTriangleHollow, false},
	{"<|..", MarkerTriangleHollow, MarkerNone, true},
	{"..|>", MarkerNone, MarkerTriangleHollow, true},
	{"*--", MarkerDiamondFilled, MarkerNone, false},
	{"--*", MarkerNone, MarkerDiamondFilled, false},
	{"o--", MarkerDiamondHollow, MarkerNone, false},
	{"--o", MarkerNone, MarkerDiamondHollow, false},
	{"<--", MarkerArrow, MarkerNone, false},
	{"-->", MarkerNone, MarkerArrow, false},
	{"<..", MarkerArrow, MarkerNone, true},
	{"..>", MarkerNone, MarkerArrow, true},
	{"--", MarkerNone, MarkerNone, false},
	{"..", MarkerNone, MarkerNone, true},
}

func parseClassRelation(line string) (ClassRelation, bool) {
	mainPart := line
	label := ""
	if colon := strings.IndexByte(line, ':'); colon >= 0 {
		mainPart = strings.TrimSpace(line[:colon])
		label = sanitizeLabel(line[colon+1:])
	}

	for _, ro := range classRelOps {
		idx := strings.Index(mainPart, ro.op)
		if idx <= 0 {
			continue
		}
		left := stripTrailingQuote(strings.TrimSpace(mainPart[:idx]))
		right := stripLeadingQuote(strings.TrimSpace(mainPart[idx+len(ro.op):]))
		if left == "" || right == "" || strings.Contains(left, " ") || strings.Contains(right, " ") {
			continue
		}
		return ClassRelation{
			From:        left,
			To:          right,
			Label:       label,
			StartMarker: ro.startMarker,
			EndMarker:   ro.endMarker,
			Dashed:      ro.dashed,
		}, true
	}
	return ClassRelation{}, false
}

func stripTrailingQuote(s string) string {
	if strings.HasSuffix(s, `"`) {
		if q := strings.LastIndexByte(s[:len(s)-1], '"'); q > 0 {
			return strings.TrimSpace(s[:q])
		}
	}
	return s
}

func stripLeadingQuote(s string) string {
	if strings.HasPrefix(s, `"`) {
		if q := strings.IndexByte(s[1:], '"'); q >= 0 {
			return strings.TrimSpace(s[q+2:])
		}
	}
	return s
}

func parseDir(s string, fallback Direction) Direction {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "LR":
		return DirLR
	case "RL":
		return DirRL
	case "BT":
		return DirBT
	case "TD", "TB":
		return DirTD
	default:
		return fallback
	}
}

type cardEdgeSpec struct {
	from, to    string
	label       string
	startMarker EdgeEndMarker
	endMarker   EdgeEndMarker
	dashed      bool
}

func layoutER(d *Diagram) *Layout {
	cards := make([]PlacedCard, 0, len(d.Entities))
	for _, e := range d.Entities {
		var rows []CardRow
		for _, a := range e.Attrs {
			rows = append(rows, CardRow{Left: a.Type, Right: a.Name, Badge: a.Key})
		}
		var sections [][]CardRow
		if len(rows) > 0 {
			sections = append(sections, rows)
		}
		cards = append(cards, PlacedCard{
			ID:       e.Name,
			Title:    e.Name,
			Sections: sections,
		})
	}
	edges := make([]cardEdgeSpec, 0, len(d.EREdges))
	for _, r := range d.EREdges {
		edges = append(edges, cardEdgeSpec{
			from:        r.From,
			to:          r.To,
			label:       r.Label,
			startMarker: r.FromCard,
			endMarker:   r.ToCard,
			dashed:      r.Dashed,
		})
	}
	return layoutCardGraph(KindER, d.Title, d.Direction, cards, edges)
}

func layoutClass(d *Diagram) *Layout {
	cards := make([]PlacedCard, 0, len(d.Classes))
	for _, c := range d.Classes {
		var sections [][]CardRow
		if len(c.Fields) > 0 {
			rows := make([]CardRow, len(c.Fields))
			for i, f := range c.Fields {
				rows[i] = CardRow{Left: f}
			}
			sections = append(sections, rows)
		}
		if len(c.Methods) > 0 {
			rows := make([]CardRow, len(c.Methods))
			for i, m := range c.Methods {
				rows[i] = CardRow{Left: m}
			}
			sections = append(sections, rows)
		}
		cards = append(cards, PlacedCard{
			ID:         c.Name,
			Title:      c.Name,
			Stereotype: c.Stereotype,
			Sections:   sections,
		})
	}
	edges := make([]cardEdgeSpec, 0, len(d.ClassEdges))
	for _, r := range d.ClassEdges {
		edges = append(edges, cardEdgeSpec{
			from:        r.From,
			to:          r.To,
			label:       r.Label,
			startMarker: r.StartMarker,
			endMarker:   r.EndMarker,
			dashed:      r.Dashed,
		})
	}
	return layoutCardGraph(KindClass, d.Title, d.Direction, cards, edges)
}

func measureCard(c *PlacedCard) (float32, float32) {
	const (
		charW    float32 = 7.2
		rowH     float32 = 18
		padX     float32 = 24
		secPadY  float32 = 8
	)
	maxChars := len([]rune(c.Title)) + 2
	if len([]rune(c.Stereotype)) > maxChars {
		maxChars = len([]rune(c.Stereotype))
	}
	headerH := float32(28)
	if c.Stereotype != "" {
		headerH = 42
	}
	c.HeaderH = headerH

	h := headerH
	for _, sec := range c.Sections {
		h += secPadY
		for _, row := range sec {
			n := len([]rune(row.Left))
			if row.Right != "" {
				n += 2 + len([]rune(row.Right))
			}
			if row.Badge != "" {
				n += 5
			}
			if n > maxChars {
				maxChars = n
			}
			h += rowH
		}
	}
	if len(c.Sections) > 0 {
		h += 6
	}
	w := float32(maxChars)*charW + padX
	if w < 128 {
		w = 128
	}
	if w > 280 {
		w = 280
	}
	return w, h
}

func layoutCardGraph(kind DiagramKind, title string, dir Direction, cards []PlacedCard, edges []cardEdgeSpec) *Layout {
	inDeg := make(map[string]int, len(cards))
	adj := make(map[string][]string, len(cards))
	for _, c := range cards {
		inDeg[c.ID] = 0
	}
	for _, e := range edges {
		if e.from == e.to {
			continue
		}
		adj[e.from] = append(adj[e.from], e.to)
		inDeg[e.to]++
	}

	layer := make(map[string]int, len(cards))
	var queue []string
	for _, c := range cards {
		if inDeg[c.ID] == 0 {
			queue = append(queue, c.ID)
		}
	}
	if len(queue) == 0 && len(cards) > 0 {
		queue = append(queue, cards[0].ID)
	}

	visited := make(map[string]int)
	maxLayer := 0
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, v := range adj[u] {
			if visited[v] > len(cards) {
				continue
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

	layers := make([][]int, maxLayer+1)
	for i := range cards {
		l := layer[cards[i].ID]
		layers[l] = append(layers[l], i)
	}
	if dir == DirBT || dir == DirRL {
		for i, j := 0, len(layers)-1; i < j; i, j = i+1, j-1 {
			layers[i], layers[j] = layers[j], layers[i]
		}
	}

	const (
		pad  float32 = 24
		gapX float32 = 68
		gapY float32 = 56
	)
	horizontal := dir == DirLR || dir == DirRL

	sizes := make([]Pt, len(cards))
	layerMain := make([]float32, len(layers))
	layerCross := make([]float32, len(layers))
	var maxCross float32

	for li, grp := range layers {
		var mainMax, crossSum float32
		for idx, ci := range grp {
			w, h := measureCard(&cards[ci])
			sizes[ci] = Pt{X: w, Y: h}
			if horizontal {
				if w > mainMax {
					mainMax = w
				}
				crossSum += h
				if idx > 0 {
					crossSum += gapY * 0.7
				}
			} else {
				if h > mainMax {
					mainMax = h
				}
				crossSum += w
				if idx > 0 {
					crossSum += gapX * 0.65
				}
			}
		}
		layerMain[li] = mainMax
		layerCross[li] = crossSum
		if crossSum > maxCross {
			maxCross = crossSum
		}
	}

	out := &Layout{Kind: kind, Title: title}
	placedByID := make(map[string]Rect, len(cards))
	mainCursor := pad

	for li, grp := range layers {
		crossOffset := pad + (maxCross-layerCross[li])/2
		for _, ci := range grp {
			sz := sizes[ci]
			var r Rect
			if horizontal {
				r = Rect{
					X: mainCursor + (layerMain[li]-sz.X)/2,
					Y: crossOffset,
					W: sz.X,
					H: sz.Y,
				}
				crossOffset += sz.Y + gapY*0.7
			} else {
				r = Rect{
					X: crossOffset,
					Y: mainCursor + (layerMain[li]-sz.Y)/2,
					W: sz.X,
					H: sz.Y,
				}
				crossOffset += sz.X + gapX*0.65
			}
			cards[ci].Rect = r
			placedByID[cards[ci].ID] = r
			out.Cards = append(out.Cards, cards[ci])
		}
		if horizontal {
			mainCursor += layerMain[li] + gapX
		} else {
			mainCursor += layerMain[li] + gapY
		}
	}

	if horizontal {
		out.Width = mainCursor - gapX + pad
		out.Height = maxCross + pad*2
	} else {
		out.Width = maxCross + pad*2
		out.Height = mainCursor - gapY + pad
	}

	for _, e := range edges {
		fromR, ok1 := placedByID[e.from]
		toR, ok2 := placedByID[e.to]
		if !ok1 || !ok2 {
			continue
		}
		pFrom, pTo, back := connectRects(fromR, toR, horizontal)
		style := EdgeSolidLine
		if e.dashed {
			style = EdgeDashedArrow
		}
		out.Edges = append(out.Edges, PlacedEdge{
			From:        pFrom,
			To:          pTo,
			Mid:         Pt{X: (pFrom.X + pTo.X) / 2, Y: (pFrom.Y + pTo.Y) / 2},
			Label:       e.label,
			Style:       style,
			Arrow:       false,
			BackRef:     back,
			StartMarker: e.startMarker,
			EndMarker:   e.endMarker,
		})
	}
	return out
}
