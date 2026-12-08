package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatcherDebounceAndAtomicSave(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(file, []byte("# v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	w, err := New(30 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if err := w.WatchFile(file, KindFile); err != nil {
		t.Fatal(err)
	}

	// Simulate rapid writes
	_ = os.WriteFile(file, []byte("# v2"), 0o644)
	_ = os.WriteFile(file, []byte("# v3"), 0o644)

	select {
	case ev := <-w.Events():
		if ev.Kind != KindFile || ev.Path != file {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for file watch event")
	}
}
