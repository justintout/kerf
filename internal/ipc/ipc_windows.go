//go:build windows

package ipc

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

type winEndpoint struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
}

// DefaultAddress returns the endpoint metadata file path on Windows.
func DefaultAddress() string {
	user := os.Getenv("USERNAME")
	if user == "" {
		user = "user"
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("kerf-%s.ipc.json", user))
}

// Listen starts a localhost authenticated IPC listener and publishes its port.
func Listen(addr string, handler Handler) (*Server, error) {
	if addr == "" {
		addr = DefaultAddress()
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var tokBytes [16]byte
	_, _ = rand.Read(tokBytes[:])
	token := hex.EncodeToString(tokBytes[:])

	meta, _ := json.Marshal(winEndpoint{
		Addr:  ln.Addr().String(),
		Token: token,
	})
	_ = os.WriteFile(addr, meta, 0o600)

	s := &Server{
		ln:      ln,
		token:   token,
		handler: handler,
		cleanup: func() { _ = os.Remove(addr) },
	}
	go s.serve()
	return s, nil
}

// Send forwards req to a running kerf instance on Windows.
func Send(addr string, req OpenRequest) (bool, error) {
	if addr == "" {
		addr = DefaultAddress()
	}
	raw, err := os.ReadFile(addr)
	if err != nil {
		return false, err
	}
	var ep winEndpoint
	if err := json.Unmarshal(raw, &ep); err != nil {
		return false, err
	}
	conn, err := net.DialTimeout("tcp", ep.Addr, 150*time.Millisecond)
	if err != nil {
		return false, err
	}
	req.Token = ep.Token
	if err := sendOverConn(conn, req); err != nil {
		return false, err
	}
	return true, nil
}
