//go:build !windows

package ipc

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// DefaultAddress returns the per-user Unix domain socket path.
func DefaultAddress() string {
	if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
		return filepath.Join(runtimeDir, "kerf.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("kerf-%d.sock", os.Getuid()))
}

// Listen starts an IPC server at addr (or DefaultAddress if empty).
func Listen(addr string, handler Handler) (*Server, error) {
	if addr == "" {
		addr = DefaultAddress()
	}
	// Clean stale socket if no live server responds.
	if _, err := os.Stat(addr); err == nil {
		if conn, dialErr := net.DialTimeout("unix", addr, 80*time.Millisecond); dialErr == nil {
			_ = conn.Close()
			return nil, fmt.Errorf("kerf instance already listening on %s", addr)
		}
		_ = os.Remove(addr)
	}
	_ = os.MkdirAll(filepath.Dir(addr), 0o700)
	ln, err := net.Listen("unix", addr)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(addr, 0o600)
	s := &Server{
		ln:      ln,
		handler: handler,
		cleanup: func() { _ = os.Remove(addr) },
	}
	go s.serve()
	return s, nil
}

// Send attempts to forward req to a running kerf instance.
// Returns (true, nil) if delivered to an existing instance, or (false, err) if none is running.
func Send(addr string, req OpenRequest) (bool, error) {
	if addr == "" {
		addr = DefaultAddress()
	}
	conn, err := net.DialTimeout("unix", addr, 150*time.Millisecond)
	if err != nil {
		return false, err
	}
	if err := sendOverConn(conn, req); err != nil {
		return false, err
	}
	return true, nil
}
