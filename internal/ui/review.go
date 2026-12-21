package ui

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"os"
	"sort"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

// ReviewDecision enumerates possible outcomes of --review mode.
type ReviewDecision string

const (
	DecisionApproved         ReviewDecision = "approved"
	DecisionChangesRequested ReviewDecision = "changes_requested"
	DecisionDismissed        ReviewDecision = "dismissed"
)

// ReviewComment is a single inline note anchored to a specific Markdown block's source line range.
type ReviewComment struct {
	BlockID   int    `json:"block_id"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Excerpt   string `json:"excerpt"`
	Comment   string `json:"comment"`
}

// ReviewResult is the deterministic JSON payload emitted to stdout (and optional --review-out)
// when kerf finishes a --review session.
type ReviewResult struct {
	Decision ReviewDecision  `json:"decision"`
	Approved bool            `json:"approved"`
	File     string          `json:"file,omitempty"`
	Comments []ReviewComment `json:"comments"`
}

// ExitCode returns the documented CLI exit status for the review decision:
// 0 = approved, 10 = changes_requested, 20 = dismissed.
func (r ReviewResult) ExitCode() int {
	switch r.Decision {
	case DecisionApproved:
		return 0
	case DecisionChangesRequested:
		return 10
	default:
		return 20
	}
}

// WriteJSON encodes r to stdout and optionally to outPath if non-empty.
func (r ReviewResult) WriteJSON(outPath string) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, _ = os.Stdout.Write(data)
	if outPath != "" {
		return os.WriteFile(outPath, data, 0o644)
	}
	return nil
}

type reviewState struct {
	enabled      bool
	decided      bool
	decision     ReviewDecision
	comments     map[int]*ReviewComment // blockID -> comment
	editingBlock int                    // -1 if no inline editor active
	editInput    widget.Editor
	needFocus    bool

	btnApprove        widget.Clickable
	btnRequestChanges widget.Clickable
	btnSaveNote       widget.Clickable
	btnCancelNote     widget.Clickable
	addClicks         map[int]*widget.Clickable
	delClicks         map[int]*widget.Clickable
}

func newReviewState(enabled bool) *reviewState {
	rs := &reviewState{
		enabled:      enabled,
		decision:     DecisionDismissed,
		comments:     make(map[int]*ReviewComment),
		editingBlock: -1,
		addClicks:    make(map[int]*widget.Clickable),
		delClicks:    make(map[int]*widget.Clickable),
	}
	rs.editInput.SingleLine = false
	rs.editInput.Submit = true
	return rs
}

func (r *reviewState) addBtn(blockID int) *widget.Clickable {
	c, ok := r.addClicks[blockID]
	if !ok {
		c = new(widget.Clickable)
		r.addClicks[blockID] = c
	}
	return c
}

func (r *reviewState) delBtn(blockID int) *widget.Clickable {
	c, ok := r.delClicks[blockID]
	if !ok {
		c = new(widget.Clickable)
		r.delClicks[blockID] = c
	}
	return c
}

func (r *reviewState) startEditing(blk doc.Block) {
	r.editingBlock = blk.ID
	r.editInput.SingleLine = false
	r.editInput.Submit = true
	if existing, ok := r.comments[blk.ID]; ok {
		r.editInput.SetText(existing.Comment)
		end := r.editInput.Len()
		r.editInput.SetCaret(end, end)
	} else {
		r.editInput.SetText("")
	}
	r.needFocus = true
}

func (r *reviewState) saveEditing(blk doc.Block) {
	txt := strings.TrimSpace(r.editInput.Text())
	if txt == "" {
		delete(r.comments, blk.ID)
	} else {
		excerpt := strings.TrimSpace(strings.ReplaceAll(blk.PlainText(), "\n", " "))
		if len(excerpt) > 96 {
			excerpt = excerpt[:93] + "..."
		}
		r.comments[blk.ID] = &ReviewComment{
			BlockID:   blk.ID,
			StartLine: blk.StartLine,
			EndLine:   blk.EndLine,
			Excerpt:   excerpt,
			Comment:   txt,
		}
	}
	r.editingBlock = -1
}

func (r *reviewState) buildResult(d *doc.Document) ReviewResult {
	var list []ReviewComment
	for _, c := range r.comments {
		list = append(list, *c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].StartLine != list[j].StartLine {
			return list[i].StartLine < list[j].StartLine
		}
		return list[i].BlockID < list[j].BlockID
	})
	file := ""
	if d != nil {
		if d.Path != "" {
			file = d.Path
		} else {
			file = d.DisplayName()
		}
	}
	return ReviewResult{
		Decision: r.decision,
		Approved: r.decision == DecisionApproved,
		File:     file,
		Comments: list,
	}
}

// layoutBlockReviewExtras renders the inline "+ Note" affordance, active comment editor,
// or saved comment card attached to blk when --review mode is enabled.
func (a *App) layoutBlockReviewExtras(gtx layout.Context, blk doc.Block, colW int) layout.Dimensions {
	rs := a.review
	if !rs.enabled {
		return layout.Dimensions{}
	}
	th := a.theme
	existing, hasComment := rs.comments[blk.ID]
	isEditing := rs.editingBlock == blk.ID

	addBtn := rs.addBtn(blk.ID)
	if addBtn.Clicked(gtx) {
		rs.startEditing(blk)
	}
	delBtn := rs.delBtn(blk.ID)
	if delBtn.Clicked(gtx) {
		delete(rs.comments, blk.ID)
	}

	if isEditing {
		rs.editInput.SingleLine = false
		rs.editInput.Submit = true
		rs.editInput.LineHeight = unit.Sp(18)
		if rs.needFocus {
			gtx.Execute(key.FocusCmd{Tag: &rs.editInput})
			rs.needFocus = false
		}
		for {
			ev, ok := rs.editInput.Update(gtx)
			if !ok {
				break
			}
			if _, isSub := ev.(widget.SubmitEvent); isSub {
				rs.saveEditing(blk)
				return layout.Dimensions{}
			}
		}
		if rs.btnSaveNote.Clicked(gtx) {
			rs.saveEditing(blk)
			return layout.Dimensions{}
		}
		if rs.btnCancelNote.Clicked(gtx) {
			rs.editingBlock = -1
			return layout.Dimensions{}
		}

		// Inline multi-line comment editor card (wraps downward; Enter saves, Shift+Enter inserts newline).
		return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(colW, 0)
			gtx.Constraints.Max.X = colW
			m := op.Record(gtx.Ops)
			d := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(10), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: unit.Dp(5), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(10.5), th.Warning, fmt.Sprintf("L%d", blk.StartLine))
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							egtx := gtx
							egtx.Constraints.Min.Y = gtx.Dp(20)
							egtx.Constraints.Max.Y = gtx.Dp(240)
							if rs.editInput.Len() == 0 {
								pgtx := egtx
								pgtx.Constraints.Min = image.Point{}
								layoutSingleLineLabel(pgtx, a.fonts, a.fonts.Body(font.Normal, font.Italic), unit.Sp(12), config.WithAlpha(th.FgMuted, 145), "Add note… (Shift+Enter for newline)")
							}
							return rs.editInput.Layout(egtx, a.fonts.Shaper, a.fonts.Body(font.Normal, font.Regular), unit.Sp(12.5), colorOp(gtx.Ops, th.Fg), colorOp(gtx.Ops, th.BgSelected))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.toolbarButton(gtx, &rs.btnSaveNote, "Save", true)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.toolbarButton(gtx, &rs.btnCancelNote, "Cancel", false)
						})
					}),
				)
			})
			call := m.Stop()
			box := image.Rect(0, 0, colW, d.Size.Y)
			fillRRect(gtx.Ops, box, gtx.Dp(5), th.BgElevated)
			strokeRRect(gtx.Ops, box, gtx.Dp(5), 1.2, th.Warning)
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(colW, d.Size.Y)}
		})
	}

	if hasComment {
		// Saved comment card anchored beneath block
		return layout.Inset{Top: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Pt(colW, 0)
			gtx.Constraints.Max.X = colW
			m := op.Record(gtx.Ops)
			d := layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: unit.Dp(5), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(10.5), th.Warning, fmt.Sprintf("NOTE L%d", existing.StartLine))
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return widget.Label{MaxLines: 0, LineHeight: unit.Sp(17.5)}.Layout(
								gtx, a.fonts.Shaper, a.fonts.Body(font.Normal, font.Regular), unit.Sp(12), existing.Comment, colorOp(gtx.Ops, th.Fg),
							)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.toolbarButton(gtx, addBtn, "Edit", false)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.toolbarButton(gtx, delBtn, "x", false)
						})
					}),
				)
			})
			call := m.Stop()
			box := image.Rect(0, 0, colW, d.Size.Y)
			fillRRect(gtx.Ops, box, gtx.Dp(5), config.WithAlpha(th.Warning, 24))
			fillRect(gtx.Ops, image.Rect(0, 0, gtx.Dp(3), d.Size.Y), th.Warning)
			strokeRRect(gtx.Ops, box, gtx.Dp(5), 1, config.WithAlpha(th.Warning, 110))
			call.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(colW, d.Size.Y)}
		})
	}

	// Subtle "+ Note" affordance below block
	return layout.Inset{Top: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return addBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fg := config.WithAlpha(th.FgMuted, 130)
			if addBtn.Hovered() {
				fg = th.Accent
			}
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10), fg, fmt.Sprintf("+ note (L%d)", blk.StartLine))
		})
	})
}

func (a *App) layoutReviewBar(gtx layout.Context) layout.Dimensions {
	rs := a.review
	if !rs.enabled {
		return layout.Dimensions{}
	}
	th := a.theme

	if rs.btnApprove.Clicked(gtx) {
		rs.decision = DecisionApproved
		rs.decided = true
		a.shouldClose = true
	}
	if rs.btnRequestChanges.Clicked(gtx) {
		rs.decision = DecisionChangesRequested
		rs.decided = true
		a.shouldClose = true
	}

	barH := gtx.Dp(42)
	fullW := gtx.Constraints.Max.X
	fillRect(gtx.Ops, image.Rect(0, 0, fullW, barH), th.BgElevated)
	drawHLine(gtx.Ops, fullW, 1, th.Border)

	barGtx := gtx
	barGtx.Constraints = layout.Constraints{Min: image.Pt(fullW, barH), Max: image.Pt(fullW, barH)}
	layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(barGtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				summary := fmt.Sprintf("REVIEW MODE  ·  %d note(s)  ·  click '+ note' on any block", len(rs.comments))
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Medium, font.Regular), unit.Sp(11), th.FgMuted, summary)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.reviewActionBtn(gtx, &rs.btnRequestChanges, "Request Changes", th.Caution, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.reviewActionBtn(gtx, &rs.btnApprove, "Approve", th.Tip, true)
						})
					}),
				)
			}),
		)
	})
	return layout.Dimensions{Size: image.Pt(fullW, barH)}
}

func (a *App) reviewActionBtn(gtx layout.Context, clk *widget.Clickable, label string, col color.NRGBA, solid bool) layout.Dimensions {
	th := a.theme
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fg := col
			if solid {
				fg = th.AccentFg
			}
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.SemiBold, font.Regular), unit.Sp(12), fg, label)
		})
		call := m.Stop()
		r := image.Rect(0, 0, d.Size.X, d.Size.Y)
		if solid {
			fillRRect(gtx.Ops, r, gtx.Dp(5), col)
		} else {
			bg := config.WithAlpha(col, 24)
			if clk.Hovered() {
				bg = config.WithAlpha(col, 44)
			}
			fillRRect(gtx.Ops, r, gtx.Dp(5), bg)
			strokeRRect(gtx.Ops, r, gtx.Dp(5), 1, col)
		}
		call.Add(gtx.Ops)
		return d
	})
}
