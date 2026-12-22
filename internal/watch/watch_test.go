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

func TestWSLUNCPollingWatch(t *testing.T) {
	if !isWSLUNCPath(`\\wsl.localhost\Ubuntu\home\me\plan.md`) {
		t.Fatal("expected wsl.localhost path to match")
	}
	if !isWSLUNCPath(`\\wsl$\Debian\tmp\doc.md`) {
		t.Fatal("expected wsl$ path to match")
	}
	if isWSLUNCPath(`C:\Users\me\plan.md`) {
		t.Fatal("did not expect local drive path to match WSL UNC")
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "plan.md")
	if err := os.WriteFile(file, []byte("# v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	w, err := New(20 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	w.forcePoll = true
	w.pollInterval = 25 * time.Millisecond

	if err := w.WatchFile(file, KindFile); err != nil {
		t.Fatal(err)
	}

	// Update file with a different size and mtime to simulate Linux-side edit over 9P.
	if err := os.WriteFile(file, []byte("# v2 updated content"), 0o644); err != nil {
		t.Fatal(err)
	}

	select {
	case ev := <-w.Events():
		if ev.Kind != KindFile || ev.Path != file {
			t.Fatalf("unexpected polled event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for polled watch event")
	}
}
