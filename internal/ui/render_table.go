package ui

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

func layoutTableBlock(
	gtx layout.Context,
	fonts *FontSet,
	cfg config.Config,
	th config.Theme,
	docSel *docSelection,
	origin image.Point,
	blk doc.Block,
) layout.Dimensions {
	if len(blk.Rows) == 0 {
		return layout.Dimensions{}
	}
	numCols := 0
	for _, r := range blk.Rows {
		if len(r.Cells) > numCols {
			numCols = len(r.Cells)
		}
	}
	if numCols == 0 {
		return layout.Dimensions{}
	}

	totalW := gtx.Constraints.Max.X
	colW := totalW / numCols
	if colW < gtx.Dp(60) {
		colW = gtx.Dp(60)
	}
	padX := gtx.Dp(10)
	padY := gtx.Dp(7)
	radius := gtx.Dp(5)
	fontSize := unit.Sp(cfg.Typography.FontSize * 0.93)

	m := op.Record(gtx.Ops)
	curY := 0
	for rowIdx, row := range blk.Rows {
		// Record all cells first to find the tallest cell in the row.
		type cellRec struct {
			call op.CallOp
			dims layout.Dimensions
			align doc.ColumnAlign
		}
		recs := make([]cellRec, numCols)
		rowH := 0
		for c := 0; c < numCols; c++ {
			var spans []doc.Span
			var align doc.ColumnAlign
			if c < len(row.Cells) {
				spans = row.Cells[c].Spans
				align = row.Cells[c].Align
			}
			cm := op.Record(gtx.Ops)
			cgtx := gtx
			cgtx.Constraints.Min = image.Point{}
			cgtx.Constraints.Max.X = max(20, colW-padX*2)
			weight := font.Normal
			fg := th.Fg
			if row.IsHeader {
				weight = font.SemiBold
				fg = th.FgHeading
			}
			cellOrigin := origin.Add(image.Pt(c*colW+padX, curY+padY))
			d := layoutRichSpans(cgtx, fonts, th, spans, fontSize, 1.35, fg, weight, cellOrigin, docSel)
			recs[c] = cellRec{call: cm.Stop(), dims: d, align: align}
			if d.Size.Y+padY*2 > rowH {
				rowH = d.Size.Y + padY*2
			}
		}
		if rowH < gtx.Dp(28) {
			rowH = gtx.Dp(28)
		}

		// Row background
		rowRect := image.Rect(0, curY, totalW, curY+rowH)
		if row.IsHeader {
			fillRect(gtx.Ops, rowRect, th.BgElevated)
		} else if rowIdx%2 == 0 {
			fillRect(gtx.Ops, rowRect, config.WithAlpha(th.BgSubtle, 120))
		}

		// Paint cells with alignment
		for c := 0; c < numCols; c++ {
			cellX := c * colW
			innerW := colW - padX*2
			dx := padX
			switch recs[c].align {
			case doc.AlignCenter:
				if recs[c].dims.Size.X < innerW {
					dx = padX + (innerW-recs[c].dims.Size.X)/2
				}
			case doc.AlignRight:
				if recs[c].dims.Size.X < innerW {
					dx = padX + (innerW - recs[c].dims.Size.X)
				}
			}
			dy := (rowH - recs[c].dims.Size.Y) / 2
			off := op.Offset(image.Pt(cellX+dx, curY+dy)).Push(gtx.Ops)
			recs[c].call.Add(gtx.Ops)
			off.Pop()

			// Vertical column divider
			if c > 0 {
				voff := op.Offset(image.Pt(cellX, curY)).Push(gtx.Ops)
				drawVLine(gtx.Ops, rowH, 1, config.WithAlpha(th.Border, 140))
				voff.Pop()
			}
		}

		// Bottom row border
		if rowIdx < len(blk.Rows)-1 {
			hoff := op.Offset(image.Pt(0, curY+rowH-1)).Push(gtx.Ops)
			thick := 1
			if row.IsHeader {
				thick = 2
			}
			drawHLine(gtx.Ops, totalW, thick, th.Border)
			hoff.Pop()
		}
		curY += rowH
	}
	tableCall := m.Stop()

	outer := image.Rect(0, 0, totalW, curY)
	fillRRect(gtx.Ops, outer, radius, th.Bg)
	tableCall.Add(gtx.Ops)
	strokeRRect(gtx.Ops, outer, radius, 1, th.Border)

	return layout.Dimensions{Size: image.Pt(totalW, curY)}
}
