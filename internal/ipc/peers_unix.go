//go:build !windows

package ipc

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultPeerDir returns the per-user directory holding peer window sockets.
func DefaultPeerDir() string {
	if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
		return filepath.Join(runtimeDir, "kerf-peers")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("kerf-peers-%d", os.Getuid()))
}

// ListenPeer binds a per-process Unix domain socket inside dir for cross-process tab dragging.
func ListenPeer(dir string, handler PeerHandler) (*PeerServer, error) {
	if dir == "" {
		dir = DefaultPeerDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	sockPath := filepath.Join(dir, fmt.Sprintf("p-%d-%s.sock", os.Getpid(), randomHex(2)))
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(sockPath, 0o600)
	s := &PeerServer{
		id:      sockPath,
		ln:      ln,
		handler: handler,
		cleanup: func() { _ = os.Remove(sockPath) },
	}
	go s.serve()
	return s, nil
}

// DiscoverPeers enumerates active peer kerf listeners in dir, excluding excludeID.
func DiscoverPeers(dir string, excludeID string) []PeerEndpoint {
	if dir == "" {
		dir = DefaultPeerDir()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []PeerEndpoint
	for _, ent := range entries {
		name := ent.Name()
		if !strings.HasPrefix(name, "p-") || !strings.HasSuffix(name, ".sock") {
			continue
		}
		p := filepath.Join(dir, name)
		if p == excludeID {
			continue
		}
		out = append(out, PeerEndpoint{ID: p, Addr: p})
	}
	return out
}

// CallPeer sends a single RPC request to ep and returns its response.
// If the peer socket is dead, its stale socket file is removed automatically.
func CallPeer(ep PeerEndpoint, req PeerRequest) (PeerResponse, error) {
	conn, err := net.DialTimeout("unix", ep.Addr, 120*time.Millisecond)
	if err != nil {
		_ = os.Remove(ep.Addr)
		return PeerResponse{}, err
	}
	return callPeerConn(conn, req)
}
