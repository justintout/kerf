package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	"github.com/justintout/kerf/internal/ipc"
	"github.com/justintout/kerf/internal/platform"
	"github.com/justintout/kerf/internal/update"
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

func TestStyledTableAndMermaidUsePaneWidth(t *testing.T) {
	ws := doc.NewWorkspace()
	ws.OpenVirtual("wide", "wide.md", []byte("Intro\n\n"+
		"| Left | Right |\n| --- | --- |\n| A | B |\n\n"+
		"```mermaid\nflowchart LR\nA --> B --> C --> D --> E --> F --> G --> H\n```\n"))
	h := newTestHarness(ws, LaunchOptions{})
	const proseW, padding, paneW = 600, 40, 1200
	h.app.cfg.Typography.MaxProseWidth = proseW
	h.app.cfg.Layout.ContentPadding = padding

	// Widen the pane beyond the prose limit. The diagram scales to fit its row.
	h.frame(proseW+2*padding, 600, 1)
	sel := h.app.docSel
	tableX := sel.rowAtoms[1][0].rect.Min.X
	diagramH := sel.rowHeights[2]
	h.frame(paneW, 600, 1)
	if got, want := sel.rowAtoms[0][0].rect.Min.X, (paneW-proseW)/2; got != want {
		t.Errorf("prose left edge = %d, want %d", got, want)
	}
	if got := sel.rowHeights[2]; got <= diagramH {
		t.Errorf("diagram did not grow with the pane: %d -> %d", diagramH, got)
	}
	cells := sel.rowAtoms[1]
	if got := cells[0].rect.Min.X; got != tableX {
		t.Errorf("first cell moved from %d to %d", tableX, got)
	}
	if got, want := cells[1].rect.Min.X-cells[0].rect.Min.X, (paneW-2*padding)/2; got != want {
		t.Errorf("table column width = %d, want %d", got, want)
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

func TestRawEditingAndAtomicSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(path, []byte("# Initial\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := doc.NewWorkspace()
	if _, err := ws.OpenFile(path); err != nil {
		t.Fatal(err)
	}

	h := newTestHarness(ws, LaunchOptions{})
	h.app.mode = config.ModeRaw
	h.frame(1020, 760, 1)

	// Simulate typing into the raw editor and verify dirty state + Save shortcut.
	h.app.rawEditor.SetText("# Updated Heading\n\nSaved from raw editor.\n")
	h.frame(1020, 760, 1)
	d := ws.ActiveDoc()
	if !d.Dirty {
		t.Fatalf("expected document to become Dirty after rawEditor change")
	}

	h.pressKey("S", key.ModShortcut, 1020, 760)
	if d.Dirty {
		t.Fatalf("expected Dirty=false after ModShortcut+S")
	}
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(disk), "Saved from raw editor.") {
		t.Fatalf("expected edited text on disk, got %q", string(disk))
	}
}

func TestNativeConfigEditingAndHotReload(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	ws := doc.NewWorkspace()
	h := newTestHarness(ws, LaunchOptions{ConfigPath: cfgPath})
	h.frame(1020, 760, 1)

	// Cmd+, opens config.toml natively inside a tab in Raw mode.
	h.app.dispatchAction(platform.MenuEvent{Action: platform.ActionOpenConfig})
	if h.app.mode != config.ModeRaw {
		t.Fatalf("expected ModeRaw when opening config.toml, got %v", h.app.mode)
	}
	if d := ws.ActiveDoc(); d == nil || d.Path != cfgPath {
		t.Fatalf("expected active tab to be %s, got %+v", cfgPath, d)
	}
	h.frame(1020, 760, 1)

	// Invalid TOML reports an error notice without clobbering the active theme.
	h.app.rawEditor.SetText("theme = [broken toml\n")
	h.frame(1020, 760, 1)
	h.app.saveActiveDoc()
	if !strings.HasPrefix(h.app.statusNotice, "Config error:") {
		t.Fatalf("expected Config error notice on invalid TOML, got %q", h.app.statusNotice)
	}
	if h.app.theme.Name != "obsidian-ink" {
		t.Fatalf("invalid TOML should preserve active theme, got %q", h.app.theme.Name)
	}

	// Valid TOML hot-reloads theme and typography immediately on save.
	h.app.rawEditor.SetText("theme = \"gruvbox-dark\"\n\n[typography]\nfont_size = 18\n")
	h.frame(1020, 760, 1)
	h.app.saveActiveDoc()
	if h.app.theme.Name != "gruvbox-dark" || h.app.defaultSize != 18 {
		t.Fatalf("expected live reload to gruvbox-dark + 18sp, got theme=%q size=%v", h.app.theme.Name, h.app.defaultSize)
	}
}

func TestInteractiveCheckboxToggleOnDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.md")
	if err := os.WriteFile(path, []byte("# Tasks\n\n- [ ] Ship accessibility\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := doc.NewWorkspace()
	d, err := ws.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h := newTestHarness(ws, LaunchOptions{})
	h.frame(1020, 760, 1)

	// Find the first task item offset and toggle it.
	offset := -1
	for _, blk := range d.Blocks {
		for _, it := range blk.Items {
			if it.IsTask {
				offset = it.CheckOffset
			}
		}
	}
	if offset < 0 {
		t.Fatalf("expected task checkbox offset in parsed blocks")
	}
	checked, err := d.ToggleTaskCheckbox(offset)
	if err != nil || !checked {
		t.Fatalf("ToggleTaskCheckbox failed: checked=%v err=%v", checked, err)
	}
	h.frame(1020, 760, 1)

	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(disk), "- [x] Ship accessibility") {
		t.Fatalf("expected checked box on disk, got %q", string(disk))
	}
}

func TestTabLifecycleAndKeyboardSwitching(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "one.md")
	p2 := filepath.Join(dir, "two.md")
	p3 := filepath.Join(dir, "three.md")
	for _, p := range []string{p1, p2, p3} {
		if err := os.WriteFile(p, []byte("# "+filepath.Base(p)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ws := doc.NewWorkspace()
	h := newTestHarness(ws, LaunchOptions{})
	h.app.openFileTab(p1)
	h.app.openFileTab(p2)
	h.app.openFileTab(p3)
	// Re-opening p1 must focus tab 0 instead of creating a duplicate tab.
	h.app.openFileTab(p1)
	if len(ws.Tabs) != 3 || ws.Active != 0 {
		t.Fatalf("expected 3 deduplicated tabs with active=0, got len=%d active=%d", len(ws.Tabs), ws.Active)
	}
	h.frame(1020, 760, 1)

	// Switch tabs with Cmd/Ctrl+Shift+] and Ctrl+Tab, then back with Cmd/Ctrl+Shift+[.
	h.pressKey("]", key.ModShortcut|key.ModShift, 1020, 760)
	if ws.Active != 1 {
		t.Fatalf("expected active tab 1 after ModShortcut+Shift+], got %d", ws.Active)
	}
	h.pressKey(key.NameTab, key.ModCtrl, 1020, 760)
	if ws.Active != 2 {
		t.Fatalf("expected active tab 2 after Ctrl+Tab, got %d", ws.Active)
	}
	h.pressKey("[", key.ModShortcut|key.ModShift, 1020, 760)
	if ws.Active != 1 {
		t.Fatalf("expected active tab 1 after ModShortcut+Shift+[, got %d", ws.Active)
	}

	// Close tabs with ModShortcut+W until last tab sets shouldClose.
	h.pressKey("W", key.ModShortcut, 1020, 760)
	if len(ws.Tabs) != 2 {
		t.Fatalf("expected 2 tabs after ModShortcut+W, got %d", len(ws.Tabs))
	}
	h.pressKey("W", key.ModShortcut, 1020, 760)
	h.pressKey("W", key.ModShortcut, 1020, 760)
	if !h.app.shouldClose {
		t.Fatalf("expected closing last tab via ModShortcut+W to mark shouldClose=true")
	}
}

func TestIPCReuseAndLiveStdinStream(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ipc.md")
	if err := os.WriteFile(path, []byte("# Top\n\nIntro.\n\n## Target Section\n\nDetails.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ws := doc.NewWorkspace()
	h := newTestHarness(ws, LaunchOptions{Follow: true})
	h.app.applyIPCRequest(ipc.OpenRequest{
		Paths:  []string{path},
		Mode:   "split",
		Theme:  "tokyo-night",
		Anchor: "#target-section",
	})
	h.frame(1020, 760, 1)
	if h.app.mode != config.ModeSplit || h.app.theme.Name != "tokyo-night" {
		t.Fatalf("IPC request did not apply mode/theme: mode=%v theme=%q", h.app.mode, h.app.theme.Name)
	}
	if ws.ActiveDoc() == nil || ws.ActiveDoc().Path != path {
		t.Fatalf("IPC request did not open file %s", path)
	}

	// Live incremental stdin streaming via io.Pipe.
	pr, pw := io.Pipe()
	h.app.startStdinStream(pr, "stream.md")
	_, _ = pw.Write([]byte("# Live Stream\n\nChunk 1\n"))
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.app.drainActions()
		if h.app.streaming && ws.ActiveDoc() != nil && strings.Contains(ws.ActiveDoc().Buffer.String(), "Chunk 1") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.app.mode = config.ModeRaw
	h.frame(1020, 760, 1)
	if !h.app.streaming || !h.app.rawEditor.ReadOnly {
		t.Fatalf("expected streaming=true and rawEditor.ReadOnly=true before EOF")
	}

	_, _ = pw.Write([]byte("\nChunk 2\n"))
	_ = pw.Close()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.app.drainActions()
		if h.app.streamEOF {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.frame(1020, 760, 1)
	if !h.app.streamEOF || h.app.streaming || !strings.Contains(ws.ActiveDoc().Buffer.String(), "Chunk 2") {
		t.Fatalf("expected clean EOF with Chunk 2, streaming=%v eof=%v", h.app.streaming, h.app.streamEOF)
	}
}

func TestZoomClampingSearchAndKeyboardMenus(t *testing.T) {
	ws := doc.NewWorkspace()
	ws.OpenVirtual("z", "zoom.md", []byte("# One\n\nalpha bravo\n\n## Two\n\nalpha charlie\n"))
	h := newTestHarness(ws, LaunchOptions{})
	h.frame(1020, 760, 1)

	// Zoom clamping across extreme repeated presses (WCAG 200%+ zoom support, safely clamped).
	for i := 0; i < 30; i++ {
		h.pressKey("+", 0, 1020, 760)
	}
	if h.app.cfg.Typography.FontSize > 48 || h.app.cfg.Typography.FontSize < 30 {
		t.Fatalf("unexpected upper zoom clamp: %v", h.app.cfg.Typography.FontSize)
	}
	// Verify rendering at maximum 48sp zoom on a narrow viewport stays stable.
	h.frame(420, 280, 1)
	for i := 0; i < 35; i++ {
		h.pressKey("-", 0, 1020, 760)
	}
	if h.app.cfg.Typography.FontSize < 9 || h.app.cfg.Typography.FontSize > 14 {
		t.Fatalf("unexpected lower zoom clamp: %v", h.app.cfg.Typography.FontSize)
	}
	h.pressKey("0", 0, 1020, 760)
	if h.app.cfg.Typography.FontSize != h.app.defaultSize {
		t.Fatalf("expected zoom reset to %v, got %v", h.app.defaultSize, h.app.cfg.Typography.FontSize)
	}

	// Search cycling (n / N) and 0-match safety.
	h.pressKey("/", 0, 1020, 760)
	h.typeText("alpha", 1020, 760)
	if len(h.app.searchMatches) < 2 {
		t.Fatalf("expected >=2 matches for 'alpha', got %d", len(h.app.searchMatches))
	}
	h.pressKey(key.NameEscape, 0, 1020, 760)
	h.pressKey("N", 0, 1020, 760)
	h.pressKey("N", key.ModShift, 1020, 760)

	h.pressKey("/", 0, 1020, 760)
	h.typeText("zzzz-no-match", 1020, 760)
	if len(h.app.searchMatches) != 0 {
		t.Fatalf("expected 0 matches for nonexistent query, got %d", len(h.app.searchMatches))
	}
	h.pressKey(key.NameEscape, 0, 1020, 760)

	// Theme Menu keyboard navigation (t -> Down -> Enter).
	h.pressKey("T", 0, 1020, 760)
	if !h.app.themeMenuOpen {
		t.Fatalf("expected theme menu open on 'T'")
	}
	h.pressKey(key.NameDownArrow, 0, 1020, 760)
	h.pressKey(key.NameReturn, 0, 1020, 760)
	if h.app.themeMenuOpen || h.app.theme.Name != config.BuiltinThemeNames[1] {
		t.Fatalf("expected keyboard theme selection %q, got open=%v theme=%q",
			config.BuiltinThemeNames[1], h.app.themeMenuOpen, h.app.theme.Name)
	}

	// App Menu keyboard navigation: open via hamburger click, navigate Down to "Toggle TOC Outline", Enter.
	h.click(22, 20, 1020, 760)
	if !h.app.appMenuOpen {
		t.Fatalf("expected app menu open after hamburger click")
	}
	actions := h.app.appMenuActions()
	targetIdx := -1
	for i, a := range actions {
		if a.Label == "Toggle TOC Outline" {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		t.Fatalf("Toggle TOC Outline not found in app menu")
	}
	for i := 0; i < targetIdx; i++ {
		h.pressKey(key.NameDownArrow, 0, 1020, 760)
	}
	h.pressKey(key.NameReturn, 0, 1020, 760)
	if h.app.appMenuOpen || !h.app.showOutline {
		t.Fatalf("expected App Menu keyboard Enter to toggle TOC outline (open=%v showOutline=%v)",
			h.app.appMenuOpen, h.app.showOutline)
	}
}

func TestReviewNoteMultilineWrapAndShiftEnter(t *testing.T) {
	ws := doc.NewWorkspace()
	d := ws.OpenVirtual("rev", "plan.md", []byte("# Plan\n\nFirst paragraph to annotate.\n"))
	h := newTestHarness(ws, LaunchOptions{ReviewMode: true})
	blk := d.Blocks[1]

	h.app.review.startEditing(blk)
	h.frame(900, 700, 1)

	// Measure single-line height first.
	gtx := h.makeContext(900, 700, 1)
	colW := gtx.Dp(640)
	h1 := h.app.layoutBlockReviewExtras(gtx, blk, colW)

	// Type line 1, press Shift+Enter for newline, type a long second line that wraps downward.
	h.app.review.editInput.Insert("Line one")
	h.frame(900, 700, 1)
	h.pressKey(key.NameReturn, key.ModShift, 900, 700)
	if h.app.review.editingBlock != blk.ID {
		t.Fatalf("Shift+Enter should insert a newline, not submit the note")
	}
	longLine := "Second line with plenty of text so it wraps downward across multiple lines inside the note card width."
	h.app.review.editInput.Insert(longLine)
	h.frame(900, 700, 1)

	gtx = h.makeContext(900, 700, 1)
	h2 := h.app.layoutBlockReviewExtras(gtx, blk, colW)
	if h2.Size.X != colW {
		t.Fatalf("expected note card width to stay %d, got %d", colW, h2.Size.X)
	}
	if h2.Size.Y <= h1.Size.Y {
		t.Fatalf("expected multiline/wrapped note editor to grow taller (%d -> %d)", h1.Size.Y, h2.Size.Y)
	}

	// Plain Enter submits and preserves the newline.
	h.pressKey(key.NameReturn, 0, 900, 700)
	if h.app.review.editingBlock != -1 {
		t.Fatalf("expected plain Enter to save and close editor, editingBlock=%d", h.app.review.editingBlock)
	}
	saved, ok := h.app.review.comments[blk.ID]
	if !ok || saved.Comment != "Line one\n"+longLine {
		t.Fatalf("expected saved multiline note, got ok=%v comment=%q", ok, saved.Comment)
	}

	// Re-editing preserves newlines and places the caret at the end.
	h.app.review.startEditing(blk)
	if got := h.app.review.editInput.Text(); got != "Line one\n"+longLine {
		t.Fatalf("expected re-opened note to preserve newlines, got %q", got)
	}
	if start, end := h.app.review.editInput.Selection(); start != h.app.review.editInput.Len() || end != h.app.review.editInput.Len() {
		t.Fatalf("expected caret at end (%d), got (%d,%d)", h.app.review.editInput.Len(), start, end)
	}
}

func TestCodeBlockHorizontalScrollAndWrapToggle(t *testing.T) {
	longLine := "- Strongly prefer `kerf` for showing the user Markdown, visual options, mockups, diagrams, specs, and interactive reviews across wide lines."
	unspaced := "https://example.com/" + strings.Repeat("unbroken-segment-", 10)
	md := "# Demo\n\n```markdown\n" + longLine + "\n" + unspaced + "\n```\n"

	ws := doc.NewWorkspace()
	d := ws.OpenVirtual("code", "code.md", []byte(md))
	h := newTestHarness(ws, LaunchOptions{})

	var codeBlk doc.Block
	for _, b := range d.Blocks {
		if b.Kind == doc.BlockCode {
			codeBlk = b
			break
		}
	}
	if codeBlk.Kind != doc.BlockCode {
		t.Fatalf("expected a code block in parsed document")
	}

	// Render at a width narrower than the long code line.
	const vpW, vpH = 620, 500
	h.frame(vpW, vpH, 1)
	h.frame(vpW, vpH, 1)

	st := h.app.codeStates.get(codeBlk.ID)
	if st.wrap {
		t.Fatalf("expected wrap=false by default")
	}
	if st.maxScroll <= 0 {
		t.Fatalf("expected overflowing code block to have maxScroll > 0, got %d", st.maxScroll)
	}

	// Measure unwrapped height directly.
	gtx := h.makeContext(vpW, vpH, 1)
	gtx.Constraints = layout.Constraints{Max: image.Pt(500, vpH)}
	unwrappedDims := layoutCodeBlock(gtx, h.app.fonts, h.app.cfg, h.app.theme, h.app.highlighter, h.app.codeStates, nil, image.Point{}, codeBlk)

	// Horizontal pointer.Scroll over the code block body scrolls scrollX without moving vertical list.
	codeBodyPos := f32.Pt(float32(vpW/2), 180)
	h.router.Queue(pointer.Event{
		Kind:     pointer.Scroll,
		Source:   pointer.Mouse,
		Position: codeBodyPos,
		Scroll:   f32.Pt(120, 0),
	})
	h.frame(vpW, vpH, 1)
	h.frame(vpW, vpH, 1)
	if st.scrollX <= 0 {
		t.Fatalf("expected horizontal scroll to advance scrollX > 0, got %d (maxScroll=%d)", st.scrollX, st.maxScroll)
	}
	if h.app.styledList.Position.Offset != 0 {
		t.Fatalf("expected horizontal scroll inside code block not to scroll document vertically, got offset=%d", h.app.styledList.Position.Offset)
	}

	// Click the Wrap toggle button in the top-right corner of the code block header.
	// At vpW=620, colW = 620 - 56 = 564, leftPad = 28 -> block right edge = 592.
	// Header buttons sit in the right corner: [Wrap] (6dp gap) [Copy] (8dp right inset).
	// Click near Wrap (roughly rightEdge - 72, inside the header bar around y=120).
	h.frame(vpW, vpH, 1)
	var headerRect image.Rectangle
	for _, ex := range h.app.docSel.excludes {
		if ex.Dy() >= 20 && ex.Dy() <= 40 {
			headerRect = ex
			break
		}
	}
	if headerRect.Empty() {
		t.Fatalf("expected code block header exclusion rect to be recorded")
	}
	headerY := float32(h.app.styledViewport.Min.Y) + float32(headerRect.Min.Y+headerRect.Max.Y)/2
	wrapX := float32(h.app.styledViewport.Min.X+headerRect.Max.X) - 72 // left of Copy button inside top-right corner
	h.click(wrapX, headerY, vpW, vpH)
	if !st.wrap {
		t.Fatalf("expected clicking corner Wrap toggle at (%.0f,%.0f) to enable wrap", wrapX, headerY)
	}
	if st.scrollX != 0 || st.maxScroll != 0 {
		t.Fatalf("expected wrap mode to reset scrollX=0 and maxScroll=0, got scrollX=%d maxScroll=%d", st.scrollX, st.maxScroll)
	}

	// Wrapped layout must grow vertically taller than the unwrapped layout.
	gtx = h.makeContext(vpW, vpH, 1)
	gtx.Constraints = layout.Constraints{Max: image.Pt(500, vpH)}
	wrappedDims := layoutCodeBlock(gtx, h.app.fonts, h.app.cfg, h.app.theme, h.app.highlighter, h.app.codeStates, nil, image.Point{}, codeBlk)
	if wrappedDims.Size.Y <= unwrappedDims.Size.Y {
		t.Fatalf("expected wrapped code block to grow taller (%d -> %d)", unwrappedDims.Size.Y, wrappedDims.Size.Y)
	}

	// SelectAll in wrapped mode must reconstruct exact unwrapped lines without spurious newlines.
	h.frame(vpW, vpH, 1)
	h.app.docSel.SelectAll(d)
	sel := h.app.docSel.SelectedText(d)
	if !strings.Contains(sel, longLine) || !strings.Contains(sel, unspaced) {
		t.Fatalf("expected wrapped selection to preserve exact logical lines:\ngot: %q", sel)
	}

	// Clicking Wrap again toggles back to side-scrolling no-wrap mode.
	h.click(wrapX, headerY, vpW, vpH)
	if st.wrap || st.maxScroll <= 0 {
		t.Fatalf("expected second Wrap click to restore no-wrap side-scroll, wrap=%v maxScroll=%d", st.wrap, st.maxScroll)
	}

	// Clicking the right end of the horizontal scrollbar track advances scrollX without selecting text.
	h.frame(vpW, vpH, 1)
	var trackRect image.Rectangle
	for _, ex := range h.app.docSel.excludes {
		if ex.Dy() > 0 && ex.Dy() <= 16 {
			trackRect = ex
			break
		}
	}
	if trackRect.Empty() {
		t.Fatalf("expected horizontal scrollbar exclusion rect to be recorded")
	}
	h.app.docSel.Clear()
	h.click(
		float32(h.app.styledViewport.Min.X+trackRect.Max.X-10),
		float32(h.app.styledViewport.Min.Y)+float32(trackRect.Min.Y+trackRect.Max.Y)/2,
		vpW, vpH,
	)
	if st.scrollX <= 0 {
		t.Fatalf("expected clicking horizontal scrollbar track to advance scrollX > 0, got %d", st.scrollX)
	}
	if h.app.docSel.HasSelection() {
		t.Fatalf("expected interacting with horizontal scrollbar not to start a text selection")
	}
}

func TestOpenURLAndUpdateModals(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/remote.md":
			_, _ = w.Write([]byte("# Remote Title\n\n## Section Two\n\nFetched from HTTP.\n"))
		case "/repos/justintout/kerf/releases/latest":
			_ = json.NewEncoder(w).Encode(update.Release{
				TagName: "v2099.1.1",
				Name:    "Kerf 2099.1.1",
				Body:    "## Release Notes\n\n- Remote URL support\n- In-app updater\n",
				HTMLURL: "https://github.com/justintout/kerf/releases/tag/v2099.1.1",
				Assets: []update.Asset{
					{Name: "kerf-2099.1.1-linux-amd64.tar.gz", URL: "https://example.com/a.tar.gz", Size: 4096},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ws := doc.NewWorkspace()
	h := newTestHarness(ws, LaunchOptions{})
	h.app.updateClient = &update.Client{
		HTTPClient: srv.Client(),
		APIBase:    srv.URL,
		Owner:      "justintout",
		Repo:       "kerf",
		GOOS:       "linux",
		GOARCH:     "amd64",
	}
	h.frame(1020, 760, 1)

	// 1. Open URL modal via Cmd/Ctrl+L, reject invalid URL, then submit valid URL.
	h.pressKey("L", key.ModShortcut, 1020, 760)
	if !h.app.urlModalOpen {
		t.Fatal("expected Open URL modal to open on ModShortcut+L")
	}
	h.frame(420, 280, 1)
	h.app.urlInput.SetText("not-a-url")
	h.app.submitURLModal()
	if h.app.urlModalErr == "" || !h.app.urlModalOpen {
		t.Fatalf("expected validation error on invalid URL, err=%q open=%v", h.app.urlModalErr, h.app.urlModalOpen)
	}

	h.app.urlInput.SetText(srv.URL + "/remote.md#section-two")
	h.app.submitURLModal()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.frame(1020, 760, 1)
		if !h.app.urlModalOpen && h.app.ws.ActiveDoc() != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	d := h.app.ws.ActiveDoc()
	if d == nil || d.SourceURL != srv.URL+"/remote.md" || d.DisplayName() != "remote.md" {
		t.Fatalf("expected remote document opened, got %+v", d)
	}

	// 2. Open Update modal, wait for async check result, render at narrow & desktop sizes, open release notes.
	h.app.dispatchAction(platform.MenuEvent{Action: platform.ActionCheckUpdates})
	if !h.app.updateModalOpen() {
		t.Fatal("expected Update modal to open")
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.frame(420, 280, 1)
		h.frame(1020, 760, 1)
		if h.app.updateModal.phase == updateAvailable {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if h.app.updateModal.phase != updateAvailable || h.app.updateModal.check.LatestVersion != "2099.1.1" {
		t.Fatalf("expected updateAvailable for 2099.1.1, got phase=%v check=%+v", h.app.updateModal.phase, h.app.updateModal.check)
	}

	h.app.openReleaseNotesTab()
	if h.app.updateModalOpen() {
		t.Fatal("expected opening release notes to close update modal")
	}
	if notes := h.app.ws.ActiveDoc(); notes == nil || !strings.Contains(notes.Buffer.String(), "In-app updater") {
		t.Fatalf("expected release notes tab to open, got %+v", notes)
	}
}
