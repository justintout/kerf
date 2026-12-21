package ui

import (
	"image"
	"math"
	"sync/atomic"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/justintout/kerf/internal/config"
)

// tabHitBox holds a visible tab's window-space rectangle measured during layoutTopBar.
type tabHitBox struct {
	Index     int
	Rect      image.Rectangle
	CloseRect image.Rectangle
}

// externalDropHover stores the live drop-indicator state when another window is dragging a tab over this window.
type externalDropHover struct {
	active    atomic.Bool
	localX    float32
	localY    float32
	title     string
	insertIdx int
	barX      int
}

// tabDragState tracks pointer-driven tab reordering, cross-window transfers, and tear-off into new windows.
type tabDragState struct {
	tag int

	pending     bool
	active      bool
	pointerID   pointer.ID
	docID       string
	origIdx     int
	currentIdx  int
	tabW        int
	tabH        int
	pressPos    f32.Point
	curPos      f32.Point
	grabOffsetX float32
	grabOffsetY float32

	// Cross-window / tear-off status updated each drag frame.
	target     dropTarget
	willDetach bool
	screenPos  screenPoint
	hasScreen  bool
}

func (d *tabDragState) reset() {
	d.pending = false
	d.active = false
	d.docID = ""
	d.origIdx = -1
	d.currentIdx = -1
	d.target = dropTarget{}
	d.willDetach = false
	d.hasScreen = false
}

func (a *App) isDraggingTab() bool {
	return a.tabDrag.active
}

func (a *App) hasExternalDropHover() bool {
	return a.extDrop.active.Load()
}

func (a *App) setExternalDropHover(localX, localY float32, title string) {
	a.extDrop.active.Store(true)
	a.extDrop.localX = localX
	a.extDrop.localY = localY
	a.extDrop.title = title
	a.extDrop.insertIdx = a.dropInsertIndex(localX, localY)
	a.extDrop.barX = a.dropIndicatorX(a.extDrop.insertIdx)
}

func (a *App) clearExternalDropHover() {
	a.extDrop.active.Store(false)
	a.extDrop.title = ""
}

// dropInsertIndex computes the tab insertion index for a window-local pointer coordinate.
func (a *App) dropInsertIndex(localX, localY float32) int {
	if len(a.ws.Tabs) == 0 {
		return 0
	}
	// If hovering over the document body below the tab strip, append cleanly at the end.
	if a.tabStripRect.Dy() > 0 && int(localY) > a.tabStripRect.Max.Y+40 {
		return len(a.ws.Tabs)
	}
	for _, box := range a.tabHitBoxes {
		mid := float32(box.Rect.Min.X+box.Rect.Max.X) * 0.5
		if localX < mid {
			return box.Index
		}
	}
	return len(a.ws.Tabs)
}

// dropIndicatorX returns the window-local X coordinate for the vertical insertion bar at insertIdx.
func (a *App) dropIndicatorX(insertIdx int) int {
	if len(a.tabHitBoxes) == 0 {
		return a.tabStripRect.Min.X
	}
	for _, box := range a.tabHitBoxes {
		if box.Index == insertIdx {
			return max(a.tabStripRect.Min.X, box.Rect.Min.X)
		}
	}
	last := a.tabHitBoxes[len(a.tabHitBoxes)-1]
	return min(a.tabStripRect.Max.X-2, last.Rect.Max.X)
}

// handleTabDrag processes root-coordinate pointer events for tab dragging.
func (a *App) handleTabDrag(gtx layout.Context) {
	if a.chrome == config.ChromeZen {
		if a.tabDrag.pending || a.tabDrag.active {
			a.cancelTabDrag()
		}
		return
	}

	d := &a.tabDrag
	threshold := float32(gtx.Dp(5))
	dragMoved := false

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &d.tag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}

		switch pe.Kind {
		case pointer.Press:
			if !pe.Buttons.Contain(pointer.ButtonPrimary) {
				continue
			}
			// Ignore presses while a modal/popover is covering the top bar.
			if a.paletteOpen || a.helpOpen || a.appMenuOpen || a.themeMenuOpen {
				continue
			}
			pt := image.Pt(int(pe.Position.X), int(pe.Position.Y))
			if !pt.In(a.tabStripRect) {
				continue
			}
			hit, found := a.hitTestTab(pt)
			if !found || hit.Index < 0 || hit.Index >= len(a.ws.Tabs) {
				continue
			}
			// Never hijack clicks on the tab's close '×' button.
			if !hit.CloseRect.Empty() && pt.In(hit.CloseRect) {
				continue
			}
			d.reset()
			d.pending = true
			d.pointerID = pe.PointerID
			d.docID = a.ws.Tabs[hit.Index].ID
			d.origIdx = hit.Index
			d.currentIdx = hit.Index
			d.tabW = hit.Rect.Dx()
			d.tabH = hit.Rect.Dy()
			d.pressPos = pe.Position
			d.curPos = pe.Position
			d.grabOffsetX = pe.Position.X - float32(hit.Rect.Min.X)
			d.grabOffsetY = pe.Position.Y - float32(hit.Rect.Min.Y)

		case pointer.Drag:
			if (!d.pending && !d.active) || pe.PointerID != d.pointerID {
				continue
			}
			d.curPos = pe.Position
			if d.pending && !d.active {
				dx := pe.Position.X - d.pressPos.X
				dy := pe.Position.Y - d.pressPos.Y
				if float32(math.Hypot(float64(dx), float64(dy))) < threshold {
					continue
				}
				// Re-verify tab index in case Tabs mutated between press and drag.
				idx := a.findTabIndexByID(d.docID)
				if idx < 0 {
					d.reset()
					continue
				}
				d.active = true
				d.pending = false
				d.currentIdx = idx
				a.selectTab(idx)
				// Grab the pointer so tabList scroll and widget.Clickable cancel cleanly.
				gtx.Execute(pointer.GrabCmd{Tag: &d.tag, ID: d.pointerID})
				if a.mgr != nil {
					a.mgr.refreshRemotePeersAsync(true)
				}
			}
			if d.active {
				dragMoved = true
			}

		case pointer.Release:
			if pe.PointerID != d.pointerID {
				continue
			}
			if d.active {
				d.curPos = pe.Position
				a.updateActiveTabDrag(gtx)
				a.finishTabDrag()
				dragMoved = false
			} else {
				d.reset()
			}

		case pointer.Cancel:
			if d.pending || d.active {
				a.cancelTabDrag()
				dragMoved = false
			}
		}
	}

	if dragMoved && d.active {
		a.updateActiveTabDrag(gtx)
	}

	if d.active {
		pointer.CursorGrabbing.Add(gtx.Ops)
	}
}

func (a *App) hitTestTab(pt image.Point) (tabHitBox, bool) {
	for _, box := range a.tabHitBoxes {
		if pt.In(box.Rect) {
			return box, true
		}
	}
	return tabHitBox{}, false
}

func (a *App) findTabIndexByID(id string) int {
	for i, tab := range a.ws.Tabs {
		if tab.ID == id {
			return i
		}
	}
	return -1
}

// updateActiveTabDrag resolves cross-window targets, vertical tear-off, and live in-window reordering.
func (a *App) updateActiveTabDrag(gtx layout.Context) {
	d := &a.tabDrag
	idx := a.findTabIndexByID(d.docID)
	if idx < 0 {
		a.cancelTabDrag()
		return
	}
	d.currentIdx = idx
	title := a.ws.Tabs[idx].DisplayName()

	// Refresh live screen coordinates and peer windows.
	sx, sy, topOSWinID, hasScreen := a.queryDragScreenCursor(d.curPos)
	d.hasScreen = hasScreen
	if hasScreen {
		d.screenPos = screenPoint{X: sx, Y: sy}
	}

	var target dropTarget
	if a.mgr != nil && hasScreen {
		a.mgr.refreshRemotePeersAsync(false)
		target = a.mgr.resolveDropTarget(a, sx, sy, topOSWinID)
	}

	d.target = target
	d.willDetach = false

	// 1. Hovering another kerf window (in-process or cross-process).
	if target.Kind == dropTargetLocalWindow || target.Kind == dropTargetPeerWindow {
		if a.mgr != nil {
			a.mgr.updateExternalHover(a, target, title)
		}
		return
	}

	if a.mgr != nil {
		a.mgr.clearAllExternalHover(a)
	}

	// 2. Outside source window OR dragged well below the tab bar (supports tear-off in maximized windows and Wayland).
	detachY := float32(a.tabStripRect.Max.Y + gtx.Dp(84))
	outOfStripVertically := d.curPos.Y >= detachY || d.curPos.Y < -float32(gtx.Dp(36))
	outOfWindowHoriz := d.curPos.X < -float32(gtx.Dp(24)) || d.curPos.X > float32(gtx.Constraints.Max.X+gtx.Dp(24))

	if len(a.ws.Tabs) > 1 && a.mgr != nil && (target.Kind == dropTargetOutside || outOfStripVertically || outOfWindowHoriz) {
		d.willDetach = true
		return
	}

	// 3. Reorder live within the current window's tab strip.
	a.reorderDraggedTabInPlace(gtx)
}

func (a *App) reorderDraggedTabInPlace(gtx layout.Context) {
	d := &a.tabDrag
	if len(a.ws.Tabs) <= 1 || len(a.tabHitBoxes) == 0 {
		return
	}

	// Auto-scroll overflowing tab strip when dragging near left/right edges.
	edgeMargin := gtx.Dp(24)
	scrollStep := gtx.Dp(8)
	if int(d.curPos.X) < a.tabStripRect.Min.X+edgeMargin && (a.tabList.Position.First > 0 || a.tabList.Position.Offset > 0) {
		a.tabList.Position.Offset -= scrollStep
		gtx.Execute(op.InvalidateCmd{})
	} else if int(d.curPos.X) > a.tabStripRect.Max.X-edgeMargin && a.tabList.Position.BeforeEnd {
		a.tabList.Position.Offset += scrollStep
		gtx.Execute(op.InvalidateCmd{})
	}

	// Use the dragged pill's visual center so wide and narrow tabs swap symmetrically without oscillation.
	pillLeft := d.curPos.X - d.grabOffsetX
	pillCenter := pillLeft + float32(d.tabW)*0.5

	targetIdx := d.currentIdx
	for _, box := range a.tabHitBoxes {
		if box.Index == d.currentIdx {
			continue
		}
		mid := float32(box.Rect.Min.X+box.Rect.Max.X) * 0.5
		if box.Index > d.currentIdx && pillCenter > mid {
			targetIdx = box.Index
		} else if box.Index < d.currentIdx && pillCenter < mid {
			targetIdx = box.Index
			break
		}
	}

	if targetIdx != d.currentIdx {
		if a.ws.MoveTab(d.currentIdx, targetIdx) {
			d.currentIdx = targetIdx
		}
	}
}

func (a *App) finishTabDrag() {
	d := &a.tabDrag
	idx := a.findTabIndexByID(d.docID)
	target := d.target
	willDetach := d.willDetach
	hasScreen := d.hasScreen
	dropPos := d.screenPos
	grabOffX := d.grabOffsetX
	grabOffY := d.grabOffsetY

	if a.mgr != nil {
		a.mgr.clearAllExternalHover(a)
	}
	d.reset()

	if idx < 0 || idx >= len(a.ws.Tabs) || a.mgr == nil {
		return
	}

	switch target.Kind {
	case dropTargetLocalWindow:
		a.mgr.transferTabToLocalWindow(a, target.LocalApp, idx, float32(target.LocalX), float32(target.LocalY))
		return
	case dropTargetPeerWindow:
		if !a.mgr.transferTabToPeerWindow(a, target, idx) {
			a.notify("Could not move tab to target window")
		}
		return
	}

	if willDetach && len(a.ws.Tabs) > 1 {
		var pos *screenPoint
		if hasScreen {
			sc := a.getCachedBounds().Scale
			if sc <= 0 {
				sc = 1
			}
			pos = &screenPoint{
				X: dropPos.X - float64(grabOffX)/sc,
				Y: dropPos.Y - float64(grabOffY)/sc,
			}
		}
		a.mgr.detachTabToNewWindow(a, idx, pos)
	}
}

func (a *App) cancelTabDrag() {
	d := &a.tabDrag
	if d.active {
		if idx := a.findTabIndexByID(d.docID); idx >= 0 && d.origIdx >= 0 && idx != d.origIdx {
			a.ws.MoveTab(idx, d.origIdx)
		}
	}
	if a.mgr != nil {
		a.mgr.clearAllExternalHover(a)
	}
	d.reset()
}

// queryDragScreenCursor updates live window bounds and returns cursor coordinates in OS screen space.
func (a *App) queryDragScreenCursor(localPos f32.Point) (sx, sy float64, topOSWinID uint64, ok bool) {
	a.geoMu.RLock()
	h := a.nativeHandle
	a.geoMu.RUnlock()

	if h.valid {
		var apps []*App
		if platformQuerySiblingBoundsOnMain && a.mgr != nil {
			apps = a.mgr.snapshotApps()
		} else {
			apps = []*App{a}
		}
		// Run once on the window/main thread to read live bounds for all in-process windows + cursor.
		a.window.Run(func() {
			for _, w := range apps {
				w.geoMu.RLock()
				wh := w.nativeHandle
				w.geoMu.RUnlock()
				if !wh.valid {
					continue
				}
				if b := platformQueryWindowBounds(wh); b.Valid {
					w.setCachedBounds(b)
				}
			}
			sx, sy, topOSWinID, ok = platformQueryCursor()
		})
		if ok {
			return sx, sy, topOSWinID, true
		}
	}

	// Headless tests or backends without live cursor query can still provide cachedBounds.
	b := a.getCachedBounds()
	if b.Valid {
		sx, sy = b.localToScreen(float64(localPos.X), float64(localPos.Y))
		return sx, sy, 0, true
	}
	return 0, 0, 0, false
}

// layoutTabDragOverlay paints the floating dragged tab pill and/or the external drop insertion bar.
func (a *App) layoutTabDragOverlay(gtx layout.Context) {
	th := a.theme

	// 1. Incoming drop preview when another window is dragging a tab over this window.
	if a.hasExternalDropHover() {
		if a.chrome == config.ChromeZen {
			fillRect(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, max(2, gtx.Dp(3))), th.Accent)
		} else {
			barTop := gtx.Dp(4)
			barBot := max(barTop+gtx.Dp(20), a.tabStripRect.Max.Y-gtx.Dp(2))
			barW := max(2, gtx.Dp(2))
			bx := a.extDrop.barX
			if bx < a.tabStripRect.Min.X {
				bx = a.tabStripRect.Min.X
			}
			if a.tabStripRect.Max.X > 0 && bx > a.tabStripRect.Max.X-barW {
				bx = a.tabStripRect.Max.X - barW
			}

			// Subtle accent wash across tab strip + crisp vertical insertion bar.
			if !a.tabStripRect.Empty() {
				fillRect(gtx.Ops, a.tabStripRect, config.WithAlpha(th.Accent, 18))
			}
			fillRRect(gtx.Ops, image.Rect(bx, barTop, bx+barW, barBot), barW/2, th.Accent)
			drawCircle(gtx.Ops, f32.Pt(float32(bx)+float32(barW)/2, float32(barTop)), float32(gtx.Dp(3)), th.Accent, config.WithAlpha(th.Bg, 0), 0)
		}
	}

	// 2. Floating lifted tab pill while dragging a tab from this window.
	d := &a.tabDrag
	if !d.active {
		return
	}
	idx := a.findTabIndexByID(d.docID)
	if idx < 0 || idx >= len(a.ws.Tabs) {
		return
	}
	// Hide local floating pill once cursor is targeting a different kerf window (that window shows the drop bar).
	if d.target.Kind == dropTargetLocalWindow || d.target.Kind == dropTargetPeerWindow {
		return
	}

	tab := a.ws.Tabs[idx]
	tabH := d.tabH
	if tabH <= 0 {
		tabH = gtx.Dp(34)
	}
	tabW := d.tabW
	if tabW <= 0 {
		tabW = gtx.Dp(120)
	}

	x := int(d.curPos.X - d.grabOffsetX)
	y := gtx.Dp(6)
	if d.willDetach {
		y = int(d.curPos.Y - d.grabOffsetY)
	} else {
		minX := a.tabStripRect.Min.X
		maxX := max(minX, a.tabStripRect.Max.X-tabW)
		x = max(minX, min(maxX, x))
	}

	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer off.Pop()

	rad := gtx.Dp(7)
	// Subtle elevation shadow
	shadowR := image.Rect(gtx.Dp(1), gtx.Dp(3), tabW+gtx.Dp(1), tabH+gtx.Dp(3))
	fillRRect(gtx.Ops, shadowR, rad, config.WithAlpha(th.Bg, 140))

	pillR := image.Rect(0, 0, tabW, tabH)
	fillRRect(gtx.Ops, pillR, rad, th.Bg)
	borderCol := th.Border
	if d.willDetach {
		borderCol = th.Accent
	}
	strokeRRect(gtx.Ops, pillR, rad, 1.2, borderCol)
	fillRect(gtx.Ops, image.Rect(gtx.Dp(8), 0, max(gtx.Dp(9), tabW-gtx.Dp(8)), gtx.Dp(2)), th.Accent)

	// Tab title inside floating pill
	lgtx := gtx
	lgtx.Constraints = layout.Exact(image.Pt(tabW, tabH))
	layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(lgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.SemiBold, font.Regular), unit.Sp(12), th.FgHeading, tab.DisplayName())
		})
	})

	// Compact tear-off hint badge when releasing will open a new window.
	if d.willDetach {
		badgeOff := op.Offset(image.Pt(0, tabH+gtx.Dp(4))).Push(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		bgtx.Constraints.Max = image.Pt(gtx.Dp(140), gtx.Dp(24))
		m := op.Record(bgtx.Ops)
		bd := layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2), Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Medium, font.Regular), unit.Sp(10), th.AccentFg, "+ New window")
		})
		call := m.Stop()
		fillRRect(bgtx.Ops, image.Rect(0, 0, bd.Size.X, bd.Size.Y), gtx.Dp(4), th.Accent)
		call.Add(bgtx.Ops)
		badgeOff.Pop()
	}
}

// registerTabDragInput registers the root-coordinate pass-through pointer area for tab dragging.
func (a *App) registerTabDragInput(gtx layout.Context, fullWin image.Rectangle) {
	if a.chrome == config.ChromeZen {
		return
	}
	area := clip.Rect(fullWin).Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.tabDrag.tag)
	pass.Pop()
	area.Pop()
}

// paintDraggedTabSlot renders the recessed landing placeholder for the tab currently being dragged in-window.
func (a *App) paintDraggedTabSlot(gtx layout.Context, w, h int) {
	th := a.theme
	rad := gtx.Dp(6)
	r := image.Rect(0, gtx.Dp(2), w, h-1)
	rr := clip.RRect{Rect: r, NW: rad, NE: rad}
	paint.FillShape(gtx.Ops, config.WithAlpha(th.Accent, 24), rr.Op(gtx.Ops))
	strokeRRect(gtx.Ops, r, rad, 1, config.WithAlpha(th.Accent, 95))
}
