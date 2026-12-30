package app

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const highlightsVersion = "1.3.333.3"

var highlights = [...]struct {
	key  string
	icon *ui.SVG
}{
	{"shortcuts", fillIcon(`<path d="M11 21h-1l1-7H6c-1 0-1.4-.7-.9-1.5L13 3h1l-1 7h5c1 0 1.4.7.9 1.5Z"/>`)},
	{"fileAssoc", iconMusic}, {"playlists", iconPlaylist},
	{"vocal", strokeIcon(`<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3m-4 0h8"/>`)},
	{"nomand", iconExplore}, {"cast", iconCast},
}

func (a *App) markWhatsNewSeen() {
	if compareVersions(a.settings.WhatsNewSeenVersion, Version) < 0 {
		a.settings.WhatsNewSeenVersion = Version
	}
}

func (a *App) checkWhatsNew() {
	seen := a.settings.WhatsNewSeenVersion
	if !a.settings.OnboardingComplete || compareVersions(seen, Version) >= 0 {
		return
	}
	if compareVersions(seen, highlightsVersion) >= 0 || compareVersions(highlightsVersion, Version) > 0 {
		a.markWhatsNewSeen()
		a.saveSettings()
		return
	}
	a.updates.markRead = true
	a.updates.page.Set(0)
}

func (a *App) showWhatsNew() {
	if a.updates.page.Peek() < 0 {
		a.updates.page.Set(0)
	}
}

func (a *App) closeWhatsNew() {
	a.updates.page.Set(-1)
	if a.updates.markRead {
		a.updates.markRead = false
		a.markWhatsNewSeen()
		a.saveSettings()
	}
}

func (a *App) whatsNewOverlay() {
	page := a.updates.page
	ui.Show(func() bool { return page.Get() >= 0 }, func() {
		move := func(delta int) { page.Set(max(0, min(len(highlights)-1, page.Peek()+delta))) }
		ui.Shortcut(0, ui.KeyLeft, func() { move(-1) })
		ui.Shortcut(0, ui.KeyRight, func() { move(1) })
		ui.Dynamic(func() {
			idx := page.Get()
			if idx < 0 {
				return
			}
			pal := a.activePalette()
			item := highlights[idx]
			key := "whatsNew.item." + item.key
			bg, fg := pal.PrimaryContainer, pal.OnPrimaryContainer
			switch idx % 3 {
			case 1:
				bg, fg = pal.SecondaryContainer, pal.OnSecondaryContainer
			case 2:
				bg, fg = pal.TertiaryContainer, pal.OnTertiaryContainer
			}
			ui.ZStack().Style(s.Position(s.Absolute), s.Insets(0), s.Background(s.RGBA(0, 0, 0, .42))).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).OnClick(a.closeWhatsNew)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().Style(s.Width(604), s.Padding(26), s.Gap(14), s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(a.T("whatsNew.title")).Style(s.FontSize(25), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
							m3IconButtonStyled(iconClose, 19, 36, a.T("btn.close"), s.Transparent, pal.OnSurfaceVariant, pal.Hover, a.closeWhatsNew)
						})
						ui.Text(a.T("whatsNew.subtitle")).Style(s.TextColor(pal.OnSurfaceVariant), s.FontSize(14))
						ui.Row().Style(s.Width(s.Fill), s.Height(222), s.Background(bg), s.Padding(22), s.Gap(22), s.Align(s.Center), s.Radius(24)).OnTouch(func(t ui.Touch) {
							dx, dy := float64(t.X-t.StartX), float64(t.Y-t.StartY)
							if t.Phase == ui.TouchEnded && math.Abs(dx) >= 44 && math.Abs(dx) >= 1.2*math.Abs(dy) {
								if dx < 0 {
									move(1)
								} else {
									move(-1)
								}
							}
						}).Children(func() {
							ui.Box().Style(s.Size(100), s.NoShrink(true), s.Radius(50), s.Background(fg.Alpha(.10)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Icon(item.icon).Style(s.Size(52), s.TextColor(fg))
							})
							ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MaxHeight(178)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
									ui.Text(fmt.Sprintf("%d / %d", idx+1, len(highlights))).Style(s.FontSize(13), s.TextColor(fg.Alpha(.8)))
									ui.Text(a.T(key+".title")).Style(s.FontSize(21), s.FontWeight(s.Semibold), s.TextColor(fg))
									ui.Text(a.T(key+".desc")).Style(s.FontSize(14), s.LineHeight(1.45), s.TextColor(fg))
								})
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							if idx > 0 {
								m3PillButtonPal(a.T("whatsNew.back"), iconBack, buttonText, pal, func() { move(-1) })
							} else {
								ui.Box().Style(s.Width(110))
							}
							ui.Row().Style(s.Align(s.Center)).Children(func() {
								for i := range highlights {
									btn := ui.ButtonBase().Label(a.T("whatsNew.item."+highlights[i].key+".title")).OnClick(func() { page.Set(i) }).Style(s.Width(23), s.Height(36), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
									btn.Children(func() {
										w, c := float32(7), pal.OutlineVariant
										if idx == i {
											w, c = 19, pal.Primary
										}
										ui.Box().Style(s.Width(w), s.Height(7), s.Radius(4), s.Background(c))
									})
								}
							})
							if idx == len(highlights)-1 {
								m3PillButtonPal(a.T("whatsNew.confirm"), iconCheck, buttonPrimary, pal, a.closeWhatsNew)
							} else {
								m3PillButtonPal(a.T("whatsNew.next"), iconForward, buttonPrimary, pal, func() { move(1) })
							}
						})
					})
				})
			})
		})
	})
}
