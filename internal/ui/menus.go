package ui

import (
	"image"
	"runtime"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/platform"
)

type menuEntry struct {
	Label    string
	Shortcut string
	Divider  bool
	Run      func()
}

func modLabel() string {
	if runtime.GOOS == "darwin" {
		// Embedded Go fonts do not include U+2318 (⌘), so use plain ASCII.
		return "Cmd+"
	}
	return "Ctrl+"
}

func (a *App) openThemeMenu() {
	a.themeMenuOpen = true
	a.appMenuOpen = false
	a.paletteOpen = false
	a.searchOpen = false
	a.helpOpen = false
	a.themeMenuIdx = 0
	for i, name := range config.BuiltinThemeNames {
		if name == a.theme.Name {
			a.themeMenuIdx = i
			break
		}
	}
}

func (a *App) closePopovers() {
	a.themeMenuOpen = false
	a.appMenuOpen = false
}

func (a *App) layoutThemeMenuOverlay(gtx layout.Context) layout.Dimensions {
	if !a.themeMenuOpen {
		return layout.Dimensions{}
	}
	th := a.theme
	names := config.BuiltinThemeNames

	// Transparent click-outside backdrop to dismiss cleanly.
	if a.menuBackdrop.Clicked(gtx) {
		a.themeMenuOpen = false
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	a.menuBackdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})

	menuW := gtx.Dp(224)
	rowH := gtx.Dp(30)
	hdrH := gtx.Dp(24)
	padV := gtx.Dp(4)
	menuH := hdrH + len(names)*rowH + padV*2

	x := max(gtx.Dp(8), gtx.Constraints.Max.X-menuW-gtx.Dp(10))
	y := gtx.Dp(42)
	if a.chrome == config.ChromeZen {
		y = gtx.Dp(12)
	}

	stack := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer stack.Pop()

	// Subtle drop shadow + bordered elevated surface
	fillRRect(gtx.Ops, image.Rect(gtx.Dp(2), gtx.Dp(4), menuW+gtx.Dp(2), menuH+gtx.Dp(4)), gtx.Dp(7), config.WithAlpha(th.Bg, 140))
	box := image.Rect(0, 0, menuW, menuH)
	fillRRect(gtx.Ops, box, gtx.Dp(7), th.BgElevated)
	strokeRRect(gtx.Ops, box, gtx.Dp(7), 1.2, th.Border)

	// Header label
	hoff := op.Offset(image.Pt(gtx.Dp(12), gtx.Dp(6))).Push(gtx.Ops)
	hgtx := gtx
	hgtx.Constraints.Min = image.Point{}
	hgtx.Constraints.Max = image.Pt(menuW-gtx.Dp(24), hdrH)
	layoutSingleLineLabel(hgtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(10), th.FgMuted, "SELECT THEME")
	hoff.Pop()

	curY := hdrH + padV
	for i, name := range names {
		clk := a.themeItemClick(i)
		if clk.Clicked(gtx) {
			a.setTheme(name)
			a.themeMenuOpen = false
		}
		preview, _ := config.BuiltinTheme(name)
		isActive := name == a.theme.Name
		isCursor := i == a.themeMenuIdx

		roff := op.Offset(image.Pt(0, curY)).Push(gtx.Ops)
		rgtx := gtx
		rgtx.Constraints = layout.Exact(image.Pt(menuW, rowH))

		clk.Layout(rgtx, func(gtx layout.Context) layout.Dimensions {
			semantic.RadioButton.Add(gtx.Ops)
			semantic.LabelOp(name + " theme").Add(gtx.Ops)
			semantic.SelectedOp(isActive).Add(gtx.Ops)
			itemR := image.Rect(gtx.Dp(4), 0, menuW-gtx.Dp(4), rowH)
			if isCursor {
				fillRRect(gtx.Ops, itemR, gtx.Dp(4), th.BgSelected)
			} else if clk.Hovered() {
				fillRRect(gtx.Ops, itemR, gtx.Dp(4), th.BgHover)
			}

			// Paint 3-dot color swatch preview (Bg, Accent, Tip)
			dotSz := gtx.Dp(9)
			dotY := (rowH - dotSz) / 2
			sx := gtx.Dp(10)
			fillRRect(gtx.Ops, image.Rect(sx, dotY, sx+dotSz, dotY+dotSz), gtx.Dp(2), preview.Bg)
			strokeRRect(gtx.Ops, image.Rect(sx, dotY, sx+dotSz, dotY+dotSz), gtx.Dp(2), 1, th.Border)
			sx += dotSz + gtx.Dp(3)
			fillRRect(gtx.Ops, image.Rect(sx, dotY, sx+dotSz, dotY+dotSz), gtx.Dp(2), preview.Accent)
			sx += dotSz + gtx.Dp(3)
			fillRRect(gtx.Ops, image.Rect(sx, dotY, sx+dotSz, dotY+dotSz), gtx.Dp(2), preview.Tip)

			// Theme name + checkmark
			lblX := sx + dotSz + gtx.Dp(9)
			lgtx := gtx
			lgtx.Constraints.Min = image.Point{}
			lgtx.Constraints.Max = image.Pt(menuW-lblX-gtx.Dp(24), rowH)
			fg := th.Fg
			wt := font.Normal
			if isActive {
				fg = th.Accent
				wt = font.SemiBold
			}
			loff := op.Offset(image.Pt(lblX, gtx.Dp(7))).Push(gtx.Ops)
			layoutSingleLineLabel(lgtx, a.fonts, a.fonts.Body(wt, font.Regular), unit.Sp(12), fg, name)
			loff.Pop()

			if isActive {
				dot := gtx.Dp(6)
				fillRRect(gtx.Ops, image.Rect(menuW-gtx.Dp(18), (rowH-dot)/2, menuW-gtx.Dp(18)+dot, (rowH+dot)/2), gtx.Dp(3), th.Accent)
			}
			return layout.Dimensions{Size: image.Pt(menuW, rowH)}
		})
		roff.Pop()
		curY += rowH
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (a *App) buildAppMenuEntries() []menuEntry {
	m := modLabel()
	cliLabel := "Install CLI Command…"
	if a.cliInstalled {
		cliLabel = "Reinstall CLI Command…"
	}
	return []menuEntry{
		{Label: "New Window", Shortcut: m + "N", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionNewWindow}) }},
		{Label: "Open File…", Shortcut: m + "O", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenFiles}) }},
		{Label: "Open Folder…", Shortcut: m + "Shift+O", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenFolder}) }},
		{Label: "Open URL…", Shortcut: m + "L", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenURL}) }},
		{Label: "Save", Shortcut: m + "S", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionSave}) }},
		{Label: "Save As…", Shortcut: m + "Shift+S", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionSaveAs}) }},
		{Label: "Edit config.toml…", Shortcut: m + ",", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenConfig}) }},
		{Label: cliLabel, Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionInstallCLI}) }},
		{Label: "Check for Updates…", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionCheckUpdates}) }},
		{Divider: true},
		{Label: "Reload Document", Shortcut: m + "R", Run: func() { a.reloadActiveDoc() }},
		{Label: "Command Palette…", Shortcut: m + "K", Run: func() { a.openPalette() }},
		{Label: "Find in Document…", Shortcut: m + "F", Run: func() { a.openSearch() }},
		{Divider: true},
		{Label: "Toggle File Drawer", Shortcut: "f", Run: func() { a.showFiles = !a.showFiles }},
		{Label: "Toggle TOC Outline", Shortcut: "o", Run: func() { a.showOutline = !a.showOutline }},
		{Label: "Cycle Chrome Density", Shortcut: "z", Run: func() { a.cycleChrome() }},
		{Label: "Select Theme…", Shortcut: "t", Run: func() { a.openThemeMenu() }},
		{Label: "Keyboard Shortcuts…", Shortcut: "?", Run: func() { a.toggleHelpModal() }},
		{Divider: true},
		{Label: "Close Tab", Shortcut: m + "W", Run: func() { a.dispatchAction(platform.MenuEvent{Action: platform.ActionCloseTab}) }},
		{Label: "Quit kerf", Shortcut: "q", Run: func() { a.shouldClose = true }},
	}
}

func (a *App) appMenuActions() []menuEntry {
	var out []menuEntry
	for _, e := range a.buildAppMenuEntries() {
		if !e.Divider {
			out = append(out, e)
		}
	}
	return out
}

func (a *App) layoutAppMenuOverlay(gtx layout.Context) layout.Dimensions {
	if !a.appMenuOpen {
		return layout.Dimensions{}
	}
	th := a.theme
	entries := a.buildAppMenuEntries()

	if a.menuBackdrop.Clicked(gtx) {
		a.appMenuOpen = false
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	a.menuBackdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})

	menuW := gtx.Dp(240)
	rowH := gtx.Dp(28)
	divH := gtx.Dp(9)
	padV := gtx.Dp(5)
	menuH := padV * 2
	for _, e := range entries {
		if e.Divider {
			menuH += divH
		} else {
			menuH += rowH
		}
	}

	x := gtx.Dp(8)
	y := gtx.Dp(42)
	if a.chrome == config.ChromeZen {
		y = gtx.Dp(12)
	}

	stack := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer stack.Pop()

	fillRRect(gtx.Ops, image.Rect(gtx.Dp(2), gtx.Dp(4), menuW+gtx.Dp(2), menuH+gtx.Dp(4)), gtx.Dp(7), config.WithAlpha(th.Bg, 140))
	box := image.Rect(0, 0, menuW, menuH)
	fillRRect(gtx.Ops, box, gtx.Dp(7), th.BgElevated)
	strokeRRect(gtx.Ops, box, gtx.Dp(7), 1.2, th.Border)

	curY := padV
	btnIdx := 0
	for _, ent := range entries {
		if ent.Divider {
			doff := op.Offset(image.Pt(gtx.Dp(8), curY+divH/2)).Push(gtx.Ops)
			drawHLine(gtx.Ops, menuW-gtx.Dp(16), 1, config.WithAlpha(th.Border, 180))
			doff.Pop()
			curY += divH
			continue
		}
		idx := btnIdx
		clk := a.appMenuItemClick(idx)
		btnIdx++
		if clk.Clicked(gtx) {
			a.appMenuOpen = false
			ent.Run()
		}

		roff := op.Offset(image.Pt(0, curY)).Push(gtx.Ops)
		rgtx := gtx
		rgtx.Constraints = layout.Exact(image.Pt(menuW, rowH))
		clk.Layout(rgtx, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(ent.Label).Add(gtx.Ops)
			focused := idx == a.appMenuIdx
			if focused {
				fillRRect(gtx.Ops, image.Rect(gtx.Dp(4), 0, menuW-gtx.Dp(4), rowH), gtx.Dp(4), th.BgSelected)
			} else if clk.Hovered() {
				fillRRect(gtx.Ops, image.Rect(gtx.Dp(4), 0, menuW-gtx.Dp(4), rowH), gtx.Dp(4), th.BgHover)
			}
			layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Normal, font.Regular), unit.Sp(12), th.Fg, ent.Label)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if ent.Shortcut == "" {
							return layout.Dimensions{}
						}
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), th.FgMuted, ent.Shortcut)
					}),
				)
			})
			return layout.Dimensions{Size: image.Pt(menuW, rowH)}
		})
		roff.Pop()
		curY += rowH
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (a *App) themeItemClick(i int) *widget.Clickable {
	for len(a.themeMenuClicks) <= i {
		a.themeMenuClicks = append(a.themeMenuClicks, new(widget.Clickable))
	}
	return a.themeMenuClicks[i]
}

func (a *App) appMenuItemClick(i int) *widget.Clickable {
	for len(a.appMenuClicks) <= i {
		a.appMenuClicks = append(a.appMenuClicks, new(widget.Clickable))
	}
	return a.appMenuClicks[i]
}
