package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/mermaid"
)

func mermaidPalette(th config.Theme) []color.NRGBA {
	return []color.NRGBA{
		th.Accent, th.Tip, th.Note, th.Warning, th.Caution, th.Info, th.SynType, th.SynAttr,
	}
}

func drawCylinder(ops *op.Ops, x0, y0, x1, y1 float32, fill, stroke color.NRGBA, strokeW float32) {
	if x1-x0 < 4 || y1-y0 < 12 {
		return
	}
	ry := (y1 - y0) * 0.16
	if ry > 10 {
		ry = 10
	}
	topEllipse := image.Rect(int(x0), int(y0), int(x1), int(y0+ry*2))
	botEllipse := image.Rect(int(x0), int(y1-ry*2), int(x1), int(y1))
	bodyRect := image.Rect(int(x0), int(y0+ry), int(x1), int(y1-ry))

	// Fill bottom cap, rectangular body, and top cap.
	paint.FillShape(ops, fill, clip.Ellipse(botEllipse).Op(ops))
	fillRect(ops, bodyRect, fill)
	paint.FillShape(ops, fill, clip.Ellipse(topEllipse).Op(ops))

	// Stroke side walls.
	drawLine(ops, f32.Pt(x0, y0+ry), f32.Pt(x0, y1-ry), strokeW, stroke, false)
	drawLine(ops, f32.Pt(x1, y0+ry), f32.Pt(x1, y1-ry), strokeW, stroke, false)

	// Stroke bottom arc (front half of bottom ellipse).
	cx := (x0 + x1) / 2
	rx := (x1 - x0) / 2
	cyBot := y1 - ry
	var arc clip.Path
	arc.Begin(ops)
	const steps = 16
	for i := 0; i <= steps; i++ {
		ang := math.Pi * float64(i) / float64(steps)
		pt := f32.Pt(cx+rx*float32(math.Cos(ang)), cyBot+ry*float32(math.Sin(ang)))
		if i == 0 {
			arc.MoveTo(pt)
		} else {
			arc.LineTo(pt)
		}
	}
	paint.FillShape(ops, stroke, clip.Stroke{Path: arc.End(), Width: strokeW}.Op())

	// Stroke top ellipse rim.
	paint.FillShape(ops, stroke, clip.Stroke{Path: clip.Ellipse(topEllipse).Path(ops), Width: strokeW}.Op())
}

func drawEdgeMarker(ops *op.Ops, from, to f32.Point, marker mermaid.EdgeEndMarker, s float32, stroke, bg color.NRGBA) {
	if marker == mermaid.MarkerNone {
		return
	}
	dx := to.X - from.X
	dy := to.Y - from.Y
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist < 1 {
		return
	}
	ux, uy := dx/dist, dy/dist // unit vector pointing toward `to`
	px, py := -uy, ux          // perpendicular unit vector

	switch marker {
	case mermaid.MarkerArrow:
		drawArrowHead(ops, from, to, 7.5*s, stroke)

	case mermaid.MarkerTriangleHollow:
		sz := 9 * s
		left := f32.Pt(to.X-ux*sz+px*(sz*0.58), to.Y-uy*sz+py*(sz*0.58))
		right := f32.Pt(to.X-ux*sz-px*(sz*0.58), to.Y-uy*sz-py*(sz*0.58))
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(to)
		p.LineTo(left)
		p.LineTo(right)
		p.Close()
		spec := p.End()
		paint.FillShape(ops, bg, clip.Outline{Path: spec}.Op())
		paint.FillShape(ops, stroke, clip.Stroke{Path: spec, Width: 1.5}.Op())

	case mermaid.MarkerDiamondFilled, mermaid.MarkerDiamondHollow:
		sz := 6.5 * s
		mid := f32.Pt(to.X-ux*sz, to.Y-uy*sz)
		tail := f32.Pt(to.X-ux*(sz*2), to.Y-uy*(sz*2))
		left := f32.Pt(mid.X+px*(sz*0.65), mid.Y+py*(sz*0.65))
		right := f32.Pt(mid.X-px*(sz*0.65), mid.Y-py*(sz*0.65))
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(to)
		p.LineTo(left)
		p.LineTo(tail)
		p.LineTo(right)
		p.Close()
		spec := p.End()
		fillCol := bg
		if marker == mermaid.MarkerDiamondFilled {
			fillCol = stroke
		}
		paint.FillShape(ops, fillCol, clip.Outline{Path: spec}.Op())
		paint.FillShape(ops, stroke, clip.Stroke{Path: spec, Width: 1.5}.Op())

	case mermaid.MarkerCrowOne, mermaid.MarkerCrowZeroOne, mermaid.MarkerCrowMany, mermaid.MarkerCrowZeroMany:
		bar := 6 * s
		drawTick := func(offset float32) {
			c := f32.Pt(to.X-ux*offset, to.Y-uy*offset)
			drawLine(ops,
				f32.Pt(c.X+px*bar, c.Y+py*bar),
				f32.Pt(c.X-px*bar, c.Y-py*bar),
				1.5, stroke, false,
			)
		}
		drawFoot := func() {
			base := f32.Pt(to.X-ux*(10*s), to.Y-uy*(10*s))
			drawLine(ops, base, f32.Pt(to.X+px*bar, to.Y+py*bar), 1.4, stroke, false)
			drawLine(ops, base, f32.Pt(to.X-px*bar, to.Y-py*bar), 1.4, stroke, false)
		}
		drawRing := func(offset float32) {
			c := f32.Pt(to.X-ux*offset, to.Y-uy*offset)
			drawCircle(ops, c, 3.6*s, bg, stroke, 1.4)
		}

		switch marker {
		case mermaid.MarkerCrowOne:
			drawTick(5 * s)
			drawTick(10 * s)
		case mermaid.MarkerCrowZeroOne:
			drawTick(5 * s)
			drawRing(12 * s)
		case mermaid.MarkerCrowMany:
			drawFoot()
			drawTick(11 * s)
		case mermaid.MarkerCrowZeroMany:
			drawFoot()
			drawRing(14 * s)
		}
	}
}

func paintMermaidCards(gtx layout.Context, fonts *FontSet, th config.Theme, ml *mermaid.Layout, s float32) {
	// 1. Relationship lines and UML / crow's-foot markers.
	for _, e := range ml.Edges {
		p0 := f32.Pt(e.From.X*s, e.From.Y*s)
		p1 := f32.Pt(e.To.X*s, e.To.Y*s)
		dashed := e.Style == mermaid.EdgeDashedArrow
		drawLine(gtx.Ops, p0, p1, 1.5, th.FgMuted, dashed)
		drawEdgeMarker(gtx.Ops, p1, p0, e.StartMarker, s, th.FgMuted, th.BgSubtle)
		drawEdgeMarker(gtx.Ops, p0, p1, e.EndMarker, s, th.FgMuted, th.BgSubtle)
		if e.Label != "" {
			paintCenteredPill(gtx, fonts, th, f32.Pt(e.Mid.X*s, e.Mid.Y*s), e.Label, unit.Sp(10))
		}
	}

	// 2. Entity / Class cards.
	for _, c := range ml.Cards {
		r := image.Rect(
			int(c.Rect.X*s),
			int(c.Rect.Y*s),
			int((c.Rect.X+c.Rect.W)*s),
			int((c.Rect.Y+c.Rect.H)*s),
		)
		rad := int(6 * s)
		hdrH := int(c.HeaderH * s)

		fillRRect(gtx.Ops, r, rad, th.BgElevated)
		// Tinted header strip
		hdrRect := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+hdrH)
		fillRRect(gtx.Ops, hdrRect, rad, config.WithAlpha(th.Accent, 32))
		if len(c.Sections) > 0 {
			// Square off the bottom corners of the header tint.
			fillRect(gtx.Ops, image.Rect(r.Min.X, r.Min.Y+hdrH-rad, r.Max.X, r.Min.Y+hdrH), config.WithAlpha(th.Accent, 32))
		}
		strokeRRect(gtx.Ops, r, rad, 1.4, th.Accent)

		// Header text (optional stereotype + title)
		if c.Stereotype != "" {
			sr := image.Rect(r.Min.X, r.Min.Y+int(3*s), r.Max.X, r.Min.Y+int(18*s))
			paintCenteredText(gtx, fonts, fonts.Body(font.Normal, font.Italic), unit.Sp(9.5), th.FgMuted, sr, c.Stereotype)
			tr := image.Rect(r.Min.X, r.Min.Y+int(17*s), r.Max.X, r.Min.Y+hdrH)
			paintCenteredText(gtx, fonts, fonts.Body(font.SemiBold, font.Regular), unit.Sp(11.5), th.FgHeading, tr, c.Title)
		} else {
			paintCenteredText(gtx, fonts, fonts.Body(font.SemiBold, font.Regular), unit.Sp(11.5), th.FgHeading, hdrRect, c.Title)
		}

		// Sections & rows
		y := r.Min.Y + hdrH
		for _, sec := range c.Sections {
			drawLine(gtx.Ops, f32.Pt(float32(r.Min.X), float32(y)), f32.Pt(float32(r.Max.X), float32(y)), 1, config.WithAlpha(th.Border, 200), false)
			y += int(6 * s)
			for _, row := range sec {
				lx := r.Min.X + int(10*s)
				maxRowW := max(20, r.Dx()-int(20*s))
				if row.Right != "" {
					// ER attribute row: type + name + optional PK/FK/UK pill
					text := row.Left + " " + row.Right
					if row.Badge != "" {
						badgeW := int(24 * s)
						br := image.Rect(r.Max.X-int(8*s)-badgeW, y+int(1*s), r.Max.X-int(8*s), y+int(15*s))
						badgeCol := th.Accent
						if row.Badge == "FK" {
							badgeCol = th.Note
						} else if row.Badge == "UK" {
							badgeCol = th.Tip
						}
						fillRRect(gtx.Ops, br, int(3*s), config.WithAlpha(badgeCol, 38))
						paintCenteredText(gtx, fonts, fonts.Mono(font.SemiBold, font.Regular), unit.Sp(8.5), badgeCol, br, row.Badge)
						maxRowW -= badgeW + int(6*s)
					}
					off := op.Offset(image.Pt(lx, y)).Push(gtx.Ops)
					lgtx := gtx
					lgtx.Constraints.Min = image.Point{}
					lgtx.Constraints.Max.X = max(16, maxRowW)
					layoutSingleLineLabel(lgtx, fonts, fonts.Mono(font.Normal, font.Regular), unit.Sp(10), th.Fg, text)
					off.Pop()
				} else {
					off := op.Offset(image.Pt(lx, y)).Push(gtx.Ops)
					lgtx := gtx
					lgtx.Constraints.Min = image.Point{}
					lgtx.Constraints.Max.X = maxRowW
					layoutSingleLineLabel(lgtx, fonts, fonts.Mono(font.Normal, font.Regular), unit.Sp(10), th.Fg, row.Left)
					off.Pop()
				}
				y += int(18 * s)
			}
			y += int(2 * s)
		}
	}
}

func paintMermaidGantt(gtx layout.Context, fonts *FontSet, th config.Theme, ml *mermaid.Layout, s float32) {
	hdrY := ml.GanttHeaderY * s
	botY := (ml.Height - 16) * s

	// 1. Vertical time grid & tick labels.
	for _, tk := range ml.GanttTicks {
		x := tk.X * s
		drawLine(gtx.Ops, f32.Pt(x, hdrY), f32.Pt(x, botY), 1, config.WithAlpha(th.Border, 130), true)
		paintCenteredText(
			gtx, fonts, fonts.Mono(font.Normal, font.Regular), unit.Sp(9.5), th.FgMuted,
			image.Rect(int(x-36*s), int(hdrY-20*s), int(x+36*s), int(hdrY-2*s)),
			tk.Label,
		)
	}
	drawLine(gtx.Ops, f32.Pt(ml.GanttChartX*s, hdrY), f32.Pt((ml.Width-24)*s, hdrY), 1.2, th.Border, false)

	palette := mermaidPalette(th)

	// 2. Section headers, task labels, and bars.
	for _, row := range ml.GanttRows {
		ry := row.RowY * s
		if row.FirstInSec && row.Section != "" {
			secRect := image.Rect(int(12*s), int(ry-18*s), int((ml.Width-12)*s), int(ry-2*s))
			fillRRect(gtx.Ops, secRect, int(3*s), config.WithAlpha(th.BgElevated, 150))
			off := op.Offset(image.Pt(int(18*s), int(ry-16*s))).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints.Min = image.Point{}
			lgtx.Constraints.Max.X = int((ml.Width - 36) * s)
			layoutSingleLineLabel(lgtx, fonts, fonts.Body(font.SemiBold, font.Regular), unit.Sp(10), th.Accent, row.Section)
			off.Pop()
		}

		// Left task label
		off := op.Offset(image.Pt(int(20*s), int(ry+7*s))).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints.Min = image.Point{}
		lgtx.Constraints.Max.X = max(24, int((ml.GanttChartX-28)*s))
		layoutSingleLineLabel(lgtx, fonts, fonts.Body(font.Normal, font.Regular), unit.Sp(10.5), th.Fg, row.Label)
		off.Pop()

		// Bar or milestone diamond
		bx0, by0 := row.Bar.X*s, row.Bar.Y*s
		bx1, by1 := (row.Bar.X+row.Bar.W)*s, (row.Bar.Y+row.Bar.H)*s
		if row.Status == "milestone" {
			drawDiamond(gtx.Ops, bx0, by0, bx1, by1, th.Warning, th.FgHeading, 1.4)
			continue
		}

		var barFill color.NRGBA
		switch row.Status {
		case "crit":
			barFill = th.Caution
		case "active":
			barFill = th.Accent
		case "done":
			barFill = config.WithAlpha(th.FgMuted, 140)
		default:
			barFill = palette[row.SecIndex%len(palette)]
		}
		br := image.Rect(int(bx0), int(by0), max(int(bx0)+4, int(bx1)), int(by1))
		fillRRect(gtx.Ops, br, int(4*s), barFill)
	}
}

func paintMermaidTimeline(gtx layout.Context, fonts *FontSet, th config.Theme, ml *mermaid.Layout, s float32) {
	if len(ml.TimelineCols) == 0 {
		return
	}
	palette := mermaidPalette(th)
	axisY := ml.TimelineAxisY * s

	// Horizontal chronological spine.
	firstX := ml.TimelineCols[0].AxisPt.X * s
	lastX := ml.TimelineCols[len(ml.TimelineCols)-1].AxisPt.X * s
	drawLine(gtx.Ops, f32.Pt(firstX-18*s, axisY), f32.Pt(lastX+22*s, axisY), 2, th.Border, false)
	drawArrowHead(gtx.Ops, f32.Pt(firstX, axisY), f32.Pt(lastX+26*s, axisY), 7*s, th.Border)

	// Section labels spanning consecutive columns.
	for i := 0; i < len(ml.TimelineCols); {
		sec := ml.TimelineCols[i].Section
		j := i + 1
		for j < len(ml.TimelineCols) && ml.TimelineCols[j].Section == sec {
			j++
		}
		if sec != "" {
			col := palette[ml.TimelineCols[i].SecIndex%len(palette)]
			x0 := ml.TimelineCols[i].PeriodBox.X * s
			lastBox := ml.TimelineCols[j-1].PeriodBox
			x1 := (lastBox.X + lastBox.W) * s
			sr := image.Rect(int(x0), int(16*s), int(x1), int(34*s))
			fillRRect(gtx.Ops, sr, int(4*s), config.WithAlpha(col, 32))
			paintCenteredText(gtx, fonts, fonts.Body(font.SemiBold, font.Regular), unit.Sp(10), col, sr, sec)
		}
		i = j
	}

	// Period headers, axis markers, and stacked event cards.
	for _, tc := range ml.TimelineCols {
		col := palette[tc.SecIndex%len(palette)]
		pr := image.Rect(
			int(tc.PeriodBox.X*s),
			int(tc.PeriodBox.Y*s),
			int((tc.PeriodBox.X+tc.PeriodBox.W)*s),
			int((tc.PeriodBox.Y+tc.PeriodBox.H)*s),
		)
		fillRRect(gtx.Ops, pr, int(5*s), config.WithAlpha(col, 36))
		strokeRRect(gtx.Ops, pr, int(5*s), 1.4, col)
		paintCenteredText(gtx, fonts, fonts.Body(font.SemiBold, font.Regular), unit.Sp(11), th.FgHeading, pr, tc.Period)

		// Spine dot & vertical connector
		ax := tc.AxisPt.X * s
		drawLine(gtx.Ops, f32.Pt(ax, float32(pr.Max.Y)), f32.Pt(ax, axisY), 1.4, col, false)
		drawCircle(gtx.Ops, f32.Pt(ax, axisY), 5*s, col, th.Bg, 1.5)

		if len(tc.Events) > 0 {
			lastEv := tc.Events[len(tc.Events)-1]
			drawLine(gtx.Ops, f32.Pt(ax, axisY+5*s), f32.Pt(ax, (lastEv.Rect.Y+4)*s), 1.2, config.WithAlpha(col, 130), true)
		}
		for _, ev := range tc.Events {
			er := image.Rect(
				int(ev.Rect.X*s),
				int(ev.Rect.Y*s),
				int((ev.Rect.X+ev.Rect.W)*s),
				int((ev.Rect.Y+ev.Rect.H)*s),
			)
			fillRRect(gtx.Ops, er, int(5*s), th.BgElevated)
			strokeRRect(gtx.Ops, er, int(5*s), 1.2, config.WithAlpha(col, 140))
			paintWrappedNodeLabel(gtx, fonts, th, er, ev.Text, unit.Sp(10))
		}
	}
}

func paintMermaidGitGraph(gtx layout.Context, fonts *FontSet, th config.Theme, ml *mermaid.Layout, s float32) {
	palette := mermaidPalette(th)

	// 1. Branch lane guides & left labels.
	for _, lane := range ml.GitLanes {
		col := palette[lane.ColorIndex%len(palette)]
		ly := lane.Y * s
		drawLine(gtx.Ops, f32.Pt((lane.LabelBox.X+lane.LabelBox.W+8)*s, ly), f32.Pt((ml.Width-20)*s, ly), 1, config.WithAlpha(th.Border, 100), true)

		lr := image.Rect(
			int(lane.LabelBox.X*s),
			int(lane.LabelBox.Y*s),
			int((lane.LabelBox.X+lane.LabelBox.W)*s),
			int((lane.LabelBox.Y+lane.LabelBox.H)*s),
		)
		fillRRect(gtx.Ops, lr, int(12*s), config.WithAlpha(col, 36))
		strokeRRect(gtx.Ops, lr, int(12*s), 1.4, col)
		paintCenteredText(gtx, fonts, fonts.Mono(font.SemiBold, font.Regular), unit.Sp(10), col, lr, lane.Name)
	}

	// 2. Commit links (straight rail lines or smooth cubic Bezier branch/merge curves).
	for _, lk := range ml.GitLinks {
		col := palette[lk.ColorIndex%len(palette)]
		p0 := f32.Pt(lk.From.X*s, lk.From.Y*s)
		p1 := f32.Pt(lk.To.X*s, lk.To.Y*s)
		if math.Abs(float64(p0.Y-p1.Y)) < 1 {
			drawLine(gtx.Ops, p0, p1, 2.4, col, false)
		} else {
			drawBezierLink(gtx.Ops, p0, p1, 2.2, col)
		}
	}

	// 3. Commit nodes, IDs, and tags.
	for _, c := range ml.GitCommits {
		col := palette[c.ColorIndex%len(palette)]
		pt := f32.Pt(c.Pos.X*s, c.Pos.Y*s)
		rad := 6.5 * s
		switch c.Type {
		case "HIGHLIGHT":
			drawCircle(gtx.Ops, pt, rad+2.5*s, th.BgSubtle, col, 2)
			drawCircle(gtx.Ops, pt, rad-1.5*s, col, col, 1)
		case "REVERSE":
			drawCircle(gtx.Ops, pt, rad, th.BgElevated, col, 2)
			d := rad * 0.55
			drawLine(gtx.Ops, f32.Pt(pt.X-d, pt.Y-d), f32.Pt(pt.X+d, pt.Y+d), 1.6, col, false)
			drawLine(gtx.Ops, f32.Pt(pt.X+d, pt.Y-d), f32.Pt(pt.X-d, pt.Y+d), 1.6, col, false)
		default:
			drawCircle(gtx.Ops, pt, rad, col, th.Bg, 1.8)
		}

		// Commit ID below dot
		if c.ID != "" {
			idRect := image.Rect(int(pt.X-30*s), int(pt.Y+9*s), int(pt.X+30*s), int(pt.Y+24*s))
			paintCenteredText(gtx, fonts, fonts.Mono(font.Normal, font.Regular), unit.Sp(9), th.FgMuted, idRect, c.ID)
		}
		// Tag badge above dot
		if c.Tag != "" {
			tw := max(int(36*s), int(float32(len([]rune(c.Tag))*6+14)*s))
			tr := image.Rect(int(pt.X)-tw/2, int(pt.Y-28*s), int(pt.X)+tw/2, int(pt.Y-11*s))
			fillRRect(gtx.Ops, tr, int(4*s), config.WithAlpha(th.Warning, 42))
			strokeRRect(gtx.Ops, tr, int(4*s), 1.1, th.Warning)
			paintCenteredText(gtx, fonts, fonts.Mono(font.SemiBold, font.Regular), unit.Sp(9), th.Warning, tr, c.Tag)
		}
	}
}

func drawBezierLink(ops *op.Ops, a, b f32.Point, width float32, c color.NRGBA) {
	midX := (a.X + b.X) / 2
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(a)
	p.CubeTo(f32.Pt(midX, a.Y), f32.Pt(midX, b.Y), b)
	paint.FillShape(ops, c, clip.Stroke{Path: p.End(), Width: width}.Op())
}

func paintCenteredText(gtx layout.Context, fonts *FontSet, f font.Font, sz unit.Sp, c color.NRGBA, r image.Rectangle, text string) {
	m := op.Record(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints.Min = image.Point{}
	lgtx.Constraints.Max = image.Pt(max(10, r.Dx()-8), max(10, r.Dy()))
	d := layoutSingleLineLabel(lgtx, fonts, f, sz, c, text)
	call := m.Stop()
	tx := r.Min.X + (r.Dx()-d.Size.X)/2
	ty := r.Min.Y + (r.Dy()-d.Size.Y)/2
	off := op.Offset(image.Pt(tx, ty)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
}

func paintWrappedNodeLabel(gtx layout.Context, fonts *FontSet, th config.Theme, r image.Rectangle, label string, sz unit.Sp) {
	m := op.Record(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints.Min = image.Point{}
	lgtx.Constraints.Max = image.Pt(max(10, r.Dx()-12), max(10, r.Dy()-6))
	d := widget.Label{MaxLines: 4}.Layout(lgtx, fonts.Shaper, fonts.Body(font.Normal, font.Regular), sz, label, colorOp(lgtx.Ops, th.Fg))
	call := m.Stop()
	tx := r.Min.X + (r.Dx()-d.Size.X)/2
	ty := r.Min.Y + (r.Dy()-d.Size.Y)/2
	off := op.Offset(image.Pt(tx, ty)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
}
