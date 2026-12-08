package ipc

import (
	"bufio"
	"encoding/json"
	"net"
	"time"
)

// OpenRequest is sent from a CLI invocation to an existing running kerf instance
// when --reuse (or config behavior.reuse_window = true) is active.
type OpenRequest struct {
	Token        string   `json:"token,omitempty"`
	Paths        []string `json:"paths,omitempty"`
	StdinContent string   `json:"stdin_content,omitempty"`
	Title        string   `json:"title,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	Chrome       string   `json:"chrome,omitempty"`
	Theme        string   `json:"theme,omitempty"`
	Anchor       string   `json:"anchor,omitempty"`
	Line         int      `json:"line,omitempty"`
	Watch        *bool    `json:"watch,omitempty"`
}

// Response is returned by the running instance to confirm receipt.
type Response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// Handler processes incoming OpenRequest payloads on the running instance.
type Handler func(OpenRequest)

// Server listens for incoming CLI reuse requests.
type Server struct {
	ln      net.Listener
	cleanup func()
	token   string
	handler Handler
}

// Close shuts down the IPC server and cleans up socket/port metadata.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	err := s.ln.Close()
	if s.cleanup != nil {
		s.cleanup()
	}
	return err
}

func (s *Server) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	sc := bufio.NewScanner(conn)
	// Allow up to 8 MB stdin payloads over IPC
	sc.Buffer(make([]byte, 4096), 8*1024*1024)
	if !sc.Scan() {
		return
	}
	var req OpenRequest
	if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
		writeResp(conn, Response{OK: false, Error: err.Error()})
		return
	}
	if s.token != "" && req.Token != s.token {
		writeResp(conn, Response{OK: false, Error: "unauthorized"})
		return
	}
	if s.handler != nil {
		s.handler(req)
	}
	writeResp(conn, Response{OK: true})
}

func writeResp(conn net.Conn, resp Response) {
	b, _ := json.Marshal(resp)
	b = append(b, '\n')
	_, _ = conn.Write(b)
}

func sendOverConn(conn net.Conn, req OpenRequest) error {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if _, err := conn.Write(b); err != nil {
		return err
	}
	sc := bufio.NewScanner(conn)
	if sc.Scan() {
		var resp Response
		if err := json.Unmarshal(sc.Bytes(), &resp); err == nil && !resp.OK && resp.Error != "" {
			return &RemoteError{Msg: resp.Error}
		}
	}
	return nil
}

// RemoteError represents an error returned by the running kerf instance.
type RemoteError struct {
	Msg string
}

func (e *RemoteError) Error() string { return "kerf ipc: " + e.Msg }
