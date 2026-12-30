package doc

import (
	"path/filepath"
	"strings"
	"time"
)

// BlockKind enumerates top-level renderable markdown blocks.
type BlockKind uint8

const (
	BlockParagraph BlockKind = iota
	BlockHeading
	BlockCode
	BlockMermaid
	BlockTable
	BlockList
	BlockQuote
	BlockAlert
	BlockRule
	BlockImage
)

// AlertKind identifies GitHub-style admonition alerts.
type AlertKind string

const (
	AlertNote      AlertKind = "NOTE"
	AlertTip       AlertKind = "TIP"
	AlertImportant AlertKind = "IMPORTANT"
	AlertWarning   AlertKind = "WARNING"
	AlertCaution   AlertKind = "CAUTION"
)

// ColumnAlign represents GFM table column alignment.
type ColumnAlign uint8

const (
	AlignNone ColumnAlign = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// InlineStyle is a bitmask of active inline text decorations.
type InlineStyle uint8

const (
	StyleBold InlineStyle = 1 << iota
	StyleItalic
	StyleStrike
	StyleCode
	StyleLink
)

// Span is a styled inline text run inside a paragraph, heading, list item, or table cell.
type Span struct {
	Text      string
	Style     InlineStyle
	LinkURL   string
	SoftBreak bool
	HardBreak bool
}

// ListItem represents an item in an ordered or unordered list (including GFM task lists).
type ListItem struct {
	Depth       int
	Ordered     bool
	Number      int
	IsTask      bool
	Checked     bool
	CheckOffset int // Exact byte offset of ' ' or 'x' inside [ ]/[x] in Buffer (-1 if unknown)
	Spans       []Span
	SubBlocks   []Block // Nested code blocks or blockquotes inside a list item
}

// TableCell represents a single cell in a GFM table.
type TableCell struct {
	Spans []Span
	Align ColumnAlign
}

// TableRow represents a row of cells.
type TableRow struct {
	IsHeader bool
	Cells    []TableCell
}

// Block is a single virtualizable visual unit in the rendered document.
type Block struct {
	ID        int
	Kind      BlockKind
	Range     SourceRange
	StartLine int
	EndLine   int

	// Heading fields
	Level  int
	Anchor string

	// Rich inline content (Paragraph, Heading)
	Spans []Span

	// Code & Mermaid fields
	Language string
	Code     string

	// Table fields
	Alignments []ColumnAlign
	Rows       []TableRow

	// List fields
	Ordered bool
	Items   []ListItem

	// Blockquote / Alert fields
	AlertKind AlertKind
	Children  []Block

	// Standalone Image fields
	ImageSrc string
	ImageAlt string
}

// PlainText extracts searchable plain text for this block.
func (b Block) PlainText() string {
	var sb strings.Builder
	writeSpans := func(spans []Span) {
		for _, s := range spans {
			sb.WriteString(s.Text)
			if s.SoftBreak {
				sb.WriteByte(' ')
			} else if s.HardBreak {
				sb.WriteByte('\n')
			}
		}
	}
	switch b.Kind {
	case BlockParagraph, BlockHeading:
		writeSpans(b.Spans)
	case BlockCode, BlockMermaid:
		sb.WriteString(b.Code)
	case BlockImage:
		sb.WriteString(b.ImageAlt)
		sb.WriteByte(' ')
		sb.WriteString(b.ImageSrc)
	case BlockList:
		for _, it := range b.Items {
			writeSpans(it.Spans)
			sb.WriteByte('\n')
		}
	case BlockTable:
		for _, row := range b.Rows {
			for _, cell := range row.Cells {
				writeSpans(cell.Spans)
				sb.WriteByte(' ')
			}
			sb.WriteByte('\n')
		}
	case BlockQuote, BlockAlert:
		for _, ch := range b.Children {
			sb.WriteString(ch.PlainText())
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// OutlineItem represents an entry in the document Table of Contents.
type OutlineItem struct {
	Level      int
	Title      string
	Anchor     string
	BlockIndex int
	Line       int
}

// Document holds both the raw source Buffer and the parsed, source-mapped Block IR.
type Document struct {
	ID        string // Unique tab identifier (cleaned absolute path, remote URL, or virtual ID)
	Path      string // Filesystem path (empty for remote URLs / stdin / virtual docs)
	SourceURL string // Canonical HTTP(S) URL for remotely fetched documents
	BaseDir   string // Directory used to resolve relative links and local images
	Title     string // Display tab title
	IsVirtual bool   // True for stdin, remote URLs, or welcome screen (not backed by a local file)
	Dirty     bool   // True when edited in memory and not yet saved to disk
	Revision  uint64 // Monotonic counter incremented on edits/saves/reloads
	Buffer    *Buffer
	Blocks    []Block
	Outline   []OutlineItem
	ParseTime time.Duration
	ModTime   time.Time
}

// DisplayName returns the concise file/tab title.
func (d *Document) DisplayName() string {
	if d == nil {
		return ""
	}
	if d.Title != "" {
		return d.Title
	}
	if d.Path != "" {
		return filepath.Base(d.Path)
	}
	return "Untitled"
}

// BlockIndexForAnchor finds the block index matching a heading anchor (with or without leading '#').
func (d *Document) BlockIndexForAnchor(anchor string) int {
	if d == nil {
		return -1
	}
	target := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(anchor), "#"))
	if target == "" {
		return -1
	}
	for _, item := range d.Outline {
		if strings.ToLower(item.Anchor) == target {
			return item.BlockIndex
		}
	}
	// Fallback: partial prefix/contains match for agent convenience
	for _, item := range d.Outline {
		if strings.Contains(strings.ToLower(item.Anchor), target) ||
			strings.Contains(strings.ToLower(item.Title), target) {
			return item.BlockIndex
		}
	}
	return -1
}

// BlockIndexForLine returns the best-matching block index for a 1-based line number.
func (d *Document) BlockIndexForLine(line int) int {
	if d == nil || len(d.Blocks) == 0 {
		return 0
	}
	if line <= 1 {
		return 0
	}
	best := 0
	for i, blk := range d.Blocks {
		if blk.StartLine <= line {
			best = i
		} else {
			break
		}
	}
	return best
}

// SearchMatches returns indices of blocks containing query (case-insensitive).
func (d *Document) SearchMatches(query string) []int {
	if d == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var matches []int
	for i, blk := range d.Blocks {
		if strings.Contains(strings.ToLower(blk.PlainText()), q) {
			matches = append(matches, i)
		}
	}
	return matches
}
