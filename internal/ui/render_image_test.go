package ui

import (
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/justintout/kerf/internal/doc"
)

func makePalettedFrame(rect image.Rectangle, pal color.Palette, idx uint8) *image.Paletted {
	p := image.NewPaletted(rect, pal)
	for i := range p.Pix {
		p.Pix[i] = idx
	}
	return p
}

func writeTestGIF(t *testing.T, dir, name string, g *gif.GIF) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatalf("create gif: %v", err)
	}
	defer f.Close()
	if err := gif.EncodeAll(f, g); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return p
}

func TestAnimatedGIFCompositingAndDisposal(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	green := color.RGBA{0, 255, 0, 255}
	blue := color.RGBA{0, 0, 255, 255}
	trans := color.RGBA{0, 0, 0, 0}
	pal := color.Palette{trans, red, green, blue}

	// 4x4 canvas exercising DisposalNone -> DisposalPrevious -> DisposalBackground -> wrap.
	g := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: 4, Height: 4},
		Image: []*image.Paletted{
			// Frame 0: full red background, keep for next frame.
			makePalettedFrame(image.Rect(0, 0, 4, 4), pal, 1),
			// Frame 1: 2x2 blue overlay at (1,1), restore to previous (full red) after.
			makePalettedFrame(image.Rect(1, 1, 3, 3), pal, 3),
			// Frame 2: 2x2 green overlay at (0,0), clear (0,0)-(2,2) to transparent after.
			makePalettedFrame(image.Rect(0, 0, 2, 2), pal, 2),
			// Frame 3: 1x1 blue pixel at (3,3); (0,0) must be transparent from frame 2's DisposalBackground.
			makePalettedFrame(image.Rect(3, 3, 4, 4), pal, 3),
		},
		Delay:     []int{0, 5, 10, 5}, // 0 -> 100ms, 5 -> 50ms, 10 -> 100ms, 5 -> 50ms (total 300ms)
		Disposal:  []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalBackground, gif.DisposalNone},
		LoopCount: 0, // loop forever
	}

	dir := t.TempDir()
	path := writeTestGIF(t, dir, "anim.gif", g)

	decoded, err := decodeImageFile(path)
	if err != nil {
		t.Fatalf("decodeImageFile: %v", err)
	}
	if decoded.anim == nil {
		t.Fatalf("expected multi-frame GIF to create gifAnim")
	}
	if decoded.size != image.Pt(4, 4) {
		t.Fatalf("unexpected canvas size: %v", decoded.size)
	}

	t0 := time.Date(2026, 12, 21, 16, 0, 0, 0, time.UTC)

	// Frame 0 at t=0: full red; delay 0 clamped to 100ms.
	_, next := decoded.anim.frameAt(t0)
	if next != t0.Add(100*time.Millisecond) {
		t.Fatalf("frame 0 nextAt = %v, want +100ms", next.Sub(t0))
	}
	if got := decoded.anim.curImg.RGBAAt(1, 1); got != red {
		t.Fatalf("frame 0 (1,1) = %v, want red", got)
	}

	// Frame 1 at t=100ms: blue at (1,1), red at (0,0); next at +150ms.
	_, next = decoded.anim.frameAt(t0.Add(100 * time.Millisecond))
	if next != t0.Add(150*time.Millisecond) {
		t.Fatalf("frame 1 nextAt = %v, want +150ms", next.Sub(t0))
	}
	if got := decoded.anim.curImg.RGBAAt(1, 1); got != blue {
		t.Fatalf("frame 1 (1,1) = %v, want blue", got)
	}
	if got := decoded.anim.curImg.RGBAAt(0, 0); got != red {
		t.Fatalf("frame 1 (0,0) = %v, want red", got)
	}

	// Frame 2 at t=150ms: DisposalPrevious restored (1,1) to red before frame 2 painted green over (0,0)-(2,2).
	// So (2,2) was blue in frame 1 and must now be red again, while (0,0) and (1,1) are green.
	_, next = decoded.anim.frameAt(t0.Add(150 * time.Millisecond))
	if next != t0.Add(250*time.Millisecond) {
		t.Fatalf("frame 2 nextAt = %v, want +250ms", next.Sub(t0))
	}
	if got := decoded.anim.curImg.RGBAAt(2, 2); got != red {
		t.Fatalf("frame 2 (2,2) = %v, want red after DisposalPrevious", got)
	}
	if got := decoded.anim.curImg.RGBAAt(0, 0); got != green {
		t.Fatalf("frame 2 (0,0) = %v, want green", got)
	}

	// Frame 3 at t=250ms: DisposalBackground cleared (0,0)-(2,2) to transparent; (3,3) is blue; (2,2) still red.
	_, next = decoded.anim.frameAt(t0.Add(250 * time.Millisecond))
	if next != t0.Add(300*time.Millisecond) {
		t.Fatalf("frame 3 nextAt = %v, want +300ms", next.Sub(t0))
	}
	if got := decoded.anim.curImg.RGBAAt(0, 0); got != trans {
		t.Fatalf("frame 3 (0,0) = %v, want transparent after DisposalBackground", got)
	}
	if got := decoded.anim.curImg.RGBAAt(3, 3); got != blue {
		t.Fatalf("frame 3 (3,3) = %v, want blue", got)
	}
	if got := decoded.anim.curImg.RGBAAt(2, 2); got != red {
		t.Fatalf("frame 3 (2,2) = %v, want red", got)
	}

	// Loop wrap at t=300ms: back to frame 0 (full red).
	_, next = decoded.anim.frameAt(t0.Add(300 * time.Millisecond))
	if decoded.anim.curIdx != 0 || next != t0.Add(400*time.Millisecond) {
		t.Fatalf("loop wrap got idx=%d next=%v, want idx=0 next=+400ms", decoded.anim.curIdx, next.Sub(t0))
	}
	if got := decoded.anim.curImg.RGBAAt(0, 0); got != red {
		t.Fatalf("wrapped frame 0 (0,0) = %v, want red", got)
	}
}

func TestAnimatedGIFLoopCountAndStaticSingleFrame(t *testing.T) {
	pal := color.Palette{color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}}
	dir := t.TempDir()

	// Single-frame GIF should decode as static (anim == nil).
	single := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: 2, Height: 2},
		Image:  []*image.Paletted{makePalettedFrame(image.Rect(0, 0, 2, 2), pal, 1)},
		Delay:  []int{10},
	}
	staticPath := writeTestGIF(t, dir, "static.gif", single)
	staticDec, err := decodeImageFile(staticPath)
	if err != nil {
		t.Fatalf("decode static gif: %v", err)
	}
	if staticDec.anim != nil {
		t.Fatalf("single-frame GIF should not allocate gifAnim")
	}

	// LoopCount == -1 plays once and stops scheduling redraws on the final frame.
	once := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: 2, Height: 2},
		Image: []*image.Paletted{
			makePalettedFrame(image.Rect(0, 0, 2, 2), pal, 0),
			makePalettedFrame(image.Rect(0, 0, 2, 2), pal, 1),
		},
		Delay:     []int{5, 5}, // 50ms each
		LoopCount: -1,
	}
	oncePath := writeTestGIF(t, dir, "once.gif", once)
	onceDec, err := decodeImageFile(oncePath)
	if err != nil {
		t.Fatalf("decode once gif: %v", err)
	}
	t0 := time.Date(2026, 12, 21, 16, 0, 0, 0, time.UTC)
	_, next := onceDec.anim.frameAt(t0)
	if next.IsZero() {
		t.Fatalf("expected frame 0 of play-once GIF to schedule frame 1")
	}
	_, next = onceDec.anim.frameAt(t0.Add(50 * time.Millisecond))
	if onceDec.anim.curIdx != 1 || !next.IsZero() {
		t.Fatalf("expected play-once GIF to stop on frame 1 with zero nextAt, got idx=%d next=%v", onceDec.anim.curIdx, next)
	}

	// LoopCount == 1 plays twice (LoopCount+1 = 2 plays) then stops.
	twice := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: 2, Height: 2},
		Image: []*image.Paletted{
			makePalettedFrame(image.Rect(0, 0, 2, 2), pal, 0),
			makePalettedFrame(image.Rect(0, 0, 2, 2), pal, 1),
		},
		Delay:     []int{5, 5}, // 100ms per cycle
		LoopCount: 1,
	}
	twicePath := writeTestGIF(t, dir, "twice.gif", twice)
	twiceDec, err := decodeImageFile(twicePath)
	if err != nil {
		t.Fatalf("decode twice gif: %v", err)
	}
	twiceDec.anim.frameAt(t0)
	// End of cycle 0 (t=50ms) must still schedule cycle 1.
	_, next = twiceDec.anim.frameAt(t0.Add(50 * time.Millisecond))
	if next != t0.Add(100*time.Millisecond) {
		t.Fatalf("cycle 0 frame 1 should schedule cycle 1 at +100ms, got %v", next)
	}
	// Cycle 1 frame 1 (t=150ms) is the final frame -> stop scheduling.
	_, next = twiceDec.anim.frameAt(t0.Add(150 * time.Millisecond))
	if twiceDec.anim.curIdx != 1 || !next.IsZero() {
		t.Fatalf("cycle 1 frame 1 should stop with zero nextAt, got idx=%d next=%v", twiceDec.anim.curIdx, next)
	}
}

func TestInlineGIFRendersAndAdvancesInUI(t *testing.T) {
	pal := color.Palette{color.RGBA{10, 20, 30, 255}, color.RGBA{200, 100, 50, 255}}
	g := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: 16, Height: 16},
		Image: []*image.Paletted{
			makePalettedFrame(image.Rect(0, 0, 16, 16), pal, 0),
			makePalettedFrame(image.Rect(0, 0, 16, 16), pal, 1),
		},
		Delay:     []int{5, 5},
		LoopCount: 0,
	}
	dir := t.TempDir()
	writeTestGIF(t, dir, "demo.gif", g)
	mdPath := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(mdPath, []byte("# Demo\n\n![Animated demo](demo.gif)\n"), 0o644); err != nil {
		t.Fatalf("write md: %v", err)
	}

	ws := doc.NewWorkspace()
	if _, err := ws.OpenFile(mdPath); err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	h := newTestHarness(ws, LaunchOptions{})
	ready := make(chan struct{}, 4)
	h.app.images = newImageCache(func() {
		select {
		case ready <- struct{}{}:
		default:
		}
	})

	// First frame triggers async GIF decode.
	h.frame(900, 640, 1)
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for async GIF decode")
	}

	// Render frame 0, then advance harness clock by 60ms so frame 1 becomes active.
	h.frame(900, 640, 1)
	ent := h.app.images.Get(dir, "demo.gif")
	if ent.anim == nil || ent.anim.curIdx != 0 {
		t.Fatalf("expected animated GIF on frame 0 after first paint, got anim=%v idx=%d", ent.anim != nil, func() int {
			if ent.anim == nil {
				return -1
			}
			return ent.anim.curIdx
		}())
	}

	h.now = h.now.Add(60 * time.Millisecond)
	h.frame(900, 640, 1)
	if ent.anim.curIdx != 1 {
		t.Fatalf("expected animated GIF to advance to frame 1 after 60ms, got idx=%d", ent.anim.curIdx)
	}
}
