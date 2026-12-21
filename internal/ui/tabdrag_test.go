package ui

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/ipc"
)

func (h *uiHarness) dragPointer(from, to f32.Point, steps, wDp, hDp int) {
	h.router.Queue(pointer.Event{
		Kind:     pointer.Press,
		Source:   pointer.Mouse,
		Buttons:  pointer.ButtonPrimary,
		Position: from,
	})
	h.frame(wDp, hDp, 1)

	for i := 1; i <= steps; i++ {
		t := float32(i) / float32(steps)
		pos := f32.Pt(from.X+(to.X-from.X)*t, from.Y+(to.Y-from.Y)*t)
		h.router.Queue(pointer.Event{
			Kind:     pointer.Move,
			Source:   pointer.Mouse,
			Buttons:  pointer.ButtonPrimary,
			Position: pos,
		})
		h.frame(wDp, hDp, 1)
	}

	h.router.Queue(pointer.Event{
		Kind:     pointer.Release,
		Source:   pointer.Mouse,
		Buttons:  0,
		Position: to,
	})
	h.frame(wDp, hDp, 1)
	h.frame(wDp, hDp, 1)
}

func tabCenter(t *testing.T, a *App, idx int) f32.Point {
	t.Helper()
	for _, box := range a.tabHitBoxes {
		if box.Index == idx {
			// Aim left of the close button so we never hit '×'.
			x := float32(box.Rect.Min.X) + float32(box.Rect.Dx())*0.35
			y := float32(box.Rect.Min.Y+box.Rect.Max.Y) * 0.5
			return f32.Pt(x, y)
		}
	}
	t.Fatalf("tab %d not found in tabHitBoxes (%+v)", idx, a.tabHitBoxes)
	return f32.Point{}
}

func TestSameWindowTabDragReorderAndCancel(t *testing.T) {
	ws := doc.NewWorkspace()
	ws.OpenVirtual("a", "alpha.md", []byte("# Alpha"))
	ws.OpenVirtual("b", "beta.md", []byte("# Beta"))
	ws.OpenVirtual("c", "gamma.md", []byte("# Gamma"))
	ws.Active = 0

	h := newTestHarness(ws, LaunchOptions{})
	h.frame(1020, 760, 1)

	if len(h.app.tabHitBoxes) != 3 {
		t.Fatalf("expected 3 tab hit boxes, got %d", len(h.app.tabHitBoxes))
	}

	// 1. Clicking tab 1 without dragging selects tab 1 without reordering.
	p1 := tabCenter(t, h.app, 1)
	h.click(p1.X, p1.Y, 1020, 760)
	if ws.Active != 1 || ws.Tabs[0].ID != "a" || ws.Tabs[1].ID != "b" || ws.Tabs[2].ID != "c" {
		t.Fatalf("click should select tab 1 without reorder: active=%d order=[%s,%s,%s]",
			ws.Active, ws.Tabs[0].ID, ws.Tabs[1].ID, ws.Tabs[2].ID)
	}

	// 2. Drag tab 0 (alpha) past tab 2 (gamma): order becomes [b, c, a], active=2.
	from0 := tabCenter(t, h.app, 0)
	to2 := f32.Pt(float32(h.app.tabHitBoxes[2].Rect.Max.X)-4, from0.Y)
	h.dragPointer(from0, to2, 6, 1020, 760)
	if ws.Tabs[0].ID != "b" || ws.Tabs[1].ID != "c" || ws.Tabs[2].ID != "a" || ws.Active != 2 {
		t.Fatalf("expected order [b,c,a] active=2 after drag right, got [%s,%s,%s] active=%d",
			ws.Tabs[0].ID, ws.Tabs[1].ID, ws.Tabs[2].ID, ws.Active)
	}

	// 3. Drag tab 2 (a) back to index 0, but press Escape mid-drag -> restores [b, c, a].
	from2 := tabCenter(t, h.app, 2)
	to0 := f32.Pt(float32(h.app.tabHitBoxes[0].Rect.Min.X)+6, from2.Y)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from2})
	h.frame(1020, 760, 1)
	for i := 1; i <= 5; i++ {
		f := float32(i) / 5
		pos := f32.Pt(from2.X+(to0.X-from2.X)*f, from2.Y)
		h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos})
		h.frame(1020, 760, 1)
	}
	if !h.app.isDraggingTab() {
		t.Fatalf("expected active tab drag before Escape")
	}
	h.pressKey(key.NameEscape, 0, 1020, 760)
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: 0, Position: to0})
	h.frame(1020, 760, 1)
	if h.app.isDraggingTab() {
		t.Fatalf("expected Escape to cancel tab drag")
	}
	if ws.Tabs[0].ID != "b" || ws.Tabs[1].ID != "c" || ws.Tabs[2].ID != "a" {
		t.Fatalf("expected Escape cancel to restore [b,c,a], got [%s,%s,%s]",
			ws.Tabs[0].ID, ws.Tabs[1].ID, ws.Tabs[2].ID)
	}

	// 4. Clicking the close '×' button on tab 2 closes it without starting a drag.
	closeBox := h.app.tabHitBoxes[2].CloseRect
	cx := float32(closeBox.Min.X+closeBox.Max.X) * 0.5
	cy := float32(closeBox.Min.Y+closeBox.Max.Y) * 0.5
	h.click(cx, cy, 1020, 760)
	if len(ws.Tabs) != 2 {
		t.Fatalf("expected close button click to close tab 2, got %d tabs", len(ws.Tabs))
	}
}

func TestBetweenWindowTabDragAndTearOff(t *testing.T) {
	mgr := NewWindowManager(false, "", nil, nil)

	ws1 := doc.NewWorkspace()
	d1 := ws1.OpenVirtual("doc1", "first.md", []byte("# First\n\nEdited."))
	d1.Dirty = true
	ws1.OpenVirtual("doc2", "second.md", []byte("# Second"))
	ws1.Active = 0

	ws2 := doc.NewWorkspace()
	ws2.OpenVirtual("doc3", "third.md", []byte("# Third"))

	h1 := newTestHarness(ws1, LaunchOptions{})
	h2 := newTestHarness(ws2, LaunchOptions{})
	mgr.Register(h1.app)
	mgr.Register(h2.app)

	// Position window 1 at [0..800, 0..600] and window 2 at [820..1620, 0..600].
	h1.app.setCachedBounds(screenRect{OSWindowID: 101, X: 0, Y: 0, W: 800, H: 600, Scale: 1, Valid: true})
	h2.app.setCachedBounds(screenRect{OSWindowID: 102, X: 820, Y: 0, W: 800, H: 600, Scale: 1, Valid: true})

	h1.frame(800, 600, 1)
	h2.frame(800, 600, 1)

	// 1. Drag dirty tab "first.md" from window 1 onto the start of window 2's tab strip.
	from := tabCenter(t, h1.app, 0)
	// Window 2's tab 0 left edge is at h2.app.tabHitBoxes[0].Rect.Min.X in local coords -> +820 in screen coords.
	dropScreenX := float32(820 + h2.app.tabHitBoxes[0].Rect.Min.X + 4)
	dropScreenY := float32(20)

	h1.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from})
	h1.frame(800, 600, 1)
	h1.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(dropScreenX, dropScreenY)})
	h1.frame(800, 600, 1)
	h2.frame(800, 600, 1)

	if !h2.app.hasExternalDropHover() || h2.app.extDrop.insertIdx != 0 {
		t.Fatalf("expected window 2 hover preview at insertIdx=0, got active=%v idx=%d",
			h2.app.hasExternalDropHover(), h2.app.extDrop.insertIdx)
	}

	h1.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: 0, Position: f32.Pt(dropScreenX, dropScreenY)})
	h1.frame(800, 600, 1)
	h2.frame(800, 600, 1)

	if len(ws1.Tabs) != 1 || ws1.Tabs[0].ID != "doc2" {
		t.Fatalf("expected window 1 to keep only doc2, got %d tabs", len(ws1.Tabs))
	}
	if len(ws2.Tabs) != 2 || ws2.Tabs[0].ID != "doc1" || !ws2.Tabs[0].Dirty || ws2.Active != 0 {
		t.Fatalf("expected window 2 to receive dirty doc1 at index 0, got len=%d active=%d", len(ws2.Tabs), ws2.Active)
	}
	if h2.app.hasExternalDropHover() {
		t.Fatalf("expected window 2 hover indicator cleared after drop")
	}

	// 2. Drag the LAST remaining tab (doc2) out of window 1 onto window 2's body -> appends and closes window 1.
	h1.frame(800, 600, 1)
	fromLast := tabCenter(t, h1.app, 0)
	h1.dragPointer(fromLast, f32.Pt(820+400, 260), 4, 800, 600)
	h2.frame(800, 600, 1)

	if len(ws1.Tabs) != 0 || !h1.app.shouldClose {
		t.Fatalf("expected moving last tab out of window 1 to mark shouldClose=true, len=%d shouldClose=%v",
			len(ws1.Tabs), h1.app.shouldClose)
	}
	if len(ws2.Tabs) != 3 || ws2.Tabs[2].ID != "doc2" || ws2.Active != 2 {
		t.Fatalf("expected doc2 appended at index 2 of window 2, got len=%d active=%d", len(ws2.Tabs), ws2.Active)
	}

	// 3. Tear-off drag: drag a tab from multi-tab window 2 well below its tab strip into empty space.
	var spawned *App
	var spawnedPos *screenPoint
	mgr.spawnHook = func(cfg config.Config, ws *doc.Workspace, opts LaunchOptions, pos *screenPoint) *App {
		spawned = NewApp(cfg, ws, opts)
		spawnedPos = pos
		return spawned
	}

	h2.frame(800, 600, 1)
	tearFrom := tabCenter(t, h2.app, 1)
	// Drag downward past vertical tear-off threshold inside window 2.
	h2.dragPointer(tearFrom, f32.Pt(tearFrom.X, 240), 5, 800, 600)

	if spawned == nil || len(spawned.ws.Tabs) != 1 || spawned.ws.Tabs[0].ID != "doc3" {
		t.Fatalf("expected tear-off to spawn new window with doc3, got spawned=%v", spawned)
	}
	if spawnedPos == nil {
		t.Fatalf("expected tear-off to pass drop screen coordinates")
	}
	if len(ws2.Tabs) != 2 {
		t.Fatalf("expected window 2 to have 2 remaining tabs after tear-off, got %d", len(ws2.Tabs))
	}
}

func TestCrossProcessPeerDropHandler(t *testing.T) {
	mgr := NewWindowManager(false, "", nil, nil)
	ws := doc.NewWorkspace()
	ws.OpenVirtual("existing", "existing.md", []byte("# Existing"))
	h := newTestHarness(ws, LaunchOptions{})
	mgr.Register(h.app)
	h.app.setCachedBounds(screenRect{OSWindowID: 77, X: 200, Y: 100, W: 800, H: 600, Scale: 2, Valid: true})
	h.frame(800, 600, 1)

	qResp := mgr.handlePeerRequest(ipc.PeerRequest{Op: ipc.PeerOpQueryWindows})
	if !qResp.OK || len(qResp.Windows) != 1 || qResp.Windows[0].WindowID != h.app.winID {
		t.Fatalf("unexpected QueryWindows response: %+v", qResp)
	}

	// Process incoming PeerOpTabDrop in background while pumping a frame on the target harness.
	done := make(chan ipc.PeerResponse, 1)
	go func() {
		done <- mgr.handlePeerRequest(ipc.PeerRequest{
			Op: ipc.PeerOpTabDrop,
			Drop: &ipc.TabPayload{
				WindowID:  h.app.winID,
				ID:        "remote-doc",
				Title:     "remote.md",
				Content:   "# From Another Process\n",
				IsVirtual: true,
				Dirty:     true,
				InsertAt:  0,
			},
		})
	}()

	var resp ipc.PeerResponse
	for {
		h.frame(800, 600, 1)
		select {
		case resp = <-done:
			goto verified
		default:
		}
	}
verified:
	if !resp.OK {
		t.Fatalf("PeerOpTabDrop failed: %+v", resp)
	}
	if len(ws.Tabs) != 2 || ws.Tabs[0].ID != "remote-doc" || !ws.Tabs[0].Dirty || ws.Active != 0 {
		t.Fatalf("expected remote dirty tab inserted at 0, got len=%d active=%d", len(ws.Tabs), ws.Active)
	}
}
