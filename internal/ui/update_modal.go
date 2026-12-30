package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/justintout/kerf/internal/cli"
	"github.com/justintout/kerf/internal/config"
	"github.com/justintout/kerf/internal/update"
)

type updatePhase int

const (
	updateIdle updatePhase = iota
	updateChecking
	updateUpToDate
	updateAvailable
	updateInstalling
	updateInstalled
	updateError
)

type updateModalState struct {
	open     bool
	phase    updatePhase
	check    update.CheckResult
	progress update.Progress
	install  update.InstallResult
	errMsg   string
	cancel   context.CancelFunc

	backdrop     widget.Clickable
	cardTag      int
	btnPrimary   widget.Clickable
	btnSecondary widget.Clickable
	btnClose     widget.Clickable
}

func (a *App) ensureUpdateModal() *updateModalState {
	if a.updateModal == nil {
		a.updateModal = &updateModalState{}
	}
	if a.updateClient == nil {
		a.updateClient = update.DefaultClient()
	}
	return a.updateModal
}

func (a *App) updateModalOpen() bool {
	return a.updateModal != nil && a.updateModal.open
}

func (a *App) openUpdateModal() {
	m := a.ensureUpdateModal()
	m.open = true
	a.urlModalOpen = false
	a.paletteOpen = false
	a.searchOpen = false
	a.helpOpen = false
	a.closePopovers()
	if m.phase != updateInstalling && m.phase != updateInstalled {
		a.startUpdateCheck()
	}
}

func (a *App) closeUpdateModal() {
	if a.updateModal == nil {
		return
	}
	if a.updateModal.cancel != nil {
		a.updateModal.cancel()
		a.updateModal.cancel = nil
	}
	a.updateModal.open = false
	if a.updateModal.phase == updateChecking || a.updateModal.phase == updateInstalling {
		a.updateModal.phase = updateIdle
	}
}

func (a *App) startUpdateCheck() {
	m := a.ensureUpdateModal()
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.phase = updateChecking
	m.errMsg = ""
	client := a.updateClient
	currentVer := cli.Version

	go func() {
		res, err := client.Check(ctx, currentVer)
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			m.cancel = nil
			if err != nil {
				m.phase = updateError
				m.errMsg = err.Error()
				return
			}
			m.check = res
			if res.UpdateAvailable {
				m.phase = updateAvailable
			} else {
				m.phase = updateUpToDate
			}
		})
	}()
}

func (a *App) startUpdateInstall() {
	m := a.ensureUpdateModal()
	if m.phase == updateInstalling {
		return
	}
	if m.check.Asset == nil {
		if m.check.Release.HTMLURL != "" {
			openExternalURL(m.check.Release.HTMLURL)
			a.notify("Opened release page")
		}
		return
	}

	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.phase = updateInstalling
	m.errMsg = ""
	m.progress = update.Progress{Stage: "downloading", BytesTotal: m.check.Asset.Size}
	client := a.updateClient
	check := m.check

	go func() {
		inst, err := client.Install(ctx, check, func(p update.Progress) {
			pCopy := p
			a.post(func() {
				if m.phase == updateInstalling {
					m.progress = pCopy
				}
			})
		})
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			m.cancel = nil
			if err != nil {
				m.phase = updateError
				m.errMsg = err.Error()
				return
			}
			if inst.Canceled {
				m.phase = updateAvailable
				a.notify("Update canceled")
				return
			}
			m.install = inst
			m.phase = updateInstalled
			a.notify("Updated to v" + inst.NewVersion)
		})
	}()
}

func (a *App) openReleaseNotesTab() {
	m := a.ensureUpdateModal()
	rel := m.check.Release
	if rel.TagName == "" {
		return
	}
	var sb strings.Builder
	title := rel.Name
	if title == "" {
		title = "Kerf " + rel.Version
	}
	sb.WriteString("# " + title + "\n\n")
	if rel.HTMLURL != "" {
		sb.WriteString(fmt.Sprintf("Release: [%s](%s)\n\n", rel.TagName, rel.HTMLURL))
	}
	if strings.TrimSpace(rel.Body) != "" {
		sb.WriteString(rel.Body)
	} else {
		sb.WriteString("_No release notes published._\n")
	}
	tabName := "Release " + rel.TagName + ".md"
	a.ws.OpenVirtual("release:"+rel.TagName, tabName, []byte(sb.String()))
	a.docSel.Clear()
	a.rawDocID = ""
	a.styledList.Position.First = 0
	a.styledList.Position.Offset = 0
	a.updateWindowTitle("")
	a.refreshSearch()
	m.open = false
}

func (a *App) layoutUpdateModalOverlay(gtx layout.Context) layout.Dimensions {
	if !a.updateModalOpen() {
		return layout.Dimensions{}
	}
	m := a.updateModal
	th := a.theme

	if m.backdrop.Clicked(gtx) {
		a.closeUpdateModal()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if m.btnClose.Clicked(gtx) {
		a.closeUpdateModal()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if m.btnPrimary.Clicked(gtx) {
		switch m.phase {
		case updateAvailable:
			a.startUpdateInstall()
		case updateInstalled:
			if err := update.Relaunch(m.install.TargetPath); err != nil {
				m.phase = updateError
				m.errMsg = "Relaunch failed: " + err.Error()
			} else {
				a.shouldClose = true
			}
		case updateError:
			a.startUpdateCheck()
		case updateUpToDate:
			a.startUpdateCheck()
		}
	}
	if m.btnSecondary.Clicked(gtx) {
		if strings.TrimSpace(m.check.Release.Body) != "" {
			a.openReleaseNotesTab()
		} else if m.check.Release.HTMLURL != "" {
			openExternalURL(m.check.Release.HTMLURL)
			a.notify("Opened release page")
		}
	}

	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Constraints.Max.Y), config.WithAlpha(th.Bg, 165))
	m.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})

	modalW := min(gtx.Dp(480), gtx.Constraints.Max.X-gtx.Dp(32))
	headerH := gtx.Dp(40)
	bodyH := gtx.Dp(142)
	if m.phase == updateInstalling {
		bodyH = gtx.Dp(152)
	}
	modalH := min(gtx.Constraints.Max.Y-gtx.Dp(32), headerH+bodyH)
	x := (gtx.Constraints.Max.X - modalW) / 2
	y := min(gtx.Dp(84), max(gtx.Dp(16), (gtx.Constraints.Max.Y-modalH)/4))

	stack := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	defer stack.Pop()

	r := image.Rect(0, 0, modalW, modalH)
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &m.cardTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	boxClip := clip.Rect(r).Push(gtx.Ops)
	defer boxClip.Pop()
	event.Op(gtx.Ops, &m.cardTag)

	fillRRect(gtx.Ops, r, gtx.Dp(9), th.BgElevated)
	strokeRRect(gtx.Ops, r, gtx.Dp(9), 1.2, th.Border)

	// Header
	hgtx := gtx
	hgtx.Constraints = layout.Exact(image.Pt(modalW, headerH))
	layout.Inset{Left: unit.Dp(16), Right: unit.Dp(14), Top: unit.Dp(11)}.Layout(hgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.SemiBold, font.Regular), unit.Sp(13.5), th.FgHeading, "Software Update")
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(10.5), th.FgMuted, "current: "+cli.Version)
			}),
		)
	})

	divOff := op.Offset(image.Pt(0, headerH)).Push(gtx.Ops)
	drawHLine(gtx.Ops, modalW, 1, th.Border)
	divOff.Pop()

	// Body
	bodyOff := op.Offset(image.Pt(0, headerH)).Push(gtx.Ops)
	bgtx := gtx
	bgtx.Constraints = layout.Exact(image.Pt(modalW, max(0, modalH-headerH)))
	layout.Inset{Left: unit.Dp(16), Right: unit.Dp(16), Top: unit.Dp(14), Bottom: unit.Dp(12)}.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
		headline, detail, headlineCol := a.updateModalCopy()
		primaryLbl, secondaryLbl, closeLbl := a.updateModalButtons()

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Body(font.SemiBold, font.Regular), unit.Sp(13), headlineCol, headline)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if detail == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: unit.Dp(5)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Normal, font.Regular), unit.Sp(11), th.FgMuted, detail)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if m.phase != updateInstalling {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					barW := gtx.Constraints.Max.X
					barH := gtx.Dp(6)
					fillRRect(gtx.Ops, image.Rect(0, 0, barW, barH), gtx.Dp(3), th.BgSubtle)
					fillW := barW / 3
					if m.progress.Stage == "verifying" || m.progress.Stage == "installing" {
						fillW = barW * 9 / 10
					} else if m.progress.BytesTotal > 0 {
						frac := float64(m.progress.BytesDone) / float64(m.progress.BytesTotal)
						if frac < 0.05 {
							frac = 0.05
						}
						if frac > 1 {
							frac = 1
						}
						fillW = int(float64(barW) * frac)
					}
					fillRRect(gtx.Ops, image.Rect(0, 0, fillW, barH), gtx.Dp(3), th.Accent)
					return layout.Dimensions{Size: image.Pt(barW, barH)}
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Spacing: layout.SpaceStart, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if secondaryLbl == "" {
							return layout.Dimensions{}
						}
						return a.modalButton(gtx, &m.btnSecondary, secondaryLbl, false)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.modalButton(gtx, &m.btnClose, closeLbl, false)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if primaryLbl == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.modalButton(gtx, &m.btnPrimary, primaryLbl, true)
						})
					}),
				)
			}),
		)
	})
	bodyOff.Pop()

	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (a *App) updateModalCopy() (headline, detail string, col color.NRGBA) {
	m := a.updateModal
	th := a.theme
	switch m.phase {
	case updateChecking:
		return "Checking GitHub Releases…", "github.com/" + a.updateClient.Owner + "/" + a.updateClient.Repo, th.FgHeading
	case updateUpToDate:
		return "Kerf v" + m.check.CurrentVersion + " is up to date.", "Latest release: " + m.check.Release.TagName, th.FgHeading
	case updateAvailable:
		headline = "Update available: v" + m.check.LatestVersion
		if m.check.IsDev {
			headline = "Latest release: v" + m.check.LatestVersion + " (running dev)"
		}
		if m.check.Asset != nil {
			detail = fmt.Sprintf("%s (%s)", m.check.Asset.Name, formatBytes(m.check.Asset.Size))
		} else {
			detail = "No prebuilt binary for this OS/arch; download from GitHub."
		}
		return headline, detail, th.Accent
	case updateInstalling:
		switch m.progress.Stage {
		case "verifying":
			return "Verifying SHA-256 checksum…", m.check.Asset.Name, th.FgHeading
		case "installing":
			return "Installing Kerf v" + m.check.LatestVersion + "…", "Replacing application files", th.FgHeading
		default:
			if m.progress.BytesTotal > 0 {
				detail = fmt.Sprintf("%s / %s", formatBytes(m.progress.BytesDone), formatBytes(m.progress.BytesTotal))
			} else if m.progress.BytesDone > 0 {
				detail = formatBytes(m.progress.BytesDone)
			}
			return "Downloading Kerf v" + m.check.LatestVersion + "…", detail, th.FgHeading
		}
	case updateInstalled:
		return "Updated to Kerf v" + m.install.NewVersion, "Restart Kerf to launch the new version.", th.Tip
	case updateError:
		return "Update failed", m.errMsg, th.Caution
	default:
		return "Software Update", "", th.FgHeading
	}
}

func (a *App) updateModalButtons() (primary, secondary, closeLbl string) {
	m := a.updateModal
	closeLbl = "Close"
	hasNotes := strings.TrimSpace(m.check.Release.Body) != "" || m.check.Release.HTMLURL != ""

	switch m.phase {
	case updateChecking:
		closeLbl = "Cancel"
	case updateUpToDate:
		if hasNotes {
			secondary = "Release Notes"
		}
	case updateAvailable:
		if m.check.Asset != nil {
			primary = "Install v" + m.check.LatestVersion
		} else if m.check.Release.HTMLURL != "" {
			primary = "Open GitHub"
		}
		if hasNotes {
			secondary = "Release Notes"
		}
	case updateInstalling:
		closeLbl = "Cancel"
	case updateInstalled:
		primary = "Restart Kerf"
		closeLbl = "Later"
	case updateError:
		primary = "Retry"
	}
	return primary, secondary, closeLbl
}

func formatBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	const mb = 1024 * 1024
	const kb = 1024
	switch {
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
