package app

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	lyricspkg "carminium-mygo/internal/lyrics"
)

// playerBar renders Project Carminium's floating bottom mini-player with
// .mini-slide-up / .mini-slide-down enter/exit animations, live mini-lyrics
// overlay (hover to reveal transport controls), and customizable secondary bar.
func (a *App) playerBar() {
	centerHover := ui.NewSignal(false)
	ui.Column().Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		acrylic := a.acrylicOn.Get()
		return s.Of(
			s.Width(s.Fill), s.Height(miniPlayerHeight), s.NoShrink(true),
			s.Margin(0, 8, 8, 8), s.Padding(0), s.Gap(0),
			s.Radius(shapeLarge), s.Background(pal.miniPlayerBg(acrylic)),
			s.Overflow(s.Clip),
			motionMiniPlayerStyle,
		)
	})).Children(func() {
		// Top progress row: curTime — animated wavy progress bar — -remainingTime
		ui.Row().Style(
			s.Width(s.Fill), s.Height(30), s.Padding(6, 18, 0, 18), s.Gap(10), s.Align(s.Center),
		).Children(func() {
			elapsed, remaining := a.clockLabels()
			ui.Text(elapsed).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				return s.Of(s.Font("Google Sans Flex"), s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.MinWidth(34), s.NoWrap(true))
			}))

			ui.Dynamic(func() {
				pal := a.activePalette()
				m3WaveProgress(
					a.positionSeconds,
					a.durationSeconds,
					a.playing,
					a.waveProgress.Get,
					16,
					pal,
					func(sec float64) { a.Seek(time.Duration(sec * float64(time.Second))) },
				)
			})

			ui.Text(remaining).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				return s.Of(s.Font("Google Sans Flex"), s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.MinWidth(38), s.NoWrap(true))
			}))
		})

		// Main row: Left non-clickable info | Center lyrics / transport | Right secondary controls + expand
		ui.Row().Style(
			s.Grow(1), s.Width(s.Fill), s.Padding(0, 16, 0, 16), s.Gap(16), s.Align(s.Center),
		).Children(func() {
			// Left: 48x48 rounded-square cover + title + artist (non-clickable in original; expand uses chevron)
			ui.Row().Style(
				s.Grow(1), s.MinWidth(0), s.Height(54), s.Padding(0, 4), s.Gap(12),
				s.Align(s.Center), s.Justify(s.Start),
			).Children(func() {
				ui.Dynamic(func() {
					pal := a.activePalette()
					t := a.currentTrack()
					bm := a.trackArtwork(t, 96)
					artworkElementRounded(bm, 48, 12, pal.SurfaceContainerHighest, pal.Primary)
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(func() string {
						return a.currentTrack().TitleOrPath()
					}).Style(s.Dynamic(func() s.Attr {
						pal := a.activePalette()
						return s.Of(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface), s.NoWrap(true))
					}))
					ui.Text(func() string {
						artist := a.currentTrack().Artist
						if artist == "" {
							return "—"
						}
						return artist
					}).Style(s.Dynamic(func() s.Attr {
						pal := a.activePalette()
						return s.Of(s.Font("Google Sans Flex"), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
					}))
				})
			})

			// Center: Live Mini-Player Lyrics (when mini_player_lyrics=true & active line exists)
			// crossfading to Prev / Play-Pause / Next transport buttons on hover
			ui.ZStack().OnHover(func(h bool) {
				centerHover.Set(h)
			}).Style(
				s.MinWidth(220), s.MaxWidth(480), s.Height(48), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				// Only a changed line remounts the animated text, not each time tick.
				lines := ui.NewMemoFunc(func() []lyricspkg.Line {
					if !a.miniLyrics.Get() {
						return nil
					}
					return a.activeLyricLines(a.currentTrack())
				}, nil)
				text := ui.NewMemo(func() string {
					ls := lines.Get()
					if len(ls) == 0 || centerHover.Get() {
						return ""
					}
					idx := lyricspkg.Index(ls, a.position.Get()+time.Duration(a.lyricsOffsetMS.Get())*time.Millisecond)
					if idx < 0 || idx >= len(ls) {
						return ""
					}
					return ls[idx].Text
				})
				showLrc := func() bool { return strings.TrimSpace(text.Get()) != "" }
				ui.Show(func() bool { return !showLrc() }, func() {
					ui.Row().Style(
						s.Gap(6), s.Align(s.Center), s.Justify(s.Center),
						ui.Animate(trControlFast),
						s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
					).Children(func() {
						a.reactiveIconButton(iconPrevious, 22, 40, "上一首", a.Previous)
						a.playPausePill(80, 46, 24, 14)
						a.reactiveIconButton(iconNext, 22, 40, "下一首", a.Next)
					})
				})
				ui.Show(showLrc, func() {
					ui.Dynamic(func() {
						pal := a.activePalette()
						lineText := text.Get()
						ui.Column().Style(
							s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 8),
							ui.Animate(trControlFast),
							s.Enter(s.Y(6), s.Opacity(0)), s.Exit(s.Y(-6), s.Opacity(0)),
						).Children(func() {
							ui.Text(lineText).Style(
								s.Font(a.resolvedLyricsFont(lineText)), s.FontSize(15), s.FontWeight(s.Bold),
								s.TextColor(pal.Primary), s.NoWrap(true),
							)
						})
					})
				})
			})

			// Right: Persistent customizable secondary controls + expand chevron (hidden on Settings)
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center), s.Justify(s.End)).Children(func() {
				a.secondaryControlsBar(true)
				ui.Show(func() bool {
					actions := a.npSecondaryActions.Get()
					return len(actions) > 0 && !slices.Contains(actions, "cast")
				}, func() {
					ui.Dynamic(func() {
						pal := a.activePalette()
						bg, fg := pal.SurfaceContainerHigh, pal.OnSurface
						if a.casting() {
							bg, fg = pal.SecondaryContainer, pal.OnSecondaryContainer
						}
						m3IconButtonStyled(iconCast, 19, 40, a.T("np.cast"), bg, fg, pal.SurfaceContainerHighest, a.openCast)
					})
				})
				ui.Show(func() bool { return a.route.Get() != RouteSettings }, func() {
					a.reactiveIconButton(iconUp, 20, 40, "展开正在播放面板", func() {
						if a.npDefaultView.Peek() == "fullscreen" {
							a.npFullscreen.Set(true)
						} else {
							a.npPaneOpen.Set(true)
						}
					})
				})
			})
		})
	})
}

func (a *App) reactiveIconButton(icon *ui.SVG, iconSize, boxSize float32, label string, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		return s.Of(
			s.Width(boxSize), s.Height(boxSize), s.Padding(0), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center), s.Radius(boxSize/2), s.Cursor(s.CursorPointer),
			s.Background(pal.SurfaceContainerHigh), s.TextColor(pal.OnSurface),
			s.Hover(s.Background(pal.SurfaceContainerHighest)),
			s.Pressed(s.Scale(0.97)),
			ui.Animate(trControlFast),
		)
	}))
	btn.Children(func() {
		ui.Icon(icon).Style(s.Width(iconSize), s.Height(iconSize))
	})
	return btn
}

// playPausePill is persistent across playing/paused toggles so its corner radius
// smoothly springs between full pill (h/2) and expressive squircle (14px mini / 16px NP).
func (a *App) playPausePill(w, h, iconSz, playRad float32) ui.Element {
	btn := ui.ButtonBase().Label("播放或暂停").OnClick(a.PlayPause).Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		playing := a.playing.Get()
		rad := h / 2
		if playing {
			rad = playRad
		}
		return s.Of(
			s.Width(w), s.Height(h), s.Radius(rad), s.NoShrink(true), s.Cursor(s.CursorPointer),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(pal.Primary), s.TextColor(pal.OnPrimary),
			s.Hover(s.Background(pal.Primary.Mix(pal.OnPrimary, 0.10))),
			s.Pressed(s.Scale(0.97), s.Radius(shapeSmall)),
			ui.Animate(trPlayPill),
		)
	}))
	btn.Children(func() {
		ui.Icon(func() *ui.SVG {
			if a.playing.Get() {
				return iconPause
			}
			return iconPlay
		}).Style(s.Width(iconSz), s.Height(iconSz))
	})
	return btn
}

// secondaryControlsBar renders Project Carminium's customizable connected action bar
// (default shuffle/repeat/like/audio_mode/cast;
// inner radius 8px, outer 20/22px, morphs to full pill when active; active Like uses
// ErrorContainer / OnErrorContainer).
func (a *App) secondaryControlsBar(compact bool) {
	btnH := float32(44)
	btnMinW := float32(48)
	if compact {
		btnH = 40
		btnMinW = 44
	}

	ui.Dynamic(func() {
		actions := a.npSecondaryActions.Get()
		if len(actions) == 0 {
			actions = []string{"shuffle", "repeat", "like", "audio_mode", "cast"}
		}
		total := len(actions)

		segBtn := func(idx int, label string, minW float32, activeFn func() bool, iconFn func() *ui.SVG, textFn func() string, isHeart bool, onClick func()) {
			baseRad := s.Radius(shapeSmall)
			if total == 1 {
				baseRad = s.Radius(btnH / 2)
			} else if idx == 0 {
				baseRad = s.Radius(btnH/2, shapeSmall, shapeSmall, btnH/2)
			} else if idx == total-1 {
				baseRad = s.Radius(shapeSmall, btnH/2, btnH/2, shapeSmall)
			}
			b := ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				active := activeFn()
				bg := pal.SurfaceContainerHigh
				fg := pal.OnSurface
				rad := baseRad
				if active {
					bg = pal.SecondaryContainer
					fg = pal.OnSecondaryContainer
					rad = s.Radius(btnH / 2)
				}
				if isHeart && active {
					bg = pal.ErrorContainer
					fg = pal.OnErrorContainer
				}
				attrs := []s.Attr{
					s.MinWidth(minW), s.Height(btnH), s.Padding(0, 10), s.Cursor(s.CursorPointer),
					rad, s.Align(s.Center), s.Justify(s.Center),
					s.Background(bg), s.TextColor(fg),
					s.Hover(s.Background(bg.Mix(pal.OnSurface, 0.08))),
					ui.Animate(trButtonMorph),
				}
				if !compact {
					attrs = append(attrs, s.Grow(1))
				} else {
					attrs = append(attrs, s.NoShrink(true))
				}
				return s.Of(attrs...)
			}))
			b.Children(func() {
				if textFn != nil {
					ui.Text(textFn).Style(s.Font("Google Sans Flex"), s.FontSize(12.5), s.FontWeight(s.Semibold), s.NoWrap(true))
				} else if iconFn != nil {
					ui.Icon(iconFn).Style(s.Width(19), s.Height(19))
				}
			})
		}

		rowStyle := s.Of(s.Gap(2), s.Align(s.Center), s.NoShrink(true))
		if !compact {
			rowStyle = s.Of(s.Width(s.Fill), s.Gap(2), s.Align(s.Center))
		}
		ui.Row().Style(rowStyle).Children(func() {
			for idx, id := range actions {
				switch id {
				case "shuffle":
					segBtn(idx, "随机播放", btnMinW, a.shuffle.Get, func() *ui.SVG { return iconShuffle }, nil, false, a.ToggleShuffle)
				case "repeat":
					segBtn(idx, "循环模式", btnMinW, func() bool { return a.repeatMode.Get() != "off" }, func() *ui.SVG {
						if a.repeatMode.Get() == "one" {
							return iconRepeatOne
						}
						return iconRepeat
					}, nil, false, a.CycleRepeat)
				case "like":
					segBtn(idx, "收藏", btnMinW, a.liked.Get, func() *ui.SVG {
						if a.liked.Get() {
							return iconHeartFilled
						}
						return iconHeart
					}, nil, true, a.ToggleLiked)
				case "audio_mode":
					w := float32(56)
					if compact {
						w = 52
					}
					segBtn(idx, "音频输出模式 (Shared/Exclusive)", w, a.wasapiExclusive.Get, nil, func() string {
						if a.wasapiExclusive.Get() {
							return "excl"
						}
						return "shrd"
					}, false, func() {
						next := !a.wasapiExclusive.Peek()
						title := "切换到 WASAPI 独占模式"
						body := "独占模式会直接占用当前音频输出设备，确定切换吗？"
						if !next {
							title = "切回共享模式"
							body = "将音频输出切换回 Windows 共享模式，确定切换吗？"
						}
						a.openConfirm(title, body, "切换", "取消", func() {
							a.wasapiExclusive.Set(next)
							a.settings.WasapiExclusive = next
							a.saveSettings()
							a.applyAudioOutputSettings()
							a.showToast(map[bool]string{true: "已切换到 WASAPI 独占模式 (excl)", false: "已切回共享模式 (shrd)"}[next])
						})
					})
				case "cast":
					segBtn(idx, a.T("np.cast"), btnMinW, a.casting, func() *ui.SVG { return iconCast }, nil, false, a.openCast)
				case "audio_settings":
					segBtn(idx, "音效与均衡器", btnMinW, func() bool {
						return a.eqEnabled.Get() || a.spatial.Get() || a.vbe.Get()
					}, func() *ui.SVG { return iconGraphicEq }, nil, false, func() {
						a.settingsSection.Set("playback")
						a.Navigate(RouteSettings)
					})
				case "mute":
					segBtn(idx, "静音", btnMinW, a.muted.Get, func() *ui.SVG {
						if a.muted.Get() {
							return iconVolumeMute
						}
						return iconVolume
					}, nil, false, a.ToggleMute)
				case "seek_back_5":
					segBtn(idx, "后退 5 秒", btnMinW, func() bool { return false }, nil, func() string { return "-5s" }, false, func() {
						a.Seek(max(0, a.position.Peek()-5*time.Second))
					})
				case "seek_fwd_5":
					segBtn(idx, "前进 5 秒", btnMinW, func() bool { return false }, nil, func() string { return "+5s" }, false, func() {
						a.Seek(a.position.Peek() + 5*time.Second)
					})
				case "seek_back_30":
					segBtn(idx, "后退 30 秒", btnMinW, func() bool { return false }, nil, func() string { return "-30s" }, false, func() {
						a.Seek(max(0, a.position.Peek()-30*time.Second))
					})
				case "seek_fwd_30":
					segBtn(idx, "前进 30 秒", btnMinW, func() bool { return false }, nil, func() string { return "+30s" }, false, func() {
						a.Seek(a.position.Peek() + 30*time.Second)
					})
				case "floating":
					segBtn(idx, "浮窗", btnMinW, func() bool { _ = a.visualRev.Get(); return a.floatingWin != nil }, func() *ui.SVG { return iconPiP }, nil, false, a.toggleFloatingWindow)
				case "fullscreen":
					segBtn(idx, "全屏视图", btnMinW, a.npFullscreen.Get, func() *ui.SVG { return iconCropFree }, nil, false, func() {
						a.npFullscreen.Set(!a.npFullscreen.Peek())
					})
				}
			}
		})
	})
}

// nowPlayingPane renders the animated collapsible 340px right-side Now Playing panel.
func (a *App) nowPlayingPane() {
	splitMenuOpen := ui.NewSignal(false)
	ui.Column().Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		acrylic := a.acrylicOn.Get()
		paneBg := pal.SurfaceContainerLow
		if acrylic {
			paneBg = s.Transparent
		}
		return s.Of(
			s.Width(340), s.Height(s.Fill), s.NoShrink(true),
			s.Margin(4, 8, 8, 0), s.Padding(12, 16, 14, 16), s.Gap(10),
			s.Radius(shapeLarge), s.Background(paneBg), s.Overflow(s.Clip),
			motionNowPlayingPaneStyle,
		)
	})).Children(func() {
		a.npBackdrop(false)
		// Top bar: collapse chevron + split fullscreen button (with Theater dropdown)
		ui.Dynamic(func() {
			pal := a.activePalette()
			ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				m3IconButtonStyled(iconDown, 20, 40, "收起正在播放面板", pal.SecondaryContainer, pal.OnSecondaryContainer, pal.SurfaceContainerHigh, func() {
					a.npPaneOpen.Set(false)
				})
				m3SplitButtonPopover("全窗口视图", iconFullscreen, splitMenuOpen, pal, func() {
					splitMenuOpen.Set(false)
					a.npFullscreen.Set(true)
				}, func(panel ui.Element) {
					panel.Style(
						s.Padding(6), s.Radius(shapeLarge), s.Background(pal.SurfaceContainerHigh),
						s.Shadow(m3MenuShadow), motionPopoverStyle,
					)
					b := ui.ButtonBase().Label("全屏视图").OnClick(func() {
						splitMenuOpen.Set(false)
						a.npTheater.Set(true)
						a.npFullscreen.Set(true)
					}).Style(
						s.Height(40), s.Padding(0, 14), s.Gap(8), s.Radius(shapeMedium),
						s.Align(s.Center), s.Background(s.Transparent), s.TextColor(pal.OnSurface),
						s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.SurfaceContainerHighest)),
					)
					b.Children(func() {
						ui.Icon(iconCropFree).Style(s.Width(18), s.Height(18))
						ui.Text("全屏视图").Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.NoWrap(true))
					})
				})
			})
		})

		// Persistent animated pivot tabs: 音乐信息 / 播放队列 / 歌词
		a.npPivotTabs(true)

		// #np-mini-info pill bar when on Queue or Lyrics tab in Side Pane (matching index.html:206-215)
		ui.Show(func() bool {
			tb := a.npTab.Get()
			return tb == "queue" || tb == "lyrics"
		}, func() {
			ui.Dynamic(func() {
				pal := a.activePalette()
				t := a.currentTrack()
				bm := a.trackArtwork(t, 96)
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(6, 12, 6, 6), s.Gap(10), s.Radius(30),
					s.Align(s.Center), s.Background(pal.SurfaceContainerHigh),
					ui.Animate(trControlFast),
					s.Enter(s.Y(-6), s.Opacity(0)), s.Exit(s.Y(-6), s.Opacity(0)),
				).Children(func() {
					artworkElementRounded(bm, 44, 22, pal.SurfaceContainerHighest, pal.Primary)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
						ui.Text(t.TitleOrPath()).Style(s.Font("Google Sans Flex"), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface), s.NoWrap(true))
						artist := t.Artist
						if artist == "" {
							artist = "—"
						}
						ui.Text(artist).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
					})
				})
			})
		})

		// Active tab body with animated transitions
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
			ui.Show(func() bool {
				tb := a.npTab.Get()
				return tb != "queue" && tb != "lyrics"
			}, func() {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), motionNPContentStyle).Children(func() {
					ui.Dynamic(func() {
						pal := a.activePalette()
						t := a.currentTrack()
						size := max(96, min(292, ui.Current().Size().Get().Height-490))
						a.npInfoPanel(t, a.trackArtwork(t, 480), size, pal, false)
					})
				})
			})
			ui.Show(func() bool { return a.npTab.Get() == "queue" }, func() {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), motionNPContentStyle).Children(func() {
					ui.Dynamic(func() { a.npQueueView(a.activePalette()) })
				})
			})
			ui.Show(func() bool { return a.npTab.Get() == "lyrics" }, func() {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), motionNPContentStyle).Children(func() {
					ui.Dynamic(func() { a.npLyricsView(a.activePalette(), false) })
				})
			})
		})

		// Persistent transport controls + secondary controls + volume
		a.npTransportCluster(false, false)
	})
}

func (a *App) nowPlayingFullscreenOverlay() {
	splitMenuOpen := ui.NewSignal(false)
	viewport := ui.Current().Size()
	layout := func() npDimensions {
		return playbackDimensions(viewport.Get(), a.npMode.Get(), a.npLayout.Get() == "fill")
	}
	ui.ZStack().Style(
		s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		motionFullscreenStyle,
	).Children(func() {
		a.npBackdrop(true)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return !a.npTheater.Get() }, func() {
				a.titleBar(true)
			})

			ui.Column().Style(s.Dynamic(func() s.Attr {
				return s.Of(s.Grow(1), s.Width(s.Fill), s.Padding(8, layout().inset, 18), s.Gap(12), s.Align(s.Center))
			})).Children(func() {
				ui.Row().Style(s.Dynamic(func() s.Attr {
					return s.Of(s.Width(s.Fill), s.MaxWidth(layout().top), s.Height(44), s.Align(s.Center), s.Justify(s.SpaceBetween))
				})).Children(func() {
					ui.Dynamic(func() {
						pal := a.activePalette()
						m3IconButtonStyled(iconDown, 20, 40, "退出全窗口视图", pal.SecondaryContainer, pal.OnSecondaryContainer, pal.SurfaceContainerHigh, func() {
							a.npTheater.Set(false)
							a.npFullscreen.Set(false)
							if a.route.Peek() == RouteNowPlaying {
								a.route.Set(RouteYourMix)
							}
						})
					})

					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						a.npContentModeSwitch()
						a.npAppearanceMenu()
					})

					ui.Dynamic(func() {
						pal := a.activePalette()
						m3SplitButtonPopover("退出全窗口视图", iconFullscreen, splitMenuOpen, pal, func() {
							splitMenuOpen.Set(false)
							a.npTheater.Set(false)
							a.npFullscreen.Set(false)
							if a.route.Peek() == RouteNowPlaying {
								a.route.Set(RouteYourMix)
							}
						}, func(panel ui.Element) {
							panel.Style(
								s.Padding(6), s.Radius(shapeLarge), s.Background(pal.SurfaceContainerHigh),
								s.Shadow(m3MenuShadow), motionPopoverStyle,
							)
							lbl := "全屏视图"
							if a.npTheater.Get() {
								lbl = "退出全屏视图"
							}
							b := ui.ButtonBase().Label(lbl).OnClick(func() {
								splitMenuOpen.Set(false)
								a.npTheater.Set(!a.npTheater.Peek())
							}).Style(
								s.Height(40), s.Padding(0, 14), s.Gap(8), s.Radius(shapeMedium),
								s.Align(s.Center), s.Background(s.Transparent), s.TextColor(pal.OnSurface),
								s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.SurfaceContainerHighest)),
							)
							b.Children(func() {
								ui.Icon(iconCropFree).Style(s.Width(18), s.Height(18))
								ui.Text(lbl).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.NoWrap(true))
							})
						})
					})
				})

				ui.Row().Style(s.Dynamic(func() s.Attr {
					return s.Of(s.Grow(1), s.Width(s.Fill), s.Gap(layout().gap), s.Align(s.Stretch), s.Justify(s.Center), s.Overflow(s.Clip))
				})).Children(func() {
					// Left column (hidden in pure lyrics mode)
					ui.Show(func() bool { return a.npMode.Get() != "lyrics" }, func() {
						ui.Column().Style(s.Dynamic(func() s.Attr {
							return s.Of(s.Width(layout().left), s.Height(s.Fill), s.NoShrink(true),
								s.Justify(s.SpaceBetween), s.Gap(12), s.Padding(8, 20, 4, 20), motionNPContentStyle)
						})).Children(func() {
							ui.Dynamic(func() {
								pal := a.activePalette()
								t := a.currentTrack()
								size := layout().cover
								resolution := 640
								if size > 320 {
									resolution = 1024
								}
								a.npInfoPanel(t, a.trackArtwork(t, resolution), size, pal, true)
							})
							a.npTransportCluster(false, false)
						})
					})

					// Right column (hidden in solo mode)
					ui.Show(func() bool { return a.npMode.Get() != "solo" }, func() {
						ui.Column().Style(s.Dynamic(func() s.Attr {
							return s.Of(
								s.Grow(1), s.MaxWidth(layout().right), s.Height(s.Fill), s.Gap(8), s.Overflow(s.Clip),
								motionNPContentStyle,
							)
						})).Children(func() {
							ui.Show(func() bool { return a.npMode.Get() != "lyrics" }, func() {
								a.npPivotTabs(false)
							})
							ui.Show(func() bool {
								return a.npTab.Get() == "queue" && a.npMode.Get() != "lyrics"
							}, func() {
								ui.Column().Style(s.Grow(1), s.Width(s.Fill), motionNPContentStyle).Children(func() {
									ui.Dynamic(func() { a.npQueueView(a.activePalette()) })
								})
							})
							ui.Show(func() bool {
								return a.npTab.Get() != "queue" || a.npMode.Get() == "lyrics"
							}, func() {
								ui.Column().Style(s.Grow(1), s.Width(s.Fill), motionNPContentStyle).Children(func() {
									ui.Dynamic(func() { a.npLyricsView(a.activePalette(), true) })
								})
							})
							// Lyrics mode retains centered Prev / Play-Pause / Next transport row at bottom
							ui.Show(func() bool { return a.npMode.Get() == "lyrics" }, func() {
								ui.Row().Style(s.Width(s.Fill), s.Padding(4, 0, 2, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
									ui.Box().Style(s.Width(s.Fill), s.MaxWidth(360)).Children(func() { a.npMainTransportRow(false) })
								})
							})
						})
					})
				})
			})
		})
	})
}

// roamModeStage renders Project Carminium's authentic Roam Mode overlay inside the
// content island (titlebar & sidebar stay visible; hides collapse/mode-switch/split/pivot,
// and swaps Previous button to Dislike thumb_down).
func (a *App) roamModeStage() {
	ui.ZStack().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip),
		motionPageStyle,
	).Children(func() {
		ui.Show(func() bool { return !a.isFullNP() }, func() { a.npBackdrop(true) })

		ui.Row().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24, 20, 24), s.Gap(20),
			s.Align(s.Stretch), s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(352), s.Height(s.Fill), s.NoShrink(true),
				s.Justify(s.SpaceBetween), s.Gap(12),
			).Children(func() {
				ui.Dynamic(func() {
					pal := a.activePalette()
					t := a.currentTrack()
					size := max(96, min(320, ui.Current().Size().Get().Height-430))
					a.npInfoPanel(t, a.trackArtwork(t, 640), size, pal, true)
				})
				a.npTransportCluster(false, true)
			})
			ui.Column().Style(s.Grow(1), s.MaxWidth(480), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
				ui.Dynamic(func() { a.npLyricsView(a.activePalette(), true) })
			})
		})
	})
}

func (a *App) npContentModeSwitch() {
	items := []struct {
		id    string
		icon  *ui.SVG
		label string
	}{
		{"solo", iconAlbum, "仅封面"},
		{"duo", iconDockRight, "双栏视图"},
		{"lyrics", iconLyrics, "纯歌词"},
	}
	ui.Row().Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		return s.Of(
			s.Height(40), s.Padding(4), s.Gap(0), s.Radius(20),
			s.Background(pal.SurfaceContainerHigh), s.Align(s.Center), s.NoShrink(true),
			ui.Animate(trThemeSurface),
		)
	})).Children(func() {
		for _, it := range items {
			it := it
			btn := ui.ButtonBase().Label(it.label).Tooltip(it.label).OnClick(func() {
				a.npMode.Set(it.id)
				a.settings.NowPlayingContentMode = it.id
				a.saveSettings()
			}).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				mode := a.npMode.Get()
				if mode != "solo" && mode != "duo" && mode != "lyrics" {
					mode = "duo"
				}
				active := mode == it.id
				bg := s.Transparent
				fg := pal.OnSurfaceVariant
				if active {
					bg = pal.SecondaryContainer
					fg = pal.OnSecondaryContainer
				}
				return s.Of(
					s.Width(40), s.Height(32), s.Radius(16), s.Cursor(s.CursorPointer),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(bg), s.TextColor(fg),
					s.Hover(s.Background(pal.SurfaceContainerHighest)),
					ui.Animate(trNavIndicator),
				)
			}))
			btn.Children(func() {
				ui.Icon(it.icon).Style(s.Width(19), s.Height(19))
			})
		}
	})
}

func (a *App) npPivotTabs(includeInfo bool) {
	tabs := []struct{ id, label string }{}
	if includeInfo {
		tabs = append(tabs, struct{ id, label string }{"info", "音乐信息"})
	}
	tabs = append(tabs,
		struct{ id, label string }{"queue", "播放队列"},
		struct{ id, label string }{"lyrics", "歌词"},
	)
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Justify(s.Center), s.Padding(2, 0)).Children(func() {
		for _, tb := range tabs {
			tb := tb
			btn := ui.ButtonBase().Label(tb.label).OnClick(func() {
				a.npTab.Set(tb.id)
			}).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				cur := a.npTab.Get()
				if !includeInfo && cur == "info" {
					cur = "lyrics"
				}
				active := cur == tb.id
				bg := s.Transparent
				fg := pal.OnSurfaceVariant
				if active {
					bg = pal.SecondaryContainer
					fg = pal.OnSecondaryContainer
				}
				return s.Of(
					s.Height(34), s.Padding(0, 16), s.Radius(17), s.Cursor(s.CursorPointer),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(bg), s.TextColor(fg),
					s.Hover(s.Background(pal.Hover), s.TextColor(pal.OnSurface)),
					ui.Animate(trPivotTab),
				)
			}))
			btn.Children(func() {
				ui.Text(tb.label).Style(s.Font("Google Sans Flex"), s.FontSize(13), s.FontWeight(s.Semibold), s.NoWrap(true))
			})
		}
	})
}

func (a *App) npInfoPanel(t Track, bm *ui.Bitmap, coverSize float32, pal visualPalette, fullscreen bool) {
	coverRadius := shapeLarge
	if a.circularCover.Get() {
		coverRadius = coverSize / 2
	}
	infoAbove := a.npInfoPos.Get() == "above_cover"
	moreOpen := ui.NewSignal(false)

	renderInfo := func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(t.TitleOrPath()).Style(
					s.Font(a.displayFont()), s.FontSize(20), s.FontWeight(s.Bold),
					s.LetterSpacing(-0.1), s.LineHeight(1.25),
					s.TextColor(pal.OnSurface), s.NoWrap(true),
				)
				artist := t.Artist
				if artist == "" {
					artist = "—"
				}
				if t.Artist != "" {
					artBtn := ui.ButtonBase().Label(t.Artist).OnClick(func() {
						a.detailArtistName.Set(t.Artist)
						a.roamActive.Set(false)
						a.Navigate(RouteArtists)
					}).Style(
						s.Padding(0), s.Justify(s.Start), s.Radius(4),
						s.Background(s.Transparent), s.TextColor(pal.Primary),
						s.Cursor(s.CursorPointer), s.Hover(s.TextColor(pal.Primary.Mix(pal.OnSurface, 0.15))),
					)
					artBtn.Children(func() {
						ui.Text(artist).Style(
							s.Font(a.displayFont()), s.FontSize(14), s.FontWeight(s.Semibold),
							s.LineHeight(1.4), s.NoWrap(true),
						)
					})
				} else {
					ui.Text(artist).Style(
						s.Font(a.displayFont()), s.FontSize(14), s.FontWeight(s.Semibold),
						s.LineHeight(1.4), s.TextColor(pal.Primary), s.NoWrap(true),
					)
				}
				if t.Album != "" {
					albBtn := ui.ButtonBase().Label(t.Album).OnClick(func() {
						a.detailAlbumKey.Set(t.Album + "\x00" + t.Artist)
						a.roamActive.Set(false)
						a.Navigate(RouteAlbums)
					}).Style(
						s.Margin(2, 0, 0, 0), s.Padding(0), s.Justify(s.Start), s.Radius(4),
						s.Background(s.Transparent), s.TextColor(pal.OnSurfaceVariant.Alpha(0.82)),
						s.Cursor(s.CursorPointer), s.Hover(s.TextColor(pal.Primary)),
					)
					albBtn.Children(func() {
						ui.Text(t.Album).Style(
							s.Font(a.displayFont()), s.FontSize(12), s.LineHeight(1.4), s.NoWrap(true),
						)
					})
				}
			})
			a.npVocalMenu(pal)
			moreBtn := m3IconButtonStyled(iconMoreVert, 20, 40, "更多曲目操作", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
				moreOpen.Set(!moreOpen.Peek())
			})
			ui.PopoverBase(moreBtn, moreOpen, func(panel ui.Element) {
				panel.Style(
					s.Width(252), s.Padding(8), s.Gap(4), s.Radius(24),
					s.Background(pal.SurfaceContainer.Alpha(0.95)),
					s.BorderWidth(1), s.BorderColor(pal.OutlineVariant.Alpha(0.45)),
					s.Shadow(m3MenuShadow), motionPopoverStyle,
				)
				type itemSpec struct {
					icon  *ui.SVG
					label string
					fn    func()
				}
				items := []itemSpec{
					{iconHeart, map[bool]string{true: "取消喜爱", false: "添加到喜爱"}[t.Liked], func() { a.setLiked(t, !t.Liked) }},
					{iconAlbum, "查看专辑", func() {
						if t.Album != "" {
							a.detailAlbumKey.Set(t.Album + "\x00" + t.Artist)
							a.roamActive.Set(false)
							a.Navigate(RouteAlbums)
						}
					}},
					{iconArtist, "查看艺术家", func() {
						if t.Artist != "" {
							a.detailArtistName.Set(t.Artist)
							a.roamActive.Set(false)
							a.Navigate(RouteArtists)
						}
					}},
					{iconAbout, "文件信息", func() {
						info := fmt.Sprintf("标题: %s\n艺术家: %s\n专辑: %s\n时长: %s\n格式: %s\n采样率: %d Hz\n码率: %d kbps\n路径: %s",
							t.TitleOrPath(), t.Artist, t.Album, formatDuration(t.DurationMS), t.Format, t.SampleRate, t.Bitrate, t.Path)
						a.openInfoDialog("文件信息", info, true)
					}},
					{iconCropFree, "查看高清封面", func() { a.openArtworkViewer(t.ID) }},
					{iconFolder, "在文件资源管理器中显示", func() { a.revealInExplorer(t.Path) }},
				}
				for i, it := range items {
					it := it
					b := ui.ButtonBase().Label(it.label).OnClick(func() {
						moreOpen.Set(false)
						it.fn()
					}).Style(
						s.Width(s.Fill), s.Height(36), s.Padding(0, 12), s.Gap(10), segRadius(i, len(items)),
						s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
						s.Background(pal.SurfaceContainerLowest.Alpha(0.90)), s.TextColor(pal.OnSurface),
						s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)),
						ui.Animate(trSegRowMorph),
					)
					b.Children(func() {
						ui.Icon(it.icon).Style(s.Width(18), s.Height(18), s.TextColor(pal.OnSurfaceVariant))
						ui.Text(it.label).Style(s.FontSize(13), s.FontWeight(s.Medium))
					})
				}
				// Tempo, linked pitch and manual pitch control.
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(4, 0), s.Background(pal.OutlineVariant.Alpha(0.5)))
				ui.Row().Style(s.Width(s.Fill), s.Padding(4, 10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text("倍速").Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant))
					ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
						m3PillButtonPal("-", nil, buttonTonal, pal, func() {
							a.SetPlaybackRate(math.Round((a.playbackRate.Peek()-0.25)*100) / 100)
						})
						ui.Text(func() string {
							return fmt.Sprintf("%.2f×", a.playbackRate.Get())
						}).Style(s.MinWidth(44), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(pal.Primary), s.TextAlign(s.Center))
						m3PillButtonPal("+", nil, buttonTonal, pal, func() {
							a.SetPlaybackRate(math.Round((a.playbackRate.Peek()+0.25)*100) / 100)
						})
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Padding(4, 10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					label := a.T("cm.pitchFollowSpeed")
					ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant))
					m3SwitchCompact(a.pitchFollowSpeed, label, pal, a.setPitchFollowSpeed)
				})
				ui.Row().Style(s.Width(s.Fill), s.Padding(4, 10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(a.T("cm.pitchShift")).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant))
					ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
						m3PillButtonPal("-", nil, buttonTonal, pal, func() {
							a.SetPitchSemitones(a.pitchSemitones.Peek() - 1)
						})
						ui.Text(func() string {
							st := a.pitchSemitones.Get()
							if st == 0 {
								return a.T("cm.pitchOriginal")
							}
							return fmt.Sprintf("%+d %s", st, a.T("cm.pitchUnit"))
						}).Style(s.MinWidth(44), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(pal.Primary), s.TextAlign(s.Center))
						m3PillButtonPal("+", nil, buttonTonal, pal, func() {
							a.SetPitchSemitones(a.pitchSemitones.Peek() + 1)
						})
					})
				})
			}, ui.Placement{Side: ui.SideTop, Offset: 4})
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
		if infoAbove {
			renderInfo()
		}
		ui.Box().Style(
			s.Radius(coverRadius),
			ui.Animate(trCardHover),
			s.Enter(s.Scale(0.94), s.Opacity(0)),
		).Children(func() {
			ui.ZStack().Children(func() {
				ui.Dynamic(func() {
					cover := bm
					if frame := a.visuals.dynamicFrame().Get(); frame != nil && a.visuals.cover.id == t.ID {
						cover = frame
					}
					artworkElementRounded(cover, coverSize, coverRadius, pal.SurfaceContainerHighest, pal.Primary)
				})
				ui.Show(func() bool {
					return math.Abs(a.playbackRate.Get()-1.0) > 1e-4 || a.pitchSemitones.Get() != 0
				}, func() {
					ui.Row().Style(
						s.Position(s.Absolute), s.Top(10), s.Right(10),
						s.Height(24), s.Padding(0, 10), s.Radius(12), s.Align(s.Center),
						s.Background(pal.PrimaryContainer.Alpha(0.92)),
					).Children(func() {
						ui.Text(func() string {
							r := a.playbackRate.Get()
							st := a.pitchSemitones.Get()
							txt := fmt.Sprintf("%.2f×", r)
							if st != 0 {
								txt = fmt.Sprintf("%s · %+d %s", txt, st, a.T("cm.pitchUnit"))
							}
							return txt
						}).Style(s.Font(a.displayFont()), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(pal.OnPrimaryContainer))
					})
				})
			})
		})
		if !infoAbove {
			renderInfo()
		}

		// Wavy progress bar + curTime | quality | -remainingTime
		handleH := float32(20)
		if fullscreen {
			handleH = 24
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			m3WaveProgress(
				a.positionSeconds,
				a.durationSeconds,
				a.playing,
				a.waveProgress.Get,
				handleH,
				pal,
				func(sec float64) { a.Seek(time.Duration(sec * float64(time.Second))) },
			)
			qual := a.trackQualityLabel(t)
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				elapsed, remaining := a.clockLabels()
				ui.Text(elapsed).Style(s.Font("Google Sans Flex"), s.FontSize(11.5), s.TextColor(pal.OnSurfaceVariant))
				if qual != "" {
					label := a.T("np.qualityInfo.title")
					ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() { a.showOutputInfo(t) }).Style(
						s.Padding(3, 8), s.Radius(10), s.Cursor(s.CursorPointer), s.Background(s.Transparent),
						s.TextColor(pal.OnSurfaceVariant), s.Hover(s.Background(pal.Hover), s.TextColor(pal.Primary)),
					).Children(func() {
						ui.Text(qual).Style(s.Font("Google Sans Flex"), s.FontSize(11.5), s.FontWeight(s.Semibold), s.NoWrap(true))
					})
				}
				ui.Text(remaining).Style(s.Font("Google Sans Flex"), s.FontSize(11.5), s.TextColor(pal.OnSurfaceVariant))
			})
		})
	})
}

func (a *App) npMainTransportRow(roamDislike bool) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		if roamDislike {
			dislikeBtn := ui.ButtonBase().Label("不喜欢").Tooltip("不喜欢并跳过").OnClick(func() {
				t := a.currentTrack()
				if t.ID == "" {
					return
				}
				a.roamDislikeTrack = t
				a.roamDislikeOpen.Set(true)
			}).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				return s.Of(
					s.Grow(1), s.Height(48), s.Radius(24), s.Cursor(s.CursorPointer),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(pal.SurfaceContainerHigh), s.TextColor(pal.OnSurface),
					s.Hover(s.Background(pal.SurfaceContainerHighest)),
					s.Pressed(s.Scale(0.97), s.Radius(shapeSmall)),
					ui.Animate(trButtonMorph),
				)
			}))
			dislikeBtn.Children(func() { ui.Icon(iconThumbDown).Style(s.Width(22), s.Height(22)) })
		} else {
			prevBtn := ui.ButtonBase().Label("上一首").OnClick(a.Previous).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				return s.Of(
					s.Grow(1), s.Height(48), s.Radius(24), s.Cursor(s.CursorPointer),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(pal.SurfaceContainerHigh), s.TextColor(pal.OnSurface),
					s.Hover(s.Background(pal.SurfaceContainerHighest)),
					s.Pressed(s.Scale(0.97), s.Radius(shapeSmall)),
					ui.Animate(trButtonMorph),
				)
			}))
			prevBtn.Children(func() { ui.Icon(iconPrevious).Style(s.Width(24), s.Height(24)) })
		}

		// Exact 96x56 Play/Pause pill (28px paused <-> 16px playing, 28px icon)
		a.playPausePill(96, 56, 28, 16)

		nextBtn := ui.ButtonBase().Label("下一首").OnClick(a.Next).Style(s.Dynamic(func() s.Attr {
			pal := a.activePalette()
			return s.Of(
				s.Grow(1), s.Height(48), s.Radius(24), s.Cursor(s.CursorPointer),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(pal.SurfaceContainerHigh), s.TextColor(pal.OnSurface),
				s.Hover(s.Background(pal.SurfaceContainerHighest)),
				s.Pressed(s.Scale(0.97), s.Radius(shapeSmall)),
				ui.Animate(trButtonMorph),
			)
		}))
		nextBtn.Children(func() { ui.Icon(iconNext).Style(s.Width(24), s.Height(24)) })
	})
}

func (a *App) npTransportCluster(compact bool, roamDislike bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.npMainTransportRow(roamDislike)
		a.secondaryControlsBar(compact)

		// Thick M3 Expressive Volume row (16px track, 4x40px handle, 3-state volume icon)
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			muteBtn := ui.ButtonBase().Label("静音").Tooltip("静音").OnClick(a.ToggleMute).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				return s.Of(
					s.Size(36), s.Radius(18), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					s.Background(s.Transparent), s.TextColor(pal.OnSurfaceVariant),
					s.Hover(s.Background(pal.Hover)),
					ui.Animate(trControlFast),
				)
			}))
			muteBtn.Children(func() {
				ui.Icon(func() *ui.SVG {
					if a.muted.Get() || a.volume.Get() == 0 {
						return iconVolumeMute
					}
					if a.volume.Get() < 0.5 {
						return iconVolumeLow
					}
					return iconVolume
				}).Style(s.Width(20), s.Height(20))
			})
			ui.Dynamic(func() {
				pal := a.activePalette()
				m3ThickSlider(a.volume, 0, 1, 0.01, 16, 40, "音量", pal, func(v float64) {
					a.SetVolume(v)
					a.saveSettings()
				})
			})
			ui.Text(func() string {
				return fmt.Sprintf("%d", int(math.Round(a.volume.Get()*100)))
			}).Style(s.Dynamic(func() s.Attr {
				pal := a.activePalette()
				return s.Of(s.Font("Google Sans Flex"), s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant), s.MinWidth(24), s.TextAlign(s.End))
			}))
		})
	})
}

func (a *App) npLyricsView(pal visualPalette, full bool) {
	t := a.currentTrack()
	lines, creditLines := a.splitLyricLines(t)
	center := a.lyricsCenter.Get()
	showTrans := a.lyricsShowTrans.Get()
	showRomaji := a.lyricsShowRomaji.Get()
	showFurigana := a.lyricsShowFurigana.Get()
	hasFurigana := slices.ContainsFunc(lines, func(l lyricspkg.Line) bool { return strings.TrimSpace(l.Furigana) != "" })
	blurOn := a.lyricsBlur.Get()
	fontSize := float32(a.lyricsFontSize.Get())
	if fontSize < 12 {
		fontSize = 16
	}

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(8), s.Overflow(s.Clip)).Children(func() {
		if len(lines) == 0 {
			// Exact 12-lobe Material cookie placeholder matching 7e2b5b1 (.md-shape-cookie12, 232×232)
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(16, 28), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.ZStack().Style(s.Size(232), s.Align(s.Center), s.Justify(s.Center)).Draw(func(p *ui.Painter, r ui.Rect) {
					cx, cy := r.X+r.W/2, r.Y+r.H/2
					baseR := min(r.W, r.H) * 0.49
					var cookie ui.Path
					const steps = 144
					for i := 0; i <= steps; i++ {
						ang := float64(i) / float64(steps) * 2 * math.Pi
						rad := float64(baseR) * (0.90 + 0.10*math.Cos(12*ang))
						px := cx + float32(math.Cos(ang)*rad)
						py := cy + float32(math.Sin(ang)*rad)
						if i == 0 {
							cookie.MoveTo(px, py)
						} else {
							cookie.LineTo(px, py)
						}
					}
					cookie.Close()
					p.FillPath(&cookie, pal.SurfaceContainerHigh)
				}).Children(func() {
					ui.Column().Style(s.Width(176), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(iconLyrics).Style(s.Width(40), s.Height(40), s.TextColor(pal.OnSurfaceVariant.Alpha(0.65)))
						ui.Text("暂无歌词").Style(s.Font(a.displayFont()), s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurfaceVariant), s.TextAlign(s.Center))
						ui.Text("嵌入或同目录放置 LRC/TTML 歌词即可同步显示").Style(s.FontSize(11.5), s.TextColor(pal.OnSurfaceVariant.Alpha(0.75)), s.TextAlign(s.Center), s.LineHeight(1.35))
					})
				})
			})
			return
		}
		activeLine := ui.NewMemo(func() int {
			return lyricspkg.Index(lines, a.position.Get()+time.Duration(a.lyricsOffsetMS.Get())*time.Millisecond)
		})
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Background(s.Transparent)).Children(func() {
			align := s.Start
			if center {
				align = s.Center
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(28, 16, 48, 16), s.Gap(12), s.Align(align)).Children(func() {
				for idx, line := range lines {
					idx, line := idx, line
					lineAlign := align
					if line.Duet && !center {
						lineAlign = s.End
					}
					wordRuby := showFurigana && line.Furigana != "" && slices.ContainsFunc(line.Words, func(w lyricspkg.Word) bool { return w.Furigana != "" })
					padL, padR := float32(12), float32(12)
					sizeScale := float32(1.0)
					if line.Background {
						sizeScale = 0.78
						padL = 24
					}
					btn := ui.ButtonBase().Label(line.Text).OnClick(func() {
						target := line.At - time.Duration(a.lyricsOffsetMS.Peek())*time.Millisecond
						if target < 0 {
							target = 0
						}
						a.Seek(target)
					}).Style(s.Dynamic(func() s.Attr {
						active := activeLine.Get()
						isActive := idx == active
						scale := float32(0.97)
						if isActive {
							scale = 1.0
						}
						var blurPx float32
						if blurOn && !isActive && active >= 0 {
							dist := idx - active
							if dist < 0 {
								dist = -dist
							}
							if dist > 4 {
								dist = 4
							}
							blurPx = float32(dist) * 0.03 * fontSize
						}
						attrs := []s.Attr{
							s.Width(s.Fill), s.Padding(6, padR, 6, padL), s.Direction(s.Vertical), s.Align(lineAlign), s.Justify(s.Start), s.Gap(4),
							s.Radius(shapeMedium), s.Background(s.Transparent), s.Cursor(s.CursorPointer), s.Scale(scale),
							s.Hover(s.Background(pal.Hover)),
							ui.Animate(trLyricLine),
						}
						if blurPx > 0.1 {
							attrs = append(attrs, s.Blur(blurPx))
						}
						return s.Of(attrs...)
					}))
					btn.Children(func() {
						if line.Singer != "" {
							ui.Text(line.Singer).Style(s.Font("Google Sans Flex"), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(pal.Primary.Alpha(0.72)))
						}
						phase := ui.NewMemo(func() int { return max(-1, min(1, activeLine.Get()-idx)) })
						ui.Dynamic(func() {
							isActive := phase.Get() == 0
							fg := pal.OnSurfaceVariant.Alpha(0.55)
							if line.Background {
								fg = pal.OnSurfaceVariant.Alpha(0.42)
							}
							if isActive {
								fg = pal.Primary
								if line.Background {
									fg = pal.Primary.Alpha(0.82)
								}
							} else if phase.Get() > 0 {
								fg = pal.OnSurfaceVariant.Alpha(0.20)
							}
							effFS := max(11, fontSize*sizeScale)
							if showFurigana && line.Furigana != "" && !wordRuby {
								ui.Text(line.Furigana).Style(s.Font(a.resolvedLyricsFont(line.Furigana)), s.FontSize(max(10, effFS*0.55)),
									s.FontWeight(s.Medium), s.LineHeight(1.12), s.TextColor(fg))
							}
							timed := isActive && len(line.Words) > 1 && line.Words[len(line.Words)-1].End > line.At
							if timed || wordRuby {
								font := a.resolvedLyricsFont(line.Text)
								ui.Row().Style(s.Wrap(true), s.Justify(lineAlign), s.Align(s.End), s.Gap(0)).Children(func() {
									for _, w := range line.Words {
										color := s.TextColor(fg)
										if timed {
											started := ui.NewMemo(func() bool { return a.position.Get()+time.Duration(a.lyricsOffsetMS.Get())*time.Millisecond >= w.Start })
											color = s.Dynamic(func() s.Attr {
												if started.Get() {
													return s.TextColor(fg)
												}
												return s.TextColor(pal.Primary.Alpha(.45))
											})
										}
										word := func() {
											ui.Text(w.Text).Style(s.Font(font), s.FontSize(effFS), s.FontWeight(s.Bold), color, s.LineHeight(1.55))
										}
										if wordRuby && w.Furigana != "" {
											ui.Column().Style(s.Align(s.Center), s.Gap(0)).Children(func() {
												ui.Text(w.Furigana).Style(s.Font(a.resolvedLyricsFont(w.Furigana)), s.FontSize(max(9, effFS*0.50)), color, s.LineHeight(1.05))
												word()
											})
										} else {
											word()
										}
									}
								})
							} else {
								ui.Text(line.Text).Style(
									s.Font(a.resolvedLyricsFont(line.Text)), s.FontSize(effFS), s.FontWeight(s.Bold),
									s.TextColor(fg), s.LineHeight(1.55), ui.Animate(trLyricLine),
								)
							}
						})
						if showRomaji {
							rom := line.Romaji
							if rom == "" {
								rom = lyricspkg.ToRomaji(line.Text)
							}
							if rom != "" {
								ui.Text(rom).Style(s.Dynamic(func() s.Attr {
									active := activeLine.Get()
									col := pal.OnSurfaceVariant.Alpha(0.42)
									if idx == active {
										col = pal.Primary.Alpha(0.75)
									}
									return s.Of(
										s.Font("Google Sans Flex"), s.FontSize(max(11, fontSize*0.50)),
										s.FontWeight(s.Medium), s.TextColor(col), s.LineHeight(1.30),
									)
								}))
							}
						}
						if showTrans && line.Translation != "" {
							ui.Text(line.Translation).Style(s.Dynamic(func() s.Attr {
								active := activeLine.Get()
								isActive := idx == active
								transFg := pal.OnSurfaceVariant.Alpha(0.45)
								if isActive {
									transFg = pal.Primary.Alpha(0.85)
								} else if idx < active {
									transFg = pal.OnSurfaceVariant.Alpha(0.18)
								}
								return s.Of(
									s.Font("Google Sans Flex"), s.FontSize(max(12, fontSize*0.56)),
									s.FontWeight(s.Medium), s.TextColor(transFg), s.LineHeight(1.35),
									ui.Animate(trLyricLine),
								)
							}))
						}
					})
				}
				if len(creditLines) > 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(20, 12, 8, 12), s.Gap(4), s.Align(align)).Children(func() {
						ui.Text("制作人员").Style(s.Font("Google Sans Flex"), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurfaceVariant.Alpha(0.65)))
						for _, cl := range creditLines {
							ui.Text(cl.Text).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant.Alpha(0.55)), s.LineHeight(1.4))
						}
					})
				}
			})
		})

		// Narrow panes keep the current source in the tooltip when ruby controls are present.
		ui.Row().Style(s.Width(s.Fill), s.Padding(4, 12, 0, 12), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			srcMap := map[string]string{
				"embedded": "EMBEDDED",
				"amll":     "AMLLDB",
				"ncm":      "网易云音乐",
				"qqmusic":  "QQ 音乐",
				"kugou":    "酷狗音乐",
				"lrclib":   "LRCLIB",
			}
			curSrc := a.lyricsSource.Get()
			srcLabel := srcMap[curSrc]
			if srcLabel == "" {
				srcLabel = "EMBEDDED"
			}
			srcBtn := ui.ButtonBase().Label("歌词来源").Tooltip(srcLabel).OnClick(func() {
				a.lyricsSourceOpen.Set(!a.lyricsSourceOpen.Peek())
			}).Style(
				s.Height(36), s.Padding(0, 12, 0, 8), s.Gap(8), s.Radius(18), s.Cursor(s.CursorPointer),
				s.Align(s.Center), s.Background(pal.SurfaceContainerHigh), s.TextColor(pal.OnSurface),
				s.Hover(s.Background(pal.SurfaceContainerHighest)), s.Pressed(s.Scale(0.97), s.Radius(shapeSmall)),
				ui.Animate(trButtonMorph),
			)
			srcBtn.Children(func() {
				ui.Row().Style(s.Size(24), s.Radius(12), s.Background(pal.PrimaryContainer), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("詞").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(pal.OnPrimaryContainer))
				})
				if full || !hasFurigana {
					ui.Text(srcLabel).Style(s.Font("Google Sans Flex"), s.FontSize(11.5), s.FontWeight(s.Semibold), s.LetterSpacing(0.4))
				}
				ui.Icon(iconDown).Style(s.Width(16), s.Height(16), s.TextColor(pal.OnSurfaceVariant))
			})
			ui.PopoverBase(srcBtn, a.lyricsSourceOpen, func(panel ui.Element) {
				panel.Style(
					s.Width(216), s.Padding(8), s.Gap(2), s.Radius(24),
					s.Background(pal.SurfaceContainer.Alpha(0.95)), s.Shadow(m3MenuShadow),
					motionPopoverStyle,
				)
				opts := []selectOption{
					{"embedded", "EMBEDDED"},
					{"amll", "AMLL TTML DB"},
					{"ncm", "网易云音乐"},
					{"qqmusic", "QQ 音乐"},
					{"kugou", "酷狗音乐"},
					{"lrclib", "LRCLIB"},
				}
				for i, o := range opts {
					o := o
					sel := o.Value == curSrc
					bg := pal.SurfaceContainerLowest.Alpha(0.90)
					if sel {
						bg = pal.SecondaryContainer
					}
					r := ui.ButtonBase().Label(o.Label).OnClick(func() {
						a.lyricsSource.Set(o.Value)
						a.lyricsSourceOpen.Set(false)
						if o.Value == "embedded" {
							a.lyricsOnlineTID = ""
							a.lyricsOnlineText.Set("")
							a.lyricsOnlineTrans.Set("")
							a.showToast("已切换歌词源：EMBEDDED")
						} else {
							a.fetchOnlineLyrics(o.Value, a.currentTrackPeek())
						}
					}).Style(
						s.Width(s.Fill), s.Height(36), s.Padding(0, 12), segRadius(i, len(opts)),
						s.Align(s.Center), s.Justify(s.SpaceBetween), s.Background(bg), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)),
						ui.Animate(trSegRowMorph),
					)
					r.Children(func() {
						ui.Text(o.Label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						if sel {
							ui.Icon(iconCheck).Style(s.Width(16), s.Height(16), s.TextColor(pal.Primary))
						}
					})
				}
			}, ui.Placement{Side: ui.SideTop, Offset: 6})

			// Right lyrics toolbar capsule
			ui.Row().Style(
				s.Height(38), s.Padding(3), s.Gap(2), s.Radius(19),
				s.Background(pal.SurfaceContainerHigh), s.Align(s.Center),
			).Children(func() {
				m3IconButtonStyled(iconSearch, 17, 32, "搜索歌词", s.Transparent, pal.OnSurfaceVariant, pal.SurfaceContainerHighest, func() {
					a.openLyricsSearchModal()
				})
				transBg, transFg := s.Transparent, pal.OnSurfaceVariant
				if showTrans {
					transBg, transFg = pal.PrimaryContainer, pal.OnPrimaryContainer
				}
				m3IconButtonStyled(iconTranslate, 17, 32, "显示/隐藏翻译", transBg, transFg, pal.SurfaceContainerHighest, func() {
					a.lyricsShowTrans.Set(!a.lyricsShowTrans.Peek())
				})
				romBg, romFg := s.Transparent, pal.OnSurfaceVariant
				if showRomaji {
					romBg, romFg = pal.PrimaryContainer, pal.OnPrimaryContainer
				}
				m3IconButtonStyled(iconAbc, 17, 32, "显示/隐藏罗马音", romBg, romFg, pal.SurfaceContainerHighest, func() {
					a.lyricsShowRomaji.Set(!a.lyricsShowRomaji.Peek())
				})
				if hasFurigana {
					label := a.T("np.toggleFurigana")
					bg, fg := s.Transparent, pal.OnSurfaceVariant
					if showFurigana {
						bg, fg = pal.PrimaryContainer, pal.OnPrimaryContainer
					}
					ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() {
						a.settings.LyricsShowFurigana = !a.lyricsShowFurigana.Peek()
						a.lyricsShowFurigana.Set(a.settings.LyricsShowFurigana)
						a.saveSettings()
					}).Style(s.Size(32), s.Radius(16), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center),
						s.Background(bg), s.TextColor(fg), s.Hover(s.Background(pal.SurfaceContainerHighest))).Children(func() {
						ui.Text("あ").Style(s.FontSize(15), s.FontWeight(s.Semibold))
					})
				}
				tuneBtn := m3IconButtonStyled(iconTune, 17, 32, "歌词设置", s.Transparent, pal.OnSurfaceVariant, pal.SurfaceContainerHighest, func() {
					a.lyricsSettingsOp.Set(!a.lyricsSettingsOp.Peek())
				})
				ui.PopoverBase(tuneBtn, a.lyricsSettingsOp, func(panel ui.Element) {
					panel.Style(
						s.Width(276), s.Padding(12), s.Gap(10), s.Radius(24),
						s.Background(pal.SurfaceContainer.Alpha(0.96)), s.Shadow(m3MenuShadow),
						motionPopoverStyle,
					)
					// 1. Time offset (±200ms, ±10000ms)
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("时间偏移").Style(s.FontSize(13.5), s.TextColor(pal.OnSurface))
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							m3PillButtonPal("-0.2s", nil, buttonTonal, pal, func() {
								next := max(-10000, a.lyricsOffsetMS.Peek()-200)
								a.lyricsOffsetMS.Set(next)
							})
							ui.Text(func() string {
								ms := a.lyricsOffsetMS.Get()
								if ms == 0 {
									return "0.0s"
								}
								return fmt.Sprintf("%+.1fs", float64(ms)/1000.0)
							}).Style(s.MinWidth(40), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(pal.Primary), s.TextAlign(s.Center))
							m3PillButtonPal("+0.2s", nil, buttonTonal, pal, func() {
								next := min(10000, a.lyricsOffsetMS.Peek()+200)
								a.lyricsOffsetMS.Set(next)
							})
						})
					})
					// 2. Font size (12-28px)
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text("歌词字体大小").Style(s.FontSize(13), s.TextColor(pal.OnSurface))
							ui.Text(func() string { return fmt.Sprintf("%d px", int(a.lyricsFontSize.Get())) }).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
						})
						m3ThickSlider(a.lyricsFontSize, 12, 28, 1, 10, 22, "歌词字号", pal, func(v float64) {
							a.settings.LyricsFontSize = int(v)
							a.saveSettings()
						})
					})
					// 3. Progressive blur
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("歌词渐进模糊").Style(s.FontSize(13.5), s.TextColor(pal.OnSurface))
						m3SwitchCompact(a.lyricsBlur, "歌词渐进模糊", pal, func(v bool) {
							a.settings.LyricsProgressiveBlur = v
							a.saveSettings()
						})
					})
					// 4. Center alignment
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("歌词居中排版").Style(s.FontSize(13.5), s.TextColor(pal.OnSurface))
						m3SwitchCompact(a.lyricsCenter, "歌词居中排版", pal, func(v bool) {
							a.settings.LyricsCenter = v
							a.saveSettings()
						})
					})
					// 5. Japanese distinct font
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("日文歌词独立字体").Style(s.FontSize(13.5), s.TextColor(pal.OnSurface))
						m3SwitchCompact(a.lyricsJPDistinct, "日文歌词独立字体", pal, func(v bool) {
							a.settings.LyricsJapaneseDistinct = v
							a.saveSettings()
						})
					})
				}, ui.Placement{Side: ui.SideTop, Offset: 6})
			})
		})
	})
}

func (a *App) npQueueView(pal visualPalette) {
	_ = a.queueRev.Get()
	queue := a.pl.Queue()
	n := len(queue)
	if n == 0 {
		m3EmptyState(iconQueue, "播放队列为空", "点击任意曲目即可加入并开始播放。", nil)
		return
	}
	current := a.pl.CurrentIndex()
	list := ui.List(rowIndices(n), rowKey, func(i int, _ ui.ListRow) {
		qt := queue[i]
		isCurrent := i == current
		bg := pal.SurfaceContainerLow
		fg := pal.OnSurface
		rad := segRadius(i, n)
		if isCurrent {
			bg = pal.Primary.Alpha(0.12).Over(pal.SurfaceContainerLow)
			fg = pal.Primary
			rad = s.Radius(shapeLarge)
		}
		row := ui.Row().Style(
			s.Width(s.Fill), s.Height(56), s.Padding(0, 12), s.Gap(10), s.Cursor(s.CursorPointer),
			rad, s.Align(s.Center),
			s.Background(bg), s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)),
			ui.Animate(trSegRowMorph),
		)
		row.Children(func() {
			var bm *ui.Bitmap
			if t, ok := a.trackByID(qt.ID); ok {
				bm = a.trackArtwork(t, 72)
			}
			artworkElementRounded(bm, 40, 4, pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(qt.Title).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(fg), s.NoWrap(true))
				if qt.Artist != "" {
					ui.Text(qt.Artist).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
				}
			})
			ui.Text(formatDuration(qt.DurationMS)).Style(s.FontSize(12.5), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
			if isCurrent {
				ui.Icon(iconGraphicEq).Style(s.Width(18), s.Height(18), s.TextColor(pal.Primary))
			} else {
				ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if i > 0 {
						m3IconButtonStyled(iconUp, 15, 26, "上移", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
							_ = a.pl.ReorderQueue(i, i-1)
						})
					}
					if i < n-1 {
						m3IconButtonStyled(iconDown, 15, 26, "下移", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
							_ = a.pl.ReorderQueue(i, i+1)
						})
					}
					m3IconButtonStyled(iconDelete, 16, 28, "从队列移除", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
						_ = a.pl.RemoveFromQueue(i)
					})
				})
			}
		})
		row.OnClick(func() { a.pl.PlayTracksAt(queue, i) })
	}).RowHeight(58).RowStyle(s.Of(s.Padding(0, 12, 2, 12), s.Background(s.Transparent)))
	list.Style(s.Grow(1), s.Width(s.Fill), s.Background(s.Transparent))
}

func rowIndices(n int) []int {
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	return idx
}

func rowKey(i int) int { return i }

func (a *App) trackByID(id string) (Track, bool) {
	t := a.selectedTrack(id, a.tracks.Peek(), a.externalTracks.Peek())
	return t, t.ID != ""
}

// logoEggStage renders Project Carminium's exact osu!-inspired full-window disc
// visualizer ("圆饼可视化", web/pages/now_playing.js:4505-5170 & style.css:3406-3498):
//   - Clean full-bleed stage (zero text labels)
//   - Overscanned blur(16px) cover backdrop + radial crimson glow & dark vignette
//   - 520ms cubic-out fly-in from titlebar logo into dead-center 62.67vmin disc
//   - 200-bar × 5 overlapping 72° rounds radial visualizer driven by real 512-pt FFT
//     (50ms sample step, indexOffset+=5, 0.0024/ms decay, 1/600 dead zone)
//   - Beat recoil (1 - 0.044*beat, 18ms attack / 170ms release), 3px white ripple ring,
//     and continuously upward-drifting pink diamond texture inside the crimson disc.
func (a *App) logoEggStage() {
	window := ui.Current()
	ui.Effect(func() {
		if a.visuals.visibleSignal().Get() && !a.reduceMotion.Get() && !window.Preferences().ReduceMotion {
			a.useSpectrum()
		}
	})
	const (
		eggEnterMS      = 520.0
		eggLogoRatio    = 0.94 * 512.0 / 768.0 // 0.626667 (62.67vmin)
		eggVisBars      = 200
		eggVisRounds    = 5
		eggVisBarLength = 600.0 / (512.0 * 0.94) // 1.24667
		eggVisUpdateMS  = 50.0
		eggVisIdxChange = 5
		eggVisDecay     = 0.0024
		eggVisDeadZone  = 1.0 / 600.0
	)
	type eggSnap struct {
		atMS float64
		bins [eggVisBars]float32
		beat float32
	}
	const (
		eggVisHistMax  = 160
		eggVisHistMS   = 2400.0
		eggBeatEarlyMS = 60.0
		eggBeatShrink  = 0.02
		eggRippleGrow  = 0.04
		eggRippleAlpha = 0.15
		eggBeatTrigger = 0.12
		eggBeatRise    = 0.012
	)
	var (
		startTime   time.Time
		lastFrame   time.Time
		visAccumMS  float64
		visOffset   int
		vis         [eggVisBars]float64
		smoothBeat  float64
		diamondAcc  float64
		initialized bool
		hist        [eggVisHistMax]eggSnap
		histCount   int
		histHead    int
		prevBeat    float64
		beatStartMS float64
		beatAmp     float64
		beatLenMS   = 500.0
		lastBeatAt  float64
	)

	ui.ZStack().Style(
		s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill),
		s.Overflow(s.Clip), s.Cursor(s.CursorPointer), s.Background(s.RGB(14, 12, 16)),
	).OnClick(func() {
		a.npLogoEgg.Set(false)
	}).Children(func() {
		// Overscanned blurred album cover backdrop (.np-osu-backdrop: inset -6%, blur 16px, brightness 0.72)
		ui.Dynamic(func() {
			t := a.currentTrack()
			bm := a.trackArtwork(t, 640)
			if bm != nil {
				ui.Box().Style(
					s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill),
					s.Scale(1.12), s.Blur(16), s.Opacity(0.72),
				).Children(func() {
					ui.Image(func() ui.ImageSource { return bm }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			}
		})

		// Unified GPU-synchronized stage canvas: vignette + 200×5 radial bars + white ripple + 62.67vmin disc
		ui.Box().Style(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			now := p.Now()
			if !initialized {
				startTime = now
				lastFrame = now
				initialized = true
			}
			dtMS := float64(now.Sub(lastFrame).Microseconds()) / 1000.0
			if dtMS < 0 {
				dtMS = 0
			}
			if dtMS > 80 {
				dtMS = 80
			}
			lastFrame = now

			elapsedMS := float64(now.Sub(startTime).Microseconds()) / 1000.0
			enterProg := clamp01(elapsedMS / eggEnterMS)
			reduced := p.ReduceMotion() || a.reduceMotion.Get()
			if reduced {
				enterProg = 1.0
				dtMS = 0
			}
			inv := 1.0 - enterProg
			ease := float32(1.0 - inv*inv*inv) // cubic ease-out

			if !reduced {
				p.AnimationFrame()
			}

			// 1. Capture FFT snapshot into 2.4s latency-compensation ring buffer,
			// then read the snapshot matching audible output latency (7e2b5b1 parity).
			var rawBeat float64
			if !reduced && a.backend != nil {
				nowMS := elapsedMS
				bins, beat, active := a.backend.SpectrumSnapshot()
				if !active {
					histCount = 0
					histHead = 0
				} else {
					slot := (histHead + histCount) % eggVisHistMax
					hist[slot] = eggSnap{atMS: nowMS, bins: bins, beat: beat}
					if histCount < eggVisHistMax {
						histCount++
					} else {
						histHead = (histHead + 1) % eggVisHistMax
					}
					// Discard snapshots older than 2400ms
					for histCount > 0 && nowMS-hist[histHead].atMS > eggVisHistMS {
						histHead = (histHead + 1) % eggVisHistMax
						histCount--
					}
					latMS := float64(a.backend.GetBeatOutputLatencyMs())
					targetMS := nowMS - latMS
					chosen := hist[(histHead+histCount-1)%eggVisHistMax]
					for k := histCount - 1; k >= 0; k-- {
						sn := hist[(histHead+k)%eggVisHistMax]
						if sn.atMS <= targetMS {
							chosen = sn
							break
						}
					}
					rawBeat = float64(chosen.beat)
					bins = chosen.bins
				}
				visAccumMS += dtMS
				if visAccumMS >= eggVisUpdateMS {
					visAccumMS -= eggVisUpdateMS
					if visAccumMS > eggVisUpdateMS {
						visAccumMS = 0
					}
					if active {
						for i := 0; i < eggVisBars; i++ {
							db := float64(bins[(i+visOffset)%eggVisBars])
							target := 0.0
							if db > -160 {
								target = math.Pow(10, db/20.0) * 4.76
							}
							if target > vis[i] {
								vis[i] = target
							}
						}
					}
					visOffset = (visOffset + eggVisIdxChange) % eggVisBars
				}
			}
			// Per-frame exponential-linear decay matching osu! LogoVisualisation
			decayStep := dtMS * eggVisDecay
			for j := 0; j < eggVisBars; j++ {
				vis[j] -= decayStep * (vis[j] + 0.03)
				if vis[j] < 0 {
					vis[j] = 0
				}
			}

			// OnNewBeat recoil curve (60ms early-aligned OutQuad attack -> 2*beatLen OutQuint release)
			if rawBeat > eggBeatTrigger && rawBeat-prevBeat > eggBeatRise {
				if lastBeatAt > 0 {
					gap := elapsedMS - lastBeatAt
					if gap > 220 && gap < 1400 {
						beatLenMS = beatLenMS*0.6 + gap*0.4
					}
				}
				lastBeatAt = elapsedMS
				beatStartMS = elapsedMS - eggBeatEarlyMS
				beatAmp = math.Min(1.0, rawBeat)
			}
			prevBeat = rawBeat

			beatAge := elapsedMS - beatStartMS
			var recoilAmt, ripEase float64
			if beatAmp > 0.001 && beatAge >= 0 {
				if beatAge < eggBeatEarlyMS {
					t := beatAge / eggBeatEarlyMS
					recoilAmt = beatAmp * (1 - (1-t)*(1-t)) // OutQuad attack
					ripEase = 0
				} else {
					relDur := math.Max(220, beatLenMS*2.0)
					t := clamp01((beatAge - eggBeatEarlyMS) / relDur)
					invT := 1 - t
					outQuint := 1 - invT*invT*invT*invT*invT
					recoilAmt = beatAmp * (1 - outQuint)
					ripEase = outQuint
				}
			}
			smoothBeat = recoilAmt

			// Upward-drifting pink diamond texture inside the disc
			diamondAcc = math.Mod(diamondAcc+(0.020+0.030*smoothBeat)*dtMS, 1073.0)

			// 2. Dual radial gradient overlay (.np-osu-stage::before): crimson glow + dark vignette
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: 0.5, Y: 0.5},
				Stops: []ui.GradientStop{
					{Color: s.RGBA(255, 61, 97, 0.12*ease), At: 0},
					{Color: s.RGBA(255, 61, 97, 0), At: 0.46},
					{Color: s.RGBA(0, 0, 0, 0), At: 0.47},
				},
			}, 0)
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: 0.5, Y: 0.5},
				Stops: []ui.GradientStop{
					{Color: s.RGBA(0, 0, 0, 0), At: 0.34},
					{Color: s.RGBA(0, 0, 0, 0.46*ease), At: 1.0},
				},
			}, 0)

			// 3. Disc & ring center geometry (dead center 62.67vmin, flying in from titlebar logo)
			vmin := min(r.W, r.H)
			discSize := vmin * float32(eggLogoRatio)
			recoil := float32(1.0 - recoilAmt*eggBeatShrink)

			srcCX, srcCY := r.X+54, r.Y+18
			dstCX, dstCY := r.X+r.W/2, r.Y+r.H/2
			curCX := srcCX + (dstCX-srcCX)*ease
			curCY := srcCY + (dstCY-srcCY)*ease
			fromScale := max(float32(0.03), 22.0/max(discSize, 1))
			curScale := (fromScale + (1.0-fromScale)*ease) * recoil
			curDisc := discSize * curScale
			curR := curDisc / 2

			// 4. Exact 200-bar × 5 overlapping 72° rounds osu! radial spectrum
			if ease > 0.05 {
				ringR := (discSize / 2) * recoil
				maxLen := discSize * float32(eggVisBarLength) * recoil
				barW := max(1.2, discSize*float32(math.Sin(math.Pi/eggVisBars))*recoil)
				barAlpha := float32((0.10 + 0.08*smoothBeat) * float64(ease))
				barCol := s.RGBA(255, 255, 255, barAlpha)
				const roundStep = 2 * math.Pi / eggVisRounds
				const barStep = 2 * math.Pi / eggVisBars
				for round := 0; round < eggVisRounds; round++ {
					baseAng := float64(round) * roundStep
					for i := 0; i < eggVisBars; i++ {
						amp := vis[i]
						if amp <= eggVisDeadZone {
							continue
						}
						if amp > 0.85 {
							amp = 0.85
						}
						ang := baseAng + float64(i)*barStep
						cosA := float32(math.Cos(ang))
						sinA := float32(math.Sin(ang))
						perpX := -sinA * (barW * 0.5)
						perpY := cosA * (barW * 0.5)
						outR := ringR + maxLen*float32(amp)
						x1, y1 := dstCX+cosA*ringR, dstCY+sinA*ringR
						x2, y2 := dstCX+cosA*outR, dstCY+sinA*outR
						var quad ui.Path
						quad.MoveTo(x1-perpX, y1-perpY)
						quad.LineTo(x2-perpX, y2-perpY)
						quad.LineTo(x2+perpX, y2+perpY)
						quad.LineTo(x1+perpX, y1+perpY)
						quad.Close()
						p.FillPath(&quad, barCol)
					}
				}
			}

			// 5. Independent white 3px beat ripple ring (unaffected by disc recoil scale)
			if beatAmp > 0.01 && ripEase > 0.001 && ripEase < 0.999 && ease > 0.1 {
				parentScale := fromScale + (1.0-fromScale)*ease
				ripR := (discSize / 2) * parentScale * float32(1.0+eggRippleGrow*beatAmp*ripEase)
				ripAlpha := float32(eggRippleAlpha * beatAmp * (1.0 - ripEase) * float64(ease))
				p.Border(
					ui.Rect{X: curCX - ripR, Y: curCY - ripR, W: ripR * 2, H: ripR * 2},
					s.RGBA(255, 255, 255, ripAlpha),
					3.0,
					ripR,
				)
			}

			// 6. Disc drop shadow + crimson gradient disc + drifting diamond lines + exact white note SVG
			shadowR := curR * 1.04
			p.FillRadialGradient(
				ui.Rect{X: curCX - shadowR, Y: curCY - shadowR + 14*ease, W: shadowR * 2, H: shadowR * 2},
				ui.RadialGradient{
					Center: ui.Point{X: 0.5, Y: 0.5},
					Stops: []ui.GradientStop{
						{Color: s.RGBA(0, 0, 0, 0.35*ease), At: 0.72},
						{Color: s.RGBA(0, 0, 0, 0), At: 1.0},
					},
				},
				shadowR,
			)
			drawCarminiumDiscBackground(p, curCX, curCY, curR, float32(diamondAcc), false, s.Transparent, s.Transparent)
			p.Icon(iconCarminiumNote, ui.Rect{X: curCX - curR, Y: curCY - curR, W: curDisc, H: curDisc}, s.Hex("#FFFFFF"))
		})
	})
}
