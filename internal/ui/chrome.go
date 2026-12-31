package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

func (a *App) layoutTopBar(gtx layout.Context) layout.Dimensions {
	if a.chrome == config.ChromeZen {
		a.tabStripRect = image.Rectangle{}
		a.tabHitBoxes = a.tabHitBoxes[:0]
		return layout.Dimensions{}
	}
	th := a.theme
	barH := gtx.Dp(40)
	fullW := gtx.Constraints.Max.X
	fillRect(gtx.Ops, image.Rect(0, 0, fullW, barH), th.BgElevated)

	// Draw bottom hairline first so the flush active tab cleanly bridges into the canvas below.
	off := op.Offset(image.Pt(0, barH-1)).Push(gtx.Ops)
	drawHLine(gtx.Ops, fullW, 1, th.Border)
	off.Pop()

	minimal := a.chrome == config.ChromeMinimal

	barGtx := gtx
	barGtx.Constraints = layout.Constraints{
		Min: image.Pt(fullW, barH),
		Max: image.Pt(fullW, barH),
	}

	tabStripX := gtx.Dp(8)

	layout.Inset{Left: unit.Dp(8), Right: unit.Dp(10)}.Layout(barGtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			// Left: Vector hamburger App Menu button
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := a.hamburgerButton(gtx, &a.btnAppMenu, a.appMenuOpen)
				tabStripX += d.Size.X
				return d
			}),
			// File drawer toggle (only in full chrome when directory/multiple files exist)
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if minimal || (len(a.ws.Files) == 0 && len(a.ws.Tabs) <= 1) {
					return layout.Dimensions{}
				}
				d := layout.Inset{Left: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.toolbarButton(gtx, &a.btnFiles, "Files", a.showFiles)
				})
				tabStripX += d.Size.X
				return d
			}),
			// Middle: Flush IDE tab strip with hugging '+' button as the trailing item
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				tabAreaH := barH
				tabTop := gtx.Dp(6)
				tabH := tabAreaH - tabTop
				itemCount := len(a.ws.Tabs)
				if !minimal {
					itemCount++
				}
				return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					stripOriginX := tabStripX + gtx.Dp(6)
					tgtx := gtx
					tgtx.Constraints.Min.Y = tabAreaH
					tgtx.Constraints.Max.Y = tabAreaH
					a.tabStripRect = image.Rect(stripOriginX, 0, stripOriginX+tgtx.Constraints.Max.X, barH)

					tabWidths := make(map[int]int, len(a.ws.Tabs))
					tabHasClose := make(map[int]bool, len(a.ws.Tabs))
					dims := a.tabList.Layout(tgtx, itemCount, func(gtx layout.Context, i int) layout.Dimensions {
						// Trailing '+' open-file button hugs the last tab directly.
						if i == len(a.ws.Tabs) {
							return layout.Inset{Top: unit.Dp(6), Left: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								pgtx := gtx
								pgtx.Constraints.Min.Y = tabH
								pgtx.Constraints.Max.Y = tabH
								return layout.Center.Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
									return a.plusButton(gtx, &a.btnOpenQuick)
								})
							})
						}
						if i < 0 || i >= len(a.ws.Tabs) {
							return layout.Dimensions{}
						}
						td := a.layoutFlushTab(gtx, i, tabTop, tabH, minimal)
						tabWidths[i] = td.Size.X
						tabHasClose[i] = !minimal && len(a.ws.Tabs) > 1
						return td
					})

					// Reconstruct exact window-space tab hit boxes from final widget.List scroll state.
					a.tabHitBoxes = a.tabHitBoxes[:0]
					curX := stripOriginX - a.tabList.Position.Offset
					first := a.tabList.Position.First
					end := min(len(a.ws.Tabs), first+a.tabList.Position.Count)
					rightGap := gtx.Dp(2)
					closePadR := gtx.Dp(8)
					closeHitW := gtx.Dp(20)
					for idx := first; idx < end; idx++ {
						w := tabWidths[idx]
						if w <= 0 {
							continue
						}
						bodyRight := curX + max(1, w-rightGap)
						tabR := image.Rect(curX, tabTop, bodyRight, barH).Intersect(a.tabStripRect)
						var closeR image.Rectangle
						if tabHasClose[idx] {
							closeR = image.Rect(max(curX, bodyRight-closePadR-closeHitW), tabTop, bodyRight-closePadR+gtx.Dp(4), barH).Intersect(a.tabStripRect)
						}
						if !tabR.Empty() {
							a.tabHitBoxes = append(a.tabHitBoxes, tabHitBox{
								Index:     idx,
								Rect:      tabR,
								CloseRect: closeR,
							})
						}
						curX += w
					}
					return dims
				})
			}),
			// Save button (shown whenever the active document has unsaved edits)
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := a.ws.ActiveDoc()
				if d == nil || !d.Dirty {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.toolbarButton(gtx, &a.btnSave, "Save", true)
				})
			}),
			// Right: Tonal Mode Segmented Pill [Styled | Raw | Split]
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.layoutModePill(gtx)
			}),
			// Subtle vertical divider + TOC & Find buttons (full chrome; themes live in Command Palette / t)
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if minimal {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							h := gtx.Dp(16)
							fillRect(gtx.Ops, image.Rect(0, 0, 1, h), th.Border)
							return layout.Dimensions{Size: image.Pt(1, h)}
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.toolbarButton(gtx, &a.btnOutline, "TOC", a.showOutline)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.toolbarButton(gtx, &a.btnSearch, "Find", a.searchOpen)
						})
					}),
				)
			}),
		)
	})

	return layout.Dimensions{Size: image.Pt(fullW, barH)}
}

func (a *App) layoutFlushTab(gtx layout.Context, i, tabTop, tabH int, minimal bool) layout.Dimensions {
	th := a.theme
	tab := a.ws.Tabs[i]
	active := i == a.ws.Active
	clk := a.tabClick(i)
	closeClk := a.tabCloseClick(i)

	if clk.Clicked(gtx) && !a.tabDrag.active {
		a.selectTab(i)
	}
	if !minimal && len(a.ws.Tabs) > 1 && closeClk.Clicked(gtx) {
		a.ws.CloseTab(i)
		a.rawDocID = ""
		a.updateWindowTitle("")
		a.refreshSearch()
		return layout.Dimensions{}
	}

	showClose := !minimal && len(a.ws.Tabs) > 1
	hovered := clk.Hovered() || closeClk.Hovered()

	return layout.Inset{Top: unit.Dp(float32(tabTop) / gtx.Metric.PxPerDp), Right: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		tgtx := gtx
		tgtx.Constraints.Min = image.Pt(0, tabH)
		tgtx.Constraints.Max.Y = tabH

		rightPad := unit.Dp(10)
		if !showClose {
			rightPad = unit.Dp(12)
		}
		d := layout.Inset{Top: unit.Dp(1), Right: rightPad}.Layout(tgtx, func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						cgtx := gtx
						cgtx.Constraints.Min.Y = tabH - gtx.Dp(1)
						cgtx.Constraints.Max.Y = tabH - gtx.Dp(1)
						return clk.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
							semantic.Button.Add(gtx.Ops)
							semantic.LabelOp("Tab " + tab.DisplayName()).Add(gtx.Ops)
							semantic.SelectedOp(active).Add(gtx.Ops)
							return layout.Inset{Left: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min = image.Point{}
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !tab.Dirty {
												return layout.Dimensions{}
											}
											return layout.Inset{Right: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												sz := gtx.Dp(6)
												drawCircle(gtx.Ops, f32.Pt(float32(sz)/2, float32(sz)/2), float32(sz)/2, th.Accent, color.NRGBA{}, 0)
												return layout.Dimensions{Size: image.Pt(sz, sz)}
											})
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											fg := th.FgMuted
											w := font.Medium
											if active {
												fg = th.FgHeading
												w = font.SemiBold
											} else if hovered {
												fg = th.Fg
											}
											// Cap tab filename width so long filenames truncate with an ellipsis
											// instead of pushing close/add buttons or right-side controls off-screen.
											lgtx := gtx
											lgtx.Constraints.Max.X = gtx.Dp(180)
											return layoutSingleLineLabel(lgtx, a.fonts, a.fonts.Body(w, font.Regular), unit.Sp(12), fg, tab.DisplayName())
										}),
									)
								})
							})
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !showClose {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							sz := gtx.Dp(14)
							return closeClk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								semantic.Button.Add(gtx.Ops)
								semantic.LabelOp("Close " + tab.DisplayName()).Add(gtx.Ops)
								if active || hovered {
									col := config.WithAlpha(th.FgMuted, 170)
									if closeClk.Hovered() {
										fillRRect(gtx.Ops, image.Rect(0, 0, sz, sz), gtx.Dp(3), th.BgHover)
										col = th.Caution
									}
									p := float32(gtx.Dp(4))
									q := float32(sz) - p
									drawLine(gtx.Ops, f32.Pt(p, p), f32.Pt(q, q), 1.3, col, false)
									drawLine(gtx.Ops, f32.Pt(q, p), f32.Pt(p, q), 1.3, col, false)
								}
								return layout.Dimensions{Size: image.Pt(sz, sz)}
							})
						})
					}),
				)
			})
		})
		call := m.Stop()

		w, h := d.Size.X, tabH
		if a.tabDrag.active && tab.ID == a.tabDrag.docID {
			a.paintDraggedTabSlot(gtx, w, h)
			return layout.Dimensions{Size: image.Pt(w, h)}
		}
		rad := gtx.Dp(7)
		if active {
			// Fill top-rounded tab body flush into the document canvas below.
			rr := clip.RRect{Rect: image.Rect(0, 0, w, h), NW: rad, NE: rad}
			paint.FillShape(gtx.Ops, th.Bg, rr.Op(gtx.Ops))

			// Stroke left, top, and right borders only (open at bottom).
			var p clip.Path
			p.Begin(gtx.Ops)
			rf := float32(rad)
			wf, hf := float32(w), float32(h)
			p.MoveTo(f32.Pt(0.5, hf))
			p.LineTo(f32.Pt(0.5, rf))
			p.QuadTo(f32.Pt(0.5, 0.5), f32.Pt(rf, 0.5))
			p.LineTo(f32.Pt(wf-rf, 0.5))
			p.QuadTo(f32.Pt(wf-0.5, 0.5), f32.Pt(wf-0.5, rf))
			p.LineTo(f32.Pt(wf-0.5, hf))
			paint.FillShape(gtx.Ops, th.Border, clip.Stroke{Path: p.End(), Width: 1}.Op())

			// Crisp 2dp top accent indicator.
			fillRect(gtx.Ops, image.Rect(gtx.Dp(8), 0, w-gtx.Dp(8), gtx.Dp(2)), th.Accent)
		} else if hovered {
			rr := clip.RRect{Rect: image.Rect(0, gtx.Dp(2), w, h-1), NW: gtx.Dp(6), NE: gtx.Dp(6)}
			paint.FillShape(gtx.Ops, config.WithAlpha(th.BgHover, 140), rr.Op(gtx.Ops))
		}
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(w, h)}
	})
}

func (a *App) plusButton(gtx layout.Context, clk *widget.Clickable) layout.Dimensions {
	th := a.theme
	sz := gtx.Dp(24)
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp("Open file").Add(gtx.Ops)
		r := image.Rect(0, 0, sz, sz)
		col := th.FgMuted
		if clk.Hovered() {
			fillRRect(gtx.Ops, r, gtx.Dp(5), th.BgHover)
			col = th.Fg
		}
		mid := float32(sz) / 2
		arm := float32(gtx.Dp(4.5))
		drawLine(gtx.Ops, f32.Pt(mid-arm, mid), f32.Pt(mid+arm, mid), 1.5, col, false)
		drawLine(gtx.Ops, f32.Pt(mid, mid-arm), f32.Pt(mid, mid+arm), 1.5, col, false)
		return layout.Dimensions{Size: image.Pt(sz, sz)}
	})
}

func (a *App) layoutModePill(gtx layout.Context) layout.Dimensions {
	th := a.theme
	if a.btnModeStyled.Clicked(gtx) {
		a.mode = config.ModeStyled
	}
	if a.btnModeRaw.Clicked(gtx) {
		a.mode = config.ModeRaw
	}
	if a.btnModeSplit.Clicked(gtx) {
		a.mode = config.ModeSplit
	}

	m := op.Record(gtx.Ops)
	d := layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2), Left: unit.Dp(2), Right: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.pillSegment(gtx, &a.btnModeStyled, "Styled", a.mode == config.ModeStyled)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.pillSegment(gtx, &a.btnModeRaw, "Raw", a.mode == config.ModeRaw)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.pillSegment(gtx, &a.btnModeSplit, "Split", a.mode == config.ModeSplit)
			}),
		)
	})
	call := m.Stop()

	r := image.Rect(0, 0, d.Size.X, d.Size.Y)
	fillRRect(gtx.Ops, r, gtx.Dp(6), th.BgSubtle)
	strokeRRect(gtx.Ops, r, gtx.Dp(6), 1, th.Border)
	call.Add(gtx.Ops)
	return d
}

func (a *App) pillSegment(gtx layout.Context, clk *widget.Clickable, label string, active bool) layout.Dimensions {
	th := a.theme
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.RadioButton.Add(gtx.Ops)
		semantic.LabelOp(label + " view").Add(gtx.Ops)
		semantic.SelectedOp(active).Add(gtx.Ops)
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: unit.Dp(3), Bottom: unit.Dp(3), Left: unit.Dp(9), Right: unit.Dp(9)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fg := th.FgMuted
			w := font.Medium
			if active {
				fg = th.FgHeading
				w = font.SemiBold
			} else if clk.Hovered() {
				fg = th.Fg
			}
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(w, font.Regular), unit.Sp(11.5), fg, label)
		})
		call := m.Stop()
		if active {
			fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(4), config.WithAlpha(th.Accent, 46))
		} else if clk.Hovered() {
			fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(4), th.BgHover)
		}
		call.Add(gtx.Ops)
		return d
	})
}

func (a *App) toolbarButton(gtx layout.Context, clk *widget.Clickable, label string, active bool) layout.Dimensions {
	th := a.theme
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(active).Add(gtx.Ops)
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: unit.Dp(5), Bottom: unit.Dp(5), Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fg := th.FgMuted
			w := font.Medium
			if active {
				fg = th.FgHeading
				w = font.SemiBold
			} else if clk.Hovered() {
				fg = th.Fg
			}
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(w, font.Regular), unit.Sp(11.5), fg, label)
		})
		call := m.Stop()
		if active {
			fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(5), config.WithAlpha(th.Accent, 42))
		} else if clk.Hovered() {
			fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(5), th.BgHover)
		}
		call.Add(gtx.Ops)
		return d
	})
}

func (a *App) hamburgerButton(gtx layout.Context, clk *widget.Clickable, active bool) layout.Dimensions {
	th := a.theme
	w := gtx.Dp(28)
	h := gtx.Dp(26)
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp("Application menu").Add(gtx.Ops)
		semantic.SelectedOp(active).Add(gtx.Ops)
		r := image.Rect(0, 0, w, h)
		if active {
			fillRRect(gtx.Ops, r, gtx.Dp(5), config.WithAlpha(th.Accent, 42))
		} else if clk.Hovered() {
			fillRRect(gtx.Ops, r, gtx.Dp(5), th.BgHover)
		}
		col := th.FgMuted
		if active {
			col = th.Accent
		} else if clk.Hovered() {
			col = th.Fg
		}
		barW := gtx.Dp(12)
		barH := max(1, gtx.Dp(1.5))
		x := (w - barW) / 2
		for _, dy := range []int{gtx.Dp(8), gtx.Dp(12), gtx.Dp(16)} {
			fillRect(gtx.Ops, image.Rect(x, dy, x+barW, dy+barH), col)
		}
		return layout.Dimensions{Size: image.Pt(w, h)}
	})
}

func (a *App) clampedDrawerWidth(gtx layout.Context, configuredDp int, bothOpen bool) int {
	maxTotal := gtx.Constraints.Max.X - gtx.Dp(200) // Always preserve >=200dp for the document pane
	if maxTotal <= 0 {
		return 0
	}
	w := gtx.Dp(unit.Dp(configuredDp))
	limit := maxTotal
	if bothOpen {
		limit = maxTotal / 2
	}
	if w > limit {
		w = limit
	}
	if w < gtx.Dp(80) {
		return 0
	}
	return w
}

func (a *App) layoutFileDrawer(gtx layout.Context) layout.Dimensions {
	th := a.theme
	w := a.clampedDrawerWidth(gtx, a.cfg.Layout.DrawerWidth, a.showOutline)
	if w <= 0 {
		return layout.Dimensions{}
	}
	h := gtx.Constraints.Max.Y
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	fillRect(gtx.Ops, image.Rect(0, 0, w, h), th.BgElevated)

	activePath := ""
	if d := a.ws.ActiveDoc(); d != nil {
		activePath = d.Path
	}

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(6), Left: unit.Dp(10), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				hdr := "FILES"
				if a.ws.RootDir != "" {
					hdr = "FILES · " + filepath.Base(a.ws.RootDir)
				}
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(10.5), th.FgMuted, hdr)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(a.ws.Files) == 0 {
				return layout.Inset{Left: unit.Dp(10), Top: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Normal, font.Italic), unit.Sp(11.5), th.FgMuted, "No directory loaded")
				})
			}
			return a.fileList.Layout(gtx, len(a.ws.Files), func(gtx layout.Context, i int) layout.Dimensions {
				fe := a.ws.Files[i]
				clk := a.fileClick(i)
				if clk.Clicked(gtx) {
					a.openFileTab(fe.Path)
				}
				isCur := fe.Path == activePath
				return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					m := op.Record(gtx.Ops)
					indent := unit.Dp(10 + fe.Depth*10)
					d := layout.Inset{Top: unit.Dp(5), Bottom: unit.Dp(5), Left: indent, Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						fg := th.Fg
						wt := font.Normal
						if isCur {
							fg = th.Accent
							wt = font.SemiBold
						}
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(wt, font.Regular), unit.Sp(12), fg, fe.RelPath)
					})
					call := m.Stop()
					rowR := image.Rect(0, 0, w, d.Size.Y)
					if isCur {
						fillRect(gtx.Ops, rowR, config.WithAlpha(th.Accent, 26))
						fillRect(gtx.Ops, image.Rect(0, 0, gtx.Dp(2), d.Size.Y), th.Accent)
					} else if clk.Hovered() {
						fillRect(gtx.Ops, rowR, th.BgHover)
					}
					call.Add(gtx.Ops)
					return layout.Dimensions{Size: image.Pt(w, d.Size.Y)}
				})
			})
		}),
	)

	// Right divider
	off := op.Offset(image.Pt(w-1, 0)).Push(gtx.Ops)
	drawVLine(gtx.Ops, h, 1, th.Border)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (a *App) layoutOutlineDrawer(gtx layout.Context, d *doc.Document) layout.Dimensions {
	th := a.theme
	w := a.clampedDrawerWidth(gtx, a.cfg.Layout.OutlineWidth, a.showFiles)
	if w <= 0 {
		return layout.Dimensions{}
	}
	h := gtx.Constraints.Max.Y
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	fillRect(gtx.Ops, image.Rect(0, 0, w, h), th.BgElevated)

	// Left divider
	drawVLine(gtx.Ops, h, 1, th.Border)

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(10.5), th.FgMuted, "OUTLINE")
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if d == nil || len(d.Outline) == 0 {
				return layout.Inset{Left: unit.Dp(12), Top: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Normal, font.Italic), unit.Sp(11.5), th.FgMuted, "No headings")
				})
			}
			curBlock := a.styledList.Position.First
			return a.outlineList.Layout(gtx, len(d.Outline), func(gtx layout.Context, i int) layout.Dimensions {
				item := d.Outline[i]
				clk := a.outlineClick(i)
				if clk.Clicked(gtx) {
					a.jumpToAnchor(d, item.Anchor)
				}
				active := curBlock >= item.BlockIndex && (i+1 == len(d.Outline) || curBlock < d.Outline[i+1].BlockIndex)
				return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					m := op.Record(gtx.Ops)
					indent := unit.Dp(12 + max(0, item.Level-1)*10)
					d := layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: indent, Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						fg := th.FgMuted
						wt := font.Normal
						if active {
							fg = th.Accent
							wt = font.SemiBold
						} else if item.Level <= 2 {
							fg = th.Fg
						}
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(wt, font.Regular), unit.Sp(12), fg, item.Title)
					})
					call := m.Stop()
					rowR := image.Rect(1, 0, w, d.Size.Y)
					if active {
						fillRect(gtx.Ops, rowR, config.WithAlpha(th.Accent, 24))
					} else if clk.Hovered() {
						fillRect(gtx.Ops, rowR, th.BgHover)
					}
					call.Add(gtx.Ops)
					return layout.Dimensions{Size: image.Pt(w, d.Size.Y)}
				})
			})
		}),
	)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (a *App) layoutStatusBar(gtx layout.Context, d *doc.Document) layout.Dimensions {
	if a.chrome == config.ChromeZen || a.chrome == config.ChromeMinimal || !a.cfg.Layout.ShowStatusBar {
		return layout.Dimensions{}
	}
	th := a.theme
	barH := gtx.Dp(22)
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, barH))
	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, barH), th.BgElevated)
	drawHLine(gtx.Ops, gtx.Constraints.Max.X, 1, th.Border)

	left := "No document"
	if d != nil {
		label := d.DisplayName()
		if gtx.Constraints.Max.X >= gtx.Dp(680) {
			if d.Path != "" {
				label = d.Path
			} else if d.SourceURL != "" {
				label = d.SourceURL
			}
		}
		left = fmt.Sprintf("%s  ·  %d lines  ·  %d words  ·  %s",
			label,
			d.Buffer.LineCount(),
			d.Buffer.WordCount(),
			formatDuration(d.ParseTime),
		)
	}
	statusTag := ""
	if d != nil && d.Dirty {
		statusTag = "● modified  ·  "
	} else if a.streaming {
		statusTag = "● STREAM  ·  "
	} else if a.streamEOF {
		statusTag = "EOF  ·  "
	} else if d != nil && d.SourceURL != "" {
		statusTag = "URL  ·  "
	} else if a.cfg.Behavior.Watch {
		statusTag = "● watch  ·  "
	}
	if a.follow {
		statusTag += "follow  ·  "
	}
	right := fmt.Sprintf("%s%s  ·  %s  ·  %sK", statusTag, a.mode, a.theme.Name, modLabel())
	if a.statusNotice != "" && gtx.Now.Before(a.statusNoticeUntil) {
		right = a.statusNotice + "  ·  " + right
	}

	maxRightW := gtx.Constraints.Max.X * 6 / 10
	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(2), Bottom: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), th.FgMuted, left)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.layoutUpdateFooterTag(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				rgtx := gtx
				if rgtx.Constraints.Max.X > maxRightW {
					rgtx.Constraints.Max.X = maxRightW
				}
				return layout.Inset{Left: unit.Dp(10)}.Layout(rgtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), th.FgMuted, right)
				})
			}),
		)
	})
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, barH)}
}

func (a *App) layoutWelcome(gtx layout.Context) layout.Dimensions {
	th := a.theme
	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y), th.Bg)
	return layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Bold, font.Regular), unit.Sp(26), th.FgHeading, "kerf")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(12.5), th.FgMuted, "kerf README.md  |  kerf https://…/doc.md  |  cat plan.md | kerf -")
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.welcomeActionButton(gtx, &a.btnWelcomeFile, "Open File…", modLabel()+"O", true)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.welcomeActionButton(gtx, &a.btnWelcomeFolder, "Open Folder…", modLabel()+"Shift+O", false)
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return a.welcomeActionButton(gtx, &a.btnWelcomeURL, "Open URL…", modLabel()+"L", false)
								})
							}),
						)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: unit.Dp(16)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Normal, font.Regular), unit.Sp(11.5), th.FgMuted, "Press "+modLabel()+"K for Command Palette  ·  t to pick a Theme")
					})
				}),
			)
		})
	})
}

func (a *App) welcomeActionButton(gtx layout.Context, clk *widget.Clickable, label, shortcut string, primary bool) layout.Dimensions {
	th := a.theme
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fg := th.Fg
			scFg := th.FgMuted
			if primary {
				fg = th.AccentFg
				scFg = config.WithAlpha(th.AccentFg, 200)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.SemiBold, font.Regular), unit.Sp(12.5), fg, label)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), scFg, shortcut)
					})
				}),
			)
		})
		call := m.Stop()
		r := image.Rect(0, 0, d.Size.X, d.Size.Y)
		bg := th.BgElevated
		if primary {
			bg = th.Accent
		} else if clk.Hovered() {
			bg = th.BgHover
		}
		fillRRect(gtx.Ops, r, gtx.Dp(6), bg)
		if !primary {
			strokeRRect(gtx.Ops, r, gtx.Dp(6), 1, th.Border)
		}
		call.Add(gtx.Ops)
		return d
	})
}

func formatDuration(d interface{ Microseconds() int64 }) string {
	us := d.Microseconds()
	if us < 1000 {
		return fmt.Sprintf("%dµs", us)
	}
	return fmt.Sprintf("%.1fms", float64(us)/1000.0)
}
