//go:build windows

package ipc

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultPeerDir returns the per-user directory holding peer window descriptors on Windows.
func DefaultPeerDir() string {
	user := os.Getenv("USERNAME")
	if user == "" {
		user = "user"
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("kerf-peers-%s", user))
}

// ListenPeer binds an authenticated localhost TCP listener and writes its descriptor inside dir.
func ListenPeer(dir string, handler PeerHandler) (*PeerServer, error) {
	if dir == "" {
		dir = DefaultPeerDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	token := randomHex(16)
	metaPath := filepath.Join(dir, fmt.Sprintf("p-%d-%s.json", os.Getpid(), randomHex(4)))
	meta, _ := json.Marshal(winEndpoint{
		Addr:  ln.Addr().String(),
		Token: token,
	})
	if err := os.WriteFile(metaPath, meta, 0o600); err != nil {
		_ = ln.Close()
		return nil, err
	}
	s := &PeerServer{
		id:      metaPath,
		ln:      ln,
		token:   token,
		handler: handler,
		cleanup: func() { _ = os.Remove(metaPath) },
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
		if !strings.HasPrefix(name, "p-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		p := filepath.Join(dir, name)
		if p == excludeID {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var ep winEndpoint
		if err := json.Unmarshal(raw, &ep); err != nil || ep.Addr == "" {
			_ = os.Remove(p)
			continue
		}
		out = append(out, PeerEndpoint{ID: p, Addr: ep.Addr, Token: ep.Token})
	}
	return out
}

// CallPeer sends a single authenticated RPC request to ep and returns its response.
// If the peer listener is dead, its stale descriptor file is removed automatically.
func CallPeer(ep PeerEndpoint, req PeerRequest) (PeerResponse, error) {
	conn, err := net.DialTimeout("tcp", ep.Addr, 120*time.Millisecond)
	if err != nil {
		_ = os.Remove(ep.ID)
		return PeerResponse{}, err
	}
	req.Token = ep.Token
	return callPeerConn(conn, req)
}
