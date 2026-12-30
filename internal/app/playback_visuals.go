package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// All dimensions are DIPs. Size the square artwork from both axes so the
// controls stay accessible on short screens and in tall, narrow windows.
type npDimensions struct {
	inset, top, gap, left, right, cover float32
}

func playbackDimensions(view ui.Size, mode string, fill bool) npDimensions {
	w, h := view.Width, view.Height
	d := npDimensions{inset: 20, gap: 12, left: 360, right: 520, top: 892}
	d.cover = max(96, min(320, h*0.40-28, h-410))
	if fill {
		d.inset = min(120, max(16, w*0.03))
		d.top = max(0, w-2*d.inset)
		d.gap = min(120, max(32, w*0.04))
		d.cover = min(700, max(96, h-450))
		d.left = max(308, d.cover+40)
		d.right = min(820, max(520, w*0.40))
		if mode == "lyrics" {
			d.right = min(1100, max(560, w*0.64))
		}
	}
	available := w - 2*d.inset
	if mode != "solo" && mode != "lyrics" {
		available -= d.gap + min(420, max(316, available-d.gap-308))
	}
	d.left = min(d.left, max(308, available))
	d.cover = min(d.cover, d.left-40)
	return d
}

func (a *App) npVocalMenu(pal visualPalette) {
	open := ui.NewSignal(false)
	label := a.T("np.vocalControl")
	btn := ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() { open.Set(!open.Peek()) }).Style(s.Dynamic(func() s.Attr {
		bg, fg := s.Transparent, pal.OnSurfaceVariant
		if a.vocalControl.Get() || open.Get() {
			bg, fg = pal.PrimaryContainer, pal.OnPrimaryContainer
		}
		return s.Of(s.Size(40), s.Radius(20), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center),
			s.Background(bg), s.TextColor(fg), s.Hover(s.Background(pal.Hover)), ui.Animate(trControlFast))
	}))
	btn.Children(func() { ui.Icon(iconGraphicEq).Style(s.Size(21)) })
	ui.PopoverBase(btn, open, func(panel ui.Element) {
		panel.Style(s.Width(468), s.Padding(8), s.Radius(24), s.Background(pal.SurfaceContainer), s.Shadow(m3MenuShadow), motionPopoverStyle)
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(360)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Dynamic(func() {
					rows := a.vocalRows(pal)
					for i, render := range rows {
						render(segRadius(i, len(rows)))
					}
				})
			})
		})
	}, ui.Placement{Side: ui.SideTop, Offset: 6})
}

func (a *App) npAppearanceMenu() {
	open := ui.NewSignal(false)
	ui.Dynamic(func() {
		pal := a.activePalette()
		label := a.T("np.bgMode")
		btn := m3IconButtonStyled(iconPalette, 20, 40, label, pal.SurfaceContainerHigh, pal.OnSurface, pal.SurfaceContainerHighest, func() {
			open.Set(!open.Peek())
		})
		ui.PopoverBase(btn, open, func(panel ui.Element) {
			panel.Style(s.Width(396), s.Padding(8), s.Gap(2), s.Radius(24), s.Background(pal.SurfaceContainer), s.Shadow(m3MenuShadow), motionPopoverStyle)
			settingsSelectRow(a.T("settings.npFullscreenLayout.label"), "", a.npLayout.Get, []selectOption{
				{"compact", a.T("settings.npFullscreenLayout.compact")}, {"fill", a.T("settings.npFullscreenLayout.fill")},
			}, pal, func(v string) {
				a.settings.NPFullscreenLayout = v
				a.npLayout.Set(v)
				a.saveSettings()
			})(segRadius(0, 2))
			settingsSelectRow(label, "", a.npBgMode.Get, []selectOption{
				{"cover", a.T("np.bgMode.cover")}, {"material", a.T("np.bgMode.material")},
				{"nomand", a.T("np.bgMode.nomand")}, {"solid", a.T("np.bgMode.solid")},
			}, pal, func(v string) {
				a.settings.NowPlayingBackgroundMode = v
				a.npBgMode.Set(v)
				a.saveSettings()
			})(segRadius(1, 2))
			ui.Show(func() bool { return a.npBgMode.Get() == "nomand" }, func() {
				settingsSelectRow(a.T("settings.nomandBgEffect.label"), "", a.nomandEffect.Get, []selectOption{
					{"dithering", a.T("settings.nomandBgEffect.dithering")},
					{"halftone-dots", a.T("settings.nomandBgEffect.halftoneDots")},
					{"fluted-glass", a.T("settings.nomandBgEffect.flutedGlass")},
					{"lens-distortion", a.T("settings.nomandBgEffect.lensDistortion")},
					{"paper-texture", a.T("settings.nomandBgEffect.paperTexture")},
				}, pal, func(v string) {
					a.settings.NomandBGEffect = v
					a.nomandEffect.Set(v)
					a.saveSettings()
				})(s.Radius(shapeMedium))
			})
		}, ui.Placement{Side: ui.SideBottom, Offset: 6})
	})
}
