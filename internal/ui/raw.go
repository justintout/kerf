package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

// syncRawEditor keeps the read-only Gio Editor in sync with the active Document buffer.
// Because widget.Editor already supports selection, clipboard copy, and caret navigation,
// toggling ReadOnly=false in a future release transitions kerf directly into an editor.
func (a *App) syncRawEditor(d *doc.Document) {
	if d == nil {
		if a.rawDocID != "" {
			a.rawDocID = ""
			a.rawEditor.SetText("")
		}
		return
	}
	key := fmt.Sprintf("%s|%d|%d", d.ID, d.Buffer.Len(), d.ModTime.UnixNano())
	if a.rawDocID == key {
		return
	}
	a.rawDocID = key
	a.rawEditor.SetText(d.Buffer.String())
}

func (a *App) layoutRawView(gtx layout.Context, d *doc.Document) layout.Dimensions {
	if d == nil {
		return a.layoutWelcome(gtx)
	}
	a.syncRawEditor(d)
	th := a.theme
	cfg := a.cfg
	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y), th.Bg)

	monoSz := unit.Sp(cfg.Typography.CodeFontSize)
	a.rawEditor.ReadOnly = true
	a.rawEditor.LineHeight = unit.Sp(cfg.Typography.CodeFontSize * 1.52)

	// Drain editor events cleanly
	for {
		if _, ok := a.rawEditor.Update(gtx); !ok {
			break
		}
	}

	// Render raw view either with a virtualized line-numbered list (crisp & exact line jump)
	// or direct selectable widget.Editor. Using widget.Editor inside padded layout gives
	// native drag-select and Cmd/Ctrl+C right out of the box!
	return layout.Inset{Top: unit.Dp(16), Bottom: unit.Dp(16), Left: unit.Dp(20), Right: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if cfg.Layout.ShowLineNums {
			lineCount := max(1, d.Buffer.LineCount())
			digits := len(fmt.Sprintf("%d", lineCount))
			gutterW := gtx.Dp(unit.Dp(digits*8 + 18))

			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					// Line indicator gutter synced to active caret / styled scroll line
					gtx.Constraints.Min = image.Pt(gutterW, gtx.Constraints.Max.Y)
					gtx.Constraints.Max.X = gutterW
					fillRect(gtx.Ops, image.Rect(0, 0, gutterW-gtx.Dp(6), gtx.Constraints.Max.Y), config.WithAlpha(th.BgSubtle, 90))
					curLine, _ := a.rawEditor.CaretPos()
					info := fmt.Sprintf("L%d\n/%d", curLine+1, lineCount)
					off := op.Offset(image.Pt(gtx.Dp(4), gtx.Dp(2))).Push(gtx.Ops)
					layoutLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(11), th.FgMuted, info)
					off.Pop()
					return layout.Dimensions{Size: image.Pt(gutterW, gtx.Constraints.Max.Y)}
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.rawEditor.Layout(
						gtx,
						a.fonts.Shaper,
						a.fonts.Mono(font.Normal, font.Regular),
						monoSz,
						colorOp(gtx.Ops, th.Fg),
						colorOp(gtx.Ops, th.BgSelected),
					)
				}),
			)
		}

		return a.rawEditor.Layout(
			gtx,
			a.fonts.Shaper,
			a.fonts.Mono(font.Normal, font.Regular),
			monoSz,
			colorOp(gtx.Ops, th.Fg),
			colorOp(gtx.Ops, th.BgSelected),
		)
	})
}

func (a *App) layoutSplitView(gtx layout.Context, d *doc.Document) layout.Dimensions {
	if d == nil {
		return a.layoutWelcome(gtx)
	}
	th := a.theme

	// Sync raw caret line when styled scroll position moves (using SourceRange!)
	if a.cfg.Behavior.SyncSplit && len(d.Blocks) > 0 {
		first := a.styledList.Position.First
		if first >= 0 && first < len(d.Blocks) && first != a.lastSyncedBlock {
			a.lastSyncedBlock = first
			off := d.Blocks[first].Range.Start
			a.syncRawEditor(d)
			a.jumpRawToByteOffset(d, off)
		}
	}

	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(0.52, func(gtx layout.Context) layout.Dimensions {
			return a.layoutStyledView(gtx, d)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Dp(1)
			drawVLine(gtx.Ops, gtx.Constraints.Max.Y, w, th.Border)
			return layout.Dimensions{Size: image.Pt(w, gtx.Constraints.Max.Y)}
		}),
		layout.Flexed(0.48, func(gtx layout.Context) layout.Dimensions {
			return a.layoutRawView(gtx, d)
		}),
	)
}

func (a *App) jumpRawToByteOffset(d *doc.Document, byteOff int) {
	if d == nil {
		return
	}
	src := d.Buffer.String()
	if byteOff < 0 {
		byteOff = 0
	}
	if byteOff > len(src) {
		byteOff = len(src)
	}
	runeOff := len([]rune(src[:byteOff]))
	a.rawEditor.SetCaret(runeOff, runeOff)
}

func (a *App) jumpToLine(d *doc.Document, line int) {
	if d == nil || line < 1 {
		return
	}
	bi := d.BlockIndexForLine(line)
	a.styledList.Position.First = bi
	a.styledList.Position.Offset = 0
	a.syncRawEditor(d)
	a.jumpRawToByteOffset(d, d.Buffer.OffsetOfLine(line))
}

func (a *App) jumpToAnchor(d *doc.Document, anchor string) {
	if d == nil || strings.TrimSpace(anchor) == "" {
		return
	}
	bi := d.BlockIndexForAnchor(anchor)
	if bi >= 0 && bi < len(d.Blocks) {
		a.styledList.Position.First = bi
		a.styledList.Position.Offset = 0
		a.syncRawEditor(d)
		a.jumpRawToByteOffset(d, d.Blocks[bi].Range.Start)
	}
}
