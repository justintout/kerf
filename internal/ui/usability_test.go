package ui

import (
	"fmt"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

type uiHarness struct {
	app    *App
	router input.Router
	ops    op.Ops
	now    time.Time
}

func newTestHarness(ws *doc.Workspace, opts LaunchOptions) *uiHarness {
	cfg := config.Default()
	a := NewApp(cfg, ws, opts)
	return &uiHarness{
		app: a,
		now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC),
	}
}

func (h *uiHarness) makeContext(wDp, hDp int, dpr float32) layout.Context {
	h.ops.Reset()
	h.now = h.now.Add(16 * time.Millisecond)
	pxW := int(float32(wDp) * dpr)
	pxH := int(float32(hDp) * dpr)
	return layout.Context{
		Ops:         &h.ops,
		Now:         h.now,
		Metric:      unit.Metric{PxPerDp: dpr, PxPerSp: dpr},
		Constraints: layout.Exact(image.Pt(pxW, pxH)),
		Source:      h.router.Source(),
	}
}

func (h *uiHarness) frame(wDp, hDp int, dpr float32) {
	gtx := h.makeContext(wDp, hDp, dpr)
	h.app.layout(gtx)
	h.router.Frame(gtx.Ops)
}

func (h *uiHarness) pressKey(name key.Name, mods key.Modifiers, wDp, hDp int) {
	h.router.Queue(
		key.Event{Name: name, Modifiers: mods, State: key.Press},
		key.Event{Name: name, Modifiers: mods, State: key.Release},
	)
	h.frame(wDp, hDp, 1)
	h.frame(wDp, hDp, 1)
}

func (h *uiHarness) typeText(s string, wDp, hDp int) {
	h.router.Queue(key.EditEvent{Text: s})
	h.frame(wDp, hDp, 1)
	h.frame(wDp, hDp, 1)
}

func (h *uiHarness) click(xPx, yPx float32, wDp, hDp int) {
	pos := f32.Pt(xPx, yPx)
	h.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos},
	)
	h.frame(wDp, hDp, 1)
	h.router.Queue(
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Buttons: 0, Position: pos},
	)
	h.frame(wDp, hDp, 1)
	h.frame(wDp, hDp, 1)
}

func TestLongFilenameTruncationAndTopBar(t *testing.T) {
	ws := doc.NewWorkspace()
	longName := strings.Repeat("extremely-long-architecture-specification-filename-", 3) + "v2.md"
	ws.OpenVirtual("long", longName, []byte("# Long Filename\n\nBody text.\n"))
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("notes-%02d-with-extra-descriptive-title.md", i)
		ws.OpenVirtual(name, name, []byte("# Note\n\nSome content.\n"))
	}
	ws.Active = 0
	ws.Tabs[0].Dirty = true

	h := newTestHarness(ws, LaunchOptions{})

	viewports := []struct {
		w, h int
		dpr  float32
	}{
		{420, 280, 1},
		{760, 620, 2},
		{1020, 760, 2},
		{1600, 900, 1},
	}

	for _, vp := range viewports {
		// Verify flush tab width stays strictly bounded despite a 150+ char filename.
		gtx := h.makeContext(vp.w, vp.h, vp.dpr)
		tabH := gtx.Dp(34)
		tabDims := h.app.layoutFlushTab(gtx, 0, gtx.Dp(6), tabH, false)
		maxExpectedTabW := gtx.Dp(245) // 180dp label cap + dirty dot + close icon + padding
		if tabDims.Size.X <= 0 || tabDims.Size.X > maxExpectedTabW {
			t.Fatalf("viewport %dx%d@%.0fx: long filename tab width=%dpx exceeds cap %dpx",
				vp.w, vp.h, vp.dpr, tabDims.Size.X, maxExpectedTabW)
		}
		if tabDims.Size.Y != gtx.Dp(40) {
			t.Fatalf("viewport %dx%d@%.0fx: tab outer height=%dpx want %dpx",
				vp.w, vp.h, vp.dpr, tabDims.Size.Y, gtx.Dp(40))
		}

		// Verify top bar height & bounds, and full app layout viewport stays non-empty.
		gtx = h.makeContext(vp.w, vp.h, vp.dpr)
		barDims := h.app.layoutTopBar(gtx)
		if barDims.Size.Y != gtx.Dp(40) || barDims.Size.X != gtx.Constraints.Max.X {
			t.Fatalf("viewport %dx%d@%.0fx: unexpected top bar size %v", vp.w, vp.h, vp.dpr, barDims.Size)
		}

		h.frame(vp.w, vp.h, vp.dpr)
		if h.app.styledViewport.Dx() <= 0 || h.app.styledViewport.Dy() <= 0 {
			t.Fatalf("viewport %dx%d@%.0fx: collapsed styledViewport %v", vp.w, vp.h, vp.dpr, h.app.styledViewport)
		}
	}

	// Verify right-edge controls (Find button) remain clickable even at narrow 420dp
	// width with a 150-char filename and 9 open tabs.
	h.frame(420, 280, 1)
	h.click(420-26, 20, 420, 280)
	if !h.app.searchOpen {
		t.Fatalf("expected right-edge Find button at (394,20) to stay reachable on 420dp window with long filename")
	}
}

func TestNarrowViewportDrawersAndOverlays(t *testing.T) {
	ws := doc.NewWorkspace()
	ws.OpenVirtual("doc", "plan.md", []byte("# Heading 1\n\n## Subheading with a very long title that must truncate cleanly in outline\n\nParagraph text.\n"))
	ws.Files = []doc.FileEntry{
		{Path: "/tmp/a.md", RelPath: "very/deeply/nested/directory/with-a-very-long-file-name.md", Depth: 3},
	}

	h := newTestHarness(ws, LaunchOptions{})
	h.app.showFiles = true
	h.app.showOutline = true

	// At minimum window size (420x280), dual drawers must clamp so the document pane keeps >= 200dp.
	for _, dpr := range []float32{1, 2} {
		h.frame(420, 280, dpr)
		minDocPx := int(200 * dpr)
		if h.app.styledViewport.Dx() < minDocPx {
			t.Fatalf("420x280@%.0fx with both drawers open: doc viewport width=%dpx < %dpx",
				dpr, h.app.styledViewport.Dx(), minDocPx)
		}
	}

	// Render every combination of view mode and chrome mode across narrow & standard viewports.
	modes := []config.ViewMode{config.ModeStyled, config.ModeRaw, config.ModeSplit}
	chromes := []config.ChromeMode{config.ChromeFull, config.ChromeMinimal, config.ChromeZen}
	for _, m := range modes {
		for _, c := range chromes {
			h.app.mode = m
			h.app.chrome = c
			h.frame(420, 280, 1)
			h.frame(1020, 760, 2)
		}
	}

	// Verify Zen mode collapses top bar and status bar to zero height.
	h.app.chrome = config.ChromeZen
	gtx := h.makeContext(1020, 760, 1)
	if dims := h.app.layoutTopBar(gtx); dims.Size.Y != 0 {
		t.Fatalf("Zen mode top bar height=%d, want 0", dims.Size.Y)
	}
	gtx = h.makeContext(1020, 760, 1)
	if dims := h.app.layoutStatusBar(gtx, ws.ActiveDoc()); dims.Size.Y != 0 {
		t.Fatalf("Zen mode status bar height=%d, want 0", dims.Size.Y)
	}

	// Exercise every floating overlay at narrow minimum size (420x280) and desktop (1020x760).
	h.app.chrome = config.ChromeFull
	h.app.mode = config.ModeStyled
	overlays := []func(bool){
		func(on bool) { h.app.paletteOpen = on },
		func(on bool) { h.app.searchOpen = on },
		func(on bool) { h.app.helpOpen = on },
		func(on bool) { h.app.themeMenuOpen = on },
		func(on bool) { h.app.appMenuOpen = on },
	}
	for _, toggle := range overlays {
		toggle(true)
		h.frame(420, 280, 1)
		h.frame(1020, 760, 2)
		toggle(false)
	}
}

func TestInteractiveKeyboardAndPointerFlows(t *testing.T) {
	ws := doc.NewWorkspace()
	ws.OpenVirtual("d1", "alpha.md", []byte("# Alpha\n\nMermaid diagrams render on GPU.\n\n## Details\n\nMore text.\n"))
	ws.OpenVirtual("d2", "beta.md", []byte("# Beta\n\nSecond document.\n"))
	ws.Active = 0

	h := newTestHarness(ws, LaunchOptions{})
	// Frame 1 establishes focus tags and hit areas.
	h.frame(1020, 760, 1)

	// 1. Mode switching via keyboard (2 -> Raw, 3 -> Split, 1 -> Styled).
	h.pressKey("2", 0, 1020, 760)
	if h.app.mode != config.ModeRaw {
		t.Fatalf("expected ModeRaw after pressing '2', got %v", h.app.mode)
	}
	h.pressKey("3", 0, 1020, 760)
	if h.app.mode != config.ModeSplit {
		t.Fatalf("expected ModeSplit after pressing '3', got %v", h.app.mode)
	}
	h.pressKey("1", 0, 1020, 760)
	if h.app.mode != config.ModeStyled {
		t.Fatalf("expected ModeStyled after pressing '1', got %v", h.app.mode)
	}

	// 2. Help modal opens on '?' and closes on Escape.
	h.pressKey("?", 0, 1020, 760)
	if !h.app.helpOpen {
		t.Fatalf("expected help modal to open on '?'")
	}
	h.pressKey(key.NameEscape, 0, 1020, 760)
	if h.app.helpOpen {
		t.Fatalf("expected help modal to close on Escape")
	}

	// 3. Command Palette opens on ModShortcut+K, filters to "paper" theme, applies on Enter.
	h.pressKey("K", key.ModShortcut, 1020, 760)
	if !h.app.paletteOpen {
		t.Fatalf("expected command palette to open on ModShortcut+K")
	}
	h.typeText("paper", 1020, 760)
	h.pressKey(key.NameReturn, 0, 1020, 760)
	if h.app.paletteOpen {
		t.Fatalf("expected command palette to close after Enter")
	}
	if h.app.theme.Name != "paper" {
		t.Fatalf("expected theme to switch to 'paper' via Command Palette, got %q", h.app.theme.Name)
	}

	// 4. Search opens on '/', finds "Mermaid", and closes on Escape.
	h.pressKey("/", 0, 1020, 760)
	if !h.app.searchOpen {
		t.Fatalf("expected search bar to open on '/'")
	}
	h.typeText("Mermaid", 1020, 760)
	if len(h.app.searchMatches) == 0 {
		t.Fatalf("expected search matches for 'Mermaid', got 0")
	}
	h.pressKey(key.NameEscape, 0, 1020, 760)
	if h.app.searchOpen {
		t.Fatalf("expected search bar to close on Escape")
	}

	// 5. Chrome cycle via 'z' (Full -> Minimal -> Zen -> Full).
	h.pressKey("Z", 0, 1020, 760)
	if h.app.chrome != config.ChromeMinimal {
		t.Fatalf("expected ChromeMinimal after first 'Z', got %v", h.app.chrome)
	}
	h.pressKey("Z", 0, 1020, 760)
	if h.app.chrome != config.ChromeZen {
		t.Fatalf("expected ChromeZen after second 'Z', got %v", h.app.chrome)
	}
	h.pressKey("Z", 0, 1020, 760)
	if h.app.chrome != config.ChromeFull {
		t.Fatalf("expected ChromeFull after third 'Z', got %v", h.app.chrome)
	}

	// 6. Real pointer click on the hamburger button (top-left of 40dp bar) opens the app menu.
	h.click(22, 20, 1020, 760)
	if !h.app.appMenuOpen {
		t.Fatalf("expected clicking top-left hamburger at (22,20) to open app menu")
	}
}

func TestStressDocumentMermaidAndReviewMode(t *testing.T) {
	gallery, err := os.ReadFile("../../docs/mermaid-gallery.md")
	if err != nil {
		t.Fatalf("read mermaid-gallery.md: %v", err)
	}
	stress := string(gallery) + "\n\n" +
		"## Edge Cases\n\n" +
		"https://example.com/" + strings.Repeat("very-long-unbroken-url-segment-", 8) + "\n\n" +
		"| C1 | C2 | C3 | C4 | C5 | C6 |\n|---|---|---|---|---|---|\n| a | b | c | d | e | f |\n\n" +
		"```mermaid\nunknownDiagramType\n  foo --> bar\n```\n"

	ws := doc.NewWorkspace()
	ws.OpenVirtual("stress", "mermaid-gallery.md", []byte(stress))
	h := newTestHarness(ws, LaunchOptions{ReviewMode: true})

	for _, mode := range []config.ViewMode{config.ModeStyled, config.ModeRaw, config.ModeSplit} {
		h.app.mode = mode
		h.frame(1020, 760, 2)
		h.frame(640, 480, 1)
	}

	// Verify review decisions return the expected structured contract and exit codes.
	h.app.review.decision = DecisionApproved
	if res := h.app.ReviewResult(); !res.Approved || res.ExitCode() != 0 {
		t.Fatalf("unexpected approved review result: %+v", res)
	}
	h.app.review.decision = DecisionChangesRequested
	if res := h.app.ReviewResult(); res.Approved || res.ExitCode() != 10 {
		t.Fatalf("unexpected changes_requested review result: %+v", res)
	}
}

func TestWelcomeEmptyState(t *testing.T) {
	ws := doc.NewWorkspace()
	h := newTestHarness(ws, LaunchOptions{})
	h.frame(420, 280, 1)
	h.frame(1020, 760, 2)
	if h.app.styledViewport.Dx() <= 0 || h.app.styledViewport.Dy() <= 0 {
		t.Fatalf("expected non-empty viewport on welcome screen, got %v", h.app.styledViewport)
	}
}
