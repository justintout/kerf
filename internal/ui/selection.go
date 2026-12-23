package ui

import (
	"image"
	"image/color"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

// docPos identifies a character-accurate position anywhere in the rendered Document.
type docPos struct {
	block int
	atom  int
	rune  int
}

func cmpDocPos(a, b docPos) int {
	if a.block != b.block {
		if a.block < b.block {
			return -1
		}
		return 1
	}
	if a.atom != b.atom {
		if a.atom < b.atom {
			return -1
		}
		return 1
	}
	if a.rune != b.rune {
		if a.rune < b.rune {
			return -1
		}
		return 1
	}
	return 0
}

// selAtom is a single rendered text run (word, inline code pill, table cell word,
// or code block token) recorded in exact viewport coordinates for document-wide selection.
type selAtom struct {
	block        int
	atom         int
	rect         image.Rectangle // viewport-local pixel bounds
	text         string
	runeLen      int
	linkURL      string
	newlineAfter bool
}

// docSelection provides unified, OS-native, cross-block text selection across the entire
// Styled viewport: drag across headings/paragraphs/lists/tables/code blocks, double-click
// word, triple-click block, click anywhere to clear, Ctrl/Cmd+C copy, Ctrl/Cmd+A select all.
type docSelection struct {
	dragTag  int
	focusTag int

	dragActive bool
	dragPID    pointer.ID
	dragging   bool
	hasSel     bool
	anchor     docPos
	cursor     docPos

	pressPos     f32.Point
	lastPressAt  time.Duration
	lastPressPos f32.Point
	clickCount   int

	// Atoms and interactive exclusion rects from the previous completed frame.
	atoms    []selAtom
	excludes []image.Rectangle

	// Per-frame recording scratch space populated while rendering visible blocks.
	curBlock    int
	curAtomIdx  int
	rowAtoms    map[int][]selAtom
	rowExcludes map[int][]image.Rectangle
	rowHeights  map[int]int
	onCopy      func(string)
}

func newDocSelection(onCopy func(string)) *docSelection {
	return &docSelection{
		rowAtoms:    make(map[int][]selAtom),
		rowExcludes: make(map[int][]image.Rectangle),
		rowHeights:  make(map[int]int),
		onCopy:      onCopy,
	}
}

func selectionColor(th config.Theme) color.NRGBA {
	return config.WithAlpha(th.Accent, 95)
}

// Clear immediately removes any active highlight.
func (s *docSelection) Clear() {
	if s == nil {
		return
	}
	s.dragActive = false
	s.dragging = false
	s.hasSel = false
	s.anchor = docPos{}
	s.cursor = docPos{}
}

// HasSelection reports whether any non-empty text range is currently highlighted.
func (s *docSelection) HasSelection() bool {
	if s == nil || !s.hasSel {
		return false
	}
	return cmpDocPos(s.anchor, s.cursor) != 0
}

func (s *docSelection) orderedRange() (docPos, docPos, bool) {
	if !s.HasSelection() {
		return docPos{}, docPos{}, false
	}
	if cmpDocPos(s.anchor, s.cursor) <= 0 {
		return s.anchor, s.cursor, true
	}
	return s.cursor, s.anchor, true
}

// BeginFrame resets scratch maps before styledList lays out visible blocks.
func (s *docSelection) BeginFrame() {
	clear(s.rowAtoms)
	clear(s.rowExcludes)
	clear(s.rowHeights)
}

// BeginBlock prepares recording for block index blockIdx.
func (s *docSelection) BeginBlock(blockIdx int) {
	s.curBlock = blockIdx
	s.curAtomIdx = 0
	s.rowAtoms[blockIdx] = s.rowAtoms[blockIdx][:0]
	s.rowExcludes[blockIdx] = s.rowExcludes[blockIdx][:0]
}

// RecordExclude marks a row-local rectangle (e.g. a horizontal scrollbar or
// interactive button) where pointer drags pass through without starting selection.
func (s *docSelection) RecordExclude(rowRect image.Rectangle) {
	if s == nil || rowRect.Empty() {
		return
	}
	s.rowExcludes[s.curBlock] = append(s.rowExcludes[s.curBlock], rowRect)
}

// RecordAtom records a rendered text run at coordinates relative to the current row's
// top-left corner (0, 0), and returns the exact rune slice [startRune, endRune) that
// should be painted highlighted on this frame.
func (s *docSelection) RecordAtom(rowRect image.Rectangle, text, linkURL string, newlineAfter bool) (startRune, endRune int, highlighted bool) {
	if s == nil {
		return 0, 0, false
	}
	rl := utf8.RuneCountInString(text)
	idx := s.curAtomIdx
	s.curAtomIdx++

	s.rowAtoms[s.curBlock] = append(s.rowAtoms[s.curBlock], selAtom{
		block:        s.curBlock,
		atom:         idx,
		rect:         rowRect,
		text:         text,
		runeLen:      rl,
		linkURL:      linkURL,
		newlineAfter: newlineAfter,
	})

	return s.highlightRangeFor(s.curBlock, idx, rl)
}

// EndBlock stores the final rendered height of blockIdx.
func (s *docSelection) EndBlock(blockIdx, height int) {
	s.rowHeights[blockIdx] = height
}

// FinalizeFrame translates all visible row atoms into exact viewport pixel coordinates
// using layout.List's finalized Position.First, Position.Offset, and Position.Count.
func (s *docSelection) FinalizeFrame(pos layout.Position) {
	s.atoms = s.atoms[:0]
	s.excludes = s.excludes[:0]
	y := -pos.Offset
	for bi := pos.First; bi < pos.First+pos.Count; bi++ {
		if list, ok := s.rowAtoms[bi]; ok {
			for _, a := range list {
				a.rect = a.rect.Add(image.Pt(0, y))
				s.atoms = append(s.atoms, a)
			}
		}
		if ex, ok := s.rowExcludes[bi]; ok {
			for _, r := range ex {
				s.excludes = append(s.excludes, r.Add(image.Pt(0, y)))
			}
		}
		y += s.rowHeights[bi]
	}
}

func (s *docSelection) isExcluded(pt f32.Point) bool {
	p := image.Pt(int(pt.X), int(pt.Y))
	for _, r := range s.excludes {
		if p.In(r) {
			return true
		}
	}
	return false
}

func (s *docSelection) highlightRangeFor(blockIdx, atomIdx, runeLen int) (int, int, bool) {
	lo, hi, ok := s.orderedRange()
	if !ok || runeLen == 0 {
		return 0, 0, false
	}
	atomStart := docPos{block: blockIdx, atom: atomIdx, rune: 0}
	atomEnd := docPos{block: blockIdx, atom: atomIdx, rune: runeLen}
	if cmpDocPos(atomEnd, lo) <= 0 || cmpDocPos(atomStart, hi) >= 0 {
		return 0, 0, false
	}
	r0 := 0
	if lo.block == blockIdx && lo.atom == atomIdx {
		r0 = max(0, min(lo.rune, runeLen))
	}
	r1 := runeLen
	if hi.block == blockIdx && hi.atom == atomIdx {
		r1 = max(0, min(hi.rune, runeLen))
	}
	if r1 <= r0 {
		return 0, 0, false
	}
	return r0, r1, true
}

// paintHighlightSlice draws a crisp highlight rectangle behind runes [r0, r1) of a text run.
func paintHighlightSlice(ops *op.Ops, rect image.Rectangle, runeLen, r0, r1 int, col color.NRGBA) {
	if runeLen <= 0 || r1 <= r0 || rect.Empty() {
		return
	}
	w := rect.Dx()
	x0 := rect.Min.X + (w*r0)/runeLen
	x1 := rect.Min.X + (w*r1)/runeLen
	if x1 <= x0 {
		x1 = x0 + 2
	}
	fillRect(ops, image.Rect(x0, rect.Min.Y-1, x1, rect.Max.Y+1), col)
}

// hitTest maps a viewport-local point to the exact (block, atom, rune) position and
// reports whether the point landed directly inside an atom (and which atom).
func (s *docSelection) hitTest(pt f32.Point) (docPos, *selAtom, bool) {
	if len(s.atoms) == 0 {
		return docPos{}, nil, false
	}
	px, py := int(pt.X), int(pt.Y)

	// 1. Exact box hit
	for i := range s.atoms {
		a := &s.atoms[i]
		if px >= a.rect.Min.X && px <= a.rect.Max.X && py >= a.rect.Min.Y && py <= a.rect.Max.Y {
			r := interpRune(a.rect, a.runeLen, px)
			return docPos{block: a.block, atom: a.atom, rune: r}, a, true
		}
	}

	// 2. Same visual line (Y overlap): clamp to start of leftmost or end of rightmost atom
	var lineAtoms []*selAtom
	for i := range s.atoms {
		a := &s.atoms[i]
		if py >= a.rect.Min.Y-4 && py <= a.rect.Max.Y+4 {
			lineAtoms = append(lineAtoms, a)
		}
	}
	if len(lineAtoms) > 0 {
		best := lineAtoms[0]
		bestDx := distX(best.rect, px)
		for _, a := range lineAtoms[1:] {
			if d := distX(a.rect, px); d < bestDx {
				bestDx = d
				best = a
			}
		}
		r := interpRune(best.rect, best.runeLen, px)
		return docPos{block: best.block, atom: best.atom, rune: r}, best, false
	}

	// 3. Above all visible atoms or below all visible atoms
	first := &s.atoms[0]
	if py < first.rect.Min.Y {
		return docPos{block: first.block, atom: first.atom, rune: 0}, first, false
	}
	last := &s.atoms[len(s.atoms)-1]
	if py > last.rect.Max.Y {
		return docPos{block: last.block, atom: last.atom, rune: last.runeLen}, last, false
	}

	// 4. Vertical gap between blocks: snap to nearest atom vertically
	best := first
	bestScore := int(^uint(0) >> 1)
	for i := range s.atoms {
		a := &s.atoms[i]
		cy := (a.rect.Min.Y + a.rect.Max.Y) / 2
		dy := py - cy
		if dy < 0 {
			dy = -dy
		}
		dx := distX(a.rect, px)
		score := dy*8 + dx
		if score < bestScore {
			bestScore = score
			best = a
		}
	}
	r := interpRune(best.rect, best.runeLen, px)
	return docPos{block: best.block, atom: best.atom, rune: r}, best, false
}

func distX(r image.Rectangle, px int) int {
	if px < r.Min.X {
		return r.Min.X - px
	}
	if px > r.Max.X {
		return px - r.Max.X
	}
	return 0
}

func interpRune(r image.Rectangle, runeLen, px int) int {
	if runeLen <= 0 || r.Dx() <= 0 {
		return 0
	}
	if px <= r.Min.X {
		return 0
	}
	if px >= r.Max.X {
		return runeLen
	}
	frac := float32(px-r.Min.X) / float32(r.Dx())
	idx := int(frac*float32(runeLen) + 0.5)
	return max(0, min(idx, runeLen))
}

// HandleEvents processes pointer drags, double/triple clicks, link short-clicks,
// focus loss, Ctrl/Cmd+C, and Ctrl/Cmd+A for the entire Styled viewport.
func (s *docSelection) HandleEvents(gtx layout.Context, d *doc.Document, onLink func(string)) {
	slop := float32(gtx.Dp(3))
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &s.dragTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if !(e.Buttons.Contain(pointer.ButtonPrimary) || e.Source == pointer.Touch) {
				continue
			}
			if s.isExcluded(e.Position) {
				s.dragActive = false
				s.dragging = false
				continue
			}
			s.dragActive = true
			s.dragPID = e.PointerID

			pos, hitAtom, exact := s.hitTest(e.Position)
			dx := e.Position.X - s.lastPressPos.X
			dy := e.Position.Y - s.lastPressPos.Y
			if e.Time-s.lastPressAt < 400*time.Millisecond && dx*dx+dy*dy < 64 {
				s.clickCount++
			} else {
				s.clickCount = 1
			}
			s.lastPressAt = e.Time
			s.lastPressPos = e.Position
			s.pressPos = e.Position

			if exact && hitAtom != nil && s.clickCount == 2 {
				// Double-click: select whole word/atom
				s.anchor = docPos{block: hitAtom.block, atom: hitAtom.atom, rune: 0}
				s.cursor = docPos{block: hitAtom.block, atom: hitAtom.atom, rune: hitAtom.runeLen}
				s.hasSel = true
				s.dragging = false
			} else if exact && hitAtom != nil && s.clickCount >= 3 {
				// Triple-click: select whole block
				s.anchor = docPos{block: hitAtom.block, atom: 0, rune: 0}
				s.cursor = docPos{block: hitAtom.block, atom: 1 << 20, rune: 1 << 20}
				s.hasSel = true
				s.dragging = false
			} else {
				// Single click: immediately unhighlight any existing selection!
				s.anchor = pos
				s.cursor = pos
				s.hasSel = false
				s.dragging = true
			}
			gtx.Execute(key.FocusCmd{Tag: &s.focusTag})

		case pointer.Drag:
			if !s.dragActive || e.PointerID != s.dragPID {
				continue
			}
			if s.dragging {
				pos, _, _ := s.hitTest(e.Position)
				s.cursor = pos
				dx := e.Position.X - s.pressPos.X
				dy := e.Position.Y - s.pressPos.Y
				if e.Priority < pointer.Grabbed && dx*dx+dy*dy > slop*slop {
					gtx.Execute(pointer.GrabCmd{Tag: &s.dragTag, ID: e.PointerID})
				}
				if dx*dx+dy*dy > 12 || cmpDocPos(s.anchor, s.cursor) != 0 {
					s.hasSel = true
				}
			}

		case pointer.Release:
			if !s.dragActive || e.PointerID != s.dragPID {
				continue
			}
			if s.dragging && !s.hasSel {
				// Short click without drag -> open link if clicked directly on one!
				if _, hitAtom, exact := s.hitTest(e.Position); exact && hitAtom != nil && hitAtom.linkURL != "" && onLink != nil {
					onLink(hitAtom.linkURL)
				}
			}
			s.dragging = false
			s.dragActive = false

		case pointer.Cancel:
			s.dragging = false
			s.dragActive = false
		}
	}

	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &s.focusTag},
			key.Filter{Focus: &s.focusTag, Name: "C", Required: key.ModShortcut},
			key.Filter{Focus: &s.focusTag, Name: "A", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		switch ke := ev.(type) {
		case key.FocusEvent:
			if !ke.Focus {
				s.Clear()
			}
		case key.Event:
			if ke.State != key.Press {
				continue
			}
			switch ke.Name {
			case "C":
				s.Copy(gtx, d)
			case "A":
				s.SelectAll(d)
			}
		}
	}
}

// RegisterOverlay attaches the viewport-wide pass-through drag & focus area so mouse-wheel
// scrolling and interactive buttons (Copy, Source, checkboxes) continue to work seamlessly.
func (s *docSelection) RegisterOverlay(ops *op.Ops, viewport image.Rectangle) {
	area := clip.Rect(viewport).Push(ops)
	pass := pointer.PassOp{}.Push(ops)
	event.Op(ops, &s.dragTag)
	event.Op(ops, &s.focusTag)
	pass.Pop()
	area.Pop()
}

// SelectAll highlights the entire document.
func (s *docSelection) SelectAll(d *doc.Document) {
	if d == nil || len(d.Blocks) == 0 {
		return
	}
	s.anchor = docPos{block: 0, atom: 0, rune: 0}
	s.cursor = docPos{block: len(d.Blocks) - 1, atom: 1 << 20, rune: 1 << 20}
	s.hasSel = true
}

// SelectedText reconstructs the exact selected text across all selected blocks (both visible
// and off-screen middle blocks).
func (s *docSelection) SelectedText(d *doc.Document) string {
	lo, hi, ok := s.orderedRange()
	if !ok || d == nil {
		return ""
	}

	// Group visible atoms by block for exact rune-sliced extraction.
	byBlock := make(map[int][]selAtom)
	for _, a := range s.atoms {
		if a.block >= lo.block && a.block <= hi.block {
			byBlock[a.block] = append(byBlock[a.block], a)
		}
	}

	var out strings.Builder
	for bi := lo.block; bi <= hi.block && bi < len(d.Blocks); bi++ {
		if bi > lo.block && out.Len() > 0 {
			out.WriteString("\n\n")
		}
		atoms, visible := byBlock[bi]
		if !visible {
			// Off-screen middle block between anchor and cursor
			out.WriteString(strings.TrimSpace(d.Blocks[bi].PlainText()))
			continue
		}
		for _, a := range atoms {
			r0, r1, sel := s.highlightRangeFor(a.block, a.atom, a.runeLen)
			if !sel {
				continue
			}
			runes := []rune(a.text)
			if r0 < 0 {
				r0 = 0
			}
			if r1 > len(runes) {
				r1 = len(runes)
			}
			out.WriteString(string(runes[r0:r1]))
			if a.newlineAfter && r1 == len(runes) {
				out.WriteByte('\n')
			}
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

// Copy writes the active selection to the OS clipboard.
func (s *docSelection) Copy(gtx layout.Context, d *doc.Document) bool {
	txt := s.SelectedText(d)
	if txt == "" {
		return false
	}
	gtx.Execute(clipboard.WriteCmd{
		Type: "application/text",
		Data: io.NopCloser(strings.NewReader(txt)),
	})
	if s.onCopy != nil {
		s.onCopy("Copied selection")
	}
	return true
}
