package app

import (
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"carminium-mygo/internal/desktop"
	"carminium-mygo/internal/i18n"
)

type releaseResult struct {
	data    release
	at      time.Time
	loading bool
	err     error
}

type updateState struct {
	ctx           context.Context
	cancel        context.CancelFunc
	auto, notify  *ui.Signal[bool]
	latest, notes *ui.Signal[releaseResult]
	tab           *ui.Signal[string]
	page          *ui.Signal[int]
	markRead      bool
	notified      string
}

func newUpdateState() updateState {
	ctx, cancel := context.WithCancel(context.Background())
	return updateState{
		ctx: ctx, cancel: cancel, auto: ui.NewSignal(true), notify: ui.NewSignal(true),
		latest: ui.NewSignal(releaseResult{}), notes: ui.NewSignal(releaseResult{}),
		tab: ui.NewSignal("content"), page: ui.NewSignal(-1),
	}
}

func (a *App) startUpdates() {
	a.checkWhatsNew()
	if !a.updates.auto.Peek() {
		return
	}
	time.AfterFunc(5*time.Second, func() {
		if a.updates.ctx.Err() != nil {
			return
		}
		a.post(func() {
			if a.updates.auto.Peek() && a.updates.latest.Peek().at.IsZero() {
				a.checkUpdates(true)
			}
		})
	})
}

func (a *App) openUpdates() {
	a.roamActive.Set(false)
	a.Navigate(RouteSettings)
	a.selectSettingsSection("update", "")
}

func (a *App) loadReleases(notes, background bool) {
	u := &a.updates
	target := u.latest
	if notes {
		target = u.notes
	}
	if target.Peek().loading || u.ctx.Err() != nil {
		return
	}
	target.Set(releaseResult{loading: true})
	go func() {
		var data release
		var err error
		if notes {
			data, err = currentRelease(u.ctx, githubAPI)
		} else {
			data, err = checkReleaseSources(u.ctx, githubAPI, gitlabAPI)
		}
		if u.ctx.Err() != nil {
			return
		}
		a.post(func() {
			target.Set(releaseResult{data: data, err: err, at: time.Now()})
			if !notes && background && u.notify.Peek() && u.auto.Peek() && u.notified != data.Tag && compareVersions(data.Tag, Version) > 0 {
				u.notified = data.Tag
				a.showToast(i18n.Tf(a.lang.Peek(), "update.toast.available", map[string]string{"version": data.version()}))
			}
		})
	}()
}

func (a *App) checkUpdates(background bool) { a.loadReleases(false, background) }

func (u *updateState) available() bool { return compareVersions(u.latest.Get().data.Tag, Version) > 0 }

func (a *App) updateStatusText() string {
	r := a.updates.latest.Get()
	switch {
	case r.loading:
		return a.T("update.status.checking")
	case r.at.IsZero():
		return a.T("update.check")
	case errors.Is(r.err, errReleaseMissing):
		return a.T("update.status.noRelease")
	case r.err != nil:
		return a.T("update.status.failed")
	case a.updates.available():
		return i18n.Tf(a.lang.Get(), "update.status.available", map[string]string{"version": r.data.version()})
	default:
		return a.T("update.status.upToDate")
	}
}

func (a *App) updateSection(pal visualPalette) {
	u := &a.updates
	latest := u.latest.Get()
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(22), s.Gap(16), s.Radius(24), s.Background(pal.PrimaryContainer), s.Align(s.Center)).Children(func() {
			ui.Icon(iconRefresh).Style(s.Size(38), s.TextColor(pal.OnPrimaryContainer))
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text(a.updateStatusText()).Style(s.FontSize(20), s.FontWeight(s.Medium), s.TextColor(pal.OnPrimaryContainer))
				msg := "Carminium · MyGo  " + Version + "  /  " + codename
				if !latest.at.IsZero() {
					msg += "    " + i18n.Tf(a.lang.Get(), "update.status.checkedAt", map[string]string{"time": latest.at.Format("15:04")})
				}
				ui.Text(msg).Style(s.FontSize(12), s.TextColor(pal.OnPrimaryContainer))
			})
			if u.available() {
				m3PillButtonPal(a.T("update.download"), iconOpenInNew, buttonPrimary, pal, func() { openExternalURL(latest.data.URL) })
			}
			if !latest.loading {
				key := "update.check"
				if latest.err != nil {
					key = "update.retry"
				}
				m3PillButtonPal(a.T(key), nil, buttonOutlined, pal, func() { a.checkUpdates(false) })
			}
		})
		m3ButtonGroup(u.tab.Get, []selectOption{{"content", a.T("update.pivot.content")}, {"settings", a.T("update.settings.title")}}, pal, u.tab.Set)
		if u.tab.Get() == "settings" {
			m3SegList([]func(s.Attr){
				settingsToggleRow(a.T("update.settings.autoCheck.label"), a.T("update.settings.autoCheck.sub"), u.auto, pal, func(v bool) { a.settings.UpdateAutoCheck = v; a.saveSettings() }),
				settingsToggleRow(a.T("update.settings.notify.label"), a.T("update.settings.notify.sub"), u.notify, pal, func(v bool) { a.settings.UpdateNotify = v; a.saveSettings() }),
				func(radius s.Attr) {
					settingsRowShell(radius, false, pal, func() {
						settingsRowLabel("MyGo", a.T("update.check"), pal)
						m3PillButtonPal(a.T("update.check"), iconRefresh, buttonOutlined, pal, desktop.CheckForUpdates)
					})
				},
			})
			return
		}
		settingsRowShell(s.Radius(shapeLarge), false, pal, func() {
			settingsRowLabel(a.T("update.features.title"), a.T("update.features.sub"), pal)
			m3PillButtonPal(a.T("update.features.entry"), iconForward, buttonPrimary, pal, a.showWhatsNew)
		})
		if u.available() && latest.data.Body != "" {
			settingsGroupHeader(latest.data.Name, true, pal)
			markdown.View(latest.data.Body, &markdown.Options{PreserveLineBreaks: true})
		}
		notes := u.notes.Get()
		ui.Column().Style(s.Width(s.Fill), s.Padding(18), s.Gap(12), s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLow)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(a.T("update.release.title")).Style(s.FontSize(17), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
				m3PillButtonPal(a.T("update.release.allReleases"), iconOpenInNew, buttonText, pal, func() { openExternalURL(githubReleases) })
			})
			switch {
			case notes.loading:
				ui.Text(a.T("update.release.loading")).Style(s.TextColor(pal.OnSurfaceVariant))
			case errors.Is(notes.err, errReleaseMissing):
				settingsRowLabel(i18n.Tf(a.lang.Get(), "update.release.empty", map[string]string{"version": Version}), a.T("update.release.emptySub"), pal)
			case notes.err != nil || notes.at.IsZero():
				if notes.err != nil {
					settingsRowLabel(a.T("update.release.failed"), a.T("update.release.failedSub"), pal)
				}
				m3PillButtonPal(a.T("update.retry"), iconRefresh, buttonOutlined, pal, func() { a.loadReleases(true, false) })
			default:
				data := notes.data
				published, _, _ := strings.Cut(data.Published, "T")
				settingsRowLabel(data.Name, i18n.Tf(a.lang.Get(), "update.release.published", map[string]string{"date": published}), pal)
				if data.Body == "" {
					ui.Text(a.T("update.release.notesEmpty")).Style(s.TextColor(pal.OnSurfaceVariant))
				} else {
					markdown.View(data.Body, &markdown.Options{PreserveLineBreaks: true})
				}
				m3PillButtonPal(a.T("update.release.viewOnGithub"), iconGitHub, buttonText, pal, func() { openExternalURL(data.URL) })
			}
		})
	})
}
