package ipc

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIPCRoundTrip(t *testing.T) {
	addr := filepath.Join(t.TempDir(), "kerf-test.sock")
	gotCh := make(chan OpenRequest, 1)

	srv, err := Listen(addr, func(req OpenRequest) {
		gotCh <- req
	})
	if err != nil {
		t.Fatalf("Listen failed: %v", err)
	}
	defer srv.Close()

	start := time.Now()
	ok, err := Send(addr, OpenRequest{
		Paths:  []string{"/tmp/README.md"},
		Mode:   "split",
		Anchor: "#intro",
	})
	elapsed := time.Since(start)
	if err != nil || !ok {
		t.Fatalf("Send failed: ok=%v err=%v", ok, err)
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("IPC round-trip unexpectedly slow: %v", elapsed)
	}

	select {
	case req := <-gotCh:
		if len(req.Paths) != 1 || req.Paths[0] != "/tmp/README.md" || req.Mode != "split" {
			t.Fatalf("unexpected request: %+v", req)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for IPC request")
	}
}

func TestPeerWindowDiscoveryAndTabDrop(t *testing.T) {
	// Use a short /tmp dir because macOS sockaddr_un.sun_path is capped at 104 bytes.
	dir, err := os.MkdirTemp("", "kp-")
	if err != nil {
		t.Fatalf("MkdirTemp failed: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	var dropped TabPayload
	var hovered TabHover
	srv1, err := ListenPeer(dir, func(req PeerRequest) PeerResponse {
		return PeerResponse{OK: true}
	})
	if err != nil {
		t.Fatalf("ListenPeer 1 failed: %v", err)
	}
	defer srv1.Close()

	srv2, err := ListenPeer(dir, func(req PeerRequest) PeerResponse {
		switch req.Op {
		case PeerOpQueryWindows:
			return PeerResponse{
				OK: true,
				Windows: []WindowInfo{
					{WindowID: "w2", OSWindowID: 42, X: 100, Y: 50, W: 900, H: 700, Scale: 2, TabBarH: 40, TabCount: 1},
				},
			}
		case PeerOpTabHover:
			if req.Hover != nil {
				hovered = *req.Hover
			}
			return PeerResponse{OK: true}
		case PeerOpTabDrop:
			if req.Drop != nil {
				dropped = *req.Drop
			}
			return PeerResponse{OK: true}
		default:
			return PeerResponse{OK: false, Error: "unknown op"}
		}
	})
	if err != nil {
		t.Fatalf("ListenPeer 2 failed: %v", err)
	}
	defer srv2.Close()

	peers := DiscoverPeers(dir, srv1.ID())
	if len(peers) != 1 || peers[0].ID != srv2.ID() {
		t.Fatalf("expected 1 peer (%s), got %+v", srv2.ID(), peers)
	}

	resp, err := CallPeer(peers[0], PeerRequest{Op: PeerOpQueryWindows})
	if err != nil || !resp.OK || len(resp.Windows) != 1 || resp.Windows[0].WindowID != "w2" {
		t.Fatalf("QueryWindows failed: resp=%+v err=%v", resp, err)
	}
	if !resp.Windows[0].ContainsScreen(250, 70) {
		t.Fatalf("expected (250,70) to lie inside %+v", resp.Windows[0])
	}
	lx, ly := resp.Windows[0].ScreenToLocal(250, 70)
	if lx != 300 || ly != 40 {
		t.Fatalf("expected ScreenToLocal=(300,40), got (%v,%v)", lx, ly)
	}

	_, err = CallPeer(peers[0], PeerRequest{
		Op:    PeerOpTabHover,
		Hover: &TabHover{WindowID: "w2", Active: true, LocalX: lx, LocalY: ly, Title: "notes.md"},
	})
	if err != nil || !hovered.Active || hovered.Title != "notes.md" {
		t.Fatalf("TabHover failed: hovered=%+v err=%v", hovered, err)
	}

	dropResp, err := CallPeer(peers[0], PeerRequest{
		Op: PeerOpTabDrop,
		Drop: &TabPayload{
			WindowID: "w2",
			ID:       "/tmp/notes.md",
			Path:     "/tmp/notes.md",
			Title:    "notes.md",
			Content:  "# Unsaved edit",
			Dirty:    true,
			InsertAt: 0,
		},
	})
	if err != nil || !dropResp.OK || dropped.Content != "# Unsaved edit" || !dropped.Dirty || dropped.InsertAt != 0 {
		t.Fatalf("TabDrop failed: resp=%+v dropped=%+v err=%v", dropResp, dropped, err)
	}
}
