package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/cast"
)

var iconCast = strokeIcon(`<path d="M2 8V6a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-6M2 11a9 9 0 0 1 9 9M2 15a5 5 0 0 1 5 5M2 19a1 1 0 0 1 1 1"/>`)

func (a *App) casting() bool { return a.cast.active.Get().ID != "" }

func (a *App) openCast() {
	if a.cast.open.Peek() {
		return
	}
	a.cast.open.Set(true)
	a.cast.scan()
}

func (a *App) closeCastDialog() bool {
	if !a.cast.open.Peek() {
		return false
	}
	a.cast.open.Set(false)
	return true
}

func (a *App) castOverlay() {
	c := a.cast
	ui.Show(c.open.Get, func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			active, connecting := c.active.Get(), c.connecting.Get()
			scanning, disconnecting := c.scanning.Get(), c.disconnecting.Get()
			devices := c.devices.Get()
			hint := a.T("cast.idleHint")
			if active.ID != "" {
				hint = a.T("cast.castingHint")
			}
			closeDialog := func() { a.closeCastDialog() }
			ui.ZStack().Style(s.Position(s.Absolute), s.Insets(0), s.Background(s.RGBA(0, 0, 0, 0.45)), ui.Animate(trControlFast), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0))).OnClick(closeDialog).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(s.Width(480), s.Padding(24), s.Gap(14), s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow), motionPopoverStyle).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(iconCast).Style(s.Width(24), s.Height(24), s.TextColor(pal.Primary))
							ui.Text(a.T("cast.title")).Style(s.Grow(1), s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
							m3IconButtonStyled(iconClose, 18, 34, a.T("common.close"), s.Transparent, pal.OnSurfaceVariant, pal.Hover, closeDialog)
						})
						ui.Text(hint).Style(s.Width(s.Fill), s.FontSize(14), s.TextColor(pal.OnSurfaceVariant))
						if active.ID != "" {
							ui.Text(a.T("cast.connectedTo")+" · "+active.Name).Style(s.Width(s.Fill), s.NoWrap(true), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.Primary))
						}
						ui.Text(a.T("cast.available")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant))
						if len(devices) > 0 {
							ui.ScrollView().Style(s.Width(s.Fill), s.Height(float32(min(4, len(devices))*66))).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									for i, d := range devices {
										a.castRow(pal, d, segRadius(i, len(devices)), active.ID == d.ID, connecting == d.ID, disconnecting || connecting != "")
									}
								})
							})
						} else if !scanning {
							ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(18), s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLow)).Children(func() {
								ui.Text(a.T("cast.noDevices")).Style(s.FontWeight(s.Medium), s.FontSize(15), s.TextColor(pal.OnSurface))
								ui.Text(a.T("cast.noDevicesHint")).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(pal.OnSurfaceVariant))
							})
						}
						if scanning {
							ui.Text(a.T("cast.scanning")).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(pal.Primary))
						}
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							if active.ID != "" && connecting == "" {
								if disconnecting {
									ui.Icon(iconLoading).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
								} else {
									m3PillButtonPal(a.T("cast.disconnect"), nil, buttonText, pal, c.disconnect)
								}
							}
							ui.Box().Style(s.Grow(1))
							if !scanning && !disconnecting && connecting == "" {
								m3PillButtonPal(a.T("cast.rescan"), iconRefresh, buttonTonal, pal, c.scan)
							}
						})
					})
				})
			})
		})
	})
}

func (a *App) castRow(pal visualPalette, d cast.Device, radius s.Attr, active, connecting, busy bool) {
	bg, fg := pal.SurfaceContainerLow, pal.OnSurface
	sub := strings.Trim(strings.TrimSpace(d.Manufacturer+" · "+d.Model), " ·")
	if sub == "" {
		sub = a.T("cast.dlnaDevice")
	}
	if connecting {
		sub = a.T("cast.connecting")
	}
	if active {
		bg, fg, radius = pal.SecondaryContainer, pal.OnSecondaryContainer, s.Radius(shapeLarge)
	}
	row := ui.ButtonBase().Label(d.Name).Style(s.Width(s.Fill), s.Height(64), s.Padding(8, 16), s.Gap(12), s.Align(s.Center), radius, s.Background(bg), ui.Animate(trSegRowMorph))
	if !active && !busy {
		row.OnClick(func() { a.cast.connect(d) }).Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)))
	}
	row.Children(func() {
		ui.Icon(iconCast).Style(s.Width(21), s.Height(21), s.TextColor(fg))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(d.Name).Style(s.FontSize(15), s.FontWeight(s.Medium), s.NoWrap(true), s.TextColor(fg))
			ui.Text(sub).Style(s.FontSize(12), s.NoWrap(true), s.TextColor(fg.Alpha(0.75)))
		})
		if active {
			ui.Icon(iconCheck).Style(s.Width(20), s.Height(20), s.TextColor(fg))
		}
		if connecting {
			ui.Icon(iconLoading).Style(s.Width(20), s.Height(20), s.TextColor(fg))
		}
	})
}
