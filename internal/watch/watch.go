package watch

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// EventKind distinguishes document modifications from config modifications.
type EventKind uint8

const (
	KindFile EventKind = iota
	KindConfig
)

// Event signals a debounced file change.
type Event struct {
	Kind EventKind
	Path string
}

// Watcher wraps fsnotify with per-file debouncing and directory-level watching
// (so atomic editor writes via rename/temp-file are caught reliably).
type Watcher struct {
	fsw       *fsnotify.Watcher
	events    chan Event
	done      chan struct{}
	debounce  time.Duration
	mu        sync.Mutex
	files     map[string]EventKind // cleaned absolute file path -> kind
	dirs      map[string]int       // watched parent directory refcount
	timers    map[string]*time.Timer
	closeOnce sync.Once
}

// New creates a debounced file watcher.
func New(debounce time.Duration) (*Watcher, error) {
	if debounce <= 0 {
		debounce = 45 * time.Millisecond
	}
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		fsw:      fsw,
		events:   make(chan Event, 32),
		done:     make(chan struct{}),
		debounce: debounce,
		files:    make(map[string]EventKind),
		dirs:     make(map[string]int),
		timers:   make(map[string]*time.Timer),
	}
	go w.loop()
	return w, nil
}

// Events returns the channel of debounced change notifications.
func (w *Watcher) Events() <-chan Event {
	return w.events
}

// WatchFile registers a file path (watching its parent dir so atomic saves work).
func (w *Watcher) WatchFile(path string, kind EventKind) error {
	if path == "" {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	dir := filepath.Dir(abs)

	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.files[abs]; exists {
		w.files[abs] = kind
		return nil
	}
	if w.dirs[dir] == 0 {
		if err := w.fsw.Add(dir); err != nil {
			return err
		}
	}
	w.files[abs] = kind
	w.dirs[dir]++
	return nil
}

// UnwatchFile stops tracking a previously watched file.
func (w *Watcher) UnwatchFile(path string) {
	if path == "" {
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	dir := filepath.Dir(abs)

	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.files[abs]; !exists {
		return
	}
	delete(w.files, abs)
	if t, ok := w.timers[abs]; ok {
		t.Stop()
		delete(w.timers, abs)
	}
	w.dirs[dir]--
	if w.dirs[dir] <= 0 {
		delete(w.dirs, dir)
		_ = w.fsw.Remove(dir)
	}
}

// Close shuts down the watcher and releases OS handles.
func (w *Watcher) Close() error {
	var err error
	w.closeOnce.Do(func() {
		close(w.done)
		w.mu.Lock()
		for _, t := range w.timers {
			t.Stop()
		}
		w.timers = nil
		w.mu.Unlock()
		err = w.fsw.Close()
	})
	return err
}

func (w *Watcher) loop() {
	for {
		select {
		case <-w.done:
			return
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
				continue
			}
			abs, err := filepath.Abs(ev.Name)
			if err != nil {
				abs = filepath.Clean(ev.Name)
			}
			w.mu.Lock()
			kind, watched := w.files[abs]
			if watched {
				if existing, ok := w.timers[abs]; ok {
					existing.Reset(w.debounce)
				} else {
					pathCopy := abs
					kindCopy := kind
					w.timers[abs] = time.AfterFunc(w.debounce, func() {
						w.mu.Lock()
						delete(w.timers, pathCopy)
						w.mu.Unlock()
						select {
						case w.events <- Event{Kind: kindCopy, Path: pathCopy}:
						case <-w.done:
						default:
						}
					})
				}
			}
			w.mu.Unlock()
		case _, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
		}
	}
}
