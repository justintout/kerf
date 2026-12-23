package ui

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/clipboard"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/highlight"
)

const maxCodeLineWidth = 1 << 20

type codeBlockState struct {
	copyBtn    widget.Clickable
	wrapBtn    widget.Clickable
	copiedAt   time.Time
	wrap       bool
	scroll     gesture.Scroll
	hScrollBar widget.Scrollbar
	scrollX    int
	maxScroll  int
	lastViewW  int
	lastTrackW int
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

type codeAtom struct {
	rect         image.Rectangle // relative to (codeStartX, 0) in content coords
	text         string
	newlineAfter bool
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

	if st.wrapBtn.Clicked(gtx) {
		st.wrap = !st.wrap
		st.scrollX = 0
		st.maxScroll = 0
		st.scroll.Stop()
		if docSel != nil {
			docSel.Clear()
		}
	}

	copied := !st.copiedAt.IsZero() && gtx.Now.Sub(st.copiedAt) < 1500*time.Millisecond
	if copied {
		gtx.Execute(op.InvalidateCmd{At: st.copiedAt.Add(1500 * time.Millisecond)})
	}

	barTrackH := gtx.Dp(12)
	if !st.wrap && st.maxScroll > 0 {
		xrange := pointer.ScrollRange{
			Min: -st.scrollX,
			Max: max(0, st.maxScroll-st.scrollX),
		}
		delta := st.scroll.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Horizontal, xrange, pointer.ScrollRange{})
		if delta != 0 {
			st.scrollX += delta
			if (st.scrollX <= 0 && delta < 0) || (st.scrollX >= st.maxScroll && delta > 0) {
				st.scroll.Stop()
			}
		}
		if st.lastTrackW > 0 && st.lastViewW > 0 {
			totalContentW := float32(st.lastViewW + st.maxScroll)
			vpStart := float32(st.scrollX) / totalContentW
			vpEnd := float32(st.scrollX+st.lastViewW) / totalContentW
			sbGtx := gtx
			sbGtx.Constraints = layout.Exact(image.Pt(st.lastTrackW, barTrackH))
			st.hScrollBar.Update(sbGtx, layout.Horizontal, vpStart, vpEnd)
			if d := st.hScrollBar.ScrollDistance(); d != 0 {
				st.scrollX += int(math.Round(float64(d * totalContentW)))
			}
		}
		st.scrollX = max(0, min(st.scrollX, st.maxScroll))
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
		// Compact header bar (language on left, wrap toggle + copy in top-right corner)
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			hgtx := gtx
			hgtx.Constraints.Min.X = gtx.Constraints.Max.X
			d := layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(hgtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						lbl := blk.Language
						if lbl == "" {
							lbl = "text"
						}
						lgtx := gtx
						lgtx.Constraints.Min = image.Point{}
						ld := layoutSingleLineLabel(lgtx, fonts, fonts.Mono(font.Medium, font.Regular), unit.Sp(11), th.FgMuted, strings.ToLower(lbl))
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, ld.Size.Y)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layoutCodeHeaderButton(gtx, fonts, th, &st.wrapBtn, "Wrap", "Wrap lines", st.wrap, false)
								}),
								layout.Rigid(layout.Spacer{Width: unit.Dp(6)}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									btnTxt := "Copy"
									if copied {
										btnTxt = "Copied"
									}
									return layoutCodeHeaderButton(gtx, fonts, th, &st.copyBtn, btnTxt, "Copy code", false, copied)
								}),
							)
						})
					}),
				)
			})
			hdrTotalH = d.Size.Y
			if docSel != nil {
				docSel.RecordExclude(image.Rect(0, 0, gtx.Constraints.Max.X, hdrTotalH).Add(origin))
			}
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
			boxW := gtx.Constraints.Max.X
			gutterW := 0
			if cfg.Layout.ShowLineNums {
				digits := len(fmt.Sprintf("%d", max(1, lineCount)))
				gutterW = gtx.Dp(unit.Dp(digits*8 + 14))
			}
			codeStartX := padH + gutterW
			clipLeft := 1
			if cfg.Layout.ShowLineNums {
				clipLeft = codeStartX
			}
			availCodeW := max(1, boxW-codeStartX-padH)

			bodyOrigin := origin.Add(image.Pt(0, hdrTotalH))
			mono := fonts.Mono(font.Normal, font.Regular)
			lineY := make([]int, lineCount)
			atoms := make([]codeAtom, 0, lineCount*2)

			y := padV
			maxLineW := 0
			codeMacro := op.Record(gtx.Ops)

			for i := 0; i < lineCount; i++ {
				lineY[i] = y
				toks := codeTokensForLine(lines, rawLines, i)
				isLastLine := i == lineCount-1

				if !st.wrap {
					x := 0
					startAtoms := len(atoms)
					for _, tok := range toks {
						if tok.Text == "" {
							continue
						}
						col := highlight.ColorForRole(th, tok.Role)
						d, call := measureCodePiece(gtx, fonts, mono, codeSz, col, tok.Text)
						off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
						call.Add(gtx.Ops)
						off.Pop()
						atoms = append(atoms, codeAtom{
							rect: image.Rect(x, y, x+d.Size.X, y+max(d.Size.Y, lineStep-2)),
							text: tok.Text,
						})
						x += d.Size.X
					}
					if len(atoms) > startAtoms {
						atoms[len(atoms)-1].newlineAfter = !isLastLine
					} else {
						atoms = append(atoms, codeAtom{
							rect:         image.Rect(0, y, 4, y+lineStep),
							text:         "",
							newlineAfter: !isLastLine,
						})
					}
					if x > maxLineW {
						maxLineW = x
					}
					y += lineStep
					continue
				}

				// Soft-wrap mode: break at whitespace segments first, then by rune for overlong tokens.
				x := 0
				startAtoms := len(atoms)
				for _, tok := range toks {
					if tok.Text == "" {
						continue
					}
					col := highlight.ColorForRole(th, tok.Role)
					for _, seg := range splitCodeSegments(tok.Text) {
						d, call := measureCodePiece(gtx, fonts, mono, codeSz, col, seg)
						if x+d.Size.X <= availCodeW {
							off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
							call.Add(gtx.Ops)
							off.Pop()
							atoms = append(atoms, codeAtom{
								rect: image.Rect(x, y, x+d.Size.X, y+max(d.Size.Y, lineStep-2)),
								text: seg,
							})
							x += d.Size.X
							continue
						}
						if isWhitespaceOnly(seg) && x > 0 && d.Size.X <= padH {
							// Keep a single boundary space on the current visual line so the
							// wrapped continuation starts flush at x = 0 while preserving exact copy text.
							off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
							call.Add(gtx.Ops)
							off.Pop()
							atoms = append(atoms, codeAtom{
								rect: image.Rect(x, y, x+d.Size.X, y+max(d.Size.Y, lineStep-2)),
								text: seg,
							})
							x += d.Size.X
							continue
						}
						if x > 0 && d.Size.X <= availCodeW {
							x = 0
							y += lineStep
							off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
							call.Add(gtx.Ops)
							off.Pop()
							atoms = append(atoms, codeAtom{
								rect: image.Rect(0, y, d.Size.X, y+max(d.Size.Y, lineStep-2)),
								text: seg,
							})
							x = d.Size.X
							continue
						}

						// Segment is wider than availCodeW: break by rune slices across lines.
						rem := []rune(seg)
						for len(rem) > 0 {
							remW := availCodeW - x
							if remW <= 0 {
								x = 0
								y += lineStep
								remW = availCodeW
							}
							count, cd, ccall := fitRunePrefix(gtx, fonts, mono, codeSz, col, rem, remW)
							if x > 0 && cd.Size.X > remW {
								x = 0
								y += lineStep
								count, cd, ccall = fitRunePrefix(gtx, fonts, mono, codeSz, col, rem, availCodeW)
							}
							chunkTxt := string(rem[:count])
							off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
							ccall.Add(gtx.Ops)
							off.Pop()
							atoms = append(atoms, codeAtom{
								rect: image.Rect(x, y, x+cd.Size.X, y+max(cd.Size.Y, lineStep-2)),
								text: chunkTxt,
							})
							rem = rem[count:]
							if len(rem) > 0 {
								x = 0
								y += lineStep
							} else {
								x += cd.Size.X
							}
						}
					}
				}
				if len(atoms) > startAtoms {
					atoms[len(atoms)-1].newlineAfter = !isLastLine
				} else {
					atoms = append(atoms, codeAtom{
						rect:         image.Rect(0, y, 4, y+lineStep),
						text:         "",
						newlineAfter: !isLastLine,
					})
				}
				y += lineStep
			}
			codeCall := codeMacro.Stop()

			if st.wrap {
				st.maxScroll = 0
				st.scrollX = 0
				st.lastViewW = 0
				st.lastTrackW = 0
			} else {
				st.maxScroll = max(0, maxLineW-availCodeW)
				st.scrollX = max(0, min(st.scrollX, st.maxScroll))
				st.lastViewW = availCodeW
			}

			showHScroll := !st.wrap && st.maxScroll > 0
			totalH := y + padV
			if showHScroll {
				totalH = y + gtx.Dp(2) + barTrackH + gtx.Dp(4)
			}

			// Clip code text + selection highlights to the code viewport (keeping gutter pinned).
			codeClip := image.Rect(clipLeft, 0, max(clipLeft+1, boxW-1), totalH)
			clipStack := clip.Rect(codeClip).Push(gtx.Ops)
			textShift := codeStartX - st.scrollX
			offStack := op.Offset(image.Pt(textShift, 0)).Push(gtx.Ops)
			for _, a := range atoms {
				visRect := a.rect.Add(image.Pt(textShift, 0))
				hitRect := visRect
				if hitRect.Max.X <= clipLeft {
					hitRect = image.Rect(clipLeft, hitRect.Min.Y, clipLeft, hitRect.Max.Y)
				} else if hitRect.Min.X >= boxW {
					hitRect = image.Rect(boxW, hitRect.Min.Y, boxW, hitRect.Max.Y)
				}
				if docSel != nil {
					r0, r1, hi := docSel.RecordAtom(hitRect.Add(bodyOrigin), a.text, "", a.newlineAfter)
					if hi {
						paintHighlightSlice(gtx.Ops, a.rect, utf8.RuneCountInString(a.text), r0, r1, selCol)
					}
				}
			}
			codeCall.Add(gtx.Ops)
			offStack.Pop()
			clipStack.Pop()

			// Paint pinned line-number gutter on top of the left clip boundary.
			if cfg.Layout.ShowLineNums {
				numSz := unit.Sp(cfg.Typography.CodeFontSize * 0.88)
				numCol := config.WithAlpha(th.FgMuted, 160)
				for i := 0; i < lineCount; i++ {
					numStr := fmt.Sprintf("%d", i+1)
					off := op.Offset(image.Pt(padH, lineY[i])).Push(gtx.Ops)
					ngtx := gtx
					ngtx.Constraints.Min = image.Point{}
					ngtx.Constraints.Max.X = gutterW
					layoutSingleLineLabel(ngtx, fonts, mono, numSz, numCol, numStr)
					off.Pop()
				}
				if !st.wrap && st.scrollX > 0 {
					sepX := codeStartX - gtx.Dp(4)
					off := op.Offset(image.Pt(sepX, 0)).Push(gtx.Ops)
					drawVLine(gtx.Ops, totalH, 1, config.WithAlpha(th.Border, 120))
					off.Pop()
				}
			}

			if showHScroll {
				scrollArea := clip.Rect(image.Rect(0, 0, boxW, totalH)).Push(gtx.Ops)
				st.scroll.Add(gtx.Ops)

				textArea := clip.Rect(image.Rect(clipLeft, 0, boxW, y)).Push(gtx.Ops)
				pointer.CursorText.Add(gtx.Ops)
				textArea.Pop()

				trackLeft := codeStartX
				if !cfg.Layout.ShowLineNums {
					trackLeft = padH
				}
				trackRight := max(trackLeft+gtx.Dp(20), boxW-gtx.Dp(8))
				trackW := trackRight - trackLeft
				st.lastTrackW = trackW
				trackRect := image.Rect(trackLeft, y+gtx.Dp(2), trackRight, y+gtx.Dp(2)+barTrackH)
				paintCodeHScrollbar(gtx, th, &st.hScrollBar, trackRect, st.scrollX, availCodeW, st.maxScroll)
				if docSel != nil {
					docSel.RecordExclude(trackRect.Add(bodyOrigin))
				}
				scrollArea.Pop()
			} else {
				textArea := clip.Rect(image.Rect(clipLeft, 0, boxW, y)).Push(gtx.Ops)
				pointer.CursorText.Add(gtx.Ops)
				textArea.Pop()
			}

			return layout.Dimensions{Size: image.Pt(boxW, totalH)}
		}),
	)
	call := m.Stop()

	box := image.Rect(0, 0, gtx.Constraints.Max.X, dims.Size.Y)
	fillRRect(gtx.Ops, box, radius, th.BgSubtle)
	strokeRRect(gtx.Ops, box, radius, 1, th.Border)
	call.Add(gtx.Ops)

	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y)}
}

func layoutCodeHeaderButton(
	gtx layout.Context,
	fonts *FontSet,
	th config.Theme,
	clk *widget.Clickable,
	label, semanticLabel string,
	active, success bool,
) layout.Dimensions {
	fg := th.FgMuted
	w := font.Medium
	bg := config.WithAlpha(th.BgHover, 140)
	if success {
		fg = th.Tip
	} else if active {
		fg = th.Accent
		w = font.SemiBold
		bg = config.WithAlpha(th.Accent, 46)
		if clk.Hovered() {
			bg = config.WithAlpha(th.Accent, 72)
		}
	} else if clk.Hovered() {
		fg = th.Fg
		bg = th.BgHover
	}
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(semanticLabel).Add(gtx.Ops)
		semantic.SelectedOp(active).Add(gtx.Ops)
		bm := op.Record(gtx.Ops)
		bd := layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2), Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layoutSingleLineLabel(gtx, fonts, fonts.Body(w, font.Regular), unit.Sp(11), fg, label)
		})
		bcall := bm.Stop()
		r := image.Rect(0, 0, bd.Size.X, bd.Size.Y)
		area := clip.Rect(r).Push(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		area.Pop()
		fillRRect(gtx.Ops, r, gtx.Dp(4), bg)
		if active {
			strokeRRect(gtx.Ops, r, gtx.Dp(4), 1, config.WithAlpha(th.Accent, 110))
		}
		bcall.Add(gtx.Ops)
		return bd
	})
}

func paintCodeHScrollbar(
	gtx layout.Context,
	th config.Theme,
	sb *widget.Scrollbar,
	trackRect image.Rectangle,
	scrollX, viewW, maxScroll int,
) {
	trackW := trackRect.Dx()
	trackH := trackRect.Dy()
	if trackW <= 0 || trackH <= 0 || maxScroll <= 0 {
		return
	}
	totalW := float32(viewW + maxScroll)
	fracVisible := float32(viewW) / totalW
	thumbW := max(gtx.Dp(28), int(float32(trackW)*fracVisible))
	if thumbW > trackW {
		thumbW = trackW
	}
	progress := float32(scrollX) / float32(maxScroll)
	if progress < 0 {
		progress = 0
	} else if progress > 1 {
		progress = 1
	}
	thumbX := int(float32(trackW-thumbW) * progress)
	barH := gtx.Dp(5)
	barY := (trackH - barH) / 2

	off := op.Offset(trackRect.Min).Push(gtx.Ops)
	trackBounds := clip.Rect(image.Rect(0, 0, trackW, trackH))
	dragArea := trackBounds.Push(gtx.Ops)
	pointer.CursorPointer.Add(gtx.Ops)
	sb.AddDrag(gtx.Ops)

	trackPass := pointer.PassOp{}.Push(gtx.Ops)
	trackClick := trackBounds.Push(gtx.Ops)
	sb.AddTrack(gtx.Ops)
	trackClick.Pop()
	trackPass.Pop()

	if sb.TrackHovered() || sb.IndicatorHovered() || sb.Dragging() {
		fillRRect(gtx.Ops, image.Rect(0, barY, trackW, barY+barH), gtx.Dp(3), config.WithAlpha(th.Border, 70))
	}
	thumbCol := config.WithAlpha(th.FgMuted, 110)
	if sb.IndicatorHovered() || sb.Dragging() {
		thumbCol = config.WithAlpha(th.FgMuted, 195)
	}
	thumbPill := image.Rect(thumbX, barY, thumbX+thumbW, barY+barH)
	fillRRect(gtx.Ops, thumbPill, gtx.Dp(3), thumbCol)

	indPass := pointer.PassOp{}.Push(gtx.Ops)
	indArea := clip.Rect(image.Rect(thumbX, 0, thumbX+thumbW, trackH)).Push(gtx.Ops)
	sb.AddIndicator(gtx.Ops)
	indArea.Pop()
	indPass.Pop()

	dragArea.Pop()
	off.Pop()
}

func codeTokensForLine(lines []highlight.Line, rawLines []string, i int) []highlight.Token {
	if lines != nil {
		return lines[i].Tokens
	}
	if i < len(rawLines) && rawLines[i] != "" {
		return []highlight.Token{{Text: rawLines[i], Role: highlight.RolePlain}}
	}
	return nil
}

func measureCodePiece(
	gtx layout.Context,
	fonts *FontSet,
	mono font.Font,
	codeSz unit.Sp,
	col color.NRGBA,
	txt string,
) (layout.Dimensions, op.CallOp) {
	tm := op.Record(gtx.Ops)
	tgtx := gtx
	tgtx.Constraints.Min = image.Point{}
	tgtx.Constraints.Max.X = maxCodeLineWidth
	d := widget.Label{MaxLines: 1, Truncator: ""}.Layout(tgtx, fonts.Shaper, mono, codeSz, txt, colorOp(tgtx.Ops, col))
	return d, tm.Stop()
}

func fitRunePrefix(
	gtx layout.Context,
	fonts *FontSet,
	mono font.Font,
	codeSz unit.Sp,
	col color.NRGBA,
	runes []rune,
	maxW int,
) (int, layout.Dimensions, op.CallOp) {
	if len(runes) <= 1 {
		d, call := measureCodePiece(gtx, fonts, mono, codeSz, col, string(runes))
		return len(runes), d, call
	}
	var scratch op.Ops
	probeWidth := func(n int) int {
		scratch.Reset()
		pgtx := gtx
		pgtx.Ops = &scratch
		pgtx.Constraints.Min = image.Point{}
		pgtx.Constraints.Max.X = maxCodeLineWidth
		d := widget.Label{MaxLines: 1, Truncator: ""}.Layout(pgtx, fonts.Shaper, mono, codeSz, string(runes[:n]), colorOp(&scratch, col))
		return d.Size.X
	}
	if probeWidth(len(runes)) <= maxW {
		d, call := measureCodePiece(gtx, fonts, mono, codeSz, col, string(runes))
		return len(runes), d, call
	}
	lo, hi := 1, len(runes)-1
	best := 1
	for lo <= hi {
		mid := (lo + hi) / 2
		if probeWidth(mid) <= maxW {
			best = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	d, call := measureCodePiece(gtx, fonts, mono, codeSz, col, string(runes[:best]))
	return best, d, call
}

// splitCodeSegments splits s into alternating whitespace and non-whitespace runs
// without discarding or altering any runes.
func splitCodeSegments(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	start := 0
	prevSpace := false
	for i, r := range s {
		sp := r == ' ' || r == '\t'
		if i > start && sp != prevSpace {
			out = append(out, s[start:i])
			start = i
		}
		prevSpace = sp
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func isWhitespaceOnly(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\t' {
			return false
		}
	}
	return s != ""
}
