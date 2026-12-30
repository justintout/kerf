package ui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
	"github.com/justintout/kerf/internal/ipc"
	"github.com/justintout/kerf/internal/platform"
)

type screenPoint struct {
	X, Y float64
}

type remoteWindow struct {
	Endpoint ipc.PeerEndpoint
	Info     ipc.WindowInfo
}

type dropTargetKind int

const (
	dropTargetNone dropTargetKind = iota
	dropTargetLocalWindow
	dropTargetPeerWindow
	dropTargetOutside
)

type dropTarget struct {
	Kind       dropTargetKind
	LocalApp   *App
	Peer       ipc.PeerEndpoint
	PeerWindow ipc.WindowInfo
	LocalX     float64
	LocalY     float64
	ScreenX    float64
	ScreenY    float64
}

// WindowManager coordinates multiple kerf windows within one process and discovers
// windows in peer kerf processes for cross-window tab dragging.
type WindowManager struct {
	mu      sync.Mutex
	apps    []*App
	focused *App
	nextID  int

	// Process-level services shared across all windows in this process.
	servicesOnce sync.Once
	ipcServer    *ipc.Server
	peerServer   *ipc.PeerServer
	peerDir      string
	enableIPC    bool
	ipcAddr      string

	// Cached remote peer window list refreshed asynchronously during drags.
	remoteMu        sync.RWMutex
	remoteWindows   []remoteWindow
	remoteFetching  bool
	remoteLastFetch time.Time

	// Tracks the last hovered peer window so we can send hover-clear cleanly.
	hoverMu       sync.Mutex
	lastHoverPeer ipc.PeerEndpoint
	lastHoverWin  string
	hoverInFlight bool

	onCrash     func(r any, stack []byte)
	onAllClosed func(lastErr error)
	closedOnce  sync.Once
	spawnHook   func(cfg config.Config, ws *doc.Workspace, opts LaunchOptions, pos *screenPoint) *App
}

// NewWindowManager creates a multi-window coordinator.
func NewWindowManager(enableIPC bool, ipcAddr string, onCrash func(any, []byte), onAllClosed func(error)) *WindowManager {
	return &WindowManager{
		enableIPC:   enableIPC,
		ipcAddr:     ipcAddr,
		onCrash:     onCrash,
		onAllClosed: onAllClosed,
	}
}

// Register attaches an existing App to this manager without starting its event loop.
// Useful for headless tests and initial window setup.
func (m *WindowManager) Register(a *App) {
	m.mu.Lock()
	m.nextID++
	a.winID = fmt.Sprintf("w%d", m.nextID)
	a.mgr = m
	m.apps = append(m.apps, a)
	if m.focused == nil {
		m.focused = a
	}
	m.mu.Unlock()
}

// StartWindow registers a and starts its Gio window loop in a new goroutine.
func (m *WindowManager) StartWindow(a *App) {
	m.Register(a)
	m.startProcessServices()

	go func() {
		defer func() {
			if r := recover(); r != nil {
				if m.onCrash != nil {
					m.onCrash(r, debug.Stack())
				}
				os.Exit(2)
			}
		}()
		err := a.Run()
		m.unregister(a, err)
	}()
}

// SpawnWindow creates and launches a new kerf window in this process.
func (m *WindowManager) SpawnWindow(cfg config.Config, ws *doc.Workspace, opts LaunchOptions, pos *screenPoint) *App {
	// Secondary windows never own review mode or stdin streaming.
	opts.ReviewMode = false
	opts.StdinStream = nil
	opts.EnableIPC = false

	if m != nil && m.spawnHook != nil {
		return m.spawnHook(cfg, ws, opts, pos)
	}

	a := NewApp(cfg, ws, opts)
	if pos != nil {
		p := *pos
		a.geoMu.Lock()
		a.pendingPos = &p
		a.geoMu.Unlock()
	}
	if m != nil {
		m.StartWindow(a)
	}
	return a
}

// SpawnNewEmptyWindow opens a fresh window inheriting the current config and theme.
func (m *WindowManager) SpawnNewEmptyWindow(src *App) *App {
	cfg := src.cfg
	opts := LaunchOptions{
		ConfigPath: src.opts.ConfigPath,
	}
	return m.SpawnWindow(cfg, doc.NewWorkspace(), opts, nil)
}

func (m *WindowManager) unregister(a *App, runErr error) {
	m.mu.Lock()
	for i, w := range m.apps {
		if w == a {
			m.apps = append(m.apps[:i], m.apps[i+1:]...)
			break
		}
	}
	if m.focused == a {
		if len(m.apps) > 0 {
			m.focused = m.apps[0]
		} else {
			m.focused = nil
		}
	}
	remaining := len(m.apps)
	m.mu.Unlock()

	if remaining == 0 {
		m.shutdownProcessServices()
		m.closedOnce.Do(func() {
			if m.onAllClosed != nil {
				m.onAllClosed(runErr)
			}
		})
	}
}

func (m *WindowManager) setFocused(a *App) {
	if m == nil || a == nil {
		return
	}
	m.mu.Lock()
	m.focused = a
	m.mu.Unlock()
}

// ActiveApp returns the most recently focused window (or the first open window).
func (m *WindowManager) ActiveApp() *App {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.focused != nil {
		return m.focused
	}
	if len(m.apps) > 0 {
		return m.apps[0]
	}
	return nil
}

// OpenURL forwards an OS-level file/URL open event to the active window.
func (m *WindowManager) OpenURL(u *url.URL) {
	if a := m.ActiveApp(); a != nil {
		a.OpenURL(u)
	}
}

func (m *WindowManager) snapshotApps() []*App {
	m.mu.Lock()
	out := make([]*App, len(m.apps))
	copy(out, m.apps)
	m.mu.Unlock()
	return out
}

func (m *WindowManager) findAppByID(winID string) *App {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.apps {
		if a.winID == winID {
			return a
		}
	}
	return nil
}

func (m *WindowManager) startProcessServices() {
	m.servicesOnce.Do(func() {
		go func() {
			// Native macOS menu bar dispatches to whichever window currently has focus.
			platform.InstallNativeMenu(config.BuiltinThemeNames, func(ev platform.MenuEvent) {
				if a := m.ActiveApp(); a != nil {
					a.post(func() {
						a.dispatchAction(ev)
					})
				}
			})

			// Single-instance --reuse IPC listener.
			if m.enableIPC {
				if srv, err := ipc.Listen(m.ipcAddr, func(req ipc.OpenRequest) {
					if a := m.ActiveApp(); a != nil {
						a.post(func() {
							a.applyIPCRequest(req)
						})
					}
				}); err == nil {
					m.mu.Lock()
					m.ipcServer = srv
					m.mu.Unlock()
				}
			}

			// Per-process peer IPC listener for cross-process tab dragging (enabled whenever not --review).
			if m.enableIPC {
				if ps, err := ipc.ListenPeer(m.peerDir, m.handlePeerRequest); err == nil {
					m.mu.Lock()
					m.peerServer = ps
					m.mu.Unlock()
				}
			}
		}()
	})
}

func (m *WindowManager) shutdownProcessServices() {
	m.mu.Lock()
	ipcSrv := m.ipcServer
	peerSrv := m.peerServer
	m.ipcServer = nil
	m.peerServer = nil
	m.mu.Unlock()

	if ipcSrv != nil {
		_ = ipcSrv.Close()
	}
	if peerSrv != nil {
		_ = peerSrv.Close()
	}
}

// handlePeerRequest serves cross-process window geometry queries, live hover previews, and tab drops.
func (m *WindowManager) handlePeerRequest(req ipc.PeerRequest) ipc.PeerResponse {
	switch req.Op {
	case ipc.PeerOpQueryWindows:
		apps := m.snapshotApps()
		wins := make([]ipc.WindowInfo, 0, len(apps))
		for _, a := range apps {
			if info, ok := a.windowInfoSnapshot(); ok {
				wins = append(wins, info)
			}
		}
		return ipc.PeerResponse{OK: true, Windows: wins}

	case ipc.PeerOpTabHover:
		if req.Hover == nil {
			return ipc.PeerResponse{OK: false, Error: "missing hover payload"}
		}
		h := *req.Hover
		if target := m.findAppByID(h.WindowID); target != nil {
			target.post(func() {
				if h.Active {
					target.setExternalDropHover(float32(h.LocalX), float32(h.LocalY), h.Title)
				} else {
					target.clearExternalDropHover()
				}
			})
			return ipc.PeerResponse{OK: true}
		}
		return ipc.PeerResponse{OK: false, Error: "window not found"}

	case ipc.PeerOpTabDrop:
		if req.Drop == nil {
			return ipc.PeerResponse{OK: false, Error: "missing drop payload"}
		}
		payload := *req.Drop
		target := m.findAppByID(payload.WindowID)
		if target == nil {
			return ipc.PeerResponse{OK: false, Error: "window not found"}
		}
		d := documentFromPayload(payload)
		done := make(chan bool, 1)
		target.post(func() {
			insertAt := payload.InsertAt
			if insertAt < 0 {
				insertAt = target.dropInsertIndex(float32(payload.LocalX), float32(payload.LocalY))
			}
			target.clearExternalDropHover()
			target.receiveTab(d, insertAt)
			target.raiseNativeWindow()
			done <- true
		})
		select {
		case <-done:
			return ipc.PeerResponse{OK: true}
		case <-time.After(350 * time.Millisecond):
			return ipc.PeerResponse{OK: false, Error: "window busy"}
		}
	default:
		return ipc.PeerResponse{OK: false, Error: "unknown peer op"}
	}
}

func documentFromPayload(p ipc.TabPayload) *doc.Document {
	if !p.Dirty && !p.IsVirtual && p.Path != "" {
		if d, err := doc.ParseFile(p.Path); err == nil {
			return d
		}
	}
	id := p.ID
	if id == "" {
		if p.Path != "" {
			id = p.Path
		} else {
			id = "tab:" + p.Title
		}
	}
	title := p.Title
	if title == "" && p.Path != "" {
		title = filepath.Base(p.Path)
	}
	d := doc.ParseBytes(id, p.Path, title, []byte(p.Content))
	d.SourceURL = p.SourceURL
	if d.SourceURL != "" {
		d.BaseDir = ""
	}
	d.Dirty = p.Dirty
	d.IsVirtual = p.IsVirtual || p.Path == ""
	return d
}

// refreshRemotePeersAsync discovers and queries other running kerf processes without blocking the UI thread.
func (m *WindowManager) refreshRemotePeersAsync(force bool) {
	if m == nil {
		return
	}
	m.remoteMu.Lock()
	if m.remoteFetching || (!force && time.Since(m.remoteLastFetch) < 250*time.Millisecond) {
		m.remoteMu.Unlock()
		return
	}
	m.remoteFetching = true
	m.remoteMu.Unlock()

	m.mu.Lock()
	selfID := ""
	if m.peerServer != nil {
		selfID = m.peerServer.ID()
	}
	dir := m.peerDir
	m.mu.Unlock()

	go func() {
		peers := ipc.DiscoverPeers(dir, selfID)
		var collected []remoteWindow
		var wg sync.WaitGroup
		var colMu sync.Mutex
		for _, ep := range peers {
			wg.Add(1)
			go func(ep ipc.PeerEndpoint) {
				defer wg.Done()
				resp, err := ipc.CallPeer(ep, ipc.PeerRequest{Op: ipc.PeerOpQueryWindows})
				if err != nil || !resp.OK {
					return
				}
				colMu.Lock()
				for _, w := range resp.Windows {
					collected = append(collected, remoteWindow{Endpoint: ep, Info: w})
				}
				colMu.Unlock()
			}(ep)
		}
		wg.Wait()

		m.remoteMu.Lock()
		m.remoteWindows = collected
		m.remoteLastFetch = time.Now()
		m.remoteFetching = false
		m.remoteMu.Unlock()
	}()
}

func (m *WindowManager) snapshotRemoteWindows() []remoteWindow {
	if m == nil {
		return nil
	}
	m.remoteMu.RLock()
	out := make([]remoteWindow, len(m.remoteWindows))
	copy(out, m.remoteWindows)
	m.remoteMu.RUnlock()
	return out
}

// resolveDropTarget checks all in-process and remote kerf windows against (sx, sy) and OS z-order.
func (m *WindowManager) resolveDropTarget(src *App, sx, sy float64, topOSWinID uint64) dropTarget {
	srcBounds := src.getCachedBounds()
	// If the OS tells us the source window itself is directly under the cursor, stay inside source.
	if topOSWinID != 0 && srcBounds.Valid && srcBounds.OSWindowID == topOSWinID {
		return dropTarget{Kind: dropTargetNone, ScreenX: sx, ScreenY: sy}
	}

	const titleBarSlop = 36.0
	matchesBounds := func(x, y, w, h float64, matchedOSWin bool) bool {
		if w <= 0 || h <= 0 {
			return false
		}
		minY := y
		if matchedOSWin {
			minY = y - titleBarSlop
		}
		return sx >= x && sx <= x+w && sy >= minY && sy <= y+h
	}

	// 1. Check in-process windows (excluding src).
	for _, a := range m.snapshotApps() {
		if a == src {
			continue
		}
		b := a.getCachedBounds()
		if !b.Valid {
			continue
		}
		if topOSWinID != 0 && b.OSWindowID != 0 {
			if b.OSWindowID != topOSWinID {
				continue
			}
			if matchesBounds(b.X, b.Y, b.W, b.H, true) {
				lx, ly := b.screenToLocal(sx, sy)
				if ly < 0 {
					ly = 0
				}
				return dropTarget{
					Kind:     dropTargetLocalWindow,
					LocalApp: a,
					LocalX:   lx,
					LocalY:   ly,
					ScreenX:  sx,
					ScreenY:  sy,
				}
			}
			continue
		}
		if b.contains(sx, sy) {
			lx, ly := b.screenToLocal(sx, sy)
			return dropTarget{
				Kind:     dropTargetLocalWindow,
				LocalApp: a,
				LocalX:   lx,
				LocalY:   ly,
				ScreenX:  sx,
				ScreenY:  sy,
			}
		}
	}

	// 2. Check cross-process peer windows.
	for _, rw := range m.snapshotRemoteWindows() {
		w := rw.Info
		if topOSWinID != 0 && w.OSWindowID != 0 {
			if w.OSWindowID != topOSWinID {
				continue
			}
			if matchesBounds(w.X, w.Y, w.W, w.H, true) {
				lx, ly := w.ScreenToLocal(sx, sy)
				if ly < 0 {
					ly = 0
				}
				return dropTarget{
					Kind:       dropTargetPeerWindow,
					Peer:       rw.Endpoint,
					PeerWindow: w,
					LocalX:     lx,
					LocalY:     ly,
					ScreenX:    sx,
					ScreenY:    sy,
				}
			}
			continue
		}
		if w.ContainsScreen(sx, sy) {
			lx, ly := w.ScreenToLocal(sx, sy)
			return dropTarget{
				Kind:       dropTargetPeerWindow,
				Peer:       rw.Endpoint,
				PeerWindow: w,
				LocalX:     lx,
				LocalY:     ly,
				ScreenX:    sx,
				ScreenY:    sy,
			}
		}
	}

	// 3. If not over any other kerf window, determine whether cursor left the source window.
	if srcBounds.Valid && !srcBounds.contains(sx, sy) {
		return dropTarget{Kind: dropTargetOutside, ScreenX: sx, ScreenY: sy}
	}
	return dropTarget{Kind: dropTargetNone, ScreenX: sx, ScreenY: sy}
}

// updateExternalHover updates live drop-bar previews on in-process or peer windows.
func (m *WindowManager) updateExternalHover(src *App, target dropTarget, title string) {
	if m == nil {
		return
	}
	// Clear hover on any in-process window that is NOT the current target.
	for _, a := range m.snapshotApps() {
		if a == src {
			continue
		}
		if target.Kind == dropTargetLocalWindow && a == target.LocalApp {
			lx, ly := float32(target.LocalX), float32(target.LocalY)
			a.post(func() {
				a.setExternalDropHover(lx, ly, title)
			})
		} else if a.hasExternalDropHover() {
			a.post(func() {
				a.clearExternalDropHover()
			})
		}
	}

	// Update or clear remote peer hover asynchronously.
	m.hoverMu.Lock()
	prevPeer := m.lastHoverPeer
	prevWin := m.lastHoverWin

	if target.Kind == dropTargetPeerWindow {
		changedWin := prevPeer.ID != target.Peer.ID || prevWin != target.PeerWindow.WindowID
		if changedWin && prevWin != "" {
			clearEP, clearWin := prevPeer, prevWin
			go func() {
				_, _ = ipc.CallPeer(clearEP, ipc.PeerRequest{
					Op:    ipc.PeerOpTabHover,
					Hover: &ipc.TabHover{WindowID: clearWin, Active: false},
				})
			}()
		}
		m.lastHoverPeer = target.Peer
		m.lastHoverWin = target.PeerWindow.WindowID
		if !m.hoverInFlight {
			m.hoverInFlight = true
			ep := target.Peer
			req := ipc.PeerRequest{
				Op: ipc.PeerOpTabHover,
				Hover: &ipc.TabHover{
					WindowID: target.PeerWindow.WindowID,
					Active:   true,
					LocalX:   target.LocalX,
					LocalY:   target.LocalY,
					Title:    title,
				},
			}
			m.hoverMu.Unlock()
			go func() {
				_, _ = ipc.CallPeer(ep, req)
				m.hoverMu.Lock()
				m.hoverInFlight = false
				m.hoverMu.Unlock()
			}()
			return
		}
		m.hoverMu.Unlock()
		return
	}

	// No peer window hovered: clear previous peer if any.
	m.lastHoverPeer = ipc.PeerEndpoint{}
	m.lastHoverWin = ""
	m.hoverMu.Unlock()
	if prevWin != "" {
		go func() {
			_, _ = ipc.CallPeer(prevPeer, ipc.PeerRequest{
				Op:    ipc.PeerOpTabHover,
				Hover: &ipc.TabHover{WindowID: prevWin, Active: false},
			})
		}()
	}
}

// clearAllExternalHover removes drop previews across all in-process and peer windows.
func (m *WindowManager) clearAllExternalHover(src *App) {
	m.updateExternalHover(src, dropTarget{Kind: dropTargetNone}, "")
}

// transferTabToLocalWindow moves tabIdx from src to dst at the slot matching (localX, localY).
func (m *WindowManager) transferTabToLocalWindow(src, dst *App, tabIdx int, localX, localY float32) bool {
	if src == nil || dst == nil || src == dst {
		return false
	}
	d, ok := src.ws.DetachTab(tabIdx)
	if !ok {
		return false
	}
	src.afterTabDetached()
	dst.post(func() {
		idx := dst.dropInsertIndex(localX, localY)
		dst.clearExternalDropHover()
		dst.receiveTab(d, idx)
		dst.raiseNativeWindow()
	})
	return true
}

// transferTabToPeerWindow sends tabIdx over peer IPC and detaches it from src on confirmation.
func (m *WindowManager) transferTabToPeerWindow(src *App, target dropTarget, tabIdx int) bool {
	if src == nil || tabIdx < 0 || tabIdx >= len(src.ws.Tabs) {
		return false
	}
	tab := src.ws.Tabs[tabIdx]
	payload := &ipc.TabPayload{
		WindowID:  target.PeerWindow.WindowID,
		ID:        tab.ID,
		Path:      tab.Path,
		SourceURL: tab.SourceURL,
		Title:     tab.Title,
		Content:   tab.Buffer.String(),
		IsVirtual: tab.IsVirtual,
		Dirty:     tab.Dirty,
		LocalX:    target.LocalX,
		LocalY:    target.LocalY,
		InsertAt:  -1,
	}
	resp, err := ipc.CallPeer(target.Peer, ipc.PeerRequest{
		Op:   ipc.PeerOpTabDrop,
		Drop: payload,
	})
	if err != nil || !resp.OK {
		return false
	}
	if _, ok := src.ws.DetachTab(tabIdx); ok {
		src.afterTabDetached()
	}
	return true
}

// detachTabToNewWindow tears off tabIdx into a brand-new window at screenPos (if non-nil).
func (m *WindowManager) detachTabToNewWindow(src *App, tabIdx int, screenPos *screenPoint) bool {
	if m == nil || src == nil || len(src.ws.Tabs) <= 1 {
		return false
	}
	d, ok := src.ws.DetachTab(tabIdx)
	if !ok {
		return false
	}
	src.afterTabDetached()

	ws := doc.NewWorkspace()
	ws.InsertTab(d, 0)
	if src.ws.RootDir != "" {
		ws.RootDir = src.ws.RootDir
		ws.Files = append([]doc.FileEntry(nil), src.ws.Files...)
	}
	cfg := src.cfg
	opts := LaunchOptions{
		ConfigPath: src.opts.ConfigPath,
	}
	m.SpawnWindow(cfg, ws, opts, screenPos)
	return true
}
