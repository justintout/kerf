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
)

func colorOp(ops *op.Ops, c color.NRGBA) op.CallOp {
	m := op.Record(ops)
	paint.ColorOp{Color: c}.Add(ops)
	return m.Stop()
}

func fillRect(ops *op.Ops, r image.Rectangle, c color.NRGBA) {
	if r.Empty() || c.A == 0 {
		return
	}
	defer clip.Rect(r).Push(ops).Pop()
	paint.Fill(ops, c)
}

func fillRRect(ops *op.Ops, r image.Rectangle, radius int, c color.NRGBA) {
	if r.Empty() || c.A == 0 {
		return
	}
	defer clip.UniformRRect(r, radius).Push(ops).Pop()
	paint.Fill(ops, c)
}

func strokeRRect(ops *op.Ops, r image.Rectangle, radius int, width float32, c color.NRGBA) {
	if r.Empty() || c.A == 0 {
		return
	}
	rr := clip.UniformRRect(r, radius)
	paint.FillShape(ops, c, clip.Stroke{
		Path:  rr.Path(ops),
		Width: width,
	}.Op())
}

func drawHLine(ops *op.Ops, width, thickness int, c color.NRGBA) {
	fillRect(ops, image.Rect(0, 0, width, thickness), c)
}

func drawVLine(ops *op.Ops, height, thickness int, c color.NRGBA) {
	fillRect(ops, image.Rect(0, 0, thickness, height), c)
}

func drawLine(ops *op.Ops, a, b f32.Point, width float32, c color.NRGBA, dashed bool) {
	if a == b || width <= 0 || c.A == 0 {
		return
	}
	if !dashed {
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(a)
		p.LineTo(b)
		paint.FillShape(ops, c, clip.Stroke{
			Path:  p.End(),
			Width: width,
		}.Op())
		return
	}
	dx := b.X - a.X
	dy := b.Y - a.Y
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist < 1 {
		return
	}
	const dashLen, gapLen float32 = 6, 4
	ux, uy := dx/dist, dy/dist
	for t := float32(0); t < dist; t += dashLen + gapLen {
		end := t + dashLen
		if end > dist {
			end = dist
		}
		p0 := f32.Pt(a.X+ux*t, a.Y+uy*t)
		p1 := f32.Pt(a.X+ux*end, a.Y+uy*end)
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(p0)
		p.LineTo(p1)
		paint.FillShape(ops, c, clip.Stroke{
			Path:  p.End(),
			Width: width,
		}.Op())
	}
}

func drawArrowHead(ops *op.Ops, from, to f32.Point, size float32, c color.NRGBA) {
	dx := to.X - from.X
	dy := to.Y - from.Y
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist < 1 {
		return
	}
	ux, uy := dx/dist, dy/dist
	px, py := -uy, ux
	left := f32.Pt(to.X-ux*size+px*(size*0.55), to.Y-uy*size+py*(size*0.55))
	right := f32.Pt(to.X-ux*size-px*(size*0.55), to.Y-uy*size-py*(size*0.55))

	var p clip.Path
	p.Begin(ops)
	p.MoveTo(to)
	p.LineTo(left)
	p.LineTo(right)
	p.Close()
	paint.FillShape(ops, c, clip.Outline{Path: p.End()}.Op())
}

func drawCircle(ops *op.Ops, center f32.Point, radius float32, fill, stroke color.NRGBA, strokeW float32) {
	if radius < 1 {
		return
	}
	r := image.Rect(
		int(center.X-radius),
		int(center.Y-radius),
		int(center.X+radius),
		int(center.Y+radius),
	)
	if fill.A > 0 {
		paint.FillShape(ops, fill, clip.Ellipse(r).Op(ops))
	}
	if stroke.A > 0 && strokeW > 0 {
		paint.FillShape(ops, stroke, clip.Stroke{
			Path:  clip.Ellipse(r).Path(ops),
			Width: strokeW,
		}.Op())
	}
}

func drawDiamond(ops *op.Ops, x0, y0, x1, y1 float32, fill, stroke color.NRGBA, strokeW float32) {
	if x1-x0 < 1 || y1-y0 < 1 {
		return
	}
	cx := (x0 + x1) / 2
	cy := (y0 + y1) / 2
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(cx, y0))
	p.LineTo(f32.Pt(x1, cy))
	p.LineTo(f32.Pt(cx, y1))
	p.LineTo(f32.Pt(x0, cy))
	p.Close()
	spec := p.End()
	if fill.A > 0 {
		paint.FillShape(ops, fill, clip.Outline{Path: spec}.Op())
	}
	if stroke.A > 0 && strokeW > 0 {
		paint.FillShape(ops, stroke, clip.Stroke{Path: spec, Width: strokeW}.Op())
	}
}

func layoutLabel(gtx layout.Context, fonts *FontSet, f font.Font, size unit.Sp, c color.NRGBA, txt string) layout.Dimensions {
	return widget.Label{MaxLines: 0}.Layout(gtx, fonts.Shaper, f, size, txt, colorOp(gtx.Ops, c))
}

func layoutSingleLineLabel(gtx layout.Context, fonts *FontSet, f font.Font, size unit.Sp, c color.NRGBA, txt string) layout.Dimensions {
	return widget.Label{MaxLines: 1, Truncator: "…"}.Layout(gtx, fonts.Shaper, f, size, txt, colorOp(gtx.Ops, c))
}
