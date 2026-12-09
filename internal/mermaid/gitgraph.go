package mermaid

import (
	"fmt"
	"strings"
)

// GitCommit is a single commit node in a gitGraph diagram.
type GitCommit struct {
	ID      string
	Tag     string
	Type    string // NORMAL, REVERSE, HIGHLIGHT
	Branch  string
	Parents []int // Indices into Diagram.GitCommits
}

func parseGitGraph(lines []string) (*Diagram, error) {
	d := &Diagram{
		Kind:        KindGitGraph,
		GitBranches: []string{"main"},
	}
	branchIdx := map[string]int{"main": 0}
	branchHead := map[string]int{"main": -1}
	commitByID := make(map[string]int)
	curBranch := "main"
	seq := 0

	ensureBranch := func(name string) {
		name = strings.Trim(strings.TrimSpace(name), `"'`)
		if name == "" {
			return
		}
		if _, ok := branchIdx[name]; !ok {
			branchIdx[name] = len(d.GitBranches)
			d.GitBranches = append(d.GitBranches, name)
			branchHead[name] = -1
		}
	}

	addCommit := func(id, tag, typ string, extraParent int) {
		seq++
		if id == "" {
			id = fmt.Sprintf("c%d", seq)
		}
		if typ == "" {
			typ = "NORMAL"
		}
		var parents []int
		if h := branchHead[curBranch]; h >= 0 {
			parents = append(parents, h)
		}
		if extraParent >= 0 && (len(parents) == 0 || parents[0] != extraParent) {
			parents = append(parents, extraParent)
		}
		idx := len(d.GitCommits)
		d.GitCommits = append(d.GitCommits, GitCommit{
			ID:      id,
			Tag:     tag,
			Type:    strings.ToUpper(typ),
			Branch:  curBranch,
			Parents: parents,
		})
		branchHead[curBranch] = idx
		commitByID[id] = idx
	}

	for _, line := range lines {
		low := strings.ToLower(line)
		switch {
		case strings.HasPrefix(low, "title ") || strings.HasPrefix(low, "title:"):
			d.Title = sanitizeLabel(strings.TrimPrefix(line[len("title"):], ":"))
		case low == "commit" || strings.HasPrefix(low, "commit "):
			attrs := parseGitAttrs(line[len("commit"):])
			addCommit(attrs["id"], attrs["tag"], attrs["type"], -1)
		case strings.HasPrefix(low, "branch "):
			rest := strings.TrimSpace(line[len("branch "):])
			name := strings.Fields(rest)[0]
			name = strings.Trim(name, `"'`)
			parent := branchHead[curBranch]
			ensureBranch(name)
			if branchHead[name] < 0 {
				branchHead[name] = parent
			}
			curBranch = name
		case strings.HasPrefix(low, "checkout ") || strings.HasPrefix(low, "switch "):
			sp := strings.IndexByte(line, ' ')
			name := strings.Trim(strings.TrimSpace(line[sp+1:]), `"'`)
			if name != "" {
				ensureBranch(name)
				curBranch = name
			}
		case strings.HasPrefix(low, "merge "):
			rest := strings.TrimSpace(line[len("merge "):])
			fields := strings.Fields(rest)
			if len(fields) == 0 {
				continue
			}
			srcBranch := strings.Trim(fields[0], `"'`)
			ensureBranch(srcBranch)
			attrs := parseGitAttrs(strings.TrimPrefix(rest, fields[0]))
			id := attrs["id"]
			if id == "" {
				id = "merge " + srcBranch
			}
			addCommit(id, attrs["tag"], attrs["type"], branchHead[srcBranch])
		case strings.HasPrefix(low, "cherry-pick "):
			attrs := parseGitAttrs(line[len("cherry-pick "):])
			srcID := attrs["id"]
			parent := -1
			if idx, ok := commitByID[srcID]; ok {
				parent = idx
			}
			id := srcID
			if id != "" {
				id = "cp:" + id
			}
			addCommit(id, attrs["tag"], "HIGHLIGHT", parent)
		}
	}

	if len(d.GitCommits) == 0 {
		return nil, fmt.Errorf("no gitGraph commits found")
	}
	return d, nil
}

func parseGitAttrs(s string) map[string]string {
	out := make(map[string]string)
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		colon := strings.IndexByte(s, ':')
		if colon <= 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(s[:colon]))
		// Take only the last token before ':' as the key.
		if fields := strings.Fields(key); len(fields) > 0 {
			key = fields[len(fields)-1]
		}
		rest := strings.TrimSpace(s[colon+1:])
		if rest == "" {
			break
		}
		var val string
		if rest[0] == '"' || rest[0] == '\'' {
			q := rest[0]
			if end := strings.IndexByte(rest[1:], q); end >= 0 {
				val = rest[1 : 1+end]
				s = strings.TrimSpace(rest[2+end:])
			} else {
				val = strings.Trim(rest, `"'`)
				s = ""
			}
		} else {
			sp := strings.IndexAny(rest, " \t,")
			if sp >= 0 {
				val = rest[:sp]
				s = strings.TrimSpace(rest[sp+1:])
			} else {
				val = rest
				s = ""
			}
		}
		out[key] = val
	}
	return out
}

func layoutGitGraph(d *Diagram) *Layout {
	const (
		pad       float32 = 24
		laneGap   float32 = 48
		stepX     float32 = 64
		pillH     float32 = 24
	)

	maxName := 6
	for _, b := range d.GitBranches {
		if n := len([]rune(b)); n > maxName {
			maxName = n
		}
	}
	labelW := float32(maxName)*7.5 + 22
	if labelW < 76 {
		labelW = 76
	}
	if labelW > 140 {
		labelW = 140
	}

	laneIndex := make(map[string]int, len(d.GitBranches))
	for i, b := range d.GitBranches {
		laneIndex[b] = i
	}

	startX := pad + labelW + 26
	topY := pad + 24 // Room for tag badges above top lane

	out := &Layout{Kind: KindGitGraph, Title: d.Title}
	posByIdx := make([]Pt, len(d.GitCommits))

	laneStart := make([]float32, len(d.GitBranches))
	laneEnd := make([]float32, len(d.GitBranches))
	laneUsed := make([]bool, len(d.GitBranches))

	for i, c := range d.GitCommits {
		li := laneIndex[c.Branch]
		cx := startX + float32(i)*stepX
		cy := topY + float32(li)*laneGap
		pos := Pt{X: cx, Y: cy}
		posByIdx[i] = pos

		if !laneUsed[li] {
			laneStart[li] = cx
			laneEnd[li] = cx
			laneUsed[li] = true
		} else {
			laneEnd[li] = cx
		}

		out.GitCommits = append(out.GitCommits, PlacedGitCommit{
			ID:         c.ID,
			Tag:        c.Tag,
			Type:       c.Type,
			Pos:        pos,
			ColorIndex: li,
		})

		for pi, pIdx := range c.Parents {
			if pIdx < 0 || pIdx >= i {
				continue
			}
			pPos := posByIdx[pIdx]
			colorIdx := li
			if pi > 0 {
				colorIdx = laneIndex[d.GitCommits[pIdx].Branch]
			}
			out.GitLinks = append(out.GitLinks, PlacedGitLink{
				From:       pPos,
				To:         pos,
				ColorIndex: colorIdx,
				IsMerge:    pi > 0,
			})
		}
	}

	lastX := startX + float32(len(d.GitCommits)-1)*stepX
	for i, b := range d.GitBranches {
		ly := topY + float32(i)*laneGap
		sx, ex := laneStart[i], laneEnd[i]
		if !laneUsed[i] {
			sx, ex = startX, startX
		}
		out.GitLanes = append(out.GitLanes, PlacedGitLane{
			Name:       b,
			Y:          ly,
			StartX:     sx,
			EndX:       ex,
			ColorIndex: i,
			LabelBox:   Rect{X: pad, Y: ly - pillH/2, W: labelW, H: pillH},
		})
	}

	out.Width = lastX + pad + 36
	out.Height = topY + float32(len(d.GitBranches)-1)*laneGap + pad + 32
	return out
}
