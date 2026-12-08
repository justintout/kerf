package ipc

import (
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
