package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

func (a *App) layoutStyledView(gtx layout.Context, d *doc.Document) layout.Dimensions {
	if d == nil {
		return a.layoutWelcome(gtx)
	}
	th := a.theme
	cfg := a.cfg
	fullRect := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	fillRect(gtx.Ops, fullRect, th.Bg)

	// Process document-wide pointer drag, double/triple click, link clicks, Ctrl+C, Ctrl+A.
	a.docSel.HandleEvents(gtx, d, a.handleLink)
	a.docSel.BeginFrame()

	padH := gtx.Dp(unit.Dp(cfg.Layout.ContentPadding))
	maxProse := gtx.Dp(unit.Dp(cfg.Typography.MaxProseWidth))
	availW := gtx.Constraints.Max.X
	contentW := availW - padH*2
	if contentW < 240 {
		contentW = max(120, availW-gtx.Dp(16))
	}
	proseW := min(contentW, maxProse)

	matchSet := make(map[int]bool, len(a.searchMatches))
	activeMatchBlock := -1
	for i, bi := range a.searchMatches {
		matchSet[bi] = true
		if i == a.searchIdx {
			activeMatchBlock = bi
		}
	}

	dims := a.styledList.Layout(gtx, len(d.Blocks), func(gtx layout.Context, i int) layout.Dimensions {
		blk := d.Blocks[i]
		colW := proseW
		if blk.Kind == doc.BlockTable || blk.Kind == doc.BlockMermaid {
			colW = contentW
		}
		leftPad := max(gtx.Dp(8), (availW-colW)/2)

		topGap := unit.Dp(6)
		botGap := unit.Dp(8)
		if i == 0 {
			topGap = unit.Dp(20)
		}
		if i == len(d.Blocks)-1 {
			botGap = unit.Dp(48)
		}
		if blk.Kind == doc.BlockHeading {
			if i > 0 {
				topGap = unit.Dp(18)
			}
			botGap = unit.Dp(6)
		}

		a.docSel.BeginBlock(i)
		rowGtx := gtx
		rowGtx.Constraints.Min.X = availW
		rowGtx.Constraints.Max.X = availW
		blockOrigin := image.Pt(leftPad, gtx.Dp(topGap))

		rowDims := layout.Inset{Top: topGap, Bottom: botGap}.Layout(rowGtx, func(gtx layout.Context) layout.Dimensions {
			cgtx := gtx
			cgtx.Constraints.Min = image.Point{}
			cgtx.Constraints.Max.X = colW

			m := op.Record(gtx.Ops)
			bd := a.layoutBlock(cgtx, d, blk, blockOrigin)
			if a.review != nil && a.review.enabled {
				rgtx := cgtx
				rgtx.Constraints.Min = image.Point{}
				rgtx.Constraints.Max.X = colW
				roff := op.Offset(image.Pt(0, bd.Size.Y)).Push(gtx.Ops)
				rd := a.layoutBlockReviewExtras(rgtx, blk, colW)
				roff.Pop()
				bd.Size.Y += rd.Size.Y
			}
			call := m.Stop()

			if matchSet[i] {
				barCol := config.WithAlpha(th.Accent, 120)
				bgCol := config.WithAlpha(th.Accent, 18)
				if i == activeMatchBlock {
					barCol = th.Accent
					bgCol = config.WithAlpha(th.Accent, 34)
				}
				fillRRect(gtx.Ops, image.Rect(leftPad-gtx.Dp(8), -gtx.Dp(3), leftPad+colW+gtx.Dp(8), bd.Size.Y+gtx.Dp(3)), gtx.Dp(4), bgCol)
				fillRect(gtx.Ops, image.Rect(leftPad-gtx.Dp(8), -gtx.Dp(3), leftPad-gtx.Dp(5), bd.Size.Y+gtx.Dp(3)), barCol)
			}

			off := op.Offset(image.Pt(leftPad, 0)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
			return layout.Dimensions{Size: image.Pt(availW, bd.Size.Y)}
		})

		a.docSel.EndBlock(i, rowDims.Size.Y)
		return rowDims
	})

	// Finalize exact viewport coordinates for all visible atoms and register pass-through drag layer.
	a.docSel.FinalizeFrame(a.styledList.Position)
	a.docSel.RegisterOverlay(gtx.Ops, fullRect)

	paintSlimScrollbar(gtx, th, a.styledList.Position, len(d.Blocks))
	return dims
}

func (a *App) layoutBlock(gtx layout.Context, d *doc.Document, blk doc.Block, origin image.Point) layout.Dimensions {
	th := a.theme
	cfg := a.cfg
	baseSz := unit.Sp(cfg.Typography.FontSize)
	lh := cfg.Typography.LineHeight

	switch blk.Kind {
	case doc.BlockHeading:
		return a.layoutHeadingBlock(gtx, blk, origin)

	case doc.BlockParagraph:
		return layoutRichSpans(gtx, a.fonts, th, blk.Spans, baseSz, lh, th.Fg, font.Normal, origin, a.docSel)

	case doc.BlockCode:
		return layoutCodeBlock(gtx, a.fonts, cfg, th, a.highlighter, a.codeStates, a.docSel, origin, blk)

	case doc.BlockMermaid:
		return layoutMermaidBlock(gtx, a.fonts, cfg, th, a.highlighter, a.codeStates, a.docSel, origin, a.mermaidStates, blk)

	case doc.BlockTable:
		return layoutTableBlock(gtx, a.fonts, cfg, th, a.docSel, origin, blk)

	case doc.BlockList:
		return a.layoutListBlock(gtx, d, blk, origin)

	case doc.BlockQuote:
		return a.layoutQuoteBlock(gtx, d, blk, "", th.Border, th.BgSubtle, origin)

	case doc.BlockAlert:
		barCol := alertColor(th, blk.AlertKind)
		bgCol := config.WithAlpha(barCol, 22)
		return a.layoutQuoteBlock(gtx, d, blk, string(blk.AlertKind), barCol, bgCol, origin)

	case doc.BlockRule:
		return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			h := gtx.Dp(1)
			drawHLine(gtx.Ops, gtx.Constraints.Max.X, h, th.Border)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		})

	case doc.BlockImage:
		return layoutImageBlock(gtx, a.fonts, th, a.images, d.BaseDir, d.SourceURL, blk)
	}
	return layout.Dimensions{}
}

func (a *App) layoutHeadingBlock(gtx layout.Context, blk doc.Block, origin image.Point) layout.Dimensions {
	th := a.theme
	base := a.cfg.Typography.FontSize * a.cfg.Typography.HeadingScale
	var mult float32
	switch blk.Level {
	case 1:
		mult = 1.95
	case 2:
		mult = 1.50
	case 3:
		mult = 1.25
	case 4:
		mult = 1.10
	case 5:
		mult = 1.00
	default:
		mult = 0.92
	}
	sz := unit.Sp(base * mult)
	fg := th.FgHeading
	if blk.Level >= 6 {
		fg = th.FgMuted
	}

	d := layoutRichSpans(gtx, a.fonts, th, blk.Spans, sz, 1.25, fg, font.Bold, origin, a.docSel)
	if blk.Level <= 2 {
		gap := gtx.Dp(6)
		off := op.Offset(image.Pt(0, d.Size.Y+gap)).Push(gtx.Ops)
		drawHLine(gtx.Ops, gtx.Constraints.Max.X, gtx.Dp(1), config.WithAlpha(th.Border, 180))
		off.Pop()
		d.Size.Y += gap + gtx.Dp(1)
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}
}

func (a *App) layoutListBlock(gtx layout.Context, d *doc.Document, blk doc.Block, origin image.Point) layout.Dimensions {
	th := a.theme
	baseSz := unit.Sp(a.cfg.Typography.FontSize)
	lh := a.cfg.Typography.LineHeight

	curY := 0
	itemGap := gtx.Dp(5)
	indentStep := gtx.Dp(20)
	markerW := gtx.Dp(22)

	for idx, it := range blk.Items {
		indent := it.Depth * indentStep
		x := indent
		textW := max(60, gtx.Constraints.Max.X-x-markerW)

		moff := op.Offset(image.Pt(x, curY+gtx.Dp(2))).Push(gtx.Ops)
		if it.IsTask {
			boxSz := gtx.Dp(14)
			hitSz := gtx.Dp(18)
			clk := a.checkboxClick(blk.ID, idx)
			if it.CheckOffset >= 0 && clk.Clicked(gtx) {
				a.docSel.Clear()
				if checked, err := d.ToggleTaskCheckbox(it.CheckOffset); err == nil {
					a.rawDocID = ""
					if checked {
						a.notify("Task checked")
					} else {
						a.notify("Task unchecked")
					}
				} else {
					a.notify("Checkbox error: " + err.Error())
				}
			}
			cgtx := gtx
			cgtx.Constraints = layout.Exact(image.Pt(hitSz, hitSz))
			clk.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
				semantic.CheckBox.Add(gtx.Ops)
				semantic.LabelOp("Task checkbox").Add(gtx.Ops)
				semantic.SelectedOp(it.Checked).Add(gtx.Ops)
				area := clip.Rect(image.Rect(0, 0, hitSz, hitSz)).Push(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
				area.Pop()

				r := image.Rect(0, gtx.Dp(1), boxSz, boxSz+gtx.Dp(1))
				if it.Checked {
					fillRRect(gtx.Ops, r, gtx.Dp(3), th.Tip)
					fillRect(gtx.Ops, image.Rect(r.Min.X+gtx.Dp(3), r.Min.Y+gtx.Dp(6), r.Min.X+gtx.Dp(6), r.Min.Y+gtx.Dp(8)), th.AccentFg)
					fillRect(gtx.Ops, image.Rect(r.Min.X+gtx.Dp(5), r.Min.Y+gtx.Dp(4), r.Min.X+gtx.Dp(11), r.Min.Y+gtx.Dp(6)), th.AccentFg)
					fillRect(gtx.Ops, image.Rect(r.Min.X+gtx.Dp(5), r.Min.Y+gtx.Dp(6), r.Min.X+gtx.Dp(7), r.Min.Y+gtx.Dp(10)), th.AccentFg)
				} else {
					strokeCol := th.FgMuted
					if clk.Hovered() {
						strokeCol = th.Accent
						fillRRect(gtx.Ops, r, gtx.Dp(3), config.WithAlpha(th.Accent, 28))
					}
					strokeRRect(gtx.Ops, r, gtx.Dp(3), 1.5, strokeCol)
				}
				return layout.Dimensions{Size: image.Pt(hitSz, hitSz)}
			})
		} else if it.Ordered {
			mgtx := gtx
			mgtx.Constraints.Min = image.Point{}
			mgtx.Constraints.Max.X = markerW
			layoutSingleLineLabel(mgtx, a.fonts, a.fonts.Mono(font.Medium, font.Regular), unit.Sp(a.cfg.Typography.FontSize*0.88), th.FgMuted, fmt.Sprintf("%d.", it.Number))
		} else {
			bullet := "•"
			if it.Depth == 1 {
				bullet = "◦"
			} else if it.Depth >= 2 {
				bullet = "▪"
			}
			mgtx := gtx
			mgtx.Constraints.Min = image.Point{}
			mgtx.Constraints.Max.X = markerW
			layoutSingleLineLabel(mgtx, a.fonts, a.fonts.Body(font.Bold, font.Regular), baseSz, th.Accent, bullet)
		}
		moff.Pop()

		tgtx := gtx
		tgtx.Constraints.Min = image.Point{}
		tgtx.Constraints.Max.X = textW
		fg := th.Fg
		if it.IsTask && it.Checked {
			fg = th.FgMuted
		}
		textOrigin := origin.Add(image.Pt(x+markerW, curY))
		toff := op.Offset(image.Pt(x+markerW, curY)).Push(gtx.Ops)
		td := layoutRichSpans(tgtx, a.fonts, th, it.Spans, baseSz, lh, fg, font.Normal, textOrigin, a.docSel)
		toff.Pop()

		curY += max(td.Size.Y, gtx.Dp(20)) + itemGap

		for _, sub := range it.SubBlocks {
			sgtx := gtx
			sgtx.Constraints.Min = image.Point{}
			sgtx.Constraints.Max.X = textW
			subOrigin := origin.Add(image.Pt(x+markerW, curY))
			soff := op.Offset(image.Pt(x+markerW, curY)).Push(gtx.Ops)
			sd := a.layoutBlock(sgtx, d, sub, subOrigin)
			soff.Pop()
			curY += sd.Size.Y + itemGap
		}
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, max(0, curY-itemGap))}
}

func (a *App) layoutQuoteBlock(gtx layout.Context, d *doc.Document, blk doc.Block, alertTitle string, barColor, bgColor color.NRGBA, origin image.Point) layout.Dimensions {
	padL := gtx.Dp(16)
	padR := gtx.Dp(12)
	padV := gtx.Dp(10)
	barW := gtx.Dp(3)
	radius := gtx.Dp(5)
	innerW := max(80, gtx.Constraints.Max.X-padL-padR)

	m := op.Record(gtx.Ops)
	curY := padV
	if alertTitle != "" {
		agtx := gtx
		agtx.Constraints.Min = image.Point{}
		agtx.Constraints.Max.X = innerW
		aoff := op.Offset(image.Pt(padL, curY)).Push(gtx.Ops)
		ad := layoutSingleLineLabel(agtx, a.fonts, a.fonts.Body(font.Bold, font.Regular), unit.Sp(11.5), barColor, alertTitle)
		aoff.Pop()
		curY += ad.Size.Y + gtx.Dp(5)
	}
	for i, ch := range blk.Children {
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		cgtx.Constraints.Max.X = innerW
		chOrigin := origin.Add(image.Pt(padL, curY))
		coff := op.Offset(image.Pt(padL, curY)).Push(gtx.Ops)
		cd := a.layoutBlock(cgtx, d, ch, chOrigin)
		coff.Pop()
		curY += cd.Size.Y
		if i < len(blk.Children)-1 {
			curY += gtx.Dp(6)
		}
	}
	curY += padV
	call := m.Stop()

	box := image.Rect(0, 0, gtx.Constraints.Max.X, curY)
	fillRRect(gtx.Ops, box, radius, bgColor)
	fillRRect(gtx.Ops, image.Rect(0, 0, barW, curY), gtx.Dp(2), barColor)
	if alertTitle != "" {
		strokeRRect(gtx.Ops, box, radius, 1, config.WithAlpha(barColor, 90))
	}
	call.Add(gtx.Ops)

	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, curY)}
}

func alertColor(th config.Theme, k doc.AlertKind) color.NRGBA {
	switch k {
	case doc.AlertTip:
		return th.Tip
	case doc.AlertImportant:
		return th.Note
	case doc.AlertWarning:
		return th.Warning
	case doc.AlertCaution:
		return th.Caution
	default:
		return th.Info
	}
}

func paintSlimScrollbar(gtx layout.Context, th config.Theme, pos layout.Position, count int) {
	if count <= 1 || pos.Count >= count {
		return
	}
	trackH := gtx.Constraints.Max.Y
	if trackH <= 20 {
		return
	}
	fracVisible := float32(max(1, pos.Count)) / float32(count)
	thumbH := max(gtx.Dp(28), int(float32(trackH)*fracVisible))
	if thumbH > trackH {
		thumbH = trackH
	}
	progress := float32(pos.First) / float32(max(1, count-pos.Count))
	if progress < 0 {
		progress = 0
	} else if progress > 1 {
		progress = 1
	}
	thumbY := int(float32(trackH-thumbH) * progress)
	barW := gtx.Dp(4)
	x := gtx.Constraints.Max.X - barW - gtx.Dp(3)
	fillRRect(gtx.Ops, image.Rect(x, thumbY+gtx.Dp(2), x+barW, thumbY+thumbH-gtx.Dp(2)), gtx.Dp(2), config.WithAlpha(th.FgMuted, 110))
}
