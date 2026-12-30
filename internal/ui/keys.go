package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/platform"
)

func (a *App) handleKeys(gtx layout.Context) {
	// When a text editor (Command Palette, Search bar, or inline Review comment editor)
	// is active, only intercept Escape (and Up/Down for Palette) so typing letters and
	// pressing Enter are delivered cleanly to the focused widget.Editor!
	if a.review != nil && a.review.editingBlock >= 0 {
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				a.review.editingBlock = -1
			}
		}
		return
	}
	if a.urlModalOpen {
		for {
			ev, ok := gtx.Event(
				key.Filter{Name: key.NameEscape},
				key.Filter{Name: "L", Required: key.ModShortcut},
			)
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			if ke.Name == key.NameEscape || ke.Name == "L" {
				a.closeURLModal()
			}
		}
		return
	}
	if a.updateModalOpen() {
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				a.closeUpdateModal()
			}
		}
		return
	}
	if a.paletteOpen {
		for {
			ev, ok := gtx.Event(
				key.Filter{Name: key.NameEscape},
				key.Filter{Name: key.NameUpArrow},
				key.Filter{Name: key.NameDownArrow},
				key.Filter{Name: "K", Required: key.ModShortcut},
				key.Filter{Name: "P", Required: key.ModShortcut},
			)
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			switch ke.Name {
			case key.NameEscape, "K", "P":
				a.closePalette()
			case key.NameUpArrow:
				if a.paletteIdx > 0 {
					a.paletteIdx--
				}
			case key.NameDownArrow:
				items := a.buildPaletteItems(a.paletteInput.Text())
				if a.paletteIdx+1 < len(items) {
					a.paletteIdx++
				}
			}
		}
		return
	}
	if a.searchOpen {
		for {
			ev, ok := gtx.Event(
				key.Filter{Name: key.NameEscape},
				key.Filter{Name: "K", Required: key.ModShortcut},
			)
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			if ke.Name == key.NameEscape {
				a.closeSearch()
			} else if ke.Modifiers.Contain(key.ModShortcut) && ke.Name == "K" {
				a.openPalette()
			}
		}
		return
	}
	// When the raw Markdown editor is focused (in Raw or Split view), only intercept
	// Escape and non-editing app shortcuts so typing, Enter, arrows, and Cmd/Ctrl+A/C/V/X/Z
	// flow straight into widget.Editor without interference.
	if !a.helpOpen && !a.themeMenuOpen && !a.appMenuOpen && !a.urlModalOpen && !a.updateModalOpen() && (a.mode == config.ModeRaw || a.mode == config.ModeSplit) && gtx.Focused(&a.rawEditor) {
		for {
			ev, ok := gtx.Event(
				key.Filter{Name: key.NameEscape},
				key.Filter{Name: "S", Required: key.ModShortcut, Optional: key.ModShift},
				key.Filter{Name: "O", Required: key.ModShortcut, Optional: key.ModShift},
				key.Filter{Name: "L", Required: key.ModShortcut},
				key.Filter{Name: "N", Required: key.ModShortcut},
				key.Filter{Name: ",", Required: key.ModShortcut},
				key.Filter{Name: "K", Required: key.ModShortcut},
				key.Filter{Name: "P", Required: key.ModShortcut},
				key.Filter{Name: "F", Required: key.ModShortcut},
				key.Filter{Name: "W", Required: key.ModShortcut},
				key.Filter{Name: "R", Required: key.ModShortcut},
				key.Filter{Name: "B", Required: key.ModShortcut},
				key.Filter{Name: "1", Required: key.ModShortcut},
				key.Filter{Name: "2", Required: key.ModShortcut},
				key.Filter{Name: "3", Required: key.ModShortcut},
				key.Filter{Name: "[", Required: key.ModShortcut | key.ModShift},
				key.Filter{Name: "]", Required: key.ModShortcut | key.ModShift},
				key.Filter{Name: key.NameTab, Required: key.ModCtrl, Optional: key.ModShift},
			)
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			if ke.Name == key.NameEscape {
				gtx.Execute(key.FocusCmd{Tag: &a.rootKeyTag})
				continue
			}
			if ke.Name == key.NameTab && ke.Modifiers.Contain(key.ModCtrl) {
				if ke.Modifiers.Contain(key.ModShift) {
					a.cycleTab(-1)
				} else {
					a.cycleTab(1)
				}
				continue
			}
			if ke.Modifiers.Contain(key.ModShortcut) {
				a.handleShortcutKey(ke)
			}
		}
		return
	}

	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: key.NameReturn},
			key.Filter{Name: key.NameEnter},
			key.Filter{Name: "C", Required: key.ModShortcut},
			key.Filter{Name: "A", Required: key.ModShortcut},
			key.Filter{Name: "K", Required: key.ModShortcut},
			key.Filter{Name: "P", Required: key.ModShortcut},
			key.Filter{Name: "F", Required: key.ModShortcut},
			key.Filter{Name: "O", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "L", Required: key.ModShortcut},
			key.Filter{Name: "N", Required: key.ModShortcut},
			key.Filter{Name: "S", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: ",", Required: key.ModShortcut},
			key.Filter{Name: "W", Required: key.ModShortcut},
			key.Filter{Name: "R", Required: key.ModShortcut},
			key.Filter{Name: "B", Required: key.ModShortcut},
			key.Filter{Name: "1", Required: key.ModShortcut},
			key.Filter{Name: "2", Required: key.ModShortcut},
			key.Filter{Name: "3", Required: key.ModShortcut},
			key.Filter{Name: "[", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: "]", Required: key.ModShortcut | key.ModShift},
			key.Filter{Name: key.NameTab, Required: key.ModCtrl, Optional: key.ModShift},
			key.Filter{Name: "+", Required: key.ModShortcut},
			key.Filter{Name: "=", Required: key.ModShortcut},
			key.Filter{Name: "-", Required: key.ModShortcut},
			key.Filter{Name: "0", Required: key.ModShortcut},
			key.Filter{Name: key.NameUpArrow, Optional: key.ModShift},
			key.Filter{Name: key.NameDownArrow, Optional: key.ModShift},
			key.Filter{Name: key.NamePageUp},
			key.Filter{Name: key.NamePageDown},
			key.Filter{Name: key.NameHome},
			key.Filter{Name: key.NameEnd},
			key.Filter{Name: "/", Optional: key.ModShift},
			key.Filter{Name: "?", Optional: key.ModShift},
			key.Filter{Name: "J"},
			key.Filter{Name: "K"},
			key.Filter{Name: "G", Optional: key.ModShift},
			key.Filter{Name: "D"},
			key.Filter{Name: "U"},
			key.Filter{Name: "R", Optional: key.ModShift},
			key.Filter{Name: "F"},
			key.Filter{Name: "O"},
			key.Filter{Name: "T"},
			key.Filter{Name: "Z"},
			key.Filter{Name: "L", Optional: key.ModShift},
			key.Filter{Name: "N", Optional: key.ModShift},
			key.Filter{Name: "Q"},
			key.Filter{Name: "1"},
			key.Filter{Name: "2"},
			key.Filter{Name: "3"},
			key.Filter{Name: "+"},
			key.Filter{Name: "="},
			key.Filter{Name: "-"},
			key.Filter{Name: "0"},
		)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}

		// 0. Active inline review comment editor: Escape cancels cleanly, don't hijack typing.
		if a.review != nil && a.review.editingBlock >= 0 {
			if ke.Name == key.NameEscape {
				a.review.editingBlock = -1
			}
			continue
		}

		// 0b. Keyboard shortcuts help modal
		if a.helpOpen {
			switch ke.Name {
			case key.NameEscape, "?", "Q":
				a.closeHelpModal()
			case "/":
				if ke.Modifiers.Contain(key.ModShift) {
					a.closeHelpModal()
				}
			case key.NameDownArrow, "J":
				a.helpList.Position.First = min(len(buildShortcutRows())-1, a.helpList.Position.First+1)
			case key.NameUpArrow, "K":
				a.helpList.Position.First = max(0, a.helpList.Position.First-1)
			case key.NamePageDown, "D":
				a.helpList.Position.First = min(len(buildShortcutRows())-1, a.helpList.Position.First+6)
			case key.NamePageUp, "U":
				a.helpList.Position.First = max(0, a.helpList.Position.First-6)
			}
			continue
		}

		// 1. Theme picker popover navigation
		if a.themeMenuOpen {
			switch ke.Name {
			case key.NameEscape:
				a.themeMenuOpen = false
			case key.NameUpArrow, "K":
				if a.themeMenuIdx > 0 {
					a.themeMenuIdx--
				}
			case key.NameDownArrow, "J":
				if a.themeMenuIdx+1 < len(config.BuiltinThemeNames) {
					a.themeMenuIdx++
				}
			case key.NameReturn, key.NameEnter:
				if a.themeMenuIdx >= 0 && a.themeMenuIdx < len(config.BuiltinThemeNames) {
					a.setTheme(config.BuiltinThemeNames[a.themeMenuIdx])
				}
				a.themeMenuOpen = false
			}
			continue
		}

		// 2. App menu popover keyboard navigation & dismiss
		if a.appMenuOpen {
			actions := a.appMenuActions()
			switch ke.Name {
			case key.NameEscape:
				a.appMenuOpen = false
			case key.NameUpArrow, "K":
				if a.appMenuIdx > 0 {
					a.appMenuIdx--
				}
			case key.NameDownArrow, "J":
				if a.appMenuIdx+1 < len(actions) {
					a.appMenuIdx++
				}
			case key.NameReturn, key.NameEnter:
				if a.appMenuIdx >= 0 && a.appMenuIdx < len(actions) {
					act := actions[a.appMenuIdx]
					a.appMenuOpen = false
					act.Run()
				}
			}
			continue
		}

		// 3. Command palette navigation
		if a.urlModalOpen {
		for {
			ev, ok := gtx.Event(
				key.Filter{Name: key.NameEscape},
				key.Filter{Name: "L", Required: key.ModShortcut},
			)
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			if ke.Name == key.NameEscape || ke.Name == "L" {
				a.closeURLModal()
			}
		}
		return
	}
	if a.updateModalOpen() {
		for {
			ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				a.closeUpdateModal()
			}
		}
		return
	}
	if a.paletteOpen {
			switch ke.Name {
			case key.NameEscape:
				a.closePalette()
			case key.NameUpArrow:
				if a.paletteIdx > 0 {
					a.paletteIdx--
				}
			case key.NameDownArrow:
				items := a.buildPaletteItems(a.paletteInput.Text())
				if a.paletteIdx+1 < len(items) {
					a.paletteIdx++
				}
			}
			continue
		}

		// 4. Search overlay
		if a.searchOpen {
			if ke.Name == key.NameEscape {
				a.closeSearch()
				continue
			}
			if ke.Modifiers.Contain(key.ModShortcut) && ke.Name == "K" {
				a.openPalette()
				continue
			}
			continue
		}

		// 4b. Ctrl+Tab / Ctrl+Shift+Tab cycles open tabs regardless of OS
		if ke.Name == key.NameTab && ke.Modifiers.Contain(key.ModCtrl) {
			if ke.Modifiers.Contain(key.ModShift) {
				a.cycleTab(-1)
			} else {
				a.cycleTab(1)
			}
			continue
		}

		// 5. Primary OS shortcuts (Ctrl on Linux/Win, Cmd on macOS)
		if ke.Modifiers.Contain(key.ModShortcut) {
			if ke.Name == "C" {
				a.docSel.Copy(gtx, a.ws.ActiveDoc())
				continue
			}
			if ke.Name == "A" && a.mode == config.ModeStyled {
				a.docSel.SelectAll(a.ws.ActiveDoc())
				continue
			}
			a.handleShortcutKey(ke)
			continue
		}

		// 6. Single-key utilitarian / Vim navigation
		switch ke.Name {
		case key.NameEscape:
			if a.isDraggingTab() {
				a.cancelTabDrag()
			} else if a.docSel.HasSelection() {
				a.docSel.Clear()
				gtx.Execute(key.FocusCmd{Tag: &a.rootKeyTag})
			} else if a.cfg.Behavior.QuitOnEsc {
				a.shouldClose = true
			}
		case "?":
			a.toggleHelpModal()
		case "/":
			if ke.Modifiers.Contain(key.ModShift) {
				a.toggleHelpModal()
			} else {
				a.openSearch()
			}
		case "1":
			a.mode = config.ModeStyled
		case "2":
			a.mode = config.ModeRaw
		case "3":
			a.mode = config.ModeSplit
		case "R":
			if ke.Modifiers.Contain(key.ModShift) {
				a.reloadActiveDoc()
			} else {
				a.cycleMode()
			}
		case "F":
			a.showFiles = !a.showFiles
		case "O":
			a.showOutline = !a.showOutline
		case "T":
			a.openThemeMenu()
		case "Z":
			a.cycleChrome()
		case "L":
			if ke.Modifiers.Contain(key.ModShift) {
				a.follow = !a.follow
				if a.follow {
					a.scrollToBottom()
					a.notify("Follow ON")
				} else {
					a.notify("Follow OFF")
				}
			}
		case "+", "=":
			a.adjustFontSize(1.5)
		case "-":
			a.adjustFontSize(-1.5)
		case "0":
			a.resetFontSize()
		case "N":
			if len(a.searchMatches) > 0 {
				if ke.Modifiers.Contain(key.ModShift) {
					a.stepSearch(-1)
				} else {
					a.stepSearch(1)
				}
			}
		case "Q":
			if a.cfg.Behavior.QuitOnEsc || a.cfg.Behavior.VimKeys {
				a.shouldClose = true
			}
		case key.NameDownArrow:
			a.scrollBlocks(1)
		case key.NameUpArrow:
			a.scrollBlocks(-1)
		case key.NamePageDown:
			a.scrollBlocks(6)
		case key.NamePageUp:
			a.scrollBlocks(-6)
		case key.NameHome:
			a.styledList.Position.First = 0
			a.styledList.Position.Offset = 0
		case key.NameEnd:
			if d := a.ws.ActiveDoc(); d != nil && len(d.Blocks) > 0 {
				a.styledList.Position.First = len(d.Blocks) - 1
				a.styledList.Position.Offset = 0
			}
		case "J":
			if a.cfg.Behavior.VimKeys {
				a.scrollBlocks(1)
			}
		case "K":
			if a.cfg.Behavior.VimKeys {
				a.scrollBlocks(-1)
			}
		case "D":
			if a.cfg.Behavior.VimKeys {
				a.scrollBlocks(5)
			}
		case "U":
			if a.cfg.Behavior.VimKeys {
				a.scrollBlocks(-5)
			}
		case "G":
			if a.cfg.Behavior.VimKeys {
				if ke.Modifiers.Contain(key.ModShift) {
					if d := a.ws.ActiveDoc(); d != nil && len(d.Blocks) > 0 {
						a.styledList.Position.First = len(d.Blocks) - 1
						a.styledList.Position.Offset = 0
					}
				} else {
					a.styledList.Position.First = 0
					a.styledList.Position.Offset = 0
				}
			}
		}
	}
}

func (a *App) handleShortcutKey(ke key.Event) {
	a.closePopovers()
	switch ke.Name {
	case "S":
		if ke.Modifiers.Contain(key.ModShift) {
			a.dispatchAction(platform.MenuEvent{Action: platform.ActionSaveAs})
		} else {
			a.dispatchAction(platform.MenuEvent{Action: platform.ActionSave})
		}
	case "O":
		if ke.Modifiers.Contain(key.ModShift) {
			a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenFolder})
		} else {
			a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenFiles})
		}
	case "L":
		a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenURL})
	case "N":
		a.dispatchAction(platform.MenuEvent{Action: platform.ActionNewWindow})
	case ",":
		a.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenConfig})
	case "K", "P":
		a.openPalette()
	case "F":
		a.openSearch()
	case "W":
		a.dispatchAction(platform.MenuEvent{Action: platform.ActionCloseTab})
	case "R":
		a.reloadActiveDoc()
	case "B":
		a.showFiles = !a.showFiles
	case "1":
		a.mode = config.ModeStyled
	case "2":
		a.mode = config.ModeRaw
	case "3":
		a.mode = config.ModeSplit
	case "[":
		if ke.Modifiers.Contain(key.ModShift) {
			a.cycleTab(-1)
		}
	case "]":
		if ke.Modifiers.Contain(key.ModShift) {
			a.cycleTab(1)
		}
	case "+", "=":
		a.adjustFontSize(1.5)
	case "-":
		a.adjustFontSize(-1.5)
	case "0":
		a.resetFontSize()
	}
}
