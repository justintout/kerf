package ui

import (
	"fmt"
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
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/highlight"
	"github.com/justintout/kerf/internal/mermaid"
)

type mermaidBlockState struct {
	toggleSrc  widget.Clickable
	showSource bool
	sourceHash string
	layout     *mermaid.Layout
	parseErr   error
}

type mermaidPool struct {
	states map[int]*mermaidBlockState
}

func newMermaidPool() *mermaidPool {
	return &mermaidPool{states: make(map[int]*mermaidBlockState)}
}

func (p *mermaidPool) get(blk doc.Block) *mermaidBlockState {
	st, ok := p.states[blk.ID]
	if !ok {
		st = &mermaidBlockState{}
		p.states[blk.ID] = st
	}
	if st.sourceHash != blk.Code {
		st.sourceHash = blk.Code
		d, err := mermaid.Parse(blk.Code)
		if err != nil {
			st.layout = nil
			st.parseErr = err
		} else {
			st.layout = mermaid.ComputeLayout(d)
			st.parseErr = nil
		}
	}
	return st
}

func layoutMermaidBlock(
	gtx layout.Context,
	fonts *FontSet,
	cfg config.Config,
	th config.Theme,
	hl *highlight.Cache,
	codePool *codeStatePool,
	docSel *docSelection,
	origin image.Point,
	mPool *mermaidPool,
	blk doc.Block,
) layout.Dimensions {
	if !cfg.Mermaid.Enabled {
		return layoutCodeBlock(gtx, fonts, cfg, th, hl, codePool, docSel, origin, blk)
	}
	st := mPool.get(blk)
	if st.toggleSrc.Clicked(gtx) {
		st.showSource = !st.showSource
	}

	// If unsupported syntax or user toggled Source view, render crisp code block with toggle pill.
	if st.parseErr != nil || st.layout == nil || st.showSource {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if st.layout == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return st.toggleSrc.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutSingleLineLabel(gtx, fonts, fonts.Body(font.Medium, font.Regular), unit.Sp(11), th.Accent, "← Show Rendered Diagram")
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutCodeBlock(gtx, fonts, cfg, th, hl, codePool, docSel, origin.Add(image.Pt(0, gtx.Dp(18))), blk)
			}),
		)
	}

	ml := st.layout
	maxW := gtx.Constraints.Max.X
	radius := gtx.Dp(6)
	headerH := gtx.Dp(26)

	// Scale diagram to fit horizontally if wider than column.
	scale := gtx.Metric.PxPerDp
	if scale <= 0 {
		scale = 1
	}
	natW := ml.Width * scale
	natH := ml.Height * scale
	if natW > float32(maxW-gtx.Dp(16)) && natW > 0 {
		factor := float32(maxW-gtx.Dp(16)) / natW
		scale *= factor
		natW = ml.Width * scale
		natH = ml.Height * scale
	}

	canvasH := int(natH) + gtx.Dp(16)
	totalH := headerH + canvasH

	box := image.Rect(0, 0, maxW, totalH)
	fillRRect(gtx.Ops, box, radius, th.BgSubtle)
	strokeRRect(gtx.Ops, box, radius, 1, th.Border)

	// Header bar
	hdrGtx := gtx
	hdrGtx.Constraints = layout.Exact(image.Pt(maxW, headerH))
	layout.Inset{Top: unit.Dp(5), Bottom: unit.Dp(5), Left: unit.Dp(12), Right: unit.Dp(10)}.Layout(hdrGtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				title := "mermaid"
				if ml.Title != "" {
					title = "mermaid · " + ml.Title
				}
				return layoutSingleLineLabel(gtx, fonts, fonts.Mono(font.Medium, font.Regular), unit.Sp(11), th.FgMuted, title)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				fg := th.FgMuted
				if st.toggleSrc.Hovered() {
					fg = th.Fg
				}
				return st.toggleSrc.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, fonts, fonts.Body(font.Medium, font.Regular), unit.Sp(11), fg, "Source")
				})
			}),
		)
	})
	hoff := op.Offset(image.Pt(0, headerH)).Push(gtx.Ops)
	drawHLine(gtx.Ops, maxW, 1, config.WithAlpha(th.Border, 160))
	hoff.Pop()

	// Paint native vector diagram centered horizontally inside canvas.
	xOff := (maxW - int(natW)) / 2
	if xOff < gtx.Dp(8) {
		xOff = gtx.Dp(8)
	}
	canvasOff := op.Offset(image.Pt(xOff, headerH+gtx.Dp(8))).Push(gtx.Ops)
	switch ml.Kind {
	case mermaid.KindFlowchart, mermaid.KindState:
		paintMermaidGraph(gtx, fonts, th, ml, scale)
	case mermaid.KindSequence:
		paintMermaidSequence(gtx, fonts, th, ml, scale)
	case mermaid.KindPie:
		paintMermaidPie(gtx, fonts, th, ml, scale)
	case mermaid.KindER, mermaid.KindClass:
		paintMermaidCards(gtx, fonts, th, ml, scale)
	case mermaid.KindGantt:
		paintMermaidGantt(gtx, fonts, th, ml, scale)
	case mermaid.KindTimeline:
		paintMermaidTimeline(gtx, fonts, th, ml, scale)
	case mermaid.KindGitGraph:
		paintMermaidGitGraph(gtx, fonts, th, ml, scale)
	}
	canvasOff.Pop()

	return layout.Dimensions{Size: image.Pt(maxW, totalH)}
}

func paintMermaidGraph(gtx layout.Context, fonts *FontSet, th config.Theme, ml *mermaid.Layout, s float32) {
	// 0. Draw subgraphs behind edges and nodes.
	for _, sg := range ml.Subgraphs {
		r := image.Rect(
			int(sg.Rect.X*s),
			int(sg.Rect.Y*s),
			int((sg.Rect.X+sg.Rect.W)*s),
			int((sg.Rect.Y+sg.Rect.H)*s),
		)
		fillRRect(gtx.Ops, r, int(6*s), config.WithAlpha(th.BgElevated, 115))
		strokeRRect(gtx.Ops, r, int(6*s), 1.2, config.WithAlpha(th.Accent, 130))
		if sg.Label != "" {
			off := op.Offset(image.Pt(r.Min.X+int(8*s), r.Min.Y+int(5*s))).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints.Min = image.Point{}
			lgtx.Constraints.Max.X = max(20, r.Dx()-int(16*s))
			layoutSingleLineLabel(lgtx, fonts, fonts.Body(font.SemiBold, font.Regular), unit.Sp(10.5), th.FgMuted, sg.Label)
			off.Pop()
		}
	}

	// 1. Draw edges first so nodes sit cleanly on top.
	for _, e := range ml.Edges {
		p0 := f32.Pt(e.From.X*s, e.From.Y*s)
		p1 := f32.Pt(e.To.X*s, e.To.Y*s)
		w := float32(1.5)
		if e.Style == mermaid.EdgeThickArrow {
			w = 2.6
		}
		dashed := e.Style == mermaid.EdgeDashedArrow
		drawLine(gtx.Ops, p0, p1, w, th.FgMuted, dashed)
		if e.Arrow {
			drawArrowHead(gtx.Ops, p0, p1, 7*s, th.FgMuted)
		}
		if e.Label != "" {
			paintCenteredPill(gtx, fonts, th, f32.Pt(e.Mid.X*s, e.Mid.Y*s), e.Label, unit.Sp(10.5))
		}
	}

	// 2. Draw nodes.
	for _, n := range ml.Nodes {
		x0, y0 := n.Rect.X*s, n.Rect.Y*s
		x1, y1 := (n.Rect.X+n.Rect.W)*s, (n.Rect.Y+n.Rect.H)*s
		r := image.Rect(int(x0), int(y0), int(x1), int(y1))
		cx := (x0 + x1) / 2
		cy := (y0 + y1) / 2

		labelRect := r
		switch n.Shape {
		case mermaid.ShapeStartEnd:
			drawCircle(gtx.Ops, f32.Pt(cx, cy), ((x1-x0)/2)*0.85, th.Accent, th.Fg, 1.5)
		case mermaid.ShapeDiamond:
			drawDiamond(gtx.Ops, x0, y0, x1, y1, th.BgElevated, th.Accent, 1.6)
		case mermaid.ShapeCircle:
			drawCircle(gtx.Ops, f32.Pt(cx, cy), (x1-x0)/2, th.BgElevated, th.Accent, 1.6)
		case mermaid.ShapeCylinder:
			drawCylinder(gtx.Ops, x0, y0, x1, y1, th.BgElevated, th.Accent, 1.6)
			labelRect.Min.Y += int(8 * s)
		case mermaid.ShapeStadium:
			rad := r.Dy() / 2
			fillRRect(gtx.Ops, r, rad, th.BgElevated)
			strokeRRect(gtx.Ops, r, rad, 1.6, th.Accent)
		case mermaid.ShapeRounded:
			fillRRect(gtx.Ops, r, int(8*s), th.BgElevated)
			strokeRRect(gtx.Ops, r, int(8*s), 1.5, th.Border)
		default:
			fillRRect(gtx.Ops, r, int(4*s), th.BgElevated)
			strokeRRect(gtx.Ops, r, int(4*s), 1.5, th.Accent)
		}

		if n.Label != "" {
			paintNodeLabel(gtx, fonts, th, labelRect, n.Label, unit.Sp(11.5))
		}
	}
}

func paintMermaidSequence(gtx layout.Context, fonts *FontSet, th config.Theme, ml *mermaid.Layout, s float32) {
	// 0. alt/opt/loop/par blocks behind lifelines and messages.
	for _, blk := range ml.SeqBlocks {
		r := image.Rect(
			int(blk.Rect.X*s),
			int(blk.Rect.Y*s),
			int((blk.Rect.X+blk.Rect.W)*s),
			int((blk.Rect.Y+blk.Rect.H)*s),
		)
		fillRRect(gtx.Ops, r, int(4*s), config.WithAlpha(th.BgElevated, 95))
		strokeRRect(gtx.Ops, r, int(4*s), 1.2, config.WithAlpha(th.Accent, 150))

		// Top-left keyword badge.
		badgeW := int(float32(len(blk.Kind)*7+16) * s)
		badgeH := int(18 * s)
		br := image.Rect(r.Min.X, r.Min.Y, r.Min.X+badgeW, r.Min.Y+badgeH)
		fillRRect(gtx.Ops, br, int(3*s), config.WithAlpha(th.Accent, 45))
		paintNodeLabel(gtx, fonts, th, br, blk.Kind, unit.Sp(10))

		if blk.Label != "" {
			off := op.Offset(image.Pt(br.Max.X+int(6*s), r.Min.Y+int(2*s))).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints.Min = image.Point{}
			lgtx.Constraints.Max.X = max(20, r.Dx()-badgeW-int(12*s))
			layoutSingleLineLabel(lgtx, fonts, fonts.Body(font.Normal, font.Italic), unit.Sp(10), th.FgMuted, "["+blk.Label+"]")
			off.Pop()
		}

		for _, dv := range blk.Dividers {
			y := dv.Y * s
			drawLine(gtx.Ops, f32.Pt(float32(r.Min.X), y), f32.Pt(float32(r.Max.X), y), 1.1, config.WithAlpha(th.Accent, 140), true)
			if dv.Label != "" {
				off := op.Offset(image.Pt(r.Min.X+int(8*s), int(y)+int(2*s))).Push(gtx.Ops)
				lgtx := gtx
				lgtx.Constraints.Min = image.Point{}
				lgtx.Constraints.Max.X = max(20, r.Dx()-int(16*s))
				layoutSingleLineLabel(lgtx, fonts, fonts.Body(font.Normal, font.Italic), unit.Sp(10), th.FgMuted, "["+dv.Label+"]")
				off.Pop()
			}
		}
	}

	// 1. Lifelines & headers.
	for _, ll := range ml.Lifelines {
		drawLine(gtx.Ops, f32.Pt(ll.X*s, ll.TopY*s), f32.Pt(ll.X*s, ll.BotY*s), 1.2, config.WithAlpha(th.Border, 200), true)
		r := image.Rect(
			int(ll.Box.X*s),
			int(ll.Box.Y*s),
			int((ll.Box.X+ll.Box.W)*s),
			int((ll.Box.Y+ll.Box.H)*s),
		)
		fillRRect(gtx.Ops, r, int(5*s), th.BgElevated)
		strokeRRect(gtx.Ops, r, int(5*s), 1.5, th.Accent)
		paintNodeLabel(gtx, fonts, th, r, ll.Label, unit.Sp(11.5))
	}

	// 2. Messages (including self-loops).
	for _, e := range ml.Edges {
		dashed := e.Style == mermaid.EdgeDashedArrow
		if e.SelfLoop {
			x0, y0 := e.From.X*s, e.From.Y*s
			loopW, loopH := 32*s, 18*s
			pA := f32.Pt(x0, y0)
			pB := f32.Pt(x0+loopW, y0)
			pC := f32.Pt(x0+loopW, y0+loopH)
			pD := f32.Pt(x0, y0+loopH)
			drawLine(gtx.Ops, pA, pB, 1.5, th.Fg, dashed)
			drawLine(gtx.Ops, pB, pC, 1.5, th.Fg, dashed)
			drawLine(gtx.Ops, pC, pD, 1.5, th.Fg, dashed)
			drawArrowHead(gtx.Ops, pC, pD, 7*s, th.Fg)
			if e.Label != "" {
				paintCenteredPill(gtx, fonts, th, f32.Pt(e.Mid.X*s, y0-8*s), e.Label, unit.Sp(10.5))
			}
			continue
		}
		p0 := f32.Pt(e.From.X*s, e.From.Y*s)
		p1 := f32.Pt(e.To.X*s, e.To.Y*s)
		drawLine(gtx.Ops, p0, p1, 1.5, th.Fg, dashed)
		drawArrowHead(gtx.Ops, p0, p1, 7*s, th.Fg)
		if e.Label != "" {
			paintCenteredPill(gtx, fonts, th, f32.Pt(e.Mid.X*s, e.Mid.Y*s-4*s), e.Label, unit.Sp(10.5))
		}
	}

	// 3. Notes on top of lifelines.
	for _, n := range ml.SeqNotes {
		r := image.Rect(
			int(n.Rect.X*s),
			int(n.Rect.Y*s),
			int((n.Rect.X+n.Rect.W)*s),
			int((n.Rect.Y+n.Rect.H)*s),
		)
		fillRRect(gtx.Ops, r, int(4*s), config.WithAlpha(th.Warning, 34))
		strokeRRect(gtx.Ops, r, int(4*s), 1.2, config.WithAlpha(th.Warning, 170))
		paintNodeLabel(gtx, fonts, th, r, n.Text, unit.Sp(10.5))
	}
}

func paintMermaidPie(gtx layout.Context, fonts *FontSet, th config.Theme, ml *mermaid.Layout, s float32) {
	palette := []color.NRGBA{
		th.Accent, th.Tip, th.Note, th.Warning, th.Caution, th.Info, th.SynType, th.SynAttr,
	}
	cx := ml.PieCenter.X * s
	cy := ml.PieCenter.Y * s
	rad := ml.PieRadius * s

	for _, sl := range ml.PieSlices {
		col := palette[sl.ColorIndex%len(palette)]
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(cx, cy))
		steps := max(8, int((sl.EndAngle-sl.StartAngle)*24))
		for i := 0; i <= steps; i++ {
			a := sl.StartAngle + (sl.EndAngle-sl.StartAngle)*float64(i)/float64(steps)
			p.LineTo(f32.Pt(cx+rad*float32(math.Cos(a)), cy+rad*float32(math.Sin(a))))
		}
		p.Close()
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: p.End()}.Op())
	}

	// Legend on the right
	lx := int((ml.PieCenter.X + ml.PieRadius + 28) * s)
	ly := int(28 * s)
	for _, sl := range ml.PieSlices {
		col := palette[sl.ColorIndex%len(palette)]
		fillRRect(gtx.Ops, image.Rect(lx, ly+3, lx+10, ly+13), 2, col)
		off := op.Offset(image.Pt(lx+16, ly)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints.Min = image.Point{}
		lgtx.Constraints.Max.X = int(200 * s)
		txt := fmt.Sprintf("%s (%.0f%%)", sl.Label, sl.Percent)
		layoutSingleLineLabel(lgtx, fonts, fonts.Body(font.Normal, font.Regular), unit.Sp(11.5), th.Fg, txt)
		off.Pop()
		ly += int(22 * s)
	}
}

func paintNodeLabel(gtx layout.Context, fonts *FontSet, th config.Theme, r image.Rectangle, label string, sz unit.Sp) {
	m := op.Record(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints.Min = image.Point{}
	lgtx.Constraints.Max = image.Pt(max(10, r.Dx()-8), max(10, r.Dy()-4))
	d := widget.Label{}.Layout(lgtx, fonts.Shaper, fonts.Body(font.Medium, font.Regular), sz, label, colorOp(lgtx.Ops, th.FgHeading))
	call := m.Stop()
	tx := r.Min.X + (r.Dx()-d.Size.X)/2
	ty := r.Min.Y + (r.Dy()-d.Size.Y)/2
	off := op.Offset(image.Pt(tx, ty)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
}

func paintCenteredPill(gtx layout.Context, fonts *FontSet, th config.Theme, center f32.Point, text string, sz unit.Sp) {
	m := op.Record(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints.Min = image.Point{}
	lgtx.Constraints.Max.X = 180
	d := layoutSingleLineLabel(lgtx, fonts, fonts.Body(font.Normal, font.Regular), sz, th.FgMuted, text)
	call := m.Stop()
	px, py := 4, 2
	w := d.Size.X + px*2
	h := d.Size.Y + py*2
	x := int(center.X) - w/2
	y := int(center.Y) - h/2
	fillRRect(gtx.Ops, image.Rect(x, y, x+w, y+h), 3, th.Bg)
	off := op.Offset(image.Pt(x+px, y+py)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
}
