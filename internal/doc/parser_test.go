package doc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleMD = `# Kerf Overview

This is a **bold**, *italic*, ~~struck~~, and ` + "`inline code`" + ` paragraph with a [link](https://example.com).

## Features

> [!IMPORTANT]
> Cold start must paint in under half a macOS dock bounce.

- [x] Fast Gio immediate-mode UI
- [ ] Full editor mode
  - Nested bullet item

| Engine | Startup | Binary |
| :--- | :---: | ---: |
| Gio | Instant | ~10MB |
| Electron | Slow | 200MB |

` + "```go\npackage main\nfunc main() {}\n```" + `

` + "```mermaid\nflowchart LR\n  A[CLI] --> B[Gio GPU]\n```" + `

---

![Diagram](./assets/demo.png)
`

func TestParseRichGFM(t *testing.T) {
	d := ParseBytes("test", "", "test.md", []byte(sampleMD))
	if len(d.Blocks) == 0 {
		t.Fatal("expected parsed blocks")
	}
	if len(d.Outline) != 2 {
		t.Fatalf("expected 2 headings in outline, got %d", len(d.Outline))
	}
	if d.Outline[0].Anchor != "kerf-overview" || d.Outline[1].Anchor != "features" {
		t.Fatalf("unexpected outline anchors: %+v", d.Outline)
	}

	kinds := make(map[BlockKind]int)
	for _, blk := range d.Blocks {
		kinds[blk.Kind]++
		if blk.StartLine < 1 {
			t.Fatalf("block %d (%v) missing StartLine", blk.ID, blk.Kind)
		}
	}
	for _, want := range []BlockKind{
		BlockHeading, BlockParagraph, BlockAlert, BlockList,
		BlockTable, BlockCode, BlockMermaid, BlockRule, BlockImage,
	} {
		if kinds[want] == 0 {
			t.Errorf("expected block kind %v to be parsed, got counts %+v", want, kinds)
		}
	}

	// Verify anchor lookup & line lookup
	if idx := d.BlockIndexForAnchor("#features"); idx < 0 {
		t.Fatalf("anchor lookup failed for #features")
	}
	if matches := d.SearchMatches("Electron"); len(matches) != 1 {
		t.Fatalf("expected 1 search match for Electron, got %v", matches)
	}
}

func TestBufferLineMappingAndEdit(t *testing.T) {
	b := NewBuffer([]byte("alpha\nbeta\ngamma"))
	if b.LineCount() != 3 {
		t.Fatalf("expected 3 lines, got %d", b.LineCount())
	}
	if b.LineOfOffset(0) != 1 || b.LineOfOffset(6) != 2 || b.LineOfOffset(11) != 3 {
		t.Fatalf("bad LineOfOffset mapping")
	}
	b.ReplaceRange(6, 10, []byte("BETA\nDELTA"))
	if b.LineCount() != 4 {
		t.Fatalf("expected 4 lines after ReplaceRange, got %d (%q)", b.LineCount(), b.String())
	}
}

func TestWorkspaceDirectoryScan(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Hi"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "docs", "guide.md"), []byte("# Guide"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".git", "ignored.md"), []byte("# No"), 0o644)

	ws := NewWorkspace()
	if err := ws.OpenInputs([]string{dir}); err != nil {
		t.Fatal(err)
	}
	if len(ws.Files) != 2 {
		t.Fatalf("expected 2 markdown files, got %+v", ws.Files)
	}
	if ws.ActiveDoc() == nil || ws.ActiveDoc().Title != "README.md" {
		t.Fatalf("expected README.md to open automatically, got %+v", ws.ActiveDoc())
	}
}

func TestToggleTaskCheckboxPersistsToDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.md")
	initial := "# Tasks\n\n- [ ] Ship kerf\n- [x] Build Mermaid\n"
	if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	d, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var listBlk *Block
	for i := range d.Blocks {
		if d.Blocks[i].Kind == BlockList {
			listBlk = &d.Blocks[i]
			break
		}
	}
	if listBlk == nil || len(listBlk.Items) != 2 {
		t.Fatalf("expected 2 task items, got %+v", listBlk)
	}
	if listBlk.Items[0].CheckOffset < 0 || listBlk.Items[0].Checked {
		t.Fatalf("expected unchecked first item with valid offset, got %+v", listBlk.Items[0])
	}

	checked, err := d.ToggleTaskCheckbox(listBlk.Items[0].CheckOffset)
	if err != nil || !checked {
		t.Fatalf("toggle failed: checked=%v err=%v", checked, err)
	}
	disk, _ := os.ReadFile(path)
	if !strings.Contains(string(disk), "- [x] Ship kerf") {
		t.Fatalf("expected persisted checkbox toggle, got:\n%s", string(disk))
	}
}

func TestUpdateContentAndAtomicSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(path, []byte("# Old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if d.Dirty {
		t.Fatalf("expected freshly parsed doc to be clean")
	}

	d.UpdateContent([]byte("# Updated\n\nNew body.\n"))
	if !d.Dirty || len(d.Outline) != 1 || d.Outline[0].Title != "Updated" {
		t.Fatalf("expected dirty doc with updated outline, got dirty=%v outline=%+v", d.Dirty, d.Outline)
	}
	if err := d.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if d.Dirty {
		t.Fatalf("expected doc to be clean after Save")
	}
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(disk) != "# Updated\n\nNew body.\n" {
		t.Fatalf("unexpected saved content: %q", string(disk))
	}

	other := filepath.Join(dir, "copy.md")
	d.UpdateContent([]byte("# Copy\n"))
	if err := d.SaveAs(other); err != nil {
		t.Fatalf("SaveAs failed: %v", err)
	}
	if d.Path != other || d.Title != "copy.md" || d.Dirty || d.IsVirtual {
		t.Fatalf("unexpected SaveAs metadata: path=%q title=%q dirty=%v virtual=%v", d.Path, d.Title, d.Dirty, d.IsVirtual)
	}
}

func BenchmarkParseTypicalDocument(b *testing.B) {
	src := []byte(strings.Repeat(sampleMD+"\n", 8))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ParseBytes("bench", "", "bench.md", src)
	}
}

func BenchmarkParseLargeDocument(b *testing.B) {
	large := []byte(strings.Repeat(sampleMD+"\n", 100))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ParseBytes("bench", "", "bench.md", large)
	}
}
