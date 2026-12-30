package app

import (
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

func mobilePlatform() bool { return runtime.GOOS == "android" || runtime.GOOS == "ios" }

var mobileTabs = []mobile.BarButton{
	{Label: "发现", Icon: mobileBarIcon(0)},
	{Label: "音乐", Icon: mobileBarIcon(1)},
	{Label: "专辑", Icon: mobileBarIcon(2)},
	{Label: "歌单", Icon: mobileBarIcon(3)},
	{Label: "更多", Icon: mobileBarIcon(4)},
}

func mobileBarIcon(kind int) func(*ui.Painter, ui.Rect, s.Color) {
	return func(p *ui.Painter, r ui.Rect, color s.Color) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		var path ui.Path
		switch kind {
		case 0:
			path.MoveTo(cx-9, cy-1).LineTo(cx, cy-9).LineTo(cx+9, cy-1).LineTo(cx+9, cy+9).LineTo(cx+2, cy+9).LineTo(cx+2, cy+2).LineTo(cx-2, cy+2).LineTo(cx-2, cy+9).LineTo(cx-9, cy+9).Close()
			p.StrokePath(&path, 2, color)
		case 1:
			path.MoveTo(cx+4, cy-9).LineTo(cx+4, cy+6)
			path.MoveTo(cx+4, cy-9).LineTo(cx+9, cy-7)
			p.StrokePath(&path, 2, color)
			p.Fill(ui.Rect{X: cx - 5, Y: cy + 3, W: 8, H: 8}, color, 4)
		case 2:
			path.MoveTo(cx-9, cy-8).LineTo(cx+9, cy-8).LineTo(cx+9, cy+8).LineTo(cx-9, cy+8).Close()
			p.StrokePath(&path, 2, color)
			p.Fill(ui.Rect{X: cx - 6, Y: cy - 4, W: 4, H: 4}, color, 2)
		case 3:
			p.Fill(ui.Rect{X: cx - 4, Y: cy - 9, W: 8, H: 8}, color, 4)
			path.MoveTo(cx-8, cy+9).LineTo(cx-5, cy+4).LineTo(cx, cy+2).LineTo(cx+5, cy+4).LineTo(cx+8, cy+9)
			p.StrokePath(&path, 2, color)
		case 4:
			p.Fill(ui.Rect{X: cx - 9, Y: cy - 2, W: 4, H: 4}, color, 2)
			p.Fill(ui.Rect{X: cx - 2, Y: cy - 2, W: 4, H: 4}, color, 2)
			p.Fill(ui.Rect{X: cx + 5, Y: cy - 2, W: 4, H: 4}, color, 2)
		}
	}
}

func (a *App) mobileView() {
	ctx := ui.Current()
	ui.Effect(func() {
		if a.mobileTab.Get() == 4 {
			a.mobileMoreOpen.Set(true)
		}
	})
	ui.Watch(a.mobileMoreOpen.Get, func(open, _ bool) {
		if !open && a.mobileTab.Peek() == 4 {
			a.mobileTab.Set(0)
		}
	})
	ui.Effect(func() {
		switch a.route.Get() {
		case RouteYourMix, RouteRoam:
			a.mobileTab.Set(0)
		case RouteMusic:
			a.mobileTab.Set(1)
		case RouteAlbums:
			a.mobileTab.Set(2)
		case RoutePlaylists:
			a.mobileTab.Set(3)
		}
	})

	ui.ZStack().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Show(func() bool { return !a.npFullscreen.Get() }, func() {
				a.mobileTopBar()
				ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
					ui.Show(func() bool { return a.route.Get() == RouteSettings }, func() { a.mobileSettingsPage() })
					ui.Show(func() bool { return a.route.Get() != RouteSettings }, func() {
						ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(a.pageHost)
					})
				})
				ui.Show(func() bool {
					return !a.roamActive.Get() && a.currentTrackPeek().ID != ""
				}, func() { a.mobileMiniPlayer() })
				mobile.BottomBar(a.mobileTab, mobileTabs...)
			})
		})

		ui.Show(a.npFullscreen.Get, func() { a.mobileNowPlaying() })
		ui.Show(a.onboardingActive.Get, a.onboardingOverlay)
		a.castOverlay()
		a.modalDialogsOverlay()
		a.whatsNewOverlay()
		mobile.Sheet(a.mobileMoreOpen, mobile.SheetOptions{Detents: []float32{0.72, 0.94}, Label: "更多"}, func() {
			a.mobileMoreSheet()
		})
	})
	_ = ctx
}

func (a *App) mobileTopBar() {
	title := a.mobileRouteTitle()
	mobile.TopBar(mobile.TopBarOptions{
		Title: title,
		Leading: func() {
			if !a.mobileCanBack() {
				return
			}
			b := ui.ButtonBase().Label("返回").OnClick(func() {
				if a.route.Get() == RouteSettings && !a.mobileSettingsList.Get() {
					a.mobileSettingsList.Set(true)
					return
				}
				a.NavigateBack()
			}).Style(s.Size(44), s.Radius(22), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Transparent))
			b.Children(func() { ui.Icon(iconBack).Style(s.Size(20)) })
		},
		Trailing: func() {
			if a.route.Get() == RouteSettings || a.route.Get() == RouteNowPlaying {
				return
			}
			b := ui.ButtonBase().Label("设置").OnClick(func() {
				a.mobileSettingsList.Set(true)
				a.Navigate(RouteSettings)
			}).Style(s.Size(44), s.Radius(22), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Transparent))
			b.Children(func() { ui.Icon(iconSettings).Style(s.Size(20)) })
		},
	})
}

func (a *App) mobileRouteTitle() string {
	if a.route.Get() == RouteSettings {
		if !a.mobileSettingsList.Get() {
			return a.T("settings.section." + a.settingsSection.Get())
		}
		return a.T("page.settings")
	}
	if a.detailAlbumKey.Get() != "" || a.detailArtistName.Get() != "" || a.detailPlaylist.Get() != "" {
		return "详情"
	}
	switch a.route.Get() {
	case RouteYourMix:
		return "发现"
	case RouteRoam:
		return "漫游"
	case RouteMusic:
		return "音乐"
	case RouteAlbums:
		return "专辑"
	case RouteArtists:
		return "艺术家"
	case RouteFolders:
		return "媒体库"
	case RouteHistory:
		return "历史"
	case RouteLiked:
		return "喜爱"
	case RoutePlaylists:
		return "歌单"
	case RouteSearch:
		return "搜索"
	default:
		return "Project Carminium"
	}
}

func (a *App) mobileCanBack() bool {
	return a.canGoBack.Get() || a.route.Get() == RouteSettings || a.detailAlbumKey.Get() != "" || a.detailArtistName.Get() != "" || a.detailPlaylist.Get() != ""
}

func (a *App) mobileMiniPlayer() {
	pal := a.activePalette()
	ui.Row().Style(
		s.Width(s.Fill), s.Height(68), s.Padding(8, 12), s.Gap(10), s.Align(s.Center),
		s.Background(pal.SurfaceContainerHigh), s.BorderWidth(1), s.BorderColor(pal.OutlineVariant.Alpha(0.35)),
	).OnClick(func() { a.Navigate(RouteNowPlaying) }).Children(func() {
		ui.Dynamic(func() {
			t := a.currentTrack()
			artworkElementRounded(a.trackArtwork(t, 80), 48, 10, pal.SurfaceContainerHighest, pal.Primary)
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(func() string { return a.currentTrack().TitleOrPath() }).Style(s.FontSize(14), s.FontWeight(s.Bold), s.NoWrap(true))
			ui.Text(func() string {
				if artist := a.currentTrack().Artist; artist != "" {
					return artist
				}
				return "—"
			}).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
		})
		a.playPausePill(44, 44, 20, 22)
	})
}

func (a *App) mobileNowPlaying() {
	pal := a.activePalette()
	ui.Box().Style(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.ShellSurface)).Children(func() {
		a.mobileTopBar()
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 16, 24, 16)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.Dynamic(func() {
					t := a.currentTrack()
					sz := max(220, min(360, ui.Current().Size().Get().Width-32))
					a.npInfoPanel(t, a.trackArtwork(t, int(sz)), sz, pal, false)
				})
				a.npMainTransportRow(false)
				a.secondaryControlsBar(false)
				a.npPivotTabs(false)
				ui.Show(func() bool { return a.npTab.Get() == "queue" }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(420)).Children(func() { a.npQueueView(pal) })
				})
				ui.Show(func() bool { return a.npTab.Get() == "lyrics" }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(500)).Children(func() { a.npLyricsView(pal, false) })
				})
			})
		})
	})
}

func (a *App) mobileSettingsPage() {
	ui.Show(a.mobileSettingsList.Get, func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(12, 16, 24, 16), s.Gap(8)).Children(func() {
				mobile.Section("曲库", func() {
					mobile.ListRow(mobile.RowOptions{Title: "添加本地音乐文件夹", Subtitle: "选择设备上的目录并扫描曲目", Disclosure: true}).OnClick(a.chooseFolder)
				})
				mobile.Section("设置", func() {
					for _, sec := range settingsSections {
						sec := sec
						mobile.ListRow(mobile.RowOptions{Title: a.T("settings.section." + sec.id), Disclosure: true}).OnClick(func() {
							a.settingsSection.Set(sec.id)
							a.mobileSettingsList.Set(false)
						})
					}
				})
			})
		})
	})
	ui.Show(func() bool { return !a.mobileSettingsList.Get() }, func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 16, 28, 16)).Children(func() {
				ui.Dynamic(func() {
					pal := a.activePalette()
					switch strings.TrimSpace(a.settingsSection.Get()) {
					case "general":
						a.settingsGeneral(pal)
					case "appearance":
						a.settingsAppearance(pal)
					case "font":
						a.settingsFont(pal)
					case "playback":
						a.settingsPlayback(pal)
					case "lyrics":
						a.settingsLyrics(pal)
					case "shortcuts":
						a.settingsShortcuts(pal)
					case "services":
						a.settingsServices(pal)
					case "system":
						a.settingsSystem(pal)
					case "other":
						a.settingsOther(pal)
					case "update":
						a.updateSection(pal)
					case "about":
						a.aboutSectionContent(pal)
					case "debug":
						a.settingsDebug(pal)
					}
				})
			})
		})
	})
}

func (a *App) mobileMoreSheet() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 16, 24, 16), s.Gap(8)).Children(func() {
			mobile.Section("导航", func() {
				for _, item := range navEntries {
					item := item
					mobile.ListRow(mobile.RowOptions{Title: item.label, Disclosure: true}).OnClick(func() {
						a.mobileMoreOpen.Set(false)
						a.onNavClick(item.route)
					})
				}
			})
			mobile.Section("应用", func() {
				mobile.ListRow(mobile.RowOptions{Title: "设置", Disclosure: true}).OnClick(func() {
					a.mobileMoreOpen.Set(false)
					a.mobileTab.Set(0)
					a.mobileSettingsList.Set(true)
					a.Navigate(RouteSettings)
				})
				mobile.ListRow(mobile.RowOptions{Title: "正在播放", Disclosure: true}).OnClick(func() {
					a.mobileMoreOpen.Set(false)
					a.mobileTab.Set(0)
					a.Navigate(RouteNowPlaying)
				})
			})
		})
	})
}
