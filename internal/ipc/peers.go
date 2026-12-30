package ipc

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"time"
)

const (
	PeerOpQueryWindows = "query_windows"
	PeerOpTabHover     = "tab_hover"
	PeerOpTabDrop      = "tab_drop"
)

// WindowInfo describes an open kerf window's live screen geometry for cross-process tab drops.
type WindowInfo struct {
	WindowID   string  `json:"window_id"`
	OSWindowID uint64  `json:"os_window_id,omitempty"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	W          float64 `json:"w"`
	H          float64 `json:"h"`
	Scale      float64 `json:"scale"`
	TabBarH    float64 `json:"tab_bar_h"`
	TabCount   int     `json:"tab_count"`
}

// ContainsScreen reports whether screen point (sx, sy) lies within this window's bounds.
func (w WindowInfo) ContainsScreen(sx, sy float64) bool {
	return w.W > 0 && w.H > 0 && sx >= w.X && sx <= w.X+w.W && sy >= w.Y && sy <= w.Y+w.H
}

// ScreenToLocal converts screen coordinates into the window's Gio local physical pixel space.
func (w WindowInfo) ScreenToLocal(sx, sy float64) (float64, float64) {
	sc := w.Scale
	if sc <= 0 {
		sc = 1
	}
	return (sx - w.X) * sc, (sy - w.Y) * sc
}

// TabHover carries live drag-over preview coordinates to a remote kerf window.
type TabHover struct {
	WindowID string  `json:"window_id"`
	Active   bool    `json:"active"`
	LocalX   float64 `json:"local_x"`
	LocalY   float64 `json:"local_y"`
	Title    string  `json:"title,omitempty"`
}

// TabPayload transfers a complete document tab (including unsaved edits or virtual content) across processes.
type TabPayload struct {
	WindowID  string  `json:"window_id"`
	ID        string  `json:"id"`
	Path      string  `json:"path,omitempty"`
	SourceURL string  `json:"source_url,omitempty"`
	Title     string  `json:"title,omitempty"`
	Content   string  `json:"content,omitempty"`
	IsVirtual bool    `json:"is_virtual,omitempty"`
	Dirty     bool    `json:"dirty,omitempty"`
	LocalX    float64 `json:"local_x,omitempty"`
	LocalY    float64 `json:"local_y,omitempty"`
	InsertAt  int     `json:"insert_at"`
}

// PeerRequest is an RPC envelope sent between running kerf processes.
type PeerRequest struct {
	Token string      `json:"token,omitempty"`
	Op    string      `json:"op"`
	Hover *TabHover   `json:"hover,omitempty"`
	Drop  *TabPayload `json:"drop,omitempty"`
}

// PeerResponse is returned by a peer kerf process.
type PeerResponse struct {
	OK      bool         `json:"ok"`
	Error   string       `json:"error,omitempty"`
	Windows []WindowInfo `json:"windows,omitempty"`
}

// PeerEndpoint identifies a discovered peer kerf process listener.
type PeerEndpoint struct {
	ID    string
	Addr  string
	Token string
}

// PeerHandler handles incoming peer RPC requests.
type PeerHandler func(PeerRequest) PeerResponse

// PeerServer listens for cross-process window discovery and tab transfer RPCs.
type PeerServer struct {
	id      string
	ln      net.Listener
	cleanup func()
	token   string
	handler PeerHandler
}

// ID returns the unique endpoint identifier for this peer server (used to exclude self during discovery).
func (s *PeerServer) ID() string {
	if s == nil {
		return ""
	}
	return s.id
}

// Close stops the peer listener and removes its discovery entry.
func (s *PeerServer) Close() error {
	if s == nil {
		return nil
	}
	err := s.ln.Close()
	if s.cleanup != nil {
		s.cleanup()
	}
	return err
}

func (s *PeerServer) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn)
	}
}

func (s *PeerServer) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	sc := bufio.NewScanner(conn)
	// Allow up to 16 MB document payloads during cross-process tab drops.
	sc.Buffer(make([]byte, 4096), 16*1024*1024)
	if !sc.Scan() {
		return
	}
	var req PeerRequest
	if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
		writePeerResp(conn, PeerResponse{OK: false, Error: err.Error()})
		return
	}
	if s.token != "" && req.Token != s.token {
		writePeerResp(conn, PeerResponse{OK: false, Error: "unauthorized"})
		return
	}
	var resp PeerResponse
	if s.handler != nil {
		resp = s.handler(req)
	} else {
		resp = PeerResponse{OK: true}
	}
	writePeerResp(conn, resp)
}

func writePeerResp(conn net.Conn, resp PeerResponse) {
	b, _ := json.Marshal(resp)
	b = append(b, '\n')
	_, _ = conn.Write(b)
}

func callPeerConn(conn net.Conn, req PeerRequest) (PeerResponse, error) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(400 * time.Millisecond))
	b, err := json.Marshal(req)
	if err != nil {
		return PeerResponse{}, err
	}
	b = append(b, '\n')
	if _, err := conn.Write(b); err != nil {
		return PeerResponse{}, err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 4096), 4*1024*1024)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return PeerResponse{}, err
		}
		return PeerResponse{}, os.ErrClosed
	}
	var resp PeerResponse
	if err := json.Unmarshal(sc.Bytes(), &resp); err != nil {
		return PeerResponse{}, err
	}
	return resp, nil
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
