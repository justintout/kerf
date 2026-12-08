package ui

import (
	"fmt"
	"image"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/highlight"
)

type codeBlockState struct {
	copyBtn  widget.Clickable
	copiedAt time.Time
}

type codeStatePool struct {
	states map[int]*codeBlockState
}

func newCodeStatePool() *codeStatePool {
	return &codeStatePool{states: make(map[int]*codeBlockState)}
}

func (p *codeStatePool) get(blockID int) *codeBlockState {
	st, ok := p.states[blockID]
	if !ok {
		st = &codeBlockState{}
		p.states[blockID] = st
	}
	return st
}

func layoutCodeBlock(
	gtx layout.Context,
	fonts *FontSet,
	cfg config.Config,
	th config.Theme,
	hl *highlight.Cache,
	pool *codeStatePool,
	docSel *docSelection,
	origin image.Point,
	blk doc.Block,
) layout.Dimensions {
	st := pool.get(blk.ID)

	if st.copyBtn.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{
			Type: "application/text",
			Data: io.NopCloser(strings.NewReader(blk.Code)),
		})
		st.copiedAt = gtx.Now
	}

	copied := !st.copiedAt.IsZero() && gtx.Now.Sub(st.copiedAt) < 1500*time.Millisecond
	if copied {
		gtx.Execute(op.InvalidateCmd{At: st.copiedAt.Add(1500 * time.Millisecond)})
	}

	codeSz := unit.Sp(cfg.Typography.CodeFontSize)
	lineStep := gtx.Sp(unit.Sp(cfg.Typography.CodeFontSize * 1.45))
	radius := gtx.Dp(6)
	padH := gtx.Dp(12)
	padV := gtx.Dp(10)
	selCol := selectionColor(th)

	var lines []highlight.Line
	if hl != nil && blk.Language != "" {
		lines = hl.Get(blk.Language, blk.Code)
	}
	var rawLines []string
	if lines == nil {
		rawLines = strings.Split(blk.Code, "\n")
	}
	lineCount := len(lines)
	if lines == nil {
		lineCount = len(rawLines)
	}

	var hdrTotalH int

	m := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Compact header bar (language + copy button)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := blk.Language
						if lbl == "" {
							lbl = "text"
						}
						return layoutSingleLineLabel(gtx, fonts, fonts.Mono(font.Medium, font.Regular), unit.Sp(11), th.FgMuted, strings.ToLower(lbl))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						btnTxt := "Copy"
						fg := th.FgMuted
						if copied {
							btnTxt = "Copied"
							fg = th.Tip
						} else if st.copyBtn.Hovered() {
							fg = th.Fg
						}
						return st.copyBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							bm := op.Record(gtx.Ops)
							bd := layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2), Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layoutSingleLineLabel(gtx, fonts, fonts.Body(font.Medium, font.Regular), unit.Sp(11), fg, btnTxt)
							})
							bcall := bm.Stop()
							bg := config.WithAlpha(th.BgHover, 140)
							if st.copyBtn.Hovered() {
								bg = th.BgHover
							}
							fillRRect(gtx.Ops, image.Rect(0, 0, bd.Size.X, bd.Size.Y), gtx.Dp(4), bg)
							bcall.Add(gtx.Ops)
							return bd
						})
					}),
				)
			})
			hdrTotalH = d.Size.Y
			return d
		}),
		// Hairline divider
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h := gtx.Dp(1)
			drawHLine(gtx.Ops, gtx.Constraints.Max.X, h, config.WithAlpha(th.Border, 160))
			hdrTotalH += h
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		}),
		// Code body (integrated directly into document-wide selection!)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gutterW := 0
			if cfg.Layout.ShowLineNums {
				digits := len(fmt.Sprintf("%d", max(1, lineCount)))
				gutterW = gtx.Dp(unit.Dp(digits*8 + 14))
			}

			bodyOrigin := origin.Add(image.Pt(0, hdrTotalH))
			y := padV
			mono := fonts.Mono(font.Normal, font.Regular)

			for i := 0; i < lineCount; i++ {
				x := padH
				if cfg.Layout.ShowLineNums {
					numStr := fmt.Sprintf("%d", i+1)
					off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
					ngtx := gtx
					ngtx.Constraints.Min = image.Point{}
					ngtx.Constraints.Max.X = gutterW
					layoutSingleLineLabel(ngtx, fonts, mono, unit.Sp(cfg.Typography.CodeFontSize*0.88), config.WithAlpha(th.FgMuted, 160), numStr)
					off.Pop()
					x += gutterW
				}

				if lines != nil {
					toks := lines[i].Tokens
					if len(toks) == 0 && docSel != nil {
						// Preserve blank lines in copied code
						docSel.RecordAtom(image.Rect(x, y, x+4, y+lineStep).Add(bodyOrigin), "", "", i < lineCount-1)
					}
					for ti, tok := range toks {
						if tok.Text == "" {
							continue
						}
						col := highlight.ColorForRole(th, tok.Role)
						tm := op.Record(gtx.Ops)
						tgtx := gtx
						tgtx.Constraints.Min = image.Point{}
						tgtx.Constraints.Max.X = max(1, gtx.Constraints.Max.X-x-padH)
						d := widget.Label{MaxLines: 1}.Layout(tgtx, fonts.Shaper, mono, codeSz, tok.Text, colorOp(tgtx.Ops, col))
						tcall := tm.Stop()

						tokRect := image.Rect(x, y, x+d.Size.X, y+max(d.Size.Y, lineStep-2))
						isLineEnd := ti == len(toks)-1 && i < lineCount-1
						if docSel != nil {
							r0, r1, hi := docSel.RecordAtom(tokRect.Add(bodyOrigin), tok.Text, "", isLineEnd)
							if hi {
								paintHighlightSlice(gtx.Ops, tokRect, utf8.RuneCountInString(tok.Text), r0, r1, selCol)
							}
						}

						off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
						tcall.Add(gtx.Ops)
						off.Pop()
						x += d.Size.X
						if x >= gtx.Constraints.Max.X-padH {
							break
						}
					}
				} else {
					lineTxt := rawLines[i]
					tm := op.Record(gtx.Ops)
					tgtx := gtx
					tgtx.Constraints.Min = image.Point{}
					tgtx.Constraints.Max.X = max(1, gtx.Constraints.Max.X-x-padH)
					d := widget.Label{MaxLines: 1}.Layout(tgtx, fonts.Shaper, mono, codeSz, lineTxt, colorOp(tgtx.Ops, th.Fg))
					tcall := tm.Stop()

					tokRect := image.Rect(x, y, x+d.Size.X, y+max(d.Size.Y, lineStep-2))
					if docSel != nil {
						r0, r1, hi := docSel.RecordAtom(tokRect.Add(bodyOrigin), lineTxt, "", i < lineCount-1)
						if hi {
							paintHighlightSlice(gtx.Ops, tokRect, utf8.RuneCountInString(lineTxt), r0, r1, selCol)
						}
					}

					off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
					tcall.Add(gtx.Ops)
					off.Pop()
				}
				y += lineStep
			}

			totalH := y + padV
			area := clip.Rect(image.Rect(padH+gutterW, 0, gtx.Constraints.Max.X, totalH)).Push(gtx.Ops)
			pointer.CursorText.Add(gtx.Ops)
			area.Pop()
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, totalH)}
		}),
	)
	call := m.Stop()

	box := image.Rect(0, 0, gtx.Constraints.Max.X, dims.Size.Y)
	fillRRect(gtx.Ops, box, radius, th.BgSubtle)
	strokeRRect(gtx.Ops, box, radius, 1, th.Border)
	call.Add(gtx.Ops)

	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y)}
}
