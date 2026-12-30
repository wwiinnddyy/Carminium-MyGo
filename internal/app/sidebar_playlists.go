package app

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openSidebarPlaylist(id string) {
	a.playlistsMenuOp.Set(false)
	a.playlistQuery.Set("")
	a.detailPlaylist.Set(id)
	a.onNavClick(RoutePlaylists)
}

func (a *App) sidebarPlaylistRows(wide, menu bool) {
	lists := a.sidebarPlaylists.Get()
	if len(lists) == 0 {
		return
	}
	pal := a.activePalette()
	if !menu {
		ui.Box().Style(s.Width(36), s.Height(1), s.Background(pal.OutlineVariant), s.Margin(4, 0))
	}
	colors := [3]s.Color{pal.PrimaryContainer, pal.SecondaryContainer, pal.TertiaryContainer}
	inks := [3]s.Color{pal.OnPrimaryContainer, pal.OnSecondaryContainer, pal.OnTertiaryContainer}
	for _, pl := range lists {
		id := strconv.FormatInt(pl.ID, 10)
		tone := uint64(pl.ID) % 3
		icon := iconMusic
		if pl.Source != "" && pl.Source != "local" {
			icon = iconCloud
		}
		btn := ui.ButtonBase().Label(pl.Name).Tooltip(pl.Name).OnClick(func() { a.openSidebarPlaylist(id) })
		btn.Style(s.Height(44), s.Radius(22), s.Gap(10), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.Hover)), ui.Animate(trControlFast))
		if wide {
			btn.Style(s.Width(s.Fill), s.Padding(0, 10), s.Justify(s.Start))
		} else {
			btn.Style(s.Width(48), s.Padding(0), s.Justify(s.Center))
		}
		btn.Style(s.Dynamic(func() s.Attr {
			if a.route.Get() == RoutePlaylists && a.detailPlaylist.Get() == id {
				return s.Background(pal.SecondaryContainer)
			}
			return s.Background(s.Transparent)
		}))
		btn.Children(func() {
			ui.Box().Style(s.Size(32), s.NoShrink(true), s.Radius(8+float32(tone)*4), s.Align(s.Center), s.Justify(s.Center), s.Background(colors[tone])).Children(func() {
				ui.Icon(icon).Style(s.Size(18), s.TextColor(inks[tone]))
			})
			if wide {
				ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
					ui.Text(pl.Name).Style(s.NoWrap(true), s.FontWeight(s.Medium), s.FontSize(13.5), s.TextColor(pal.OnSurface))
				})
				ui.Text(strconv.Itoa(pl.TrackCount)).Style(s.NoShrink(true), s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
			}
		})
	}
}
