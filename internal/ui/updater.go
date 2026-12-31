package ui

import (
	"context"
	"fmt"
	"image"
	"os"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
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
	updateAvailable
	updateInstalling
	updateInstalled
)

type updateState struct {
	phase    updatePhase
	check    update.CheckResult
	progress update.Progress
	install  update.InstallResult
	tagBtn   widget.Clickable
}

func (a *App) ensureUpdater() *updateState {
	if a.updater == nil {
		a.updater = &updateState{}
	}
	if a.updateClient == nil {
		a.updateClient = update.DefaultClient()
	}
	return a.updater
}

// checkForUpdates runs a GitHub Releases check off the UI thread.
// When silent is true (startup background check), errors and up-to-date results
// produce no UI notice and dev builds are skipped.
func (a *App) checkForUpdates(silent bool) {
	if silent && (a.opts.ReviewMode || os.Getenv("KERF_BENCH_FRAME1") == "1" || cli.Version == "dev") {
		return
	}
	st := a.ensureUpdater()
	if st.phase == updateChecking || st.phase == updateInstalling || st.phase == updateInstalled {
		return
	}
	st.phase = updateChecking
	if !silent {
		a.notify("Checking for updates…")
	}
	client := a.updateClient
	currentVer := cli.Version

	go func() {
		res, err := client.Check(context.Background(), currentVer)
		a.post(func() {
			if err != nil {
				st.phase = updateIdle
				if !silent {
					a.notify("Update check failed: " + err.Error())
				}
				return
			}
			st.check = res
			if res.UpdateAvailable && (!silent || !res.IsDev) {
				st.phase = updateAvailable
				if !silent {
					a.notify("Update v" + res.LatestVersion + " available")
				}
				return
			}
			st.phase = updateIdle
			if !silent {
				a.notify("Up to date (v" + res.CurrentVersion + ")")
			}
		})
	}()
}

func (a *App) installAvailableUpdate() {
	st := a.ensureUpdater()
	if st.phase != updateAvailable {
		return
	}
	if st.check.Asset == nil {
		if st.check.Release.HTMLURL != "" {
			openExternalURL(st.check.Release.HTMLURL)
			a.notify("Opened release page")
		}
		return
	}

	st.phase = updateInstalling
	st.progress = update.Progress{Stage: "downloading", BytesTotal: st.check.Asset.Size}
	client := a.updateClient
	check := st.check

	go func() {
		inst, err := client.Install(context.Background(), check, func(p update.Progress) {
			pCopy := p
			a.post(func() {
				if st.phase == updateInstalling {
					st.progress = pCopy
				}
			})
		})
		a.post(func() {
			if err != nil {
				st.phase = updateAvailable
				a.notify("Update failed: " + err.Error())
				return
			}
			if inst.Canceled {
				st.phase = updateAvailable
				a.notify("Update canceled")
				return
			}
			st.install = inst
			st.phase = updateInstalled
			a.notify("Updated to v" + inst.NewVersion)
		})
	}()
}

func (a *App) handleUpdateTagClick() {
	st := a.ensureUpdater()
	switch st.phase {
	case updateAvailable:
		a.installAvailableUpdate()
	case updateInstalled:
		if err := update.Relaunch(st.install.TargetPath); err != nil {
			a.notify("Relaunch failed: " + err.Error())
		} else {
			a.shouldClose = true
		}
	}
}

func (a *App) layoutUpdateFooterTag(gtx layout.Context) layout.Dimensions {
	if a.updater == nil {
		return layout.Dimensions{}
	}
	st := a.updater
	var label string
	var accent = a.theme.Accent
	clickable := false

	switch st.phase {
	case updateAvailable:
		label = "update available"
		clickable = true
	case updateInstalling:
		switch st.progress.Stage {
		case "verifying":
			label = "verifying…"
		case "installing":
			label = "installing…"
		default:
			if st.progress.BytesTotal > 0 {
				pct := int(st.progress.BytesDone * 100 / st.progress.BytesTotal)
				if pct > 100 {
					pct = 100
				}
				label = fmt.Sprintf("updating %d%%", pct)
			} else {
				label = "updating…"
			}
		}
	case updateInstalled:
		label = "restart to update"
		accent = a.theme.Tip
		clickable = true
	default:
		return layout.Dimensions{}
	}

	if clickable && st.tagBtn.Clicked(gtx) {
		a.handleUpdateTagClick()
	}

	renderTag := func(gtx layout.Context, hovered bool) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		m := op.Record(gtx.Ops)
		d := layout.Inset{Left: unit.Dp(5), Right: unit.Dp(5), Top: unit.Dp(1), Bottom: unit.Dp(1)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layoutSingleLineLabel(gtx, a.fonts, a.fonts.Mono(font.Medium, font.Regular), unit.Sp(10), accent, label)
		})
		call := m.Stop()
		alpha := uint8(24)
		if hovered {
			alpha = 46
		}
		fillRRect(gtx.Ops, image.Rect(0, 0, d.Size.X, d.Size.Y), gtx.Dp(3), config.WithAlpha(accent, alpha))
		call.Add(gtx.Ops)
		return d
	}

	if !clickable {
		return renderTag(gtx, false)
	}
	gtx.Constraints.Min = image.Point{}
	return st.tagBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		return renderTag(gtx, st.tagBtn.Hovered())
	})
}
