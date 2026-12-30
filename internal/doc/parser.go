package doc

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var mdParser = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
	),
	goldmark.WithParserOptions(
		parser.WithAutoHeadingID(),
	),
)

// ParseBytes parses raw markdown bytes into a source-mapped Document.
func ParseBytes(id, path, title string, src []byte) *Document {
	start := time.Now()
	buf := NewBuffer(src)
	reader := text.NewReader(buf.Bytes())
	root := mdParser.Parser().Parse(reader)

	p := &irBuilder{
		src:       buf.Bytes(),
		buf:       buf,
		slugCount: make(map[string]int),
	}
	blocks := p.convertChildren(root, true)

	baseDir := ""
	if path != "" {
		baseDir = filepath.Dir(path)
	} else {
		baseDir, _ = os.Getwd()
	}

	return &Document{
		ID:        id,
		Path:      path,
		BaseDir:   baseDir,
		Title:     title,
		IsVirtual: path == "",
		Buffer:    buf,
		Blocks:    blocks,
		Outline:   p.outline,
		ParseTime: time.Since(start),
	}
}

// ParseFile loads and parses a markdown file from disk.
func ParseFile(path string) (*Document, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	d := ParseBytes(abs, abs, filepath.Base(abs), data)
	d.ModTime = info.ModTime()
	return d, nil
}

// UpdateContent replaces the document's in-memory text, re-parses the Block IR
// and outline, and marks the document dirty.
func (d *Document) UpdateContent(src []byte) {
	if d == nil {
		return
	}
	parsed := ParseBytes(d.ID, d.Path, d.Title, src)
	d.Buffer = parsed.Buffer
	d.Blocks = parsed.Blocks
	d.Outline = parsed.Outline
	d.ParseTime = parsed.ParseTime
	d.Dirty = true
	d.Revision++
}

// Save writes the document's buffer atomically to its existing Path.
func (d *Document) Save() error {
	if d == nil {
		return fmt.Errorf("no active document")
	}
	if d.Path == "" {
		return fmt.Errorf("document has no file path; use Save As")
	}
	return d.SaveAs(d.Path)
}

// SaveAs writes the document's buffer atomically to targetPath and binds the document to it.
func (d *Document) SaveAs(targetPath string) error {
	if d == nil {
		return fmt.Errorf("no active document")
	}
	abs, err := filepath.Abs(targetPath)
	if err != nil {
		abs = targetPath
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	mode := os.FileMode(0o644)
	if info, err := os.Stat(abs); err == nil {
		mode = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(dir, ".kerf-save-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(d.Buffer.Bytes()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, abs); err != nil {
		return err
	}
	cleanup = false

	if info, err := os.Stat(abs); err == nil {
		d.ModTime = info.ModTime()
	} else {
		d.ModTime = time.Now()
	}
	d.ID = abs
	d.Path = abs
	d.SourceURL = ""
	d.BaseDir = dir
	d.Title = filepath.Base(abs)
	d.IsVirtual = false
	d.Dirty = false
	d.Revision++
	return nil
}

type irBuilder struct {
	src       []byte
	buf       *Buffer
	outline   []OutlineItem
	slugCount map[string]int
	nextID    int
}

func (b *irBuilder) allocID() int {
	id := b.nextID
	b.nextID++
	return id
}

func (b *irBuilder) nodeRange(n ast.Node) SourceRange {
	r := b.rawNodeRange(n)
	if r.Start < 0 {
		return SourceRange{Start: 0, End: 0}
	}
	return r
}

func (b *irBuilder) rawNodeRange(n ast.Node) SourceRange {
	minStart := -1
	maxEnd := -1
	if n.Type() == ast.TypeBlock {
		lines := n.Lines()
		for i := 0; i < lines.Len(); i++ {
			seg := lines.At(i)
			if minStart < 0 || seg.Start < minStart {
				minStart = seg.Start
			}
			if seg.Stop > maxEnd {
				maxEnd = seg.Stop
			}
		}
	} else if t, ok := n.(*ast.Text); ok {
		seg := t.Segment
		if minStart < 0 || seg.Start < minStart {
			minStart = seg.Start
		}
		if seg.Stop > maxEnd {
			maxEnd = seg.Stop
		}
	}
	for ch := n.FirstChild(); ch != nil; ch = ch.NextSibling() {
		r := b.rawNodeRange(ch)
		if r.Start >= 0 && (minStart < 0 || r.Start < minStart) {
			minStart = r.Start
		}
		if r.End > maxEnd {
			maxEnd = r.End
		}
	}
	return SourceRange{Start: minStart, End: maxEnd}
}

func (b *irBuilder) fillLines(blk *Block, n ast.Node) {
	r := b.nodeRange(n)
	blk.Range = r
	blk.StartLine = b.buf.LineOfOffset(r.Start)
	endOff := r.End
	if endOff > r.Start {
		endOff--
	}
	blk.EndLine = b.buf.LineOfOffset(endOff)
}

func (b *irBuilder) convertChildren(parent ast.Node, topLevel bool) []Block {
	var blocks []Block
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		blk, ok := b.convertBlock(n, topLevel, len(blocks))
		if ok {
			blocks = append(blocks, blk)
		}
	}
	return blocks
}

func (b *irBuilder) convertBlock(n ast.Node, topLevel bool, blockIndex int) (Block, bool) {
	switch node := n.(type) {
	case *ast.Heading:
		spans := b.extractSpans(node, 0, "")
		title := spansPlainText(spans)
		anchor := b.uniqueSlug(title)
		blk := Block{
			ID:     b.allocID(),
			Kind:   BlockHeading,
			Level:  node.Level,
			Anchor: anchor,
			Spans:  spans,
		}
		b.fillLines(&blk, node)
		if topLevel {
			b.outline = append(b.outline, OutlineItem{
				Level:      node.Level,
				Title:      title,
				Anchor:     anchor,
				BlockIndex: blockIndex,
				Line:       blk.StartLine,
			})
		}
		return blk, true

	case *ast.Paragraph:
		// Detect standalone image paragraph so it renders as a crisp image block.
		if img, ok := singleImageChild(node); ok {
			blk := Block{
				ID:       b.allocID(),
				Kind:     BlockImage,
				ImageSrc: string(img.Destination),
				ImageAlt: b.extractNodeText(img),
			}
			b.fillLines(&blk, node)
			return blk, true
		}
		spans := b.extractSpans(node, 0, "")
		if len(spans) == 0 {
			return Block{}, false
		}
		blk := Block{
			ID:    b.allocID(),
			Kind:  BlockParagraph,
			Spans: spans,
		}
		b.fillLines(&blk, node)
		return blk, true

	case *ast.TextBlock:
		spans := b.extractSpans(node, 0, "")
		if len(spans) == 0 {
			return Block{}, false
		}
		blk := Block{
			ID:    b.allocID(),
			Kind:  BlockParagraph,
			Spans: spans,
		}
		b.fillLines(&blk, node)
		return blk, true

	case *ast.FencedCodeBlock:
		lang := strings.TrimSpace(string(node.Language(b.src)))
		code := b.extractLines(node)
		kind := BlockCode
		if strings.EqualFold(lang, "mermaid") {
			kind = BlockMermaid
		}
		blk := Block{
			ID:       b.allocID(),
			Kind:     kind,
			Language: lang,
			Code:     code,
		}
		b.fillLines(&blk, node)
		return blk, true

	case *ast.CodeBlock:
		code := b.extractLines(node)
		blk := Block{
			ID:   b.allocID(),
			Kind: BlockCode,
			Code: code,
		}
		b.fillLines(&blk, node)
		return blk, true

	case *ast.Blockquote:
		children := b.convertChildren(node, false)
		blk := Block{
			ID:       b.allocID(),
			Kind:     BlockQuote,
			Children: children,
		}
		b.detectAlert(&blk)
		b.fillLines(&blk, node)
		return blk, true

	case *ast.List:
		var items []ListItem
		b.flattenList(node, 0, &items)
		blk := Block{
			ID:      b.allocID(),
			Kind:    BlockList,
			Ordered: node.IsOrdered(),
			Items:   items,
		}
		b.fillLines(&blk, node)
		return blk, true

	case *ast.ThematicBreak:
		blk := Block{
			ID:   b.allocID(),
			Kind: BlockRule,
		}
		b.fillLines(&blk, node)
		return blk, true

	case *extast.Table:
		blk := b.convertTable(node)
		b.fillLines(&blk, node)
		return blk, true

	case *ast.HTMLBlock:
		raw := strings.TrimSpace(b.extractLines(node))
		if raw == "" {
			return Block{}, false
		}
		blk := Block{
			ID:       b.allocID(),
			Kind:     BlockCode,
			Language: "html",
			Code:     raw,
		}
		b.fillLines(&blk, node)
		return blk, true
	}
	return Block{}, false
}

func (b *irBuilder) detectAlert(blk *Block) {
	if len(blk.Children) == 0 || blk.Children[0].Kind != BlockParagraph || len(blk.Children[0].Spans) == 0 {
		return
	}
	first := strings.TrimSpace(blk.Children[0].Spans[0].Text)
	var kind AlertKind
	var prefix string
	for _, candidate := range []AlertKind{AlertNote, AlertTip, AlertImportant, AlertWarning, AlertCaution} {
		tag := "[!" + string(candidate) + "]"
		if strings.HasPrefix(strings.ToUpper(first), tag) {
			kind = candidate
			prefix = first[:len(tag)]
			break
		}
	}
	if kind == "" {
		return
	}
	blk.Kind = BlockAlert
	blk.AlertKind = kind

	// Strip the [!TYPE] marker from the first span cleanly.
	rest := strings.TrimLeft(strings.TrimPrefix(blk.Children[0].Spans[0].Text, prefix), " \t\n")
	if rest == "" {
		blk.Children[0].Spans = blk.Children[0].Spans[1:]
		if len(blk.Children[0].Spans) > 0 && (blk.Children[0].Spans[0].SoftBreak || blk.Children[0].Spans[0].HardBreak) {
			blk.Children[0].Spans = blk.Children[0].Spans[1:]
		}
		if len(blk.Children[0].Spans) == 0 {
			blk.Children = blk.Children[1:]
		}
	} else {
		blk.Children[0].Spans[0].Text = rest
	}
}

func (b *irBuilder) flattenList(list *ast.List, depth int, out *[]ListItem) {
	num := list.Start
	if num <= 0 {
		num = 1
	}
	for ch := list.FirstChild(); ch != nil; ch = ch.NextSibling() {
		li, ok := ch.(*ast.ListItem)
		if !ok {
			continue
		}
		item := ListItem{
			Depth:       depth,
			Ordered:     list.IsOrdered(),
			Number:      num,
			CheckOffset: -1,
		}
		num++

		var nestedLists []*ast.List
		for sub := li.FirstChild(); sub != nil; sub = sub.NextSibling() {
			switch s := sub.(type) {
			case *ast.List:
				nestedLists = append(nestedLists, s)
			case *ast.Paragraph, *ast.TextBlock:
				b.extractTaskCheckbox(s, &item)
				spans := b.extractSpans(s, 0, "")
				if len(item.Spans) > 0 && len(spans) > 0 {
					item.Spans = append(item.Spans, Span{HardBreak: true})
				}
				item.Spans = append(item.Spans, spans...)
			default:
				if subBlk, ok := b.convertBlock(sub, false, 0); ok {
					item.SubBlocks = append(item.SubBlocks, subBlk)
				}
			}
		}
		*out = append(*out, item)
		for _, nl := range nestedLists {
			b.flattenList(nl, depth+1, out)
		}
	}
}

func (b *irBuilder) extractTaskCheckbox(container ast.Node, item *ListItem) {
	if first := container.FirstChild(); first != nil {
		if cb, ok := first.(*extast.TaskCheckBox); ok {
			item.IsTask = true
			item.Checked = cb.IsChecked
			item.CheckOffset = b.findCheckboxOffset(container)
		}
	}
}

func (b *irBuilder) findCheckboxOffset(container ast.Node) int {
	off := -1
	_ = ast.Walk(container, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || off >= 0 {
			return ast.WalkContinue, nil
		}
		if t, ok := n.(*ast.Text); ok {
			off = t.Segment.Start
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	if off < 0 {
		off = b.nodeRange(container).Start
	}
	line := b.buf.LineOfOffset(off)
	lineStart := b.buf.OffsetOfLine(line)
	lineEnd := len(b.src)
	if nl := bytes.IndexByte(b.src[lineStart:], '\n'); nl >= 0 {
		lineEnd = lineStart + nl
	}
	seg := b.src[lineStart:lineEnd]
	for i := 0; i+2 < len(seg); i++ {
		if seg[i] == '[' && seg[i+2] == ']' {
			ch := seg[i+1]
			if ch == ' ' || ch == 'x' || ch == 'X' {
				return lineStart + i + 1
			}
		}
	}
	return -1
}

// ToggleTaskCheckbox surgically flips a task checkbox (' ' <-> 'x') at checkOffset
// in the raw Buffer, persists to disk if the Document is file-backed, and re-parses
// the Block IR in place.
func (d *Document) ToggleTaskCheckbox(checkOffset int) (bool, error) {
	if d == nil || d.Buffer == nil {
		return false, fmt.Errorf("no active document")
	}
	raw := d.Buffer.Bytes()
	if checkOffset <= 0 || checkOffset+1 >= len(raw) {
		return false, fmt.Errorf("checkbox offset out of range")
	}
	if raw[checkOffset-1] != '[' || raw[checkOffset+1] != ']' {
		return false, fmt.Errorf("buffer changed at checkbox offset")
	}
	var next byte
	checked := false
	switch raw[checkOffset] {
	case ' ':
		next = 'x'
		checked = true
	case 'x', 'X':
		next = ' '
		checked = false
	default:
		return false, fmt.Errorf("unexpected checkbox char %q", raw[checkOffset])
	}

	d.Buffer.ReplaceRange(checkOffset, checkOffset+1, []byte{next})
	if d.Path != "" {
		if err := os.WriteFile(d.Path, d.Buffer.Bytes(), 0o644); err != nil {
			return false, err
		}
		if info, err := os.Stat(d.Path); err == nil {
			d.ModTime = info.ModTime()
		}
	}

	reparsed := ParseBytes(d.ID, d.Path, d.Title, d.Buffer.Bytes())
	d.Blocks = reparsed.Blocks
	d.Outline = reparsed.Outline
	d.ParseTime = reparsed.ParseTime
	return checked, nil
}

func (b *irBuilder) convertTable(tbl *extast.Table) Block {
	aligns := make([]ColumnAlign, len(tbl.Alignments))
	for i, a := range tbl.Alignments {
		switch a {
		case extast.AlignLeft:
			aligns[i] = AlignLeft
		case extast.AlignCenter:
			aligns[i] = AlignCenter
		case extast.AlignRight:
			aligns[i] = AlignRight
		default:
			aligns[i] = AlignNone
		}
	}

	var rows []TableRow
	for rowNode := tbl.FirstChild(); rowNode != nil; rowNode = rowNode.NextSibling() {
		var isHeader bool
		switch rowNode.(type) {
		case *extast.TableHeader:
			isHeader = true
		case *extast.TableRow:
			isHeader = false
		default:
			continue
		}
		var cells []TableCell
		col := 0
		for cellNode := rowNode.FirstChild(); cellNode != nil; cellNode = cellNode.NextSibling() {
			align := AlignNone
			if col < len(aligns) {
				align = aligns[col]
			}
			cells = append(cells, TableCell{
				Spans: b.extractSpans(cellNode, 0, ""),
				Align: align,
			})
			col++
		}
		rows = append(rows, TableRow{
			IsHeader: isHeader,
			Cells:    cells,
		})
	}

	return Block{
		ID:         b.allocID(),
		Kind:       BlockTable,
		Alignments: aligns,
		Rows:       rows,
	}
}

func (b *irBuilder) extractSpans(parent ast.Node, style InlineStyle, linkURL string) []Span {
	var spans []Span
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch node := n.(type) {
		case *extast.TaskCheckBox:
			// Already handled on ListItem.
			continue
		case *ast.Text:
			txt := string(node.Segment.Value(b.src))
			if txt != "" {
				spans = append(spans, Span{Text: txt, Style: style, LinkURL: linkURL})
			}
			if node.HardLineBreak() {
				spans = append(spans, Span{HardBreak: true})
			} else if node.SoftLineBreak() {
				spans = append(spans, Span{SoftBreak: true, Text: " ", Style: style, LinkURL: linkURL})
			}
		case *ast.String:
			txt := string(node.Value)
			if txt != "" {
				spans = append(spans, Span{Text: txt, Style: style, LinkURL: linkURL})
			}
		case *ast.CodeSpan:
			code := b.extractNodeText(node)
			spans = append(spans, Span{Text: code, Style: style | StyleCode, LinkURL: linkURL})
		case *ast.Emphasis:
			nextStyle := style
			if node.Level >= 2 {
				nextStyle |= StyleBold
			} else {
				nextStyle |= StyleItalic
			}
			spans = append(spans, b.extractSpans(node, nextStyle, linkURL)...)
		case *extast.Strikethrough:
			spans = append(spans, b.extractSpans(node, style|StyleStrike, linkURL)...)
		case *ast.Link:
			dest := string(node.Destination)
			spans = append(spans, b.extractSpans(node, style|StyleLink, dest)...)
		case *ast.AutoLink:
			u := string(node.URL(b.src))
			lbl := string(node.Label(b.src))
			if lbl == "" {
				lbl = u
			}
			spans = append(spans, Span{Text: lbl, Style: style | StyleLink, LinkURL: u})
		case *ast.Image:
			alt := b.extractNodeText(node)
			if alt == "" {
				alt = string(node.Destination)
			}
			spans = append(spans, Span{
				Text:    fmt.Sprintf("[img: %s]", alt),
				Style:   style | StyleLink,
				LinkURL: string(node.Destination),
			})
		case *ast.RawHTML:
			raw := string(node.Segments.Value(b.src))
			if strings.EqualFold(strings.TrimSpace(raw), "<br>") || strings.EqualFold(strings.TrimSpace(raw), "<br/>") || strings.EqualFold(strings.TrimSpace(raw), "<br />") {
				spans = append(spans, Span{HardBreak: true})
			}
		default:
			spans = append(spans, b.extractSpans(node, style, linkURL)...)
		}
	}
	return coalesceSpans(spans)
}

func coalesceSpans(in []Span) []Span {
	if len(in) <= 1 {
		return in
	}
	out := make([]Span, 0, len(in))
	for _, s := range in {
		if len(out) > 0 && !s.HardBreak && !s.SoftBreak {
			prev := &out[len(out)-1]
			if !prev.HardBreak && !prev.SoftBreak && prev.Style == s.Style && prev.LinkURL == s.LinkURL {
				prev.Text += s.Text
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

func (b *irBuilder) extractNodeText(n ast.Node) string {
	var buf bytes.Buffer
	_ = ast.Walk(n, func(curr ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := curr.(type) {
		case *ast.Text:
			buf.Write(t.Segment.Value(b.src))
			if t.SoftLineBreak() {
				buf.WriteByte(' ')
			}
		case *ast.String:
			buf.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return buf.String()
}

func (b *irBuilder) extractLines(n ast.Node) string {
	var buf bytes.Buffer
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		buf.Write(seg.Value(b.src))
	}
	return strings.TrimRight(buf.String(), "\n")
}

func singleImageChild(p *ast.Paragraph) (*ast.Image, bool) {
	if p.ChildCount() != 1 {
		return nil, false
	}
	img, ok := p.FirstChild().(*ast.Image)
	return img, ok
}

func spansPlainText(spans []Span) string {
	var sb strings.Builder
	for _, s := range spans {
		if s.HardBreak {
			sb.WriteByte(' ')
			continue
		}
		sb.WriteString(s.Text)
	}
	return strings.TrimSpace(sb.String())
}

func (b *irBuilder) uniqueSlug(title string) string {
	base := Slugify(title)
	if base == "" {
		base = "section"
	}
	count := b.slugCount[base]
	b.slugCount[base] = count + 1
	if count == 0 {
		return base
	}
	return fmt.Sprintf("%s-%d", base, count)
}

// Slugify converts a heading title into a GitHub-compatible anchor slug.
func Slugify(s string) string {
	var out strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			out.WriteRune(r)
			prevDash = false
		case r == ' ' || r == '-' || r == '_':
			if !prevDash && out.Len() > 0 {
				out.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.TrimRight(out.String(), "-")
}
