package ui

import (
	"context"
	"fmt"
	"image"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/highlight"
	"github.com/justintout/kerf/internal/ipc"
	"github.com/justintout/kerf/internal/platform"
	"github.com/justintout/kerf/internal/update"
	"github.com/justintout/kerf/internal/watch"
)

// LaunchOptions passes initial runtime flags from CLI into the UI shell.
type LaunchOptions struct {
	ConfigPath    string
	WindowTitle   string
	InitialAnchor string
	InitialLine   int
	EnableIPC     bool
	IPCAddr       string
	StdinStream   io.Reader
	StdinTitle    string
	Follow        bool
	ReviewMode    bool
}

// App is the top-level Gio immediate-mode viewer state.
type App struct {
	window      *app.Window
	cfg         config.Config
	defaultSize float32
	theme       config.Theme
	fonts       *FontSet
	ws          *doc.Workspace
	opts        LaunchOptions

	mode        config.ViewMode
	chrome      config.ChromeMode
	showFiles   bool
	showOutline bool

	highlighter   *highlight.Cache
	images        *ImageCache
	docSel        *docSelection
	codeStates    *codeStatePool
	mermaidStates *mermaidPool
	watcher       *watch.Watcher
	ipcServer     *ipc.Server
	actions       chan func()

	// Scroll & editor state
	styledList      widget.List
	tabList         widget.List
	fileList        widget.List
	outlineList     widget.List
	paletteList     widget.List
	helpList        widget.List
	rawEditor       widget.Editor
	rawNeedFocus    bool
	rawDocID        string
	lastSyncedBlock int

	// Toolbar & welcome clickables
	btnAppMenu       widget.Clickable
	btnOpenQuick     widget.Clickable
	btnSave          widget.Clickable
	btnFiles         widget.Clickable
	btnOutline       widget.Clickable
	btnSearch        widget.Clickable
	btnModeStyled    widget.Clickable
	btnModeRaw       widget.Clickable
	btnModeSplit     widget.Clickable
	btnWelcomeFile   widget.Clickable
	btnWelcomeFolder widget.Clickable
	btnWelcomeURL    widget.Clickable

	// Dynamic clickable slices (stable heap pointers so Gio event.Op tags never move)
	tabClicks       []*widget.Clickable
	tabCloseClks    []*widget.Clickable
	fileClicks      []*widget.Clickable
	outlineClicks   []*widget.Clickable
	paletteClicks   []*widget.Clickable
	themeMenuClicks []*widget.Clickable
	appMenuClicks   []*widget.Clickable
	checkboxClicks  map[uint64]*widget.Clickable

	// Review & live streaming state
	review    *reviewState
	follow    bool
	streaming bool
	streamEOF bool

	// Popover menus (Theme selector & ≡ App menu)
	menuBackdrop  widget.Clickable
	themeMenuOpen bool
	themeMenuIdx  int
	appMenuOpen   bool
	appMenuIdx    int

	// Overlays
	paletteOpen      bool
	paletteNeedFocus bool
	paletteInput     widget.Editor
	paletteIdx       int
	paletteBackdrop  widget.Clickable
	paletteCardTag   int

	searchOpen      bool
	searchNeedFocus bool
	searchInput     widget.Editor
	searchMatches   []int
	searchIdx       int

	helpOpen     bool
	helpBackdrop widget.Clickable
	helpCloseBtn widget.Clickable
	helpCardTag  int

	urlModalOpen      bool
	urlModalNeedFocus bool
	urlModalLoading   bool
	urlModalErr       string
	urlModalCancel    context.CancelFunc
	urlInput          widget.Editor
	urlBackdrop       widget.Clickable
	urlOpenBtn        widget.Clickable
	urlCancelBtn      widget.Clickable
	urlCardTag        int

	updateClient *update.Client
	updater      *updateState

	// Misc runtime feedback
	statusNotice       string
	statusNoticeUntil  time.Time
	lastSelfSave       map[string]time.Time
	copyActiveMarkdown bool
	rootKeyTag         int
	rootPressTag       int
	styledViewport     image.Rectangle
	shouldClose        bool
	dialogOpen         bool
	cliInstalled       bool

	// Multi-window coordination & draggable tab state
	mgr          *WindowManager
	winID        string
	geoMu        sync.RWMutex
	nativeHandle nativeWindowHandle
	cachedBounds screenRect
	pendingPos   *screenPoint

	tabStripRect image.Rectangle
	tabHitBoxes  []tabHitBox
	tabDrag      tabDragState
	extDrop      externalDropHover
}

// NewApp creates the immediate-mode UI shell ready to paint Frame 1 immediately.
func NewApp(cfg config.Config, ws *doc.Workspace, opts LaunchOptions) *App {
	a := &App{
		window:          new(app.Window),
		cfg:             cfg,
		defaultSize:     cfg.Typography.FontSize,
		theme:           cfg.ActiveTheme(),
		fonts:           NewFontSet(cfg.Typography),
		ws:              ws,
		opts:            opts,
		mode:            cfg.Layout.DefaultMode,
		chrome:          cfg.Layout.Chrome,
		showFiles:       cfg.Layout.ShowFileDrawer || len(ws.Files) > 0,
		showOutline:     cfg.Layout.ShowOutline,
		codeStates:      newCodeStatePool(),
		mermaidStates:   newMermaidPool(),
		checkboxClicks:  make(map[uint64]*widget.Clickable),
		lastSelfSave:    make(map[string]time.Time),
		review:          newReviewState(opts.ReviewMode),
		follow:          opts.Follow,
		actions:         make(chan func(), 64),
		lastSyncedBlock: -1,
		updateClient:    update.DefaultClient(),
	}
	a.styledList.Axis = layout.Vertical
	a.tabList.Axis = layout.Horizontal
	a.fileList.Axis = layout.Vertical
	a.outlineList.Axis = layout.Vertical
	a.paletteList.Axis = layout.Vertical
	a.helpList.Axis = layout.Vertical

	invalidate := func() {
		a.window.Invalidate()
	}
	a.highlighter = highlight.NewCache(invalidate)
	a.images = newImageCache(invalidate)
	a.docSel = newDocSelection(func(msg string) {
		a.notify(msg)
	})

	title := opts.WindowTitle
	if title == "" {
		if d := ws.ActiveDoc(); d != nil {
			title = d.DisplayName() + " — kerf"
		} else {
			title = "kerf"
		}
	}
	winOpts := []app.Option{
		app.Title(title),
		app.Size(unit.Dp(cfg.Window.Width), unit.Dp(cfg.Window.Height)),
		app.MinSize(unit.Dp(420), unit.Dp(280)),
	}
	if cfg.Window.TopMost {
		winOpts = append(winOpts, app.TopMost(true))
	}
	a.window.Option(winOpts...)

	if d := ws.ActiveDoc(); d != nil {
		if opts.InitialAnchor != "" {
			a.jumpToAnchor(d, opts.InitialAnchor)
		} else if opts.InitialLine > 0 {
			a.jumpToLine(d, opts.InitialLine)
		}
	}

	return a
}

// Run starts background watchers/IPC/native menu asynchronously and drives the Gio frame loop.
func (a *App) Run() error {
	go a.startBackgroundServices()
	defer a.shutdownBackgroundServices()

	benchFrame1 := os.Getenv("KERF_BENCH_FRAME1") == "1"
	var ops op.Ops
	for {
		switch e := a.window.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ViewEvent:
			h := captureViewHandle(e)
			var movePos *screenPoint
			a.geoMu.Lock()
			a.nativeHandle = h
			if h.valid && a.pendingPos != nil {
				p := *a.pendingPos
				movePos = &p
				a.pendingPos = nil
			}
			a.geoMu.Unlock()
			if h.valid {
				a.window.Run(func() {
					if movePos != nil {
						platformMoveWindow(h, movePos.X, movePos.Y)
					}
					if b := platformQueryWindowBounds(h); b.Valid {
						a.setCachedBounds(b)
					}
				})
			}
		case app.ConfigEvent:
			if e.Config.Focused && a.mgr != nil {
				a.mgr.setFocused(a)
			}
			a.geoMu.RLock()
			h := a.nativeHandle
			a.geoMu.RUnlock()
			if h.valid {
				a.window.Run(func() {
					if b := platformQueryWindowBounds(h); b.Valid {
						a.setCachedBounds(b)
					}
				})
			}
		case app.FrameEvent:
			a.drainActions()
			if a.shouldClose {
				a.window.Perform(system.ActionClose)
				a.shouldClose = false
			}
			gtx := app.NewContext(&ops, e)
			a.layout(gtx)
			e.Frame(gtx.Ops)
			if a.shouldClose {
				a.window.Perform(system.ActionClose)
				a.shouldClose = false
			}
			if benchFrame1 {
				os.Exit(0)
			}
		}
	}
}

func (a *App) post(fn func()) {
	select {
	case a.actions <- fn:
		a.window.Invalidate()
	default:
	}
}

func (a *App) drainActions() {
	for {
		select {
		case fn := <-a.actions:
			fn()
		default:
			return
		}
	}
}

func (a *App) startBackgroundServices() {
	// 1. Native macOS top menu bar (managed by WindowManager when multi-window is active)
	if a.mgr == nil {
		platform.InstallNativeMenu(config.BuiltinThemeNames, func(ev platform.MenuEvent) {
			a.post(func() {
				a.dispatchAction(ev)
			})
		})
	}
	installed := platform.IsCLIInstalled()
	a.post(func() {
		a.cliInstalled = installed
	})

	// 1a. Quiet background update check (release builds only; sets tiny footer tag if newer).
	a.post(func() {
		a.checkForUpdates(true)
	})

	// 1b. Non-blocking incremental stdin streaming (if piped)
	if a.opts.StdinStream != nil {
		a.startStdinStream(a.opts.StdinStream, a.opts.StdinTitle)
	}

	// 2. Debounced file + config watcher
	if w, err := watch.New(45 * time.Millisecond); err == nil {
		a.watcher = w
		if a.opts.ConfigPath != "" {
			_ = w.WatchFile(a.opts.ConfigPath, watch.KindConfig)
		}
		if a.cfg.Behavior.Watch {
			for _, p := range a.ws.WatchPaths() {
				_ = w.WatchFile(p, watch.KindFile)
			}
		}
		go func() {
			for ev := range w.Events() {
				evCopy := ev
				a.post(func() {
					switch evCopy.Kind {
					case watch.KindConfig:
						if t, ok := a.lastSelfSave[evCopy.Path]; ok && time.Since(t) < 600*time.Millisecond {
							return
						}
						a.reloadConfig()
						if tab := a.ws.FindTabByPath(evCopy.Path); tab != nil && !tab.Dirty {
							if _, ok, err := a.ws.ReloadFile(evCopy.Path); err == nil && ok {
								a.rawDocID = ""
							}
						}
					case watch.KindFile:
						if a.cfg.Behavior.Watch {
							if t, ok := a.lastSelfSave[evCopy.Path]; ok && time.Since(t) < 600*time.Millisecond {
								return
							}
							if tab := a.ws.FindTabByPath(evCopy.Path); tab != nil && tab.Dirty {
								a.notify("Changed on disk (unsaved edits kept)")
								return
							}
							if _, ok, err := a.ws.ReloadFile(evCopy.Path); err == nil && ok {
								a.rawDocID = ""
								if a.follow {
									a.scrollToBottom()
								}
								a.refreshSearch()
								a.updateWindowTitle("")
								a.notify("Reloaded " + filepath.Base(evCopy.Path))
							}
						}
					}
				})
			}
		}()
	}

	// 3. Single-instance IPC listener (managed by WindowManager when multi-window is active)
	if a.mgr == nil && a.opts.EnableIPC {
		if srv, err := ipc.Listen(a.opts.IPCAddr, func(req ipc.OpenRequest) {
			a.post(func() {
				a.applyIPCRequest(req)
			})
		}); err == nil {
			a.ipcServer = srv
		}
	}
}

// OpenURL handles OS-level file/URL open events yielded by app.Events on the main goroutine.
func (a *App) OpenURL(u *url.URL) {
	if u == nil {
		return
	}
	uCopy := *u
	// Dispatch off the main goroutine so Window.Invalidate never runs re-entrantly
	// inside Gio's global event callback.
	go a.post(func() {
		switch strings.ToLower(uCopy.Scheme) {
		case "file", "":
			p := uCopy.Path
			if unesc, err := url.PathUnescape(p); err == nil {
				p = unesc
			}
			if p != "" {
				a.openFileTab(p)
			}
		case "http", "https":
			a.openURLTab(uCopy.String(), uCopy.Fragment, 0)
		}
	})
}

func (a *App) shutdownBackgroundServices() {
	if a.watcher != nil {
		_ = a.watcher.Close()
	}
	if a.ipcServer != nil {
		_ = a.ipcServer.Close()
	}
}

func (a *App) dispatchAction(ev platform.MenuEvent) {
	switch ev.Action {
	case platform.ActionOpenFiles:
		a.promptOpenFiles()
	case platform.ActionOpenFolder:
		a.promptOpenFolder()
	case platform.ActionOpenURL:
		a.openURLModal()
	case platform.ActionCheckUpdates:
		a.checkForUpdates(false)
	case platform.ActionOpenConfig:
		a.openConfigInEditor()
	case platform.ActionCloseTab:
		if len(a.ws.Tabs) > 1 {
			a.ws.CloseTab(a.ws.Active)
			a.rawDocID = ""
			a.updateWindowTitle("")
			a.refreshSearch()
		} else {
			a.shouldClose = true
		}
	case platform.ActionReload:
		a.reloadActiveDoc()
	case platform.ActionModeStyled:
		a.mode = config.ModeStyled
	case platform.ActionModeRaw:
		a.mode = config.ModeRaw
	case platform.ActionModeSplit:
		a.mode = config.ModeSplit
	case platform.ActionToggleFiles:
		a.showFiles = !a.showFiles
	case platform.ActionToggleOutline:
		a.showOutline = !a.showOutline
	case platform.ActionCycleChrome:
		a.cycleChrome()
	case platform.ActionFind:
		a.openSearch()
	case platform.ActionPalette:
		if a.paletteOpen {
			a.closePalette()
		} else {
			a.openPalette()
		}
	case platform.ActionZoomIn:
		a.adjustFontSize(1.5)
	case platform.ActionZoomOut:
		a.adjustFontSize(-1.5)
	case platform.ActionZoomReset:
		a.resetFontSize()
	case platform.ActionSetTheme:
		if ev.Arg != "" {
			a.setTheme(ev.Arg)
		}
	case platform.ActionQuit:
		a.shouldClose = true
	case platform.ActionSave:
		a.saveActiveDoc()
	case platform.ActionSaveAs:
		a.promptSaveAs()
	case platform.ActionInstallCLI:
		a.installCLI()
	case platform.ActionNewWindow:
		if a.mgr != nil {
			a.mgr.SpawnNewEmptyWindow(a)
		}
	}
}

func (a *App) defaultDialogDir() string {
	if d := a.ws.ActiveDoc(); d != nil && d.BaseDir != "" {
		return d.BaseDir
	}
	if a.ws.RootDir != "" {
		return a.ws.RootDir
	}
	wd, _ := os.Getwd()
	return wd
}

func (a *App) promptOpenFiles() {
	if a.dialogOpen {
		return
	}
	a.dialogOpen = true
	dir := a.defaultDialogDir()
	go func() {
		paths, err := platform.OpenFiles(dir)
		a.post(func() {
			a.dialogOpen = false
			if err != nil {
				a.notify("Open error: " + err.Error())
				return
			}
			for _, p := range paths {
				a.openFileTab(p)
			}
		})
	}()
}

func (a *App) promptOpenFolder() {
	if a.dialogOpen {
		return
	}
	a.dialogOpen = true
	dir := a.defaultDialogDir()
	go func() {
		folder, err := platform.OpenFolder(dir)
		a.post(func() {
			a.dialogOpen = false
			if err != nil {
				a.notify("Folder error: " + err.Error())
				return
			}
			if folder == "" {
				return
			}
			a.ws.SetDirectory(folder)
			a.showFiles = true
			if len(a.ws.Files) > 0 {
				a.openFileTab(a.ws.Files[0].Path)
			}
			a.notify("Folder: " + filepath.Base(folder))
		})
	}()
}

func (a *App) activeConfigPath() string {
	p := a.opts.ConfigPath
	if p == "" {
		p = config.DefaultPath()
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

func (a *App) isConfigPath(p string) bool {
	if p == "" {
		return false
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	return abs == a.activeConfigPath()
}

func (a *App) openConfigInEditor() {
	path, err := platform.EnsureConfigFile(a.opts.ConfigPath)
	if err != nil {
		a.notify("Config error: " + err.Error())
		return
	}
	a.opts.ConfigPath = path
	if a.watcher != nil {
		_ = a.watcher.WatchFile(path, watch.KindConfig)
	}
	a.openFileTab(path)
	a.mode = config.ModeRaw
	a.rawNeedFocus = true
	a.notify("Editing " + filepath.Base(path) + " (" + modLabel() + "S to save)")
}

func (a *App) installCLI() {
	if a.dialogOpen {
		return
	}
	a.dialogOpen = true
	go func() {
		res, err := platform.InstallCLI()
		installed := platform.IsCLIInstalled()
		a.post(func() {
			a.dialogOpen = false
			a.cliInstalled = installed
			if err != nil {
				a.notify("CLI install error: " + err.Error())
				return
			}
			if res.Canceled {
				return
			}
			switch {
			case res.NeedsNewShell:
				a.notify("Installed CLI (open a new terminal)")
			case res.NeedsPathHint:
				a.notify("Installed " + res.Path + " (add dir to PATH)")
			default:
				a.notify("Installed CLI: " + res.Path)
			}
		})
	}()
}

func (a *App) applyIPCRequest(req ipc.OpenRequest) {
	if req.Theme != "" {
		a.setTheme(req.Theme)
	}
	if req.Mode != "" {
		switch config.ViewMode(strings.ToLower(req.Mode)) {
		case config.ModeStyled, config.ModeRaw, config.ModeSplit:
			a.mode = config.ViewMode(strings.ToLower(req.Mode))
		}
	}
	if req.Chrome != "" {
		switch config.ChromeMode(strings.ToLower(req.Chrome)) {
		case config.ChromeFull, config.ChromeMinimal, config.ChromeZen:
			a.chrome = config.ChromeMode(strings.ToLower(req.Chrome))
		}
	}
	if req.Watch != nil {
		a.cfg.Behavior.Watch = *req.Watch
	}
	if len(req.Paths) > 0 {
		var localPaths, remoteURLs []string
		for _, p := range req.Paths {
			if doc.IsRemoteURL(p) {
				remoteURLs = append(remoteURLs, p)
			} else {
				localPaths = append(localPaths, p)
			}
		}
		if len(localPaths) > 0 {
			if err := a.ws.OpenInputs(localPaths); err == nil {
				if len(a.ws.Files) > 0 {
					a.showFiles = true
				}
				a.watchActivePaths()
			}
		}
		for _, u := range remoteURLs {
			a.openURLTab(u, req.Anchor, req.Line)
		}
	}
	if req.StdinContent != "" {
		title := req.Title
		if title == "" {
			title = "stdin.md"
		}
		a.ws.OpenVirtual("stdin:"+title, title, []byte(req.StdinContent))
	}
	a.rawDocID = ""
	if d := a.ws.ActiveDoc(); d != nil {
		if req.Anchor != "" {
			a.jumpToAnchor(d, req.Anchor)
		} else if req.Line > 0 {
			a.jumpToLine(d, req.Line)
		}
		a.updateWindowTitle(req.Title)
	}
	a.refreshSearch()
	a.window.Perform(system.ActionRaise)
}

func (a *App) layout(gtx layout.Context) {
	a.drainActions()

	if a.copyActiveMarkdown {
		a.copyActiveMarkdown = false
		if d := a.ws.ActiveDoc(); d != nil {
			gtx.Execute(clipboard.WriteCmd{
				Type: "application/text",
				Data: io.NopCloser(strings.NewReader(d.Buffer.String())),
			})
			a.notify("Copied markdown")
		}
	}

	// Process toolbar & welcome clicks
	if a.btnAppMenu.Clicked(gtx) {
		a.appMenuOpen = !a.appMenuOpen
		a.appMenuIdx = 0
		a.themeMenuOpen = false
	}
	if a.btnOpenQuick.Clicked(gtx) || a.btnWelcomeFile.Clicked(gtx) {
		a.closePopovers()
		a.promptOpenFiles()
	}
	if a.btnSave.Clicked(gtx) {
		a.closePopovers()
		a.saveActiveDoc()
	}
	if a.btnWelcomeFolder.Clicked(gtx) {
		a.closePopovers()
		a.promptOpenFolder()
	}
	if a.btnWelcomeURL.Clicked(gtx) {
		a.closePopovers()
		a.openURLModal()
	}
	if a.btnFiles.Clicked(gtx) {
		a.closePopovers()
		a.showFiles = !a.showFiles
	}
	if a.btnOutline.Clicked(gtx) {
		a.closePopovers()
		a.showOutline = !a.showOutline
	}
	if a.btnSearch.Clicked(gtx) {
		a.closePopovers()
		if a.searchOpen {
			a.closeSearch()
		} else {
			a.openSearch()
		}
	}

	// Root pass-through press monitor: clicking ANYWHERE outside the Styled document
	// viewport (top bar, tabs, drawers, outline, status bar, menus) unhighlights immediately!
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &a.rootPressTag,
			Kinds:  pointer.Press,
		})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Press && pe.Buttons.Contain(pointer.ButtonPrimary) {
			pt := image.Pt(int(pe.Position.X), int(pe.Position.Y))
			if !pt.In(a.styledViewport) {
				a.docSel.Clear()
			}
		}
	}

	// Global keyboard scope + root pass-through press monitor on the full window area.
	fullWin := image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	area := clip.Rect(fullWin).Push(gtx.Ops)
	event.Op(gtx.Ops, &a.rootKeyTag)
	a.handleKeys(gtx)
	area.Pop()

	// Process tab drag gestures in root window coordinates before laying out chrome.
	a.handleTabDrag(gtx)

	d := a.ws.ActiveDoc()

	// Track exact styled viewport rect in window coordinates so clicks outside it clear selection.
	var topBarH, fileDrawerW int

	// Main vertical shell: TopBar + Body + StatusBar
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := a.layoutTopBar(gtx)
			topBarH = dims.Size.Y
			return dims
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !a.showFiles || a.chrome == config.ChromeZen {
						return layout.Dimensions{}
					}
					dims := a.layoutFileDrawer(gtx)
					fileDrawerW = dims.Size.X
					return dims
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					switch a.mode {
					case config.ModeRaw:
						a.styledViewport = image.Rectangle{}
						return a.layoutRawView(gtx, d)
					case config.ModeSplit:
						dims := a.layoutSplitView(gtx, d)
						a.styledViewport = image.Rect(fileDrawerW, topBarH, fileDrawerW+int(float32(dims.Size.X)*0.52), topBarH+dims.Size.Y)
						return dims
					default:
						dims := a.layoutStyledView(gtx, d)
						a.styledViewport = image.Rect(fileDrawerW, topBarH, fileDrawerW+dims.Size.X, topBarH+dims.Size.Y)
						return dims
					}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !a.showOutline || a.chrome == config.ChromeZen {
						return layout.Dimensions{}
					}
					return a.layoutOutlineDrawer(gtx, d)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutReviewBar(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutStatusBar(gtx, d)
		}),
	)

	// Floating overlays painted last on top of document content.
	if a.searchOpen {
		a.layoutSearchOverlay(gtx)
	}
	if a.themeMenuOpen {
		a.layoutThemeMenuOverlay(gtx)
	}
	if a.appMenuOpen {
		a.layoutAppMenuOverlay(gtx)
	}
	if a.paletteOpen {
		a.layoutPaletteOverlay(gtx)
	}
	if a.helpOpen {
		a.layoutHelpOverlay(gtx)
	}
	if a.urlModalOpen {
		a.layoutURLModalOverlay(gtx)
	}
	a.layoutTabDragOverlay(gtx)

	// Register root pass-through tab drag monitor and press monitor AFTER all chrome & overlays.
	a.registerTabDragInput(gtx, fullWin)
	pArea := clip.Rect(fullWin).Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.rootPressTag)
	pass.Pop()
	pArea.Pop()
}

func (a *App) scrollBlocks(delta int) {
	d := a.ws.ActiveDoc()
	if d == nil || len(d.Blocks) == 0 {
		return
	}
	next := a.styledList.Position.First + delta
	if next < 0 {
		next = 0
	}
	if next >= len(d.Blocks) {
		next = len(d.Blocks) - 1
	}
	a.styledList.Position.First = next
	a.styledList.Position.Offset = 0
}

func (a *App) handleLink(target string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return
	}
	if strings.HasPrefix(target, "#") {
		a.jumpToAnchor(a.ws.ActiveDoc(), target)
		return
	}
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
		if a.cfg.Behavior.OpenLinksExt {
			openExternalURL(target)
			a.notify("Opened link")
		}
		return
	}
	if d := a.ws.ActiveDoc(); d != nil && d.SourceURL != "" {
		if resolved, frag, err := doc.ResolveRelativeURL(d.SourceURL, target); err == nil {
			if doc.IsMarkdownURL(resolved) {
				a.openURLTab(resolved, frag, 0)
			} else if a.cfg.Behavior.OpenLinksExt {
				openExternalURL(resolved)
				a.notify("Opened link")
			}
		}
		return
	}
	pathPart := target
	anchor := ""
	if idx := strings.IndexByte(target, '#'); idx >= 0 {
		pathPart = target[:idx]
		anchor = target[idx:]
	}
	if d := a.ws.ActiveDoc(); d != nil && d.BaseDir != "" && !filepath.IsAbs(pathPart) {
		pathPart = filepath.Join(d.BaseDir, pathPart)
	}
	pathPart = filepath.Clean(pathPart)
	if info, err := os.Stat(pathPart); err == nil && !info.IsDir() {
		if doc.IsMarkdownExt(pathPart) {
			a.openFileTab(pathPart)
			if anchor != "" {
				a.jumpToAnchor(a.ws.ActiveDoc(), anchor)
			}
		} else {
			platform.OpenInSystem(pathPart)
			a.notify("Opened " + filepath.Base(pathPart))
		}
	}
}

// ReviewResult returns the structured review outcome for --review mode.
func (a *App) ReviewResult() ReviewResult {
	if a.review == nil {
		return ReviewResult{Decision: DecisionDismissed}
	}
	return a.review.buildResult(a.ws.ActiveDoc())
}

func (a *App) checkboxClick(blockID, itemIdx int) *widget.Clickable {
	k := (uint64(uint32(blockID)) << 32) | uint64(uint32(itemIdx))
	c, ok := a.checkboxClicks[k]
	if !ok {
		c = new(widget.Clickable)
		a.checkboxClicks[k] = c
	}
	return c
}

func (a *App) openFileTab(path string) {
	if _, err := a.ws.OpenFile(path); err != nil {
		a.notify("Open failed: " + err.Error())
		return
	}
	a.docSel.Clear()
	a.rawDocID = ""
	a.styledList.Position.First = 0
	a.styledList.Position.Offset = 0
	a.watchActivePaths()
	a.updateWindowTitle("")
	a.refreshSearch()
}

func (a *App) selectTab(idx int) {
	if idx < 0 || idx >= len(a.ws.Tabs) {
		return
	}
	a.ws.Active = idx
	a.docSel.Clear()
	a.rawDocID = ""
	a.styledList.Position.First = 0
	a.styledList.Position.Offset = 0
	a.updateWindowTitle("")
	a.refreshSearch()
}

func (a *App) receiveTab(d *doc.Document, insertAt int) {
	if d == nil {
		return
	}
	a.ws.InsertTab(d, insertAt)
	a.docSel.Clear()
	a.rawDocID = ""
	a.styledList.Position.First = 0
	a.styledList.Position.Offset = 0
	a.watchActivePaths()
	a.updateWindowTitle("")
	a.refreshSearch()
}

func (a *App) afterTabDetached() {
	a.docSel.Clear()
	a.rawDocID = ""
	a.styledList.Position.First = 0
	a.styledList.Position.Offset = 0
	if len(a.ws.Tabs) == 0 {
		a.shouldClose = true
		return
	}
	a.updateWindowTitle("")
	a.refreshSearch()
}

func (a *App) setCachedBounds(r screenRect) {
	a.geoMu.Lock()
	a.cachedBounds = r
	a.geoMu.Unlock()
}

func (a *App) getCachedBounds() screenRect {
	a.geoMu.RLock()
	r := a.cachedBounds
	a.geoMu.RUnlock()
	return r
}

func (a *App) windowInfoSnapshot() (ipc.WindowInfo, bool) {
	a.geoMu.RLock()
	h := a.nativeHandle
	b := a.cachedBounds
	a.geoMu.RUnlock()

	if h.valid {
		a.window.Run(func() {
			if live := platformQueryWindowBounds(h); live.Valid {
				b = live
				a.setCachedBounds(live)
			}
		})
	}
	if !b.Valid {
		return ipc.WindowInfo{}, false
	}
	return ipc.WindowInfo{
		WindowID:   a.winID,
		OSWindowID: b.OSWindowID,
		X:          b.X,
		Y:          b.Y,
		W:          b.W,
		H:          b.H,
		Scale:      b.Scale,
		TabBarH:    40,
		TabCount:   len(a.ws.Tabs),
	}, true
}

func (a *App) raiseNativeWindow() {
	a.geoMu.RLock()
	h := a.nativeHandle
	a.geoMu.RUnlock()
	if h.valid {
		platformRaiseWindow(h)
	}
	a.window.Perform(system.ActionRaise)
}

func (a *App) cycleTab(delta int) {
	n := len(a.ws.Tabs)
	if n <= 1 {
		return
	}
	next := (a.ws.Active + delta) % n
	if next < 0 {
		next += n
	}
	a.selectTab(next)
}

func (a *App) reloadActiveDoc() {
	d := a.ws.ActiveDoc()
	if d == nil {
		return
	}
	if d.Path != "" {
		if _, ok, err := a.ws.ReloadFile(d.Path); err == nil && ok {
			a.rawDocID = ""
			a.refreshSearch()
			a.updateWindowTitle("")
			a.notify("Reloaded " + d.DisplayName())
		}
		return
	}
	if d.SourceURL != "" {
		sourceURL := d.SourceURL
		name := d.DisplayName()
		a.notify("Reloading " + name + "…")
		go func() {
			updated, _, err := doc.FetchURL(context.Background(), sourceURL)
			a.post(func() {
				if err != nil {
					a.notify("Reload failed: " + err.Error())
					return
				}
				for i, tab := range a.ws.Tabs {
					if tab.SourceURL == sourceURL {
						updated.Revision = tab.Revision + 1
						a.ws.Tabs[i] = updated
						break
					}
				}
				a.rawDocID = ""
				a.refreshSearch()
				a.updateWindowTitle("")
				a.notify("Reloaded " + updated.DisplayName())
			})
		}()
	}
}

func (a *App) saveActiveDoc() {
	d := a.ws.ActiveDoc()
	if d == nil {
		return
	}
	if d.Path == "" {
		a.promptSaveAs()
		return
	}
	if err := d.Save(); err != nil {
		a.notify("Save error: " + err.Error())
		return
	}
	a.lastSelfSave[d.Path] = time.Now()
	a.rawDocID = rawDocKey(d)
	a.updateWindowTitle("")
	if a.isConfigPath(d.Path) {
		a.reloadConfig()
		return
	}
	a.notify("Saved " + d.DisplayName())
}

func (a *App) promptSaveAs() {
	d := a.ws.ActiveDoc()
	if d == nil || a.dialogOpen {
		return
	}
	a.dialogOpen = true
	dir := a.defaultDialogDir()
	defName := d.DisplayName()
	if defName == "" || defName == "Untitled" {
		defName = "untitled.md"
	} else if !doc.IsMarkdownExt(defName) {
		defName += ".md"
	}
	targetDoc := d
	go func() {
		path, err := platform.SaveFile(dir, defName)
		a.post(func() {
			a.dialogOpen = false
			if err != nil {
				a.notify("Save error: " + err.Error())
				return
			}
			if path == "" {
				return
			}
			if err := targetDoc.SaveAs(path); err != nil {
				a.notify("Save error: " + err.Error())
				return
			}
			a.lastSelfSave[targetDoc.Path] = time.Now()
			a.rawDocID = rawDocKey(targetDoc)
			a.watchActivePaths()
			a.updateWindowTitle("")
			a.notify("Saved " + targetDoc.DisplayName())
		})
	}()
}

func (a *App) reloadConfig() {
	cfg, err := config.Load(a.activeConfigPath())
	if err != nil {
		a.notify("Config error: " + err.Error())
		return
	}
	prev := a.cfg
	a.cfg = cfg
	a.defaultSize = cfg.Typography.FontSize
	a.theme = cfg.ActiveTheme()
	a.fonts = NewFontSet(cfg.Typography)
	if cfg.Layout.Chrome != prev.Layout.Chrome {
		a.chrome = cfg.Layout.Chrome
	}
	if cfg.Layout.ShowOutline != prev.Layout.ShowOutline {
		a.showOutline = cfg.Layout.ShowOutline
	}
	if cfg.Layout.ShowFileDrawer != prev.Layout.ShowFileDrawer {
		a.showFiles = cfg.Layout.ShowFileDrawer
	}
	a.notify("Config reloaded")
}

func (a *App) watchActivePaths() {
	if a.watcher == nil || !a.cfg.Behavior.Watch {
		return
	}
	for _, p := range a.ws.WatchPaths() {
		if a.isConfigPath(p) {
			_ = a.watcher.WatchFile(p, watch.KindConfig)
			continue
		}
		_ = a.watcher.WatchFile(p, watch.KindFile)
	}
}

func (a *App) cycleMode() {
	switch a.mode {
	case config.ModeStyled:
		a.mode = config.ModeRaw
	case config.ModeRaw:
		a.mode = config.ModeSplit
	default:
		a.mode = config.ModeStyled
	}
}

func (a *App) cycleChrome() {
	switch a.chrome {
	case config.ChromeFull:
		a.chrome = config.ChromeMinimal
	case config.ChromeMinimal:
		a.chrome = config.ChromeZen
	default:
		a.chrome = config.ChromeFull
	}
}

func (a *App) setTheme(name string) {
	a.cfg.Theme = name
	a.theme = a.cfg.ActiveTheme()
	a.notify("Theme: " + a.theme.Name)
}

func (a *App) adjustFontSize(delta float32) {
	a.cfg.Typography.FontSize += delta
	a.cfg.Typography.CodeFontSize += delta * 0.9
	a.cfg.Normalize()
	a.notify(fmt.Sprintf("Font %.0fsp", a.cfg.Typography.FontSize))
}

func (a *App) resetFontSize() {
	a.cfg.Typography.FontSize = a.defaultSize
	a.cfg.Typography.CodeFontSize = a.defaultSize * 0.9
	a.cfg.Normalize()
	a.notify("Zoom reset")
}

func (a *App) updateWindowTitle(override string) {
	if override != "" {
		a.window.Option(app.Title(override))
		return
	}
	if a.opts.WindowTitle != "" {
		a.window.Option(app.Title(a.opts.WindowTitle))
		return
	}
	if d := a.ws.ActiveDoc(); d != nil {
		prefix := ""
		if d.Dirty {
			prefix = "• "
		}
		a.window.Option(app.Title(prefix + d.DisplayName() + " — kerf"))
	} else {
		a.window.Option(app.Title("kerf"))
	}
}

func (a *App) notify(msg string) {
	a.statusNotice = msg
	a.statusNoticeUntil = time.Now().Add(2200 * time.Millisecond)
	a.window.Invalidate()
}

func (a *App) tabClick(i int) *widget.Clickable {
	for len(a.tabClicks) <= i {
		a.tabClicks = append(a.tabClicks, new(widget.Clickable))
	}
	return a.tabClicks[i]
}

func (a *App) tabCloseClick(i int) *widget.Clickable {
	for len(a.tabCloseClks) <= i {
		a.tabCloseClks = append(a.tabCloseClks, new(widget.Clickable))
	}
	return a.tabCloseClks[i]
}

func (a *App) fileClick(i int) *widget.Clickable {
	for len(a.fileClicks) <= i {
		a.fileClicks = append(a.fileClicks, new(widget.Clickable))
	}
	return a.fileClicks[i]
}

func (a *App) outlineClick(i int) *widget.Clickable {
	for len(a.outlineClicks) <= i {
		a.outlineClicks = append(a.outlineClicks, new(widget.Clickable))
	}
	return a.outlineClicks[i]
}

func (a *App) paletteClick(i int) *widget.Clickable {
	for len(a.paletteClicks) <= i {
		a.paletteClicks = append(a.paletteClicks, new(widget.Clickable))
	}
	return a.paletteClicks[i]
}
