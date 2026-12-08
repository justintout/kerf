package ui

import (
	"image"
	"image/color"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

type spanPiece struct {
	text      string
	style     doc.InlineStyle
	linkURL   string
	hardBreak bool
}

// layoutRichSpans lays out single- or multi-styled inline spans (bold, italic,
// strikethrough, inline code pills, clickable links) with clean word-wrapping and
// unified document-wide character-accurate selection via docSel.
func layoutRichSpans(
	gtx layout.Context,
	fonts *FontSet,
	th config.Theme,
	spans []doc.Span,
	baseSize unit.Sp,
	lineHeightMult float32,
	baseColor color.NRGBA,
	baseWeight font.Weight,
	origin image.Point,
	docSel *docSelection,
) layout.Dimensions {
	if len(spans) == 0 {
		return layout.Dimensions{}
	}

	maxW := gtx.Constraints.Max.X
	if maxW <= 0 {
		maxW = 800
	}

	var pieces []spanPiece
	for _, s := range spans {
		if s.HardBreak {
			pieces = append(pieces, spanPiece{hardBreak: true})
			continue
		}
		if s.Style&doc.StyleCode != 0 {
			pieces = append(pieces, spanPiece{
				text:    s.Text,
				style:   s.Style,
				linkURL: s.LinkURL,
			})
			continue
		}
		for _, w := range splitKeepSpaces(s.Text) {
			pieces = append(pieces, spanPiece{
				text:    w,
				style:   s.Style,
				linkURL: s.LinkURL,
			})
		}
	}

	lineStep := gtx.Sp(unit.Sp(float32(baseSize) * lineHeightMult))
	if lineStep < gtx.Sp(baseSize)+4 {
		lineStep = gtx.Sp(baseSize) + 4
	}

	codePadX := gtx.Dp(4)
	codePadY := gtx.Dp(1)
	codeRadius := gtx.Dp(3)
	selCol := selectionColor(th)

	curX := 0
	curY := 0
	maxUsedX := 0
	lineH := lineStep

	for i, pc := range pieces {
		if pc.hardBreak {
			curX = 0
			curY += lineH
			lineH = lineStep
			continue
		}
		txt := pc.text
		if curX == 0 {
			txt = strings.TrimLeft(txt, " ")
			if txt == "" {
				continue
			}
		}

		f, sz, fg := styleForPiece(fonts, th, pc.style, baseSize, baseColor, baseWeight)
		isCode := pc.style&doc.StyleCode != 0
		isLink := pc.style&doc.StyleLink != 0 && pc.linkURL != ""
		isStrike := pc.style&doc.StyleStrike != 0

		m := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		if isCode {
			cgtx.Constraints.Max.X = max(1, maxW-codePadX*2)
		} else {
			cgtx.Constraints.Max.X = maxW
		}
		dims := widget.Label{MaxLines: 1}.Layout(cgtx, fonts.Shaper, f, sz, txt, colorOp(cgtx.Ops, fg))
		call := m.Stop()

		pieceW := dims.Size.X
		pieceH := dims.Size.Y
		if isCode {
			pieceW += codePadX * 2
			pieceH += codePadY * 2
		}

		if curX > 0 && curX+pieceW > maxW {
			curX = 0
			curY += lineH
			lineH = lineStep
			trimmed := strings.TrimLeft(txt, " ")
			if trimmed != txt {
				txt = trimmed
				if txt == "" {
					continue
				}
				m = op.Record(gtx.Ops)
				dims = widget.Label{MaxLines: 1}.Layout(cgtx, fonts.Shaper, f, sz, txt, colorOp(cgtx.Ops, fg))
				call = m.Stop()
				pieceW = dims.Size.X
				pieceH = dims.Size.Y
				if isCode {
					pieceW += codePadX * 2
					pieceH += codePadY * 2
				}
			}
		}

		yOff := (lineStep - pieceH) / 2
		if yOff < 0 {
			yOff = 0
		}

		localRect := image.Rect(curX, curY+yOff, curX+pieceW, curY+yOff+pieceH)
		nextIsHardBreak := i+1 < len(pieces) && pieces[i+1].hardBreak

		// Register in unified document-wide selection engine & paint highlight slice if active.
		if docSel != nil {
			r0, r1, highlighted := docSel.RecordAtom(localRect.Add(origin), txt, pc.linkURL, nextIsHardBreak)
			if highlighted {
				paintHighlightSlice(gtx.Ops, localRect, utf8.RuneCountInString(txt), r0, r1, selCol)
			}
		}

		stack := op.Offset(localRect.Min).Push(gtx.Ops)
		if isCode {
			fillRRect(gtx.Ops, image.Rect(0, 0, pieceW, pieceH), codeRadius, th.BgSubtle)
			strokeRRect(gtx.Ops, image.Rect(0, 0, pieceW, pieceH), codeRadius, 1, config.WithAlpha(th.Border, 180))
		}

		if isLink {
			area := clip.Rect(image.Rect(0, 0, pieceW, pieceH)).Push(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
			area.Pop()
			ulY := pieceH - 2
			if ulY > 0 {
				fillRect(gtx.Ops, image.Rect(0, ulY, pieceW, ulY+1), config.WithAlpha(th.Accent, 200))
			}
		} else {
			area := clip.Rect(image.Rect(0, 0, pieceW, pieceH)).Push(gtx.Ops)
			pointer.CursorText.Add(gtx.Ops)
			area.Pop()
		}

		if isCode {
			off := op.Offset(image.Pt(codePadX, codePadY)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
		} else {
			call.Add(gtx.Ops)
		}

		if isStrike {
			sy := pieceH / 2
			fillRect(gtx.Ops, image.Rect(0, sy, pieceW, sy+1), fg)
		}
		stack.Pop()

		curX += pieceW
		if curX > maxUsedX {
			maxUsedX = curX
		}
		if pieceH+2 > lineH {
			lineH = pieceH + 2
		}
	}

	totalH := curY + lineH
	return layout.Dimensions{Size: image.Pt(max(maxUsedX, gtx.Constraints.Min.X), totalH)}
}

func styleForPiece(fonts *FontSet, th config.Theme, style doc.InlineStyle, baseSize unit.Sp, baseColor color.NRGBA, baseWeight font.Weight) (font.Font, unit.Sp, color.NRGBA) {
	w := baseWeight
	st := font.Regular
	if style&doc.StyleBold != 0 {
		w = font.Bold
	}
	if style&doc.StyleItalic != 0 {
		st = font.Italic
	}
	fg := baseColor
	if style&doc.StyleLink != 0 {
		fg = th.Accent
	}
	if style&doc.StyleStrike != 0 {
		fg = th.FgMuted
	}
	if style&doc.StyleCode != 0 {
		sz := unit.Sp(float32(baseSize) * 0.90)
		if style&doc.StyleLink == 0 {
			fg = th.SynTag
		}
		return fonts.Mono(w, st), sz, fg
	}
	return fonts.Body(w, st), baseSize, fg
}

func splitKeepSpaces(s string) []string {
	var out []string
	start := 0
	inSpace := false
	for i, r := range s {
		isSp := r == ' ' || r == '\t'
		if i > start && inSpace && !isSp {
			out = append(out, s[start:i])
			start = i
		}
		inSpace = isSp
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
