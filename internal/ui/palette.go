package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/platform"
)

type paletteItem struct {
	Label    string
	Category string
	Shortcut string
	Run      func()
}

func (a *App) buildPaletteItems(query string) []paletteItem {
	rawQuery := strings.TrimSpace(query)
	q := strings.ToLower(rawQuery)
	var all []paletteItem

	if doc.IsRemoteURL(rawQuery) {
		targetURL := rawQuery
		all = append(all, paletteItem{
			Category: "URL",
			Label:    "Open URL: " + targetURL,
			Shortcut: "Enter",
			Run:      func() { a.openURLTab(targetURL, "", 0) },
		})
	}

	add := func(cat, label, shortcut string, fn func()) {
		if q != "" && !strings.Contains(strings.ToLower(label+" "+cat), q) {
			return
		}
		all = append(all, paletteItem{
			Category: cat,
			Label:    label,
			Shortcut: shortcut,
			Run:      fn,
		})
	}

	add("File", "New Window", modLabel()+"N", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionNewWindow}) })
	add("File", "Open File…", modLabel()+"O", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenFiles}) })
	add("File", "Open Folder…", modLabel()+"Shift+O", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenFolder}) })
	add("File", "Open URL…", modLabel()+"L", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenURL}) })
	add("File", "Save Document", modLabel()+"S", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionSave}) })
	add("File", "Save Document As…", modLabel()+"Shift+S", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionSaveAs}) })
	add("Config", "Edit config.toml…", modLabel()+",", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenConfig}) })
	cliPaletteLabel := "Install CLI Command (add kerf to PATH)…"
	if a.cliInstalled {
		cliPaletteLabel = "Reinstall CLI Command (kerf on PATH)…"
	}
	add("Config", cliPaletteLabel, "", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionInstallCLI}) })
	add("App", "Check for Updates…", "", func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionCheckUpdates}) })
	add("View", "Mode: Styled", "1", func() { a.mode = config.ModeStyled })
	add("View", "Mode: Raw Markdown", "2", func() { a.mode = config.ModeRaw })
	add("View", "Mode: Split (Styled + Raw)", "3", func() { a.mode = config.ModeSplit })
	add("View", "Toggle File Drawer", "f", func() { a.showFiles = !a.showFiles })
	add("View", "Toggle TOC Outline", "o", func() { a.showOutline = !a.showOutline })
	add("View", "Cycle Chrome (Full / Minimal / Zen)", "z", func() { a.cycleChrome() })
	add("View", "Select Theme…", "t", func() { a.openThemeMenu() })
	add("View", "Find in Document", "/", func() { a.openSearch() })
	add("View", "Zoom In", "+", func() { a.adjustFontSize(1.5) })
	add("View", "Zoom Out", "-", func() { a.adjustFontSize(-1.5) })
	add("View", "Reset Zoom", "0", func() { a.resetFontSize() })
	add("View", "Toggle Line Numbers", "", func() { a.cfg.Layout.ShowLineNums = !a.cfg.Layout.ShowLineNums })
	add("View", "Toggle Follow (Auto-Scroll Stream/Watch)", "L", func() {
		a.follow = !a.follow
		if a.follow {
			a.scrollToBottom()
			a.notify("Follow ON")
		} else {
			a.notify("Follow OFF")
		}
	})
	add("Doc", "Reload Active Document", "R", func() { a.reloadActiveDoc() })
	add("Doc", "Copy Raw Markdown to Clipboard", "", func() { a.copyActiveMarkdown = true })
	add("Help", "Keyboard Shortcuts…", "?", func() { a.toggleHelpModal() })

	for _, name := range config.BuiltinThemeNames {
		themeName := name
		badge := ""
		if themeName == a.theme.Name {
			badge = "active"
		}
		add("Theme", "Theme: "+themeName, badge, func() {
			a.setTheme(themeName)
		})
	}

	// Active document headings
	if d := a.ws.ActiveDoc(); d != nil {
		for _, h := range d.Outline {
			anchor := h.Anchor
			add("Heading", strings.Repeat("#", h.Level)+" "+h.Title, fmt.Sprintf("L%d", h.Line), func() {
				a.jumpToAnchor(d, anchor)
			})
		}
	}

	// Workspace files
	for _, fe := range a.ws.Files {
		p := fe.Path
		add("File", fe.RelPath, "", func() {
			a.openFileTab(p)
		})
	}

	return all
}

func (a *App) openPalette() {
	a.paletteOpen = true
	a.searchOpen = false
	a.helpOpen = false
	a.paletteIdx = 0
	a.paletteInput.SetText("")
	a.paletteNeedFocus = true
}

func (a *App) closePalette() {
	a.paletteOpen = false
}

func (a *App) openSearch() {
	a.searchOpen = true
	a.paletteOpen = false
	a.helpOpen = false
	a.searchNeedFocus = true
}

func (a *App) closeSearch() {
	a.searchOpen = false
	a.searchMatches = nil
	a.searchIdx = 0
	a.searchInput.SetText("")
}

func (a *App) refreshSearch() {
	d := a.ws.ActiveDoc()
	q := a.searchInput.Text()
	a.searchMatches = d.SearchMatches(q)
	if a.searchIdx >= len(a.searchMatches) {
		a.searchIdx = 0
	}
	if len(a.searchMatches) > 0 {
		a.styledList.Position.First = a.searchMatches[a.searchIdx]
		a.styledList.Position.Offset = 0
	}
}

func (a *App) stepSearch(delta int) {
	if len(a.searchMatches) == 0 {
		return
	}
	a.searchIdx = (a.searchIdx + delta + len(a.searchMatches)) % len(a.searchMatches)
	a.styledList.Position.First = a.searchMatches[a.searchIdx]
	a.styledList.Position.Offset = 0
}

func (a *App) layoutSearchOverlay(gtx layout.Context) layout.Dimensions {
	if !a.searchOpen {
		return layout.Dimensions{}
	}
	th := a.theme
	a.searchInput.SingleLine = true
	a.searchInput.Submit = true

	if a.searchNeedFocus {
		gtx.Execute(key.FocusCmd{Tag: &a.searchInput})
		a.searchNeedFocus = false
	}

	for {
		ev, ok := a.searchInput.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			a.refreshSearch()
		case widget.SubmitEvent:
			a.stepSearch(1)
		}
	}

	boxW := min(gtx.Dp(320), gtx.Constraints.Max.X-gtx.Dp(24))
	boxH := gtx.Dp(36)
	x := gtx.Constraints.Max.X - boxW - gtx.Dp(16)
	y := gtx.Dp(40)
	if a.chrome == config.ChromeZen {
		y = gtx.Dp(12)
	}

	stack := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer stack.Pop()

	r := image.Rect(0, 0, boxW, boxH)
	fillRRect(gtx.Ops, r, gtx.Dp(6), th.BgElevated)
	strokeRRect(gtx.Ops, r, gtx.Dp(6), 1.2, th.Accent)

	sgtx := gtx
	sgtx.Constraints = layout.Exact(image.Pt(boxW, boxH))
	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8), Bottom: unit.Dp(6)}.Layout(sgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(12), th.Accent, "/")
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.searchInput.Layout(gtx, a.fonts.Shaper, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(12.5), colorOp(gtx.Ops, th.Fg), colorOp(gtx.Ops, th.BgSelected))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				txt := "0/0"
				if len(a.searchMatches) > 0 {
					txt = fmt.Sprintf("%d/%d", a.searchIdx+1, len(a.searchMatches))
				}
				return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(11), th.FgMuted, txt)
				})
			}),
		)
	})
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (a *App) layoutPaletteOverlay(gtx layout.Context) layout.Dimensions {
	if !a.paletteOpen {
		return layout.Dimensions{}
	}
	th := a.theme
	a.paletteInput.SingleLine = true
	a.paletteInput.Submit = true

	if a.paletteNeedFocus {
		gtx.Execute(key.FocusCmd{Tag: &a.paletteInput})
		a.paletteNeedFocus = false
	}

	items := a.buildPaletteItems(a.paletteInput.Text())
	if a.paletteIdx >= len(items) {
		a.paletteIdx = max(0, len(items)-1)
	}

	for {
		ev, ok := a.paletteInput.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			a.paletteIdx = 0
		case widget.SubmitEvent:
			if a.paletteIdx >= 0 && a.paletteIdx < len(items) {
				fn := items[a.paletteIdx].Run
				a.closePalette()
				fn()
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
		}
	}

	// Click-outside dimmed backdrop dismisses the palette cleanly.
	if a.paletteBackdrop.Clicked(gtx) {
		a.closePalette()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y), config.WithAlpha(th.Bg, 150))
	a.paletteBackdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})

	modalW := min(gtx.Dp(540), gtx.Constraints.Max.X-gtx.Dp(32))
	maxItems := min(len(items), 10)
	rowH := gtx.Dp(30)
	inputH := gtx.Dp(40)
	modalH := inputH + maxItems*rowH + gtx.Dp(8)
	if maxItems == 0 {
		modalH = inputH + gtx.Dp(36)
	}
	x := (gtx.Constraints.Max.X - modalW) / 2
	y := min(gtx.Dp(64), max(gtx.Dp(16), (gtx.Constraints.Max.Y-modalH)/4))

	stack := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer stack.Pop()

	r := image.Rect(0, 0, modalW, modalH)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.paletteCardTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	cardClip := clip.Rect(r).Push(gtx.Ops)
	defer cardClip.Pop()
	event.Op(gtx.Ops, &a.paletteCardTag)
	fillRRect(gtx.Ops, r, gtx.Dp(8), th.BgElevated)
	strokeRRect(gtx.Ops, r, gtx.Dp(8), 1.2, th.Border)

	// Input row
	igtx := gtx
	igtx.Constraints = layout.Exact(image.Pt(modalW, inputH))
	layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14), Top: unit.Dp(11)}.Layout(igtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(13), th.Accent, ">")
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.paletteInput.Layout(gtx, a.fonts.Shaper, a.fonts.Body(font.Normal, font.Regular), unit.Sp(13.5), colorOp(gtx.Ops, th.Fg), colorOp(gtx.Ops, th.BgSelected))
			}),
		)
	})

	divOff := op.Offset(image.Pt(0, inputH)).Push(gtx.Ops)
	drawHLine(gtx.Ops, modalW, 1, th.Border)
	divOff.Pop()

	// Results list
	listOff := op.Offset(image.Pt(0, inputH+gtx.Dp(4))).Push(gtx.Ops)
	defer listOff.Pop()

	if len(items) == 0 {
		egtx := gtx
		egtx.Constraints.Min = image.Point{}
		egtx.Constraints.Max = image.Pt(modalW, gtx.Dp(30))
		off := op.Offset(image.Pt(gtx.Dp(14), gtx.Dp(6))).Push(gtx.Ops)
		layoutSingleLineLabel(egtx, a.fonts, a.fonts.Body(font.Normal, font.Italic), unit.Sp(12), th.FgMuted, "No matching commands, headings, or files")
		off.Pop()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}

	lgtx := gtx
	lgtx.Constraints = layout.Exact(image.Pt(modalW, maxItems*rowH))
	a.paletteList.Layout(lgtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
		it := items[i]
		clk := a.paletteClick(i)
		if clk.Clicked(gtx) {
			a.closePalette()
			it.Run()
		}
		sel := i == a.paletteIdx
		return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			rowR := image.Rect(gtx.Dp(4), 0, modalW-gtx.Dp(4), rowH)
			if sel {
				fillRRect(gtx.Ops, rowR, gtx.Dp(4), th.BgSelected)
			} else if clk.Hovered() {
				fillRRect(gtx.Ops, rowR, gtx.Dp(4), th.BgHover)
			}
			rgtx := gtx
			rgtx.Constraints = layout.Exact(image.Pt(modalW, rowH))
			layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6)}.Layout(rgtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Medium, font.Regular), unit.Sp(10.5), th.Accent, fmt.Sprintf("%-7s", it.Category))
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Normal, font.Regular), unit.Sp(12.5), th.Fg, it.Label)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if it.Shortcut == "" {
							return layout.Dimensions{}
						}
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), th.FgMuted, it.Shortcut)
					}),
				)
			})
			return layout.Dimensions{Size: image.Pt(modalW, rowH)}
		})
	})

	return layout.Dimensions{Size: gtx.Constraints.Max}
}
