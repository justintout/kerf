package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/doc"
)

func (a *App) layoutTopBar(gtx layout.Context) layout.Dimensions {
	if a.chrome == config.ChromeZen {
		return layout.Dimensions{}
	}
	th := a.theme
	barH := gtx.Dp(34)
	fullW := gtx.Constraints.Max.X
	fillRect(gtx.Ops, image.Rect(0, 0, fullW, barH), th.BgElevated)

	minimal := a.chrome == config.ChromeMinimal

	// Allow children to size naturally vertically while Flex{Alignment: layout.Middle}
	// centers them cleanly inside the 34dp bar.
	barGtx := gtx
	barGtx.Constraints = layout.Constraints{
		Min: image.Pt(fullW, barH),
		Max: image.Pt(fullW, barH),
	}

	layout.Inset{Left: unit.Dp(6), Right: unit.Dp(8)}.Layout(barGtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			// Left: Crisp vector hamburger App Menu button
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.hamburgerButton(gtx, &a.btnAppMenu, a.appMenuOpen)
			}),
			// File drawer toggle (only in full chrome when directory/multiple files exist)
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if minimal || (len(a.ws.Files) == 0 && len(a.ws.Tabs) <= 1) {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.toolbarButton(gtx, &a.btnFiles, "Files", a.showFiles)
				})
			}),
			// Middle: Document Tabs (scrollable) + quick '+' open button
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(4), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.tabList.Layout(gtx, len(a.ws.Tabs), func(gtx layout.Context, i int) layout.Dimensions {
								tab := a.ws.Tabs[i]
								active := i == a.ws.Active
								clk := a.tabClick(i)
								closeClk := a.tabCloseClick(i)

								if clk.Clicked(gtx) {
									a.selectTab(i)
								}
								if !minimal && len(a.ws.Tabs) > 1 && closeClk.Clicked(gtx) {
									a.ws.CloseTab(i)
									a.rawDocID = ""
									a.refreshSearch()
									return layout.Dimensions{}
								}

								return layout.Inset{Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									m := op.Record(gtx.Ops)
									d := layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(9), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												fg := th.FgMuted
												w := font.Normal
												if active {
													fg = th.FgHeading
													w = font.SemiBold
												}
												return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
													label := tab.DisplayName()
													if tab.Dirty {
														label = "• " + label
													}
													return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(w, font.Regular), unit.Sp(12), fg, label)
												})
											}),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												if minimal || len(a.ws.Tabs) <= 1 {
													return layout.Dimensions{}
												}
												return layout.Inset{Left: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
													return closeClk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
														fg := th.FgMuted
														if closeClk.Hovered() {
															fg = th.Caution
														}
														return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Bold, font.Regular), unit.Sp(11), fg, "x")
													})
												})
											}),
										)
									})
									call := m.Stop()
									bg := color.NRGBA{}
									if active {
										bg = th.Bg
									} else if clk.Hovered() {
										bg = th.BgHover
									}
									if bg.A > 0 {
										fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(4), bg)
									}
									if active {
										fillRect(gtx.Ops, image.Rect(gtx.Dp(4), d.Size.Y-gtx.Dp(2), d.Size.X-gtx.Dp(4), d.Size.Y), th.Accent)
									}
									call.Add(gtx.Ops)
									return d
								})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if minimal {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: unit.Dp(2)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.toolbarButton(gtx, &a.btnOpenQuick, "+", false)
							})
						}),
					)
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
			// Right: Mode Segmented Pill [Styled | Raw | Split]
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.layoutModePill(gtx)
			}),
			// Outline, Search, Theme selector buttons (full chrome)
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if minimal {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.toolbarButton(gtx, &a.btnOutline, "TOC", a.showOutline)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.toolbarButton(gtx, &a.btnSearch, "Find", a.searchOpen)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return a.themeSelectorButton(gtx, &a.btnTheme, a.themeMenuOpen)
							})
						}),
					)
				})
			}),
		)
	})

	// Bottom 1dp divider
	off := op.Offset(image.Pt(0, barH-1)).Push(gtx.Ops)
	drawHLine(gtx.Ops, fullW, 1, th.Border)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(fullW, barH)}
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
	fillRRect(gtx.Ops, r, gtx.Dp(5), th.BgSubtle)
	strokeRRect(gtx.Ops, r, gtx.Dp(5), 1, th.Border)
	call.Add(gtx.Ops)
	return d
}

func (a *App) pillSegment(gtx layout.Context, clk *widget.Clickable, label string, active bool) layout.Dimensions {
	th := a.theme
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: unit.Dp(2), Bottom: unit.Dp(2), Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fg := th.FgMuted
			w := font.Normal
			if active {
				fg = th.AccentFg
				w = font.SemiBold
			} else if clk.Hovered() {
				fg = th.Fg
			}
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(w, font.Regular), unit.Sp(11), fg, label)
		})
		call := m.Stop()
		if active {
			fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(4), th.Accent)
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
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			fg := th.FgMuted
			if active {
				fg = th.Accent
			} else if clk.Hovered() {
				fg = th.Fg
			}
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Medium, font.Regular), unit.Sp(11), fg, label)
		})
		call := m.Stop()
		if active {
			fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(4), config.WithAlpha(th.Accent, 32))
		} else if clk.Hovered() {
			fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(4), th.BgHover)
		}
		call.Add(gtx.Ops)
		return d
	})
}

func (a *App) hamburgerButton(gtx layout.Context, clk *widget.Clickable, active bool) layout.Dimensions {
	th := a.theme
	w := gtx.Dp(26)
	h := gtx.Dp(22)
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		r := image.Rect(0, 0, w, h)
		if active {
			fillRRect(gtx.Ops, r, gtx.Dp(4), config.WithAlpha(th.Accent, 34))
		} else if clk.Hovered() {
			fillRRect(gtx.Ops, r, gtx.Dp(4), th.BgHover)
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
		for _, dy := range []int{gtx.Dp(6), gtx.Dp(10), gtx.Dp(14)} {
			fillRect(gtx.Ops, image.Rect(x, dy, x+barW, dy+barH), col)
		}
		return layout.Dimensions{Size: image.Pt(w, h)}
	})
}

func (a *App) themeSelectorButton(gtx layout.Context, clk *widget.Clickable, active bool) layout.Dimensions {
	th := a.theme
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		d := layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(7), Right: unit.Dp(7)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				// Live swatch dot of current theme
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(8)
					fillRRect(gtx.Ops, image.Rect(0, 0, sz, sz), gtx.Dp(2), th.Accent)
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: unit.Dp(5), Right: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						fg := th.Fg
						if active {
							fg = th.Accent
						}
						return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Medium, font.Regular), unit.Sp(11), fg, th.Name)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					fg := th.FgMuted
					if active {
						fg = th.Accent
					}
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Bold, font.Regular), unit.Sp(9.5), fg, "v")
				}),
			)
		})
		call := m.Stop()
		r := image.Rect(0, 0, d.Size.X, d.Size.Y)
		bg := th.BgSubtle
		if active {
			bg = config.WithAlpha(th.Accent, 36)
		} else if clk.Hovered() {
			bg = th.BgHover
		}
		fillRRect(gtx.Ops, r, gtx.Dp(4), bg)
		border := th.Border
		if active {
			border = th.Accent
		}
		strokeRRect(gtx.Ops, r, gtx.Dp(4), 1, border)
		call.Add(gtx.Ops)
		return d
	})
}

func (a *App) layoutFileDrawer(gtx layout.Context) layout.Dimensions {
	th := a.theme
	w := gtx.Dp(unit.Dp(a.cfg.Layout.DrawerWidth))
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
	w := gtx.Dp(unit.Dp(a.cfg.Layout.OutlineWidth))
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
		if d.Path != "" {
			label = d.Path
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

	layout.Inset{Left: unit.Dp(10), Right: unit.Dp(10), Top: unit.Dp(3)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), th.FgMuted, left)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.Bold, font.Regular), unit.Sp(26), th.FgHeading, "kerf")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(12.5), th.FgMuted, "kerf README.md  |  kerf ./docs/  |  cat plan.md | kerf -")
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
