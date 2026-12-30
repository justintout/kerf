package doc

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileEntry represents a discoverable markdown file in the workspace drawer.
type FileEntry struct {
	Path    string // Absolute path
	RelPath string // Display path relative to root
	Name    string
	Dir     string
	Depth   int
}

// Workspace manages open document tabs and an optional directory file list.
type Workspace struct {
	RootDir string
	Files   []FileEntry
	Tabs    []*Document
	Active  int
}

// NewWorkspace constructs an empty workspace.
func NewWorkspace() *Workspace {
	return &Workspace{}
}

// OpenInputs opens a list of files, directories, remote HTTP(S) URLs, or virtual documents.
// If a directory is given, its markdown files are indexed into Files and
// the first preferred file (README.md if present, else first alphabetical) is opened.
func (w *Workspace) OpenInputs(inputs []string) error {
	for _, raw := range inputs {
		if raw == "" || raw == "-" {
			continue
		}
		if IsRemoteURL(raw) {
			if _, _, err := w.OpenURL(context.Background(), raw); err != nil {
				return err
			}
			continue
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			abs = raw
		}
		info, err := os.Stat(abs)
		if err != nil {
			return err
		}
		if info.IsDir() {
			w.SetDirectory(abs)
			if len(w.Tabs) == 0 && len(w.Files) > 0 {
				idx := preferredEntryIndex(w.Files)
				if _, err := w.OpenFile(w.Files[idx].Path); err != nil {
					return err
				}
			}
		} else {
			if _, err := w.OpenFile(abs); err != nil {
				return err
			}
			// If no directory was explicitly provided, also populate sibling markdown files silently
			// only when a single directory wasn't set.
		}
	}
	return nil
}

// SetDirectory scans dir for markdown files (skipping heavy/hidden directories).
func (w *Workspace) SetDirectory(dir string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	w.RootDir = abs
	w.Files = ScanMarkdownDir(abs, 500)
}

// OpenFile opens (or focuses if already open) a file tab.
func (w *Workspace) OpenFile(path string) (*Document, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	for i, tab := range w.Tabs {
		if tab.ID == abs {
			w.Active = i
			return tab, nil
		}
	}
	d, err := ParseFile(abs)
	if err != nil {
		return nil, err
	}
	w.Tabs = append(w.Tabs, d)
	w.Active = len(w.Tabs) - 1
	return d, nil
}

// OpenURL fetches and opens (or focuses if already open) a remote HTTP(S) Markdown URL.
func (w *Workspace) OpenURL(ctx context.Context, rawURL string) (*Document, string, error) {
	fetchURL, fragment, err := NormalizeRemoteURL(rawURL)
	if err != nil {
		return nil, "", err
	}
	for i, tab := range w.Tabs {
		if tab.ID == fetchURL || tab.SourceURL == fetchURL {
			w.Active = i
			return tab, fragment, nil
		}
	}
	d, frag, err := FetchURL(ctx, rawURL)
	if err != nil {
		return nil, "", err
	}
	if frag != "" {
		fragment = frag
	}
	for i, tab := range w.Tabs {
		if tab.ID == d.ID || (d.SourceURL != "" && tab.SourceURL == d.SourceURL) {
			d.Revision = tab.Revision + 1
			w.Tabs[i] = d
			w.Active = i
			return d, fragment, nil
		}
	}
	w.Tabs = append(w.Tabs, d)
	w.Active = len(w.Tabs) - 1
	return d, fragment, nil
}

// ReloadURL re-fetches an already open remote URL document in place.
func (w *Workspace) ReloadURL(ctx context.Context, sourceURL string) (*Document, bool, error) {
	for i, tab := range w.Tabs {
		if tab.SourceURL == sourceURL {
			updated, _, err := FetchURL(ctx, sourceURL)
			if err != nil {
				return nil, false, err
			}
			updated.Revision = tab.Revision + 1
			w.Tabs[i] = updated
			return updated, true, nil
		}
	}
	return nil, false, nil
}

// FindTabByURL returns the open document matching sourceURL (after normalization), or nil.
func (w *Workspace) FindTabByURL(rawURL string) (*Document, int) {
	fetchURL, _, err := NormalizeRemoteURL(rawURL)
	if err != nil {
		return nil, -1
	}
	for i, tab := range w.Tabs {
		if tab.ID == fetchURL || tab.SourceURL == fetchURL {
			return tab, i
		}
	}
	return nil, -1
}

// OpenVirtual adds a virtual in-memory document (such as stdin or welcome doc).
func (w *Workspace) OpenVirtual(id, title string, src []byte) *Document {
	for i, tab := range w.Tabs {
		if tab.ID == id {
			d := ParseBytes(id, "", title, src)
			w.Tabs[i] = d
			w.Active = i
			return d
		}
	}
	d := ParseBytes(id, "", title, src)
	w.Tabs = append(w.Tabs, d)
	w.Active = len(w.Tabs) - 1
	return d
}

// CloseTab closes the tab at index idx.
func (w *Workspace) CloseTab(idx int) {
	w.DetachTab(idx)
}

// DetachTab removes and returns the tab at index idx, keeping the active tab consistent.
func (w *Workspace) DetachTab(idx int) (*Document, bool) {
	if idx < 0 || idx >= len(w.Tabs) {
		return nil, false
	}
	d := w.Tabs[idx]
	w.Tabs = append(w.Tabs[:idx], w.Tabs[idx+1:]...)
	if len(w.Tabs) == 0 {
		w.Active = 0
	} else if idx < w.Active {
		w.Active--
	} else if w.Active >= len(w.Tabs) {
		w.Active = len(w.Tabs) - 1
	}
	return d, true
}

// MoveTab moves the tab at index from to index to, keeping the active document active.
func (w *Workspace) MoveTab(from, to int) bool {
	n := len(w.Tabs)
	if from < 0 || from >= n || n <= 1 {
		return false
	}
	if to < 0 {
		to = 0
	}
	if to >= n {
		to = n - 1
	}
	if from == to {
		return false
	}
	tab := w.Tabs[from]
	if from < to {
		copy(w.Tabs[from:to], w.Tabs[from+1:to+1])
	} else {
		copy(w.Tabs[to+1:from+1], w.Tabs[to:from])
	}
	w.Tabs[to] = tab

	switch {
	case w.Active == from:
		w.Active = to
	case from < w.Active && w.Active <= to:
		w.Active--
	case to <= w.Active && w.Active < from:
		w.Active++
	}
	return true
}

// InsertTab inserts d at index idx (or appends if idx < 0 or >= len(Tabs)) and activates it.
// If a tab with the same ID is already open, it is updated and moved to idx rather than duplicated.
func (w *Workspace) InsertTab(d *Document, idx int) int {
	if d == nil {
		return -1
	}
	for i, tab := range w.Tabs {
		if tab.ID == d.ID {
			w.Tabs[i] = d
			w.Active = i
			if idx < 0 || idx >= len(w.Tabs) {
				idx = len(w.Tabs) - 1
			}
			w.MoveTab(i, idx)
			return w.Active
		}
	}
	if idx < 0 || idx > len(w.Tabs) {
		idx = len(w.Tabs)
	}
	w.Tabs = append(w.Tabs, nil)
	copy(w.Tabs[idx+1:], w.Tabs[idx:])
	w.Tabs[idx] = d
	w.Active = idx
	return idx
}

// ActiveDoc returns the currently active Document, or nil if no tabs are open.
func (w *Workspace) ActiveDoc() *Document {
	if len(w.Tabs) == 0 || w.Active < 0 || w.Active >= len(w.Tabs) {
		return nil
	}
	return w.Tabs[w.Active]
}

// ReloadFile re-parses an already open file in place if its path matches.
func (w *Workspace) ReloadFile(path string) (*Document, bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	for i, tab := range w.Tabs {
		if tab.Path == abs {
			updated, err := ParseFile(abs)
			if err != nil {
				return nil, false, err
			}
			updated.Revision = tab.Revision + 1
			w.Tabs[i] = updated
			return updated, true, nil
		}
	}
	return nil, false, nil
}

// FindTabByPath returns the open document for path, or nil if not open.
func (w *Workspace) FindTabByPath(path string) *Document {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	for _, tab := range w.Tabs {
		if tab.Path == abs {
			return tab
		}
	}
	return nil
}

// WatchPaths returns all filesystem paths currently open across tabs.
func (w *Workspace) WatchPaths() []string {
	var paths []string
	for _, tab := range w.Tabs {
		if tab.Path != "" {
			paths = append(paths, tab.Path)
		}
	}
	return paths
}

// IsMarkdownExt checks whether filename has a supported markdown/text extension.
func IsMarkdownExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdown", ".mkd", ".mdx":
		return true
	default:
		return false
	}
}

// ScanMarkdownDir walks root up to limit entries, ignoring VCS and build folders.
func ScanMarkdownDir(root string, limit int) []FileEntry {
	var entries []FileEntry
	skipDirs := map[string]bool{
		".git":         true,
		"node_modules": true,
		"vendor":       true,
		".venv":        true,
		"dist":         true,
		"build":        true,
		"target":       true,
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root {
				name := d.Name()
				if skipDirs[name] || strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !IsMarkdownExt(d.Name()) {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			rel = d.Name()
		}
		depth := strings.Count(filepath.ToSlash(rel), "/")
		entries = append(entries, FileEntry{
			Path:    p,
			RelPath: filepath.ToSlash(rel),
			Name:    d.Name(),
			Dir:     filepath.ToSlash(filepath.Dir(rel)),
			Depth:   depth,
		})
		if limit > 0 && len(entries) >= limit {
			return fs.SkipAll
		}
		return nil
	})
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Depth != entries[j].Depth {
			return entries[i].Depth < entries[j].Depth
		}
		return strings.ToLower(entries[i].RelPath) < strings.ToLower(entries[j].RelPath)
	})
	return entries
}

func preferredEntryIndex(entries []FileEntry) int {
	for i, e := range entries {
		if e.Depth == 0 && strings.EqualFold(e.Name, "README.md") {
			return i
		}
	}
	return 0
}
