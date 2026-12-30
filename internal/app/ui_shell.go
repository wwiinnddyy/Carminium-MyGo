package app

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/desktop"
	"carminium-mygo/internal/player"
)

type navEntry struct {
	route Route
	label string
	icon  *ui.SVG
}

// navEntries matches Project Carminium v1.3's exact 9-item navigation rail.
var navEntries = []navEntry{
	{RouteYourMix, "发现", iconDiscover},
	{RouteRoam, "漫游", iconExplore},
	{RouteMusic, "音乐", iconMusic},
	{RouteAlbums, "专辑", iconAlbum},
	{RouteArtists, "艺术家", iconArtist},
	{RouteFolders, "媒体库", iconFolder},
	{RouteHistory, "历史", iconHistory},
	{RouteLiked, "喜爱", iconHeart},
	{RoutePlaylists, "歌单", iconPlaylist},
}

func (a *App) isFullNP() bool {
	return a.npFullscreen.Get() || a.route.Get() == RouteNowPlaying
}

func (a *App) view() {
	ctx := ui.Current()
	a.uiCtx = ctx
	vib := ctx.Vibrancy()
	ui.Effect(func() {
		motion := ui.MotionSystem
		if a.reduceMotion.Get() {
			motion = ui.MotionReduced
		}
		ctx.SetMotion(motion)
	})
	ui.Effect(func() {
		_ = ctx.Preferences().ReduceMotion
		_ = a.reduceMotion.Get()
		_ = a.route.Get()
		_ = a.selected.Get()
		_ = a.playing.Get()
		_ = a.npFullscreen.Get()
		_ = a.npPaneOpen.Get()
		_ = a.npTab.Get()
		_ = a.npMode.Get()
		_ = a.roamActive.Get()
		_ = a.npLogoEgg.Get()
		_ = a.videoBg.Get()
		_ = a.dynamicCover.Get()
		_ = a.npBgMode.Get()
		_ = a.nomandEffect.Get()
		a.post(a.syncVideoBackground)
	})

	// Keep the toolkit's light/dark theme synchronized with both the user's
	// theme mode and the live Monet palette extracted from album artwork.
	ui.Effect(func() {
		lightPal := a.palLight.Get()
		darkPal := a.palDark.Get()
		lightTheme := visualTheme{palette: lightPal, dark: false}.native()
		darkTheme := visualTheme{palette: darkPal, dark: true}.native()
		if key := a.settingsTarget.Get(); key != "" && a.settingsQuery.Get() == "" {
			lightTheme = settingHighlight.With(lightTheme, key)
			darkTheme = settingHighlight.With(darkTheme, key)
		}
		ctx.SetThemes(lightTheme, darkTheme)
		switch a.themeMode.Get() {
		case "light":
			ctx.SetTheme(lightTheme)
		case "dark":
			ctx.SetTheme(darkTheme)
		default:
			ctx.SetTheme(nil)
		}
	})

	if mobilePlatform() {
		a.mobileView()
		return
	}

	// Persistent root ZStack: keeps shell chrome, sidebar, content island,
	// mini-player, side pane, fullscreen overlays, and modal dialogs cleanly mounted.
	ui.ZStack().OnKey(a.handlePhysicalShortcut).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Layer 1: Persistent main application shell
		ui.Column().Style(s.Dynamic(func() s.Attr {
			pal := a.activePalette()
			acrylic := a.acrylicOn.Get()
			rootBg := pal.ShellSurface
			if acrylic && vib.Get() {
				rootBg = pal.acrylicShellBg()
			} else if acrylic {
				rootBg = pal.ShellSurface.Mix(pal.Primary, 0.10)
			}
			// Hide underlying shell when fullscreen NP, Logo Egg, or Onboarding is active
			// so nav rail & content island never bleed through (style.css:11904-11908).
			shellOp := float32(1.0)
			if a.isFullNP() || a.npLogoEgg.Get() || a.onboardingActive.Get() {
				shellOp = 0
			}
			return s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Opacity(shellOp),
				s.Background(rootBg), ui.Animate(trThemeSurface),
			)
		})).Children(func() {
			// Persistent titlebar
			a.titleBar(false)

			// Persistent main workspace row (Sidebar + Content Island + Animated Side NP Pane)
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Gap(0), s.Overflow(s.Clip)).Children(func() {
				// Hide main left nav drawer when Settings is active (matching body.settings-active)
				ui.Show(func() bool { return a.route.Get() != RouteSettings }, func() {
					a.sidebar()
				})

				// Persistent rounded content island
				ui.ZStack().Style(s.Dynamic(func() s.Attr {
					pal := a.activePalette()
					acrylic := a.acrylicOn.Get()
					leftMargin := float32(0)
					if a.route.Get() == RouteSettings {
						leftMargin = 8
					}
					return s.Of(
						s.Grow(1), s.Height(s.Fill),
						s.Margin(4, 8, 8, leftMargin),
						s.Radius(shapeLarge),
						s.Background(pal.contentIslandBg(acrylic)),
						s.Overflow(s.Clip),
						ui.Animate(trThemeSurface),
					)
				})).Children(func() {
					// Regular scrollable routes
					ui.Show(func() bool { return a.route.Get() != RouteSettings && !a.roamActive.Get() }, func() {
						page := ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent))
						ui.Watch(a.route.Get, func(Route, Route) { page.ScrollTo(0, 0) })
						page.Children(a.pageHost)
					})
					// Settings owns the full content island with independent 2-column scrolling
					ui.Show(func() bool { return a.route.Get() == RouteSettings }, func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), motionPageStyle).Children(func() {
							a.settingsPageHost()
						})
					})
					// Roam Mode overlay inside content island (keeps titlebar & sidebar visible!)
					ui.Show(func() bool { return a.roamActive.Get() && a.route.Get() != RouteSettings }, func() {
						a.roamModeStage()
					})
				})

				// Animated collapsible right Now Playing pane (hidden when Settings or Roam or Fullscreen)
				ui.Show(func() bool {
					return a.npPaneOpen.Get() && !a.isFullNP() && a.route.Get() != RouteSettings && !a.roamActive.Get()
				}, func() {
					a.nowPlayingPane()
				})
			})

			// Animated floating bottom mini-player (visible when side pane collapsed OR on Settings, hidden in Roam)
			ui.Show(func() bool {
				return (!a.npPaneOpen.Get() || a.route.Get() == RouteSettings) && !a.roamActive.Get()
			}, func() {
				a.playerBar()
			})
		})

		// Layer 2: Animated Full-Window Now Playing Overlay (.fs-expand / .fs-shrink)
		ui.Show(func() bool { return a.isFullNP() && !a.npLogoEgg.Get() }, func() {
			a.nowPlayingFullscreenOverlay()
		})

		// Layer 3: Animated Logo Visualizer Easter Egg Overlay ("圆饼可视化")
		ui.Show(func() bool { return a.npLogoEgg.Get() }, func() {
			a.logoEggStage()
		})

		// Layer 3.5: First-Launch / Restartable 7-Step Onboarding Wizard (1:1 web/onboarding.js)
		ui.Show(func() bool { return a.onboardingActive.Get() }, func() {
			a.onboardingOverlay()
		})

		// Layer 4: Modal Confirm/Info/Library/Lyrics/NP-Actions Dialogs & Snackbar Toast
		a.castOverlay()
		a.modalDialogsOverlay()
		a.whatsNewOverlay()
	})

	a.bindInAppShortcuts()
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.updates.page.Peek() >= 0 {
			a.closeWhatsNew()
			return
		}
		if a.shortcutRecording.Peek() != "" {
			a.shortcutRecording.Set("")
			return
		}
		if a.playlistsMenuOp.Peek() {
			a.playlistsMenuOp.Set(false)
			return
		}
		if a.closeCastDialog() {
			return
		}
		if a.titleMenuOpen.Peek() {
			a.titleMenuOpen.Set(false)
			return
		}
		if a.lyricsSourceOpen.Peek() {
			a.lyricsSourceOpen.Set(false)
			return
		}
		if a.lyricsSettingsOp.Peek() {
			a.lyricsSettingsOp.Set(false)
			return
		}
		if a.confirmOpen.Peek() {
			a.confirmOpen.Set(false)
			return
		}
		if a.promptOpen.Peek() {
			a.promptOpen.Set(false)
			return
		}
		if a.infoOpen.Peek() {
			a.infoOpen.Set(false)
			return
		}
		if a.artistEditOpen.Peek() {
			a.artistEditOpen.Set(false)
			return
		}
		if a.artistLinkOpen.Peek() {
			a.artistLinkOpen.Set(false)
			return
		}
		if a.roamDislikeOpen.Peek() {
			a.roamDislikeOpen.Set(false)
			return
		}
		if a.artViewerOpen.Peek() {
			a.artViewerOpen.Set(false)
			return
		}
		if a.lyricsSearchOpen.Peek() {
			a.lyricsSearchOpen.Set(false)
			return
		}
		if a.musicFilterOpen.Peek() {
			a.musicFilterOpen.Set(false)
			return
		}
		if a.addLibOpen.Peek() {
			a.addLibOpen.Set(false)
			return
		}
		if a.editRemoteOpen.Peek() {
			a.editRemoteOpen.Set(false)
			return
		}
		if a.syncOverlayOpen.Peek() && a.syncDone.Peek() {
			a.syncOverlayOpen.Set(false)
			return
		}
		if a.npActionsEditorOp.Peek() {
			a.npActionsEditorOp.Set(false)
			return
		}
		if a.route.Peek() == RouteSettings && a.settingsQuery.Peek() != "" {
			a.settingsQuery.Set("")
			return
		}
		if a.onboardingActive.Peek() && a.onboardingRestart {
			a.onboardingActive.Set(false)
			return
		}
		if a.npLogoEgg.Peek() {
			a.npLogoEgg.Set(false)
			return
		}
		if a.npTheater.Peek() {
			a.npTheater.Set(false)
			return
		}
		if a.roamActive.Peek() {
			a.roamActive.Set(false)
			return
		}
		if a.npFullscreen.Peek() || a.route.Peek() == RouteNowPlaying {
			a.npFullscreen.Set(false)
			if a.route.Peek() == RouteNowPlaying {
				a.route.Set(RouteYourMix)
			}
		}
	})
}

func (a *App) titleBar(minimal bool) {
	bar := ui.Current().TitleBar()
	ui.Row().Style(s.Dynamic(func() s.Attr {
		tb := bar.Get()
		rightPad := max(tb.Right, 4)
		leftPad := max(tb.Left, 4)
		barH := max(tb.Height, titleBarHeight)
		return s.Of(
			s.Width(s.Fill), s.Height(barH),
			s.Padding(0, rightPad, 0, leftPad),
			s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Background(s.Transparent), s.NoShrink(true),
		)
	})).DragWindow().Children(func() {
		// Left group: Back (40x28) + Brand Logo (22x22) + App Name + Version + Inline Busy
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Height(28)).Children(func() {
			if !minimal {
				backBtn := ui.ButtonBase().Label("返回").Tooltip("返回").OnClick(a.NavigateBack).Style(s.Dynamic(func() s.Attr {
					pal := a.activePalette()
					enabled := a.canGoBack.Get() ||
						a.route.Get() == RouteSettings ||
						a.roamActive.Get() ||
						a.detailAlbumKey.Get() != "" ||
						a.detailArtistName.Get() != "" ||
						a.detailPlaylist.Get() != ""
					backFg := pal.OnSurface
					op := float32(1.0)
					if !enabled {
						op = 0.40
					}
					return s.Of(
						s.Width(40), s.Height(28), s.Radius(6), s.Cursor(s.CursorPointer),
						s.Align(s.Center), s.Justify(s.Center), s.Opacity(op),
						s.Background(s.Transparent), s.TextColor(backFg),
						s.Hover(s.Background(pal.Hover)),
						ui.Animate(trTitlebarBtn),
					)
				}))
				backBtn.Children(func() {
					ui.Icon(iconBack).Style(s.Width(18), s.Height(18))
				})

				logoBtn := ui.ButtonBase().Label("Carminium 标志").Tooltip("圆饼可视化").OnClick(func() {
					a.npLogoEgg.Set(!a.npLogoEgg.Peek())
				}).Style(
					s.Size(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center),
					s.Cursor(s.CursorPointer), s.Background(s.Transparent),
					ui.Animate(trTitlebarBtn),
				)
				logoBtn.Children(func() {
					carminiumLogo(22)
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 0, 4)).Children(func() {
					ui.Text(func() string {
						if a.appDisplayName.Get() == "zh" {
							return "茜草音乐"
						}
						return "Project Carminium"
					}).Style(s.Dynamic(func() s.Attr {
						pal := a.activePalette()
						return s.Of(s.Font("Google Sans Flex"), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface), s.NoWrap(true), ui.Animate(trThemeSurface))
					}))
					ui.Text(Version).Style(s.Dynamic(func() s.Attr {
						pal := a.activePalette()
						return s.Of(s.Font("Google Sans Flex"), s.FontSize(11), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true), ui.Animate(trThemeSurface))
					}))
				})

				// Inline unboxed spinning M3E busy indicator (matching style.css:9016-9044)
				ui.Show(a.busy.Get, func() {
					ui.Dynamic(func() {
						pal := a.activePalette()
						ui.Row().Style(
							s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 0, 8),
							ui.Animate(trThemeSurface),
							s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
						).Children(func() {
							ui.Box().Style(s.Size(18)).Draw(func(p *ui.Painter, r ui.Rect) {
								if !p.ReduceMotion() {
									p.AnimationFrame()
								}
								sec := float64(p.Now().UnixNano()) / 1e9
								baseAng := math.Mod(sec*2*math.Pi/1.4, 2*math.Pi)
								cx, cy := r.X+r.W/2, r.Y+r.H/2
								rad := min(r.W, r.H)/2 - 2
								var arc ui.Path
								for i := 0; i <= 18; i++ {
									ang := baseAng + float64(i)/18.0*math.Pi*1.45
									px := cx + float32(math.Cos(ang))*rad
									py := cy + float32(math.Sin(ang))*rad
									if i == 0 {
										arc.MoveTo(px, py)
									} else {
										arc.LineTo(px, py)
									}
								}
								p.StrokePath(&arc, 2.2, pal.Primary)
							})
						})
					})
				})
			}
		})

		ui.Spacer()

		// Right group: Overflow menu (more_vert, 40x28) with exact 4 .mdx items
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Height(28)).Children(func() {
			menuBtn := ui.ButtonBase().Label("菜单").Tooltip("菜单").OnClick(func() {
				a.titleMenuOpen.Set(!a.titleMenuOpen.Peek())
			}).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				return s.Of(
					s.Width(40), s.Height(28), s.Radius(6), s.Cursor(s.CursorPointer),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(pal.OnSurface),
					s.Hover(s.Background(pal.Hover)),
					ui.Animate(trTitlebarBtn),
				)
			}))
			menuBtn.Children(func() {
				ui.Icon(iconMoreVert).Style(s.Width(18), s.Height(18))
			})
			ui.PopoverBase(menuBtn, a.titleMenuOpen, func(panel ui.Element) {
				pal := a.palLight.Peek()
				if a.uiCtx != nil && a.uiCtx.Theme().Dark {
					pal = a.palDark.Peek()
				}
				panel.Style(
					s.Width(212), s.Padding(8), s.Gap(2),
					s.Radius(24), s.Background(pal.SurfaceContainer.Alpha(0.94)),
					s.BorderWidth(1), s.BorderColor(pal.OutlineVariant.Alpha(0.45)),
					s.Shadow(m3MenuShadow),
					motionPopoverStyle,
				)
				type menuEntry struct {
					icon    *ui.SVG
					label   string
					checked bool
					action  func()
				}
				entries := []menuEntry{
					{
						icon: iconLyrics, label: "桌面歌词", checked: a.desktopLyrics.Get(),
						action: func() {
							next := !a.desktopLyrics.Peek()
							a.desktopLyrics.Set(next)
							a.settings.DesktopLyrics = next
							a.saveSettings()
							a.syncDesktopLyricsWindow()
							a.showToast(map[bool]string{true: "桌面歌词已开启", false: "桌面歌词已关闭"}[next])
						},
					},
					{
						icon: iconPiP, label: "迷你浮窗", checked: func() bool { _ = a.visualRev.Get(); return a.floatingWin != nil }(),
						action: func() {
							a.toggleFloatingWindow()
						},
					},
					{
						icon: iconSettings, label: "设置",
						action: func() {
							a.roamActive.Set(false)
							a.Navigate(RouteSettings)
						},
					},
					{
						icon: iconRadioChecked, label: "圆饼可视化", checked: a.npLogoEgg.Get(),
						action: func() { a.npLogoEgg.Set(!a.npLogoEgg.Peek()) },
					},
				}
				n := len(entries)
				for i, entry := range entries {
					entry := entry
					row := ui.ButtonBase().Label(entry.label).OnClick(func() {
						a.titleMenuOpen.Set(false)
						entry.action()
					}).Style(
						s.Width(s.Fill), s.Height(40), s.Padding(0, 12), s.Gap(10), s.Cursor(s.CursorPointer),
						segRadius(i, n), s.Align(s.Center), s.Justify(s.SpaceBetween),
						s.Background(pal.SurfaceContainerLowest.Alpha(0.90)), s.TextColor(pal.OnSurface),
						s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)),
						ui.Animate(trSegRowMorph),
					)
					row.Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Grow(1)).Children(func() {
							ui.Icon(entry.icon).Style(s.Width(18), s.Height(18), s.TextColor(pal.OnSurfaceVariant))
							ui.Text(entry.label).Style(s.Font("Google Sans Flex"), s.FontSize(13.5), s.FontWeight(s.Medium))
						})
						if entry.checked {
							ui.Icon(iconCheck).Style(s.Width(16), s.Height(16), s.TextColor(pal.Primary))
						}
					})
				}
			}, ui.Placement{Side: ui.SideBottom, Offset: 4})
		})
	})
}

// sidebar renders Project Carminium's exact 96px rail / 248px drawer (80/232px island + 16px margins)
// with the right-edge resize/toggle grip handle (.nav-drawer-handle).
func (a *App) sidebar() {
	ui.Row().Style(s.Height(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(0)).Children(func() {
		ui.Column().Style(s.Dynamic(func() s.Attr {
			pal := a.activePalette()
			acrylic := a.acrylicOn.Get()
			wide := a.navWide.Get()
			width := navRailWidth
			padH := float32(0)
			if wide {
				width = navDrawerWidth
				padH = 12
			}
			return s.Of(
				s.Width(width), s.Height(s.Fill), s.NoShrink(true),
				s.Margin(4, 0, 8, 8), s.Padding(16, padH, 16, padH), s.Gap(8),
				s.Radius(shapeLarge), s.Background(pal.navSurfaceBg(acrylic)),
				s.Align(s.Center), s.Overflow(s.Clip),
				ui.Animate(&ui.Transition{Animation: animSpatialDefault, Colors: true, Width: true}),
			)
		})).Children(func() {
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Background(s.Transparent)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					for _, item := range navEntries {
						item := item
						a.navItem(item)
					}
					ui.Show(func() bool { return a.navPlaylistsMode.Get() != "menu" }, func() {
						ui.Dynamic(func() { a.sidebarPlaylistRows(a.navWide.Get(), false) })
					})
				})
			})
		})

		// Right-edge .nav-drawer-handle (8px wide hit strip with 4×64px hover grip pill to toggle rail <-> drawer)
		handleHover := ui.NewSignal(false)
		handle := ui.ButtonBase().Label("展开或收起导航栏").Tooltip("点击切换导航栏宽度").OnClick(func() {
			a.navWide.Set(!a.navWide.Peek())
		}).OnHover(func(h bool) {
			handleHover.Set(h)
		}).Style(
			s.Width(8), s.Height(s.Fill), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer), s.Background(s.Transparent),
		)
		handle.Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				op := float32(0)
				if handleHover.Get() {
					op = 0.65
				}
				return s.Of(
					s.Width(4), s.Height(64), s.Radius(2),
					s.Background(pal.Outline), s.Opacity(op),
					ui.Animate(trControlFast),
				)
			}))
		})
	})
}

func (a *App) navItem(item navEntry) {
	isActive := func() bool {
		if item.route == RouteRoam {
			return a.roamActive.Get()
		}
		return !a.roamActive.Get() && a.route.Get() == item.route && (item.route != RoutePlaylists || a.detailPlaylist.Get() == "" || a.navPlaylistsMode.Get() == "menu")
	}
	btn := ui.ButtonBase().Label(item.label).OnClick(func() {
		if item.route == RoutePlaylists {
			if a.navPlaylistsMode.Peek() == "menu" {
				a.playlistsMenuOp.Set(!a.playlistsMenuOp.Peek())
				return
			}
			a.detailPlaylist.Set("")
		}
		a.onNavClick(item.route)
	}).Style(s.Dynamic(func() s.Attr {
		wide := a.navWide.Get()
		if wide {
			return s.Of(
				s.Width(s.Fill), s.Height(48), s.Padding(2, 4), s.Gap(12), s.Cursor(s.CursorPointer),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start),
				s.Background(s.Transparent),
			)
		}
		return s.Of(
			s.Width(s.Fill), s.Height(64), s.Padding(4, 0), s.Cursor(s.CursorPointer),
			s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
			s.Background(s.Transparent),
		)
	}))
	btn.Children(func() {
		// Capsule indicator (56x32 pill) — only the capsule tints on hover and morphs to 8px + 0.90 scale on press!
		ui.Row().Style(s.Dynamic(func() s.Attr {
			pal := a.activePalette()
			active := isActive()
			pillBg := s.Transparent
			iconFg := pal.OnSurfaceVariant
			if active {
				pillBg = pal.SecondaryContainer
				iconFg = pal.OnSecondaryContainer
			}
			hoverBg := pal.Hover
			if active {
				hoverBg = pal.SecondaryContainer
			}
			return s.Of(
				s.Width(navIndicatorWidth), s.Height(navIndicatorHeight), s.NoShrink(true),
				s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
				s.Background(pillBg), s.TextColor(iconFg),
				s.GroupHover(s.Background(hoverBg)),
				s.GroupPressed(s.Scale(0.90), s.Radius(shapeSmall)),
				ui.Animate(trNavIndicator),
			)
		})).Children(func() {
			ui.Icon(item.icon).Style(s.Width(navIconSize), s.Height(navIconSize))
		})
		ui.Text(func() string {
			switch item.route {
			case RouteYourMix:
				return a.T("nav.discover")
			case RouteRoam:
				return a.T("nav.roam")
			case RouteMusic:
				return a.T("nav.music")
			case RouteAlbums:
				return a.T("nav.albums")
			case RouteArtists:
				return a.T("nav.artists")
			case RouteFolders:
				return a.T("nav.folders")
			case RouteHistory:
				return a.T("nav.history")
			case RouteLiked:
				return a.T("nav.liked")
			case RoutePlaylists:
				return a.T("nav.playlists")
			default:
				return item.label
			}
		}).Style(s.Dynamic(func() s.Attr {
			pal := a.activePalette()
			active := isActive()
			wide := a.navWide.Get()
			fg := pal.OnSurfaceVariant
			if active {
				fg = pal.OnSurface
			}
			fs := float32(12)
			if wide {
				fs = 14
			}
			return s.Of(
				s.Font("Google Sans Flex"), s.FontSize(fs), s.FontWeight(s.Medium),
				s.TextColor(fg), s.NoWrap(true), ui.Animate(trControlFast),
			)
		}))
	})
	if item.route == RoutePlaylists {
		ui.PopoverBase(btn, a.playlistsMenuOp, func(panel ui.Element) {
			panel.Style(s.Width(254), s.MaxHeight(368), s.Padding(8), s.Radius(24), s.Dynamic(func() s.Attr { return s.Background(a.activePalette().SurfaceContainerHigh) }), s.Shadow(m3MenuShadow), motionPopoverStyle)
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(352)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Dynamic(func() {
						m3PillButtonPal(a.T("page.playlists"), iconPlaylist, buttonText, a.activePalette(), func() { a.openSidebarPlaylist("") })
					})
					ui.Dynamic(func() { a.sidebarPlaylistRows(true, true) })
				})
			})
		}, ui.Placement{Side: ui.SideRight, Offset: 8})
	}
}

func (a *App) onNavClick(route Route) {
	if route == RouteRoam {
		if a.roamActive.Peek() {
			// Clicking Roam again exits Roam view without stopping playback
			a.roamActive.Set(false)
			return
		}
		a.startRoam()
		return
	}
	a.roamActive.Set(false)
	a.Navigate(route)
}

func (a *App) startRoam() {
	tracks := a.tracks.Peek()
	if len(tracks) == 0 {
		a.showToast("媒体库暂无曲目，请先添加本地文件夹")
		a.Navigate(RouteFolders)
		return
	}
	// Filter out songs, artists, albums, and genres disliked in Roam mode (roam_dislikes table).
	splitMulti := func(raw string) []string {
		var out []string
		for _, p := range strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == ';' || r == '/' || r == '|' || r == '、' || r == '，' || r == '；'
		}) {
			if s := strings.ToLower(strings.TrimSpace(p)); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	if a.lib != nil {
		if dis, err := a.lib.ListRoamDislikes(context.Background()); err == nil && len(dis) > 0 {
			disSong, disArt, disAlb, disGenre := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
			for _, d := range dis {
				nm := strings.ToLower(strings.TrimSpace(d.Name))
				switch d.Kind {
				case "artist":
					disArt[nm] = true
				case "album":
					disAlb[nm] = true
				case "genre":
					disGenre[nm] = true
				default:
					disSong[nm] = true
					disSong[d.Name] = true
				}
			}
			filtered := make([]Track, 0, len(tracks))
			for _, t := range tracks {
				if disSong[t.ID] || disSong[strings.ToLower(strings.TrimSpace(t.TitleOrPath()))] {
					continue
				}
				if disAlb[strings.ToLower(strings.TrimSpace(t.Album))] {
					continue
				}
				blocked := false
				for _, ar := range splitMulti(t.Artist) {
					if disArt[ar] {
						blocked = true
						break
					}
				}
				if !blocked {
					for _, g := range splitMulti(t.Genre) {
						if disGenre[g] {
							blocked = true
							break
						}
					}
				}
				if !blocked {
					filtered = append(filtered, t)
				}
			}
			if len(filtered) > 0 {
				tracks = filtered
			}
		}
	}
	// Smart seeding: when a track is selected, place same-artist / same-genre tracks first.
	if seed := a.currentTrackPeek(); seed.ID != "" {
		seedArts := map[string]bool{}
		for _, ar := range splitMulti(seed.Artist) {
			seedArts[ar] = true
		}
		seedGenres := map[string]bool{}
		for _, g := range splitMulti(seed.Genre) {
			seedGenres[g] = true
		}
		var similar, rest []Track
		for _, t := range tracks {
			if t.ID == seed.ID {
				continue
			}
			matched := false
			for _, ar := range splitMulti(t.Artist) {
				if seedArts[ar] {
					matched = true
					break
				}
			}
			if !matched {
				for _, g := range splitMulti(t.Genre) {
					if seedGenres[g] {
						matched = true
						break
					}
				}
			}
			if matched {
				similar = append(similar, t)
			} else {
				rest = append(rest, t)
			}
		}
		if len(similar) > 0 {
			tracks = append(similar, rest...)
		}
	}
	if a.repeatMode.Peek() == "one" {
		a.repeatMode.Set("off")
		if a.pl != nil {
			a.pl.SetRepeat(player.RepeatOff)
		}
	}
	// If not currently playing, start a shuffled roam session
	if !a.playing.Peek() || a.selected.Peek() == "" {
		if a.pl != nil {
			a.pl.SetShuffle(true)
			a.shuffle.Set(true)
		}
		a.playTrackList(tracks, 0)
	}
	a.npFullscreen.Set(false)
	a.roamActive.Set(true)
}

func (a *App) setThemeMode(mode string) {
	switch mode {
	case "light", "dark", "system":
	default:
		mode = "system"
	}
	a.settings.Theme = mode
	a.themeMode.Set(mode)
	a.refreshMonetPalette()
	a.saveSettings()
}

func (a *App) setColorScheme(scheme string) {
	a.settings.ColorScheme = normalizedScheme(scheme)
	a.colorScheme.Set(a.settings.ColorScheme)
	a.refreshMonetPalette()
	a.saveSettings()
}

func (a *App) setColorSpec(spec string) {
	if spec != string(ColorSpec2025) {
		spec = string(ColorSpec2021)
	}
	a.settings.ColorSpec = spec
	a.colorSpec.Set(spec)
	a.refreshMonetPalette()
	a.saveSettings()
}

func (a *App) setMonetSource(src string) {
	a.settings.MonetSource = src
	a.monetSource.Set(src)
	a.refreshMonetPalette()
	a.saveSettings()
}

func (a *App) trackArtwork(track Track, maxSide int) *ui.Bitmap {
	if !track.HasCover || a.artwork == nil || a.lib == nil {
		return nil
	}
	bitmap, _ := loadArtwork(context.Background(), a.lib, track.ID, a.artwork, a.coverCacheDir(), maxSide)
	return bitmap
}

func (a *App) artworkSeed(track Track) s.Color {
	fallback := s.Hex(artworkFallbackHex)
	switch MonetSource(a.settings.MonetSource) {
	case MonetSourceFixed:
		return fallback
	case MonetSourceSystemWallpaper:
		if data, err := desktop.ReadSystemWallpaper(); err == nil && len(data) > 0 {
			return seedArtwork(data)
		}
		return fallback
	}
	if !track.HasCover || a.artwork == nil || a.lib == nil {
		return fallback
	}
	a.artwork.mu.Lock()
	if cached, ok := a.artwork.seeds[track.ID]; ok {
		a.artwork.mu.Unlock()
		return cached
	}
	a.artwork.mu.Unlock()

	data, err := a.lib.ReadCover(context.Background(), track.ID, a.artwork.cache, a.coverCacheDir())
	if err != nil {
		return fallback
	}
	seed := seedArtwork(data)
	a.artwork.mu.Lock()
	if len(a.artwork.seeds) >= artworkMaxSeeds {
		for id := range a.artwork.seeds {
			delete(a.artwork.seeds, id)
			break
		}
	}
	a.artwork.seeds[track.ID] = seed
	a.artwork.mu.Unlock()
	return seed
}

// pageHost mounts each scrollable route in a ui.Show with M3E spring Enter/Exit
// transitions so switching routes animates out the previous page (150ms upward)
// and springs in the new page (500ms rise + scale + fade) natively on the GPU.
func (a *App) pageHost() {
	pageWrap := func(fn func(visualPalette)) {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			ui.Dynamic(func() {
				fn(a.activePalette())
			})
		})
	}

	ui.Show(func() bool {
		r := a.route.Get()
		return r == RouteYourMix || r == RouteNowPlaying || r == ""
	}, func() { pageWrap(a.homePage) })
	ui.Show(func() bool { return a.route.Get() == RouteRoam }, func() { pageWrap(a.roamPage) })
	ui.Show(func() bool { return a.route.Get() == RouteMusic }, func() { pageWrap(a.musicPage) })
	ui.Show(func() bool { return a.route.Get() == RouteAlbums }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			a.albumsPageHost()
		})
	})
	ui.Show(func() bool { return a.route.Get() == RouteArtists }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			a.artistsPageHost()
		})
	})
	ui.Show(func() bool { return a.route.Get() == RouteFolders }, func() { pageWrap(a.foldersPage) })
	ui.Show(func() bool { return a.route.Get() == RouteHistory }, func() { pageWrap(a.historyPage) })
	ui.Show(func() bool { return a.route.Get() == RouteLiked }, func() { pageWrap(a.likedPage) })
	ui.Show(func() bool { return a.route.Get() == RoutePlaylists }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			a.playlistsPageHost()
		})
	})
	ui.Show(func() bool { return a.route.Get() == RouteSearch }, func() { pageWrap(a.searchPage) })
	ui.Show(func() bool { return a.route.Get() == RouteYearly }, func() { pageWrap(a.yearlyReportPage) })
	ui.Show(func() bool { return a.route.Get() == RouteAbout }, func() { pageWrap(a.aboutPage) })
}

func (a *App) currentTrack() Track {
	return a.withMediaLyrics(a.selectedTrack(a.selected.Get(), a.tracks.Get(), a.externalTracks.Get()), true)
}

func (t Track) TitleOrPath() string {
	if strings.TrimSpace(t.Title) != "" {
		return t.Title
	}
	return t.Path
}

func (a *App) selectTrack(t Track) {
	a.playTrackList(a.tracks.Peek(), findTrackIndex(a.tracks.Peek(), t.ID))
}

func findTrackIndex(items []Track, id string) int {
	for i, it := range items {
		if it.ID == id {
			return i
		}
	}
	return 0
}

func (a *App) playTrackList(items []Track, index int) {
	if len(items) == 0 {
		return
	}
	if index < 0 || index >= len(items) {
		index = 0
	}
	t := items[index]
	a.selected.Set(t.ID)
	a.liked.Set(t.Liked)
	a.durationSeconds.Set(float64(t.DurationMS) / 1000)
	a.position.Set(0)
	a.positionSeconds.Set(0)
	queue := make([]player.Track, len(items))
	for i := range items {
		queue[i] = items[i].playerTrack()
	}
	if a.pl != nil {
		a.pl.PlayTracksAt(queue, index)
	} else {
		a.playing.Set(true)
	}
	a.status.Set("正在播放：" + t.TitleOrPath())
}

func (t Track) playerTrack() player.Track {
	return player.Track{ID: t.ID, Source: t.Source, Path: t.Path, Title: t.TitleOrPath(), Artist: t.Artist,
		Album: t.Album, AlbumArtist: t.AlbumArtist, TrackNumber: t.TrackNum, DiscNumber: t.DiscNum, DurationMS: t.DurationMS}
}

func filterLiked(items []Track) []Track {
	out := make([]Track, 0, len(items))
	for _, t := range items {
		if t.Liked {
			out = append(out, t)
		}
	}
	return out
}

func formatDuration(ms int64) string {
	if ms <= 0 {
		return "0:00"
	}
	sec := ms / 1000
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// Scrubbing and waveform painting keep their high-resolution clock. Text
// shaping only needs the displayed seconds, not every audio callback.
func (a *App) clockLabels() (func() string, func() string) {
	elapsed := ui.NewMemo(func() int64 { return int64(a.position.Get() / time.Second) })
	remaining := ui.NewMemo(func() int64 {
		return max(0, int64(a.durationSeconds.Get()*1000)-a.position.Get().Milliseconds()) / 1000
	})
	return func() string { return formatDuration(elapsed.Get() * 1000) }, func() string { return "-" + formatDuration(remaining.Get()*1000) }
}

func routeTitle(route Route) string {
	for _, item := range navEntries {
		if item.route == route {
			return item.label
		}
	}
	switch route {
	case RouteSettings:
		return "设置"
	case RouteAbout:
		return "关于"
	case RouteYearly:
		return "年度回顾"
	}
	return "Project Carminium"
}
