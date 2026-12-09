package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

func rawDocKey(d *doc.Document) string {
	if d == nil {
		return ""
	}
	return fmt.Sprintf("%s|%d", d.ID, d.Revision)
}

// syncRawEditor keeps the Gio Editor in sync with the active Document buffer.
func (a *App) syncRawEditor(d *doc.Document) {
	if d == nil {
		if a.rawDocID != "" {
			a.rawDocID = ""
			a.rawEditor.SetText("")
		}
		return
	}
	key := rawDocKey(d)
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
	// Allow live editing in Raw and Split views (stay read-only only while stdin is actively streaming).
	a.rawEditor.ReadOnly = a.streaming
	a.rawEditor.LineHeight = unit.Sp(cfg.Typography.CodeFontSize * 1.52)
	if a.rawNeedFocus {
		gtx.Execute(key.FocusCmd{Tag: &a.rawEditor})
		a.rawNeedFocus = false
	}

	edited := false
	for {
		ev, ok := a.rawEditor.Update(gtx)
		if !ok {
			break
		}
		if _, isChange := ev.(widget.ChangeEvent); isChange && !a.rawEditor.ReadOnly {
			edited = true
		}
	}
	if edited {
		d.UpdateContent([]byte(a.rawEditor.Text()))
		a.rawDocID = rawDocKey(d)
		a.updateWindowTitle("")
		if a.searchOpen {
			a.refreshSearch()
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

	// Sync raw caret line when styled scroll position moves (skip while actively editing raw).
	if a.cfg.Behavior.SyncSplit && len(d.Blocks) > 0 && !gtx.Focused(&a.rawEditor) {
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
