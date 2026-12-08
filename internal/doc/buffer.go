package doc

import (
	"bytes"
	"sort"
)

// SourceRange identifies an exact [Start, End) byte range in the raw Buffer.
// Carrying SourceRange on every rendered Block enables exact Styled<->Raw sync
// scrolling today and incremental block-level editing in the future.
type SourceRange struct {
	Start int
	End   int
}

// Buffer is the source-of-truth raw document text with a precomputed line index.
type Buffer struct {
	data       []byte
	lineStarts []int
}

// NewBuffer constructs a Buffer and indexes line boundaries in a single linear pass.
func NewBuffer(src []byte) *Buffer {
	cp := make([]byte, len(src))
	copy(cp, src)
	b := &Buffer{data: cp}
	b.reindex()
	return b
}

func (b *Buffer) reindex() {
	b.lineStarts = b.lineStarts[:0]
	b.lineStarts = append(b.lineStarts, 0)
	for i, c := range b.data {
		if c == '\n' && i+1 < len(b.data) {
			b.lineStarts = append(b.lineStarts, i+1)
		}
	}
}

// Bytes returns the underlying raw markdown bytes (read-only view).
func (b *Buffer) Bytes() []byte {
	if b == nil {
		return nil
	}
	return b.data
}

// String returns the full source text.
func (b *Buffer) String() string {
	if b == nil {
		return ""
	}
	return string(b.data)
}

// Len returns the byte length of the buffer.
func (b *Buffer) Len() int {
	if b == nil {
		return 0
	}
	return len(b.data)
}

// LineCount returns the 1-based number of lines in the document.
func (b *Buffer) LineCount() int {
	if b == nil || len(b.data) == 0 {
		return 0
	}
	return len(b.lineStarts)
}

// LineOfOffset returns the 1-based line number containing byte offset off.
func (b *Buffer) LineOfOffset(off int) int {
	if b == nil || len(b.lineStarts) == 0 {
		return 1
	}
	if off <= 0 {
		return 1
	}
	if off >= len(b.data) {
		return len(b.lineStarts)
	}
	idx := sort.SearchInts(b.lineStarts, off)
	if idx < len(b.lineStarts) && b.lineStarts[idx] == off {
		return idx + 1
	}
	if idx == 0 {
		return 1
	}
	return idx
}

// OffsetOfLine returns the starting byte offset of a 1-based line number.
func (b *Buffer) OffsetOfLine(line int) int {
	if b == nil || len(b.lineStarts) == 0 {
		return 0
	}
	if line <= 1 {
		return 0
	}
	if line > len(b.lineStarts) {
		return len(b.data)
	}
	return b.lineStarts[line-1]
}

// Slice returns the raw text inside SourceRange r safely clamped to bounds.
func (b *Buffer) Slice(r SourceRange) []byte {
	if b == nil {
		return nil
	}
	start := max(0, min(r.Start, len(b.data)))
	end := max(start, min(r.End, len(b.data)))
	return b.data[start:end]
}

// ReplaceRange replaces [start, end) with replacement and reindexes lines.
// Designed for future live editing support.
func (b *Buffer) ReplaceRange(start, end int, replacement []byte) {
	if start < 0 {
		start = 0
	}
	if end > len(b.data) {
		end = len(b.data)
	}
	if start > end {
		start = end
	}
	out := make([]byte, 0, len(b.data)-(end-start)+len(replacement))
	out = append(out, b.data[:start]...)
	out = append(out, replacement...)
	out = append(out, b.data[end:]...)
	b.data = out
	b.reindex()
}

// WordCount estimates the word count cleanly without regex overhead.
func (b *Buffer) WordCount() int {
	if b == nil || len(b.data) == 0 {
		return 0
	}
	return len(bytes.Fields(b.data))
}
