package watch

import (
	"os"
	"path/filepath"
	"strings"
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

type polledFile struct {
	kind    EventKind
	exists  bool
	modTime time.Time
	size    int64
}

// Watcher wraps fsnotify with per-file debouncing and directory-level watching
// (so atomic editor writes via rename/temp-file are caught reliably). Files on
// WSL UNC shares (\\wsl.localhost\ or \\wsl$\) use lightweight stat polling
// because Windows ReadDirectoryChangesW misses Linux-side writes over 9P.
type Watcher struct {
	fsw          *fsnotify.Watcher
	events       chan Event
	done         chan struct{}
	debounce     time.Duration
	pollInterval time.Duration
	forcePoll    bool
	mu           sync.Mutex
	files        map[string]EventKind   // cleaned absolute file path -> kind (fsnotify)
	polled       map[string]*polledFile // cleaned absolute file path -> stat snapshot (WSL 9P)
	pollRunning  bool
	dirs         map[string]int // watched parent directory refcount
	timers       map[string]*time.Timer
	closeOnce    sync.Once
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
		fsw:          fsw,
		events:       make(chan Event, 32),
		done:         make(chan struct{}),
		debounce:     debounce,
		pollInterval: 250 * time.Millisecond,
		files:        make(map[string]EventKind),
		polled:       make(map[string]*polledFile),
		dirs:         make(map[string]int),
		timers:       make(map[string]*time.Timer),
	}
	go w.loop()
	return w, nil
}

func isWSLUNCPath(path string) bool {
	lower := strings.ToLower(strings.ReplaceAll(path, "/", `\`))
	return strings.HasPrefix(lower, `\\wsl.localhost\`) || strings.HasPrefix(lower, `\\wsl$\`)
}

func statSnapshot(path string) (exists bool, modTime time.Time, size int64) {
	info, err := os.Stat(path)
	if err != nil {
		return false, time.Time{}, 0
	}
	return true, info.ModTime(), info.Size()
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

	if w.forcePoll || isWSLUNCPath(abs) {
		exists, modTime, size := statSnapshot(abs)
		w.mu.Lock()
		defer w.mu.Unlock()
		if existing, ok := w.polled[abs]; ok {
			existing.kind = kind
			return nil
		}
		w.polled[abs] = &polledFile{
			kind:    kind,
			exists:  exists,
			modTime: modTime,
			size:    size,
		}
		if !w.pollRunning {
			w.pollRunning = true
			go w.pollLoop()
		}
		return nil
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
	if _, ok := w.polled[abs]; ok {
		delete(w.polled, abs)
		if t, ok := w.timers[abs]; ok {
			t.Stop()
			delete(w.timers, abs)
		}
		return
	}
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

func (w *Watcher) scheduleEventLocked(abs string, kind EventKind) {
	if w.timers == nil {
		return
	}
	if existing, ok := w.timers[abs]; ok {
		existing.Reset(w.debounce)
		return
	}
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

func (w *Watcher) pollLoop() {
	interval := w.pollInterval
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	type checkItem struct {
		path    string
		exists  bool
		modTime time.Time
		size    int64
	}

	for {
		select {
		case <-w.done:
			return
		case <-ticker.C:
			w.mu.Lock()
			if len(w.polled) == 0 {
				w.mu.Unlock()
				continue
			}
			items := make([]checkItem, 0, len(w.polled))
			for p, pf := range w.polled {
				items = append(items, checkItem{
					path:    p,
					exists:  pf.exists,
					modTime: pf.modTime,
					size:    pf.size,
				})
			}
			w.mu.Unlock()

			for _, it := range items {
				exists, modTime, size := statSnapshot(it.path)
				if exists == it.exists && modTime.Equal(it.modTime) && size == it.size {
					continue
				}
				w.mu.Lock()
				if pf, ok := w.polled[it.path]; ok {
					pf.exists = exists
					pf.modTime = modTime
					pf.size = size
					if exists {
						w.scheduleEventLocked(it.path, pf.kind)
					}
				}
				w.mu.Unlock()
			}
		}
	}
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
			if kind, watched := w.files[abs]; watched {
				w.scheduleEventLocked(abs, kind)
			}
			w.mu.Unlock()
		case _, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
		}
	}
}
