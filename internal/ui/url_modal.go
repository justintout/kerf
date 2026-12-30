package ui

import (
	"context"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

func (a *App) openURLModal() {
	a.urlModalOpen = true
	a.urlModalNeedFocus = true
	a.urlModalErr = ""
	a.paletteOpen = false
	a.searchOpen = false
	a.helpOpen = false
	a.closePopovers()
	if a.updateModal != nil {
		a.updateModal.open = false
	}
}

func (a *App) closeURLModal() {
	if a.urlModalCancel != nil {
		a.urlModalCancel()
		a.urlModalCancel = nil
	}
	a.urlModalOpen = false
	a.urlModalLoading = false
	a.urlModalErr = ""
}

func (a *App) submitURLModal() {
	if a.urlModalLoading {
		return
	}
	raw := strings.TrimSpace(a.urlInput.Text())
	if raw == "" {
		a.urlModalErr = "Enter an http:// or https:// URL to a Markdown file."
		return
	}
	if _, _, err := doc.NormalizeRemoteURL(raw); err != nil {
		a.urlModalErr = err.Error()
		return
	}

	if a.urlModalCancel != nil {
		a.urlModalCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.urlModalCancel = cancel
	a.urlModalLoading = true
	a.urlModalErr = ""

	go func() {
		d, frag, err := doc.FetchURL(ctx, raw)
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			a.urlModalLoading = false
			a.urlModalCancel = nil
			if err != nil {
				a.urlModalErr = err.Error()
				return
			}
			a.urlInput.SetText("")
			a.urlModalOpen = false
			a.urlModalErr = ""
			a.openFetchedDocument(d, frag, 0)
		})
	}()
}

// openURLTab fetches a remote Markdown URL asynchronously and activates it in a tab.
func (a *App) openURLTab(rawURL, anchor string, line int) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return
	}
	_, frag, err := doc.NormalizeRemoteURL(raw)
	if err != nil {
		a.notify("Invalid URL: " + err.Error())
		return
	}
	if anchor == "" && frag != "" {
		anchor = "#" + frag
	}

	if existing, idx := a.ws.FindTabByURL(raw); existing != nil {
		a.selectTab(idx)
		if anchor != "" {
			a.jumpToAnchor(existing, anchor)
		} else if line > 0 {
			a.jumpToLine(existing, line)
		}
		return
	}

	a.notify("Fetching " + doc.TitleFromURL(raw) + "…")
	go func() {
		d, fetchedFrag, err := doc.FetchURL(context.Background(), raw)
		a.post(func() {
			if err != nil {
				a.notify("Open URL failed: " + err.Error())
				return
			}
			if anchor == "" && fetchedFrag != "" {
				anchor = "#" + fetchedFrag
			}
			a.openFetchedDocument(d, anchor, line)
		})
	}()
}

func (a *App) openFetchedDocument(d *doc.Document, anchor string, line int) {
	if d == nil {
		return
	}
	a.ws.InsertTab(d, -1)
	a.docSel.Clear()
	a.rawDocID = ""
	a.styledList.Position.First = 0
	a.styledList.Position.Offset = 0
	if anchor != "" {
		a.jumpToAnchor(d, anchor)
	} else if line > 0 {
		a.jumpToLine(d, line)
	}
	a.updateWindowTitle("")
	a.refreshSearch()
	a.notify("Opened " + d.DisplayName())
}

func (a *App) layoutURLModalOverlay(gtx layout.Context) layout.Dimensions {
	if !a.urlModalOpen {
		return layout.Dimensions{}
	}
	th := a.theme
	a.urlInput.SingleLine = true
	a.urlInput.Submit = true

	if a.urlModalNeedFocus {
		gtx.Execute(key.FocusCmd{Tag: &a.urlInput})
		a.urlModalNeedFocus = false
	}

	for {
		ev, ok := a.urlInput.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			a.urlModalErr = ""
		case widget.SubmitEvent:
			a.submitURLModal()
		}
	}

	if a.urlBackdrop.Clicked(gtx) {
		a.closeURLModal()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if a.urlCancelBtn.Clicked(gtx) {
		a.closeURLModal()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if a.urlOpenBtn.Clicked(gtx) {
		a.submitURLModal()
	}

	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y), config.WithAlpha(th.Bg, 165))
	a.urlBackdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})

	modalW := min(gtx.Dp(540), gtx.Constraints.Max.X-gtx.Dp(32))
	headerH := gtx.Dp(40)
	bodyH := gtx.Dp(116)
	if a.urlModalErr != "" || a.urlModalLoading {
		bodyH = gtx.Dp(136)
	}
	modalH := min(gtx.Constraints.Max.Y-gtx.Dp(32), headerH+bodyH)
	x := (gtx.Constraints.Max.X - modalW) / 2
	y := min(gtx.Dp(84), max(gtx.Dp(16), (gtx.Constraints.Max.Y-modalH)/4))

	stack := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer stack.Pop()

	r := image.Rect(0, 0, modalW, modalH)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.urlCardTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	boxClip := clip.Rect(r).Push(gtx.Ops)
	defer boxClip.Pop()
	event.Op(gtx.Ops, &a.urlCardTag)

	fillRRect(gtx.Ops, r, gtx.Dp(9), th.BgElevated)
	strokeRRect(gtx.Ops, r, gtx.Dp(9), 1.2, th.Border)

	// Header
	hgtx := gtx
	hgtx.Constraints = layout.Exact(image.Pt(modalW, headerH))
	layout.Inset{Left: unit.Dp(16), Right: unit.Dp(14), Top: unit.Dp(11)}.Layout(hgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.SemiBold, font.Regular), unit.Sp(13.5), th.FgHeading, "Open Markdown URL")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), th.FgMuted, modLabel()+"L")
			}),
		)
	})

	divOff := op.Offset(image.Pt(0, headerH)).Push(gtx.Ops)
	drawHLine(gtx.Ops, modalW, 1, th.Border)
	divOff.Pop()

	// Body: input box + status/hint + buttons
	bodyOff := op.Offset(image.Pt(0, headerH)).Push(gtx.Ops)
	bgtx := gtx
	bgtx.Constraints = layout.Exact(image.Pt(modalW, max(0, modalH-headerH)))
	layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: unit.Dp(12), Bottom: unit.Dp(12)}.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				inH := gtx.Dp(34)
				inW := gtx.Constraints.Max.X
				boxR := image.Rect(0, 0, inW, inH)
				fillRRect(gtx.Ops, boxR, gtx.Dp(6), th.Bg)
				borderCol := th.Border
				if a.urlModalErr != "" {
					borderCol = th.Caution
				} else if gtx.Focused(&a.urlInput) {
					borderCol = th.Accent
				}
				strokeRRect(gtx.Ops, boxR, gtx.Dp(6), 1.2, borderCol)

				igtx := gtx
				igtx.Constraints = layout.Exact(image.Pt(inW, inH))
				layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(8), Bottom: unit.Dp(6)}.Layout(igtx, func(gtx layout.Context) layout.Dimensions {
					if a.urlInput.Text() == "" {
						layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(12), th.FgMuted, "https://raw.githubusercontent.com/.../README.md")
					}
					return a.urlInput.Layout(gtx, a.fonts.Shaper, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(12), colorOp(gtx.Ops, th.Fg), colorOp(gtx.Ops, th.BgSelected))
				})
				return layout.Dimensions{Size: image.Pt(inW, inH)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					switch {
					case a.urlModalErr != "":
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Normal, font.Regular), unit.Sp(11), th.Caution, a.urlModalErr)
					case a.urlModalLoading:
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(11), th.Accent, "Fetching markdown…")
					default:
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Normal, font.Regular), unit.Sp(11), th.FgMuted, "Direct HTTP(S) Markdown URLs and GitHub/GitLab file links supported.")
					}
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.modalButton(gtx, &a.urlCancelBtn, "Cancel", false)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							lbl := "Open URL"
							if a.urlModalLoading {
								lbl = "Loading…"
							}
							return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.modalButton(gtx, &a.urlOpenBtn, lbl, true)
							})
						}),
					)
				})
			}),
		)
	})
	bodyOff.Pop()

	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (a *App) modalButton(gtx layout.Context, clk *widget.Clickable, label string, primary bool) layout.Dimensions {
	th := a.theme
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fg := th.Fg
			wt := font.Medium
			if primary {
				fg = th.AccentFg
				wt = font.SemiBold
			}
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(wt, font.Regular), unit.Sp(12), fg, label)
		})
		call := m.Stop()
		r := image.Rect(0, 0, d.Size.X, d.Size.Y)
		bg := th.BgSubtle
		if primary {
			bg = th.Accent
		} else if clk.Hovered() {
			bg = th.BgHover
		}
		fillRRect(gtx.Ops, r, gtx.Dp(5), bg)
		if !primary {
			strokeRRect(gtx.Ops, r, gtx.Dp(5), 1, th.Border)
		}
		call.Add(gtx.Ops)
		return d
	})
}
