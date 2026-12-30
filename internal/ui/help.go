package ui

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/justintout/kerf/internal/config"
)

type shortcutRow struct {
	Section string // non-empty renders a group heading instead of a key/action row
	Keys    string
	Label   string
}

func buildShortcutRows() []shortcutRow {
	m := modLabel()
	return []shortcutRow{
		{Section: "Files & Window"},
		{Keys: m + "N", Label: "New window"},
		{Keys: m + "O", Label: "Open Markdown file(s)"},
		{Keys: m + "Shift+O", Label: "Open folder in file drawer"},
		{Keys: m + "L", Label: "Open Markdown from URL"},
		{Keys: m + "S", Label: "Save edits to disk"},
		{Keys: m + "Shift+S", Label: "Save As…"},
		{Keys: m + ",", Label: "Edit config.toml"},
		{Keys: "R / " + m + "R", Label: "Reload active document"},
		{Keys: m + "Shift+[ / ]", Label: "Previous / next open tab"},
		{Keys: m + "W", Label: "Close tab (or window if last)"},
		{Keys: "q", Label: "Quit kerf (Esc with --quit-on-esc)"},

		{Section: "Navigation & Search"},
		{Keys: m + "K / " + m + "P", Label: "Open Command Palette"},
		{Keys: "/ / " + m + "F", Label: "Find in document"},
		{Keys: "n / N", Label: "Next / previous search match"},
		{Keys: "j / k / ↑ / ↓", Label: "Scroll down / up"},
		{Keys: "d / u / PgDn / PgUp", Label: "Half-page / page scroll"},
		{Keys: "g / G / Home / End", Label: "Jump to top / bottom"},

		{Section: "Views & Panels"},
		{Keys: "1 / 2 / 3", Label: "Styled / Raw / Split view"},
		{Keys: "r", Label: "Cycle view mode"},
		{Keys: "f / " + m + "B", Label: "Toggle file drawer"},
		{Keys: "o", Label: "Toggle TOC outline"},
		{Keys: "z", Label: "Cycle chrome (Full / Minimal / Zen)"},
		{Keys: "L", Label: "Toggle live follow (auto-scroll)"},

		{Section: "Appearance & Help"},
		{Keys: "t", Label: "Open theme picker"},
		{Keys: "+ / - / 0", Label: "Zoom font size in / out / reset"},
		{Keys: m + "C / " + m + "A", Label: "Copy / select all (Styled view)"},
		{Keys: "?", Label: "Show or hide keyboard shortcuts"},
	}
}

func (a *App) toggleHelpModal() {
	if a.helpOpen {
		a.helpOpen = false
		return
	}
	a.helpOpen = true
	a.paletteOpen = false
	a.searchOpen = false
	a.closePopovers()
	a.helpList.Position.First = 0
	a.helpList.Position.Offset = 0
}

func (a *App) closeHelpModal() {
	a.helpOpen = false
}

func (a *App) layoutHelpOverlay(gtx layout.Context) layout.Dimensions {
	if !a.helpOpen {
		return layout.Dimensions{}
	}
	th := a.theme
	rows := buildShortcutRows()

	// Click-outside dimmed backdrop dismisses cleanly.
	if a.helpBackdrop.Clicked(gtx) {
		a.closeHelpModal()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y), config.WithAlpha(th.Bg, 165))
	a.helpBackdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})

	modalW := min(gtx.Dp(540), gtx.Constraints.Max.X-gtx.Dp(32))
	maxH := max(gtx.Dp(200), gtx.Constraints.Max.Y-gtx.Dp(64))
	headerH := gtx.Dp(42)
	footerH := gtx.Dp(32)
	padV := gtx.Dp(8)

	contentH := 0
	for _, r := range rows {
		if r.Section != "" {
			contentH += gtx.Dp(28)
		} else {
			contentH += gtx.Dp(27)
		}
	}
	modalH := min(maxH, headerH+contentH+footerH+padV*2)
	listH := max(gtx.Dp(80), modalH-headerH-footerH-padV*2)

	x := (gtx.Constraints.Max.X - modalW) / 2
	y := max(gtx.Dp(16), (gtx.Constraints.Max.Y-modalH)/2)

	stack := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer stack.Pop()

	r := image.Rect(0, 0, modalW, modalH)
	// Absorb clicks inside the modal box so they do not bubble to helpBackdrop.
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.helpCardTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	boxClip := clip.Rect(r).Push(gtx.Ops)
	event.Op(gtx.Ops, &a.helpCardTag)
	fillRRect(gtx.Ops, r, gtx.Dp(9), th.BgElevated)
	strokeRRect(gtx.Ops, r, gtx.Dp(9), 1.2, th.Border)

	// Header row
	if a.helpCloseBtn.Clicked(gtx) {
		a.closeHelpModal()
		boxClip.Pop()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	hgtx := gtx
	hgtx.Constraints = layout.Exact(image.Pt(modalW, headerH))
	layout.Inset{Left: unit.Dp(16), Right: unit.Dp(12), Top: unit.Dp(10), Bottom: unit.Dp(8)}.Layout(hgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.SemiBold, font.Regular), unit.Sp(14), th.FgHeading, "Keyboard Shortcuts")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.toolbarButton(gtx, &a.helpCloseBtn, "Esc  ×", false)
			}),
		)
	})

	divOff := op.Offset(image.Pt(0, headerH)).Push(gtx.Ops)
	drawHLine(gtx.Ops, modalW, 1, th.Border)
	divOff.Pop()

	// Scrollable shortcut list
	listOff := op.Offset(image.Pt(0, headerH+padV)).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Exact(image.Pt(modalW, listH))
	a.helpList.Layout(lgtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		row := rows[i]
		if row.Section != "" {
			topPad := unit.Dp(8)
			if i == 0 {
				topPad = unit.Dp(2)
			}
			return layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: topPad, Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(10.5), th.Accent, row.Section)
			})
		}

		rowH := gtx.Dp(27)
		rgtx := gtx
		rgtx.Constraints = layout.Exact(image.Pt(modalW, rowH))
		layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: unit.Dp(4), Bottom: unit.Dp(4)}.Layout(rgtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Normal, font.Regular), unit.Sp(12.5), th.Fg, row.Label)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					m := op.Record(gtx.Ops)
					d := layout.Inset{Left: unit.Dp(7), Right: unit.Dp(7), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Medium, font.Regular), unit.Sp(10.5), th.FgHeading, row.Keys)
					})
					call := m.Stop()
					badge := image.Rect(0, 0, d.Size.X, d.Size.Y)
					fillRRect(gtx.Ops, badge, gtx.Dp(4), th.BgSubtle)
					strokeRRect(gtx.Ops, badge, gtx.Dp(4), 1, th.Border)
					call.Add(gtx.Ops)
					return d
				}),
			)
		})
		return layout.Dimensions{Size: image.Pt(modalW, rowH)}
	})
	listOff.Pop()

	// Footer hint
	fdivOff := op.Offset(image.Pt(0, modalH-footerH)).Push(gtx.Ops)
	drawHLine(gtx.Ops, modalW, 1, th.Border)
	fgtx := gtx
	fgtx.Constraints = layout.Exact(image.Pt(modalW, footerH))
	layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: unit.Dp(8)}.Layout(fgtx, func(gtx layout.Context) layout.Dimensions {
		return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), th.FgMuted, "Press ? or Esc to close  ·  j/k or scroll to browse")
	})
	fdivOff.Pop()

	boxClip.Pop()
	return layout.Dimensions{Size: gtx.Constraints.Max}
}
