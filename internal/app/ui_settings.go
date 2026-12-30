package app

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/i18n"
)

type settingsNavSection struct {
	id   string
	icon *ui.SVG
}

var settingsSections = []settingsNavSection{
	{"general", iconSettings}, {"appearance", iconPalette}, {"font", iconTextFields},
	{"playback", iconHeadphones}, {"lyrics", iconLyrics}, {"shortcuts", iconGamepad},
	{"services", iconCloud}, {"system", iconMemory}, {"other", iconTune},
	{"update", iconRefresh}, {"about", iconAbout},
}

// Exact 16 EQ center frequencies matching dsp.zig & Project-Carminium/web/pages/settings.js
var eqBandLabels = [16]string{
	"25", "40", "63", "100", "160", "250", "400", "630",
	"1k", "1.6k", "2.5k", "4k", "6.3k", "10k", "16k", "20k",
}

type npActionSpec struct {
	id    string
	label string
	icon  *ui.SVG
}

var npSecondaryCatalog = []npActionSpec{
	{"shuffle", "随机播放", iconShuffle},
	{"repeat", "循环模式", iconRepeat},
	{"like", "喜欢", iconHeart},
	{"audio_mode", "音频输出模式", iconHeadphones},
	{"seek_back_5", "后退 5 秒", iconPrevious},
	{"seek_fwd_5", "前进 5 秒", iconNext},
	{"seek_back_30", "后退 30 秒", iconPrevious},
	{"seek_fwd_30", "前进 30 秒", iconNext},
	{"audio_settings", "音频设置", iconGraphicEq},
	{"mute", "静音", iconVolumeMute},
	{"floating", "悬浮窗", iconPiP},
	{"fullscreen", "全屏视图", iconCropFree},
	{"cast", "投屏", iconCast},
}

var embeddedFontCredits = []struct {
	name      string
	copyright string
}{
	{"Google Sans Flex", "Copyright 2015 Google LLC. All Rights Reserved."},
	{"Google Sans", "Copyright 2025 The Google Sans Project Authors."},
	{"Google Sans Flex Rounded", "Copyright 2015 Google LLC. All Rights Reserved."},
	{"MiSans VF", "Copyright © 2020-2025 Beijing Xiaomi Mobile Software Co.,Ltd."},
	{"MiSans Japanese VF", "Copyright © Beijing Xiaomi Mobile Software Co.,Ltd."},
	{"MiSans Korean VF", "Copyright © Beijing Xiaomi Mobile Software Co.,Ltd."},
}

func (a *App) showToast(msg string) {
	a.toastMsg.Set(msg)
	a.status.Set(msg)
	go func(expected string) {
		time.Sleep(2600 * time.Millisecond)
		a.post(func() {
			if a.toastMsg.Peek() == expected {
				a.toastMsg.Set("")
			}
		})
	}(msg)
}

func (a *App) openConfirm(title, body, okText, cancelText string, onOK func()) {
	a.confirmTitle.Set(title)
	a.confirmBody.Set(body)
	if okText == "" {
		okText = "确定"
	}
	if cancelText == "" {
		cancelText = "取消"
	}
	a.confirmOKText.Set(okText)
	a.confirmNoText.Set(cancelText)
	a.confirmOnOK = onOK
	a.confirmOpen.Set(true)
}

func (a *App) openInfoDialog(title, body string, mono bool) {
	a.infoTitle.Set(title)
	a.infoBody.Set(body)
	a.infoMono.Set(mono)
	a.infoOpen.Set(true)
}

func openExternalURL(url string) {
	go mygo.Shell.OpenExternal(url)
}

// settingsPageHost implements Project Carminium's exact split-pane Settings layout
// (.settings-page: 248px independently scrolling left nav + 1fr independently scrolling
// right content with max-width 1320px, NO outer full-width top header).
func (a *App) settingsPageHost() {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Overflow(s.Clip),
	).Children(func() {
		// Left Navigation Column (248px fixed, independent scroll)
		ui.ScrollView().Style(
			s.Width(248), s.Height(s.Fill), s.NoShrink(true),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, 16, 0), s.Gap(0)).Children(func() {
				// .settings-nav-header: padding 28px 32px 14px, 24px weight 500
				ui.Box().Style(s.Width(s.Fill), s.Padding(28, 32, 14, 32)).Children(func() {
					ui.Text(func() string { return a.T("page.settings") }).Style(s.Dynamic(func() s.Attr {
						pal := a.activePalette()
						return s.Of(
							s.Font("Google Sans Flex"), s.FontSize(24), s.FontWeight(s.Medium),
							s.LineHeight(1.33), s.TextColor(pal.OnSurface),
						)
					}))
				})

				ui.Box().Style(s.Width(s.Fill), s.Padding(0, 12, 12, 12)).Children(func() {
					ui.Dynamic(func() { a.settingsSearchBar(a.activePalette()) })
				})
				// .md-seglist.settings-nav-list (margin-inline: 12px, gap: 2px)
				ui.Dynamic(func() {
					secs := settingsSections
					if a.debugUnlocked.Get() {
						secs = append(secs, settingsNavSection{"debug", iconBugReport})
					}
					n := len(secs)
					ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12, 0, 12), s.Gap(2)).Children(func() {
						for i, sec := range secs {
							label := a.T("settings.section." + sec.id)
							btn := ui.ButtonBase().Label(label).OnClick(func() {
								a.selectSettingsSection(sec.id, "")
							}).Style(s.Dynamic(func() s.Attr {
								pal := a.activePalette()
								active := a.settingsSection.Get() == sec.id && strings.TrimSpace(a.settingsQuery.Get()) == ""
								bg := pal.SurfaceContainerLow
								fg := pal.OnSurfaceVariant
								rad := segRadius(i, n)
								if active {
									bg = pal.SecondaryContainer
									fg = pal.OnSecondaryContainer
									rad = s.Radius(shapeLarge)
								}
								return s.Of(
									s.Width(s.Fill), s.Height(48), s.Padding(0, 16), s.Gap(12),
									rad, s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
									s.Background(bg), s.TextColor(fg),
									s.Hover(s.Background(pal.SurfaceContainer), s.Radius(shapeMedium)),
									ui.Animate(trSegRowMorph),
								)
							}))
							btn.Children(func() {
								ui.Icon(sec.icon).Style(s.Width(24), s.Height(24))
								ui.Text(label).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.NoWrap(true))
							})
						}
					})
				})
			})
		})

		// Right Content Column (independent scroll, padding 14px 12px 28px 12px, max-width 1320px)
		ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(1320), s.Padding(14, 12, 28, 12), s.Gap(0),
			).Children(func() {
				searching := func() bool { return strings.TrimSpace(a.settingsQuery.Get()) != "" }
				ui.Show(searching, func() { ui.Dynamic(func() { a.settingsSearchResults(a.activePalette()) }) })
				sectionMount := func(id string, render func(visualPalette)) {
					ui.Show(func() bool { return a.settingsSection.Get() == id && !searching() }, func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(0), motionSettingsSectionStyle).Children(func() {
							ui.Dynamic(func() {
								render(a.activePalette())
							})
						})
					})
				}
				sectionMount("general", a.settingsGeneral)
				sectionMount("appearance", a.settingsAppearance)
				sectionMount("font", a.settingsFont)
				sectionMount("playback", a.settingsPlayback)
				sectionMount("lyrics", a.settingsLyrics)
				sectionMount("shortcuts", a.settingsShortcuts)
				sectionMount("services", a.settingsServices)
				sectionMount("system", a.settingsSystem)
				sectionMount("other", a.settingsOther)
				sectionMount("update", a.updateSection)
				sectionMount("about", a.aboutSectionContent)
				sectionMount("debug", a.settingsDebug)
			})
		})
	})
}

func settingsGroupHeader(title string, first bool, pal visualPalette) {
	topPad := float32(28)
	if first {
		topPad = 4
	}
	ui.Text(title).Style(
		s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Bold),
		s.TextColor(pal.Primary), s.Padding(topPad, 16, 10, 16),
	)
}

func settingsRowShell(radius s.Attr, disabled bool, pal visualPalette, children func()) {
	op := float32(1.0)
	if disabled {
		op = 0.50
	}
	attrs := []s.Attr{
		s.Width(s.Fill), s.MinHeight(62), s.Padding(12, 16), s.Gap(12),
		radius, s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.Background(pal.SurfaceContainerLow), s.Opacity(op),
		ui.Animate(trSegRowMorph),
	}
	if !disabled {
		attrs = append(attrs, s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)))
	}
	ui.Row().Style(s.Of(attrs...)).Children(children)
}

func settingsRowLabel(title, subtitle string, pal visualPalette) {
	ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
		label := ui.Text(title).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
		if key, ok := settingHighlight.Lookup(ui.Current().Theme()); ok && (title == i18n.T("zh-CN", key) || title == i18n.T(ui.Current().Locale(), key)) {
			label.Style(s.TextColor(pal.Primary), s.FontWeight(s.Bold))
			label.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, NearestContainer: true})
		}
		if subtitle != "" {
			ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.LineHeight(1.35))
		}
	})
}

func settingsToggleRow(title, subtitle string, sig *ui.Signal[bool], pal visualPalette, onChange func(bool)) func(s.Attr) {
	return settingsToggleRowDisabled(title, subtitle, sig, false, pal, onChange)
}

func settingsToggleRowDisabled(title, subtitle string, sig *ui.Signal[bool], disabled bool, pal visualPalette, onChange func(bool)) func(s.Attr) {
	return func(radius s.Attr) {
		settingsRowShell(radius, disabled, pal, func() {
			settingsRowLabel(title, subtitle, pal)
			if disabled {
				ui.Box().Style(s.NoShrink(true)).Children(func() {
					m3Switch(sig, title, pal, func(_ bool) {
						// Revert when disabled
						sig.Set(!sig.Peek())
					})
				})
			} else {
				m3Switch(sig, title, pal, onChange)
			}
		})
	}
}

func settingsSelectRow(title, subtitle string, current func() string, options []selectOption, pal visualPalette, onSelect func(string)) func(s.Attr) {
	return settingsSelectRowDisabled(title, subtitle, current, options, false, pal, onSelect)
}

func settingsSelectRowDisabled(title, subtitle string, current func() string, options []selectOption, disabled bool, pal visualPalette, onSelect func(string)) func(s.Attr) {
	return func(radius s.Attr) {
		settingsRowShell(radius, disabled, pal, func() {
			settingsRowLabel(title, subtitle, pal)
			if disabled {
				m3DropdownSelect(title, current, options, pal, nil)
			} else {
				m3DropdownSelect(title, current, options, pal, onSelect)
			}
		})
	}
}

// settingsSliderRow renders Project Carminium's exact horizontal inline slider row:
// label + subtitle on left, 160px thick (16px) slider + 44px value readout on right.
func settingsSliderRow(title, subtitle string, sig *ui.Signal[float64], lo, hi, step float64, unit string, pal visualPalette, onChange func(float64)) func(s.Attr) {
	return settingsSliderRowDisabled(title, subtitle, sig, lo, hi, step, unit, false, pal, onChange)
}

func settingsSliderRowDisabled(title, subtitle string, sig *ui.Signal[float64], lo, hi, step float64, unit string, disabled bool, pal visualPalette, onChange func(float64)) func(s.Attr) {
	return func(radius s.Attr) {
		settingsRowShell(radius, disabled, pal, func() {
			settingsRowLabel(title, subtitle, pal)
			ui.Row().Style(s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
				ui.Box().Style(s.Width(160), s.NoShrink(true)).Children(func() {
					cb := onChange
					if disabled {
						cb = nil
					}
					m3ThickSlider(sig, lo, hi, step, 16, 36, title, pal, cb)
				})
				ui.Text(func() string {
					return fmt.Sprintf("%.0f%s", sig.Get(), unit)
				}).Style(
					s.MinWidth(48), s.FontSize(14), s.FontWeight(s.Medium),
					s.TextColor(pal.OnSurfaceVariant), s.TextAlign(s.End), s.NoWrap(true),
				)
			})
		})
	}
}

func settingsTextRow(title, subtitle, placeholder string, sig *ui.Signal[string], maxW float32, disabled bool, pal visualPalette, onCommit func(string)) func(s.Attr) {
	return func(radius s.Attr) {
		op := float32(1.0)
		if disabled {
			op = 0.50
		}
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), radius,
			s.Background(pal.SurfaceContainerLow), s.Opacity(op),
			ui.Animate(trSegRowMorph),
		).Children(func() {
			settingsRowLabel(title, subtitle, pal)
			cb := onCommit
			if disabled {
				cb = nil
			}
			m3TextField(sig, placeholder, maxW, pal, cb)
		})
	}
}

func settingsNoticeRow(icon *ui.SVG, title string, bullets []string, radius s.Attr, pal visualPalette) {
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(14, 16), s.Gap(12), radius,
		s.Background(pal.PrimaryContainer), s.BorderWidth(1), s.BorderColor(pal.Primary.Alpha(0.30)),
		s.Align(s.Start),
	).Children(func() {
		ui.Row().Style(
			s.Size(28), s.Radius(14), s.NoShrink(true),
			s.Background(pal.Primary.Alpha(0.16)), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(pal.Primary))
		})
		ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(pal.OnPrimaryContainer))
			for _, b := range bullets {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Size(4), s.Radius(2), s.Background(pal.Primary), s.NoShrink(true))
					ui.Text(b).Style(s.FontSize(12), s.TextColor(pal.OnPrimaryContainer.Alpha(0.88)), s.LineHeight(1.38))
				})
			}
		})
	})
}

// ---------- Section 1: 常规设置 ----------

func (a *App) settingsGeneral(pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("语言", true, pal)
		m3SegList([]func(s.Attr){
			settingsSelectRow("语言", "应用界面显示语言", func() string { return a.lang.Get() }, []selectOption{
				{"zh-CN", "简体中文(Simplified Chinese)"},
				{"zh-TW", "繁體中文（台灣）(Traditional Chinese, Taiwan)"},
				{"zh-HK", "繁體中文（香港）(Traditional Chinese, Hong Kong)"},
				{"ja", "日本語(Japanese)"},
				{"ko", "한국어(Korean)"},
				{"en", "English(English)"},
				{"fr", "Français(French)"},
				{"ru", "Русский(Russian)"},
			}, pal, func(v string) {
				a.setLanguage(v)
			}),
		})

		settingsGroupHeader("应用名称", false, pal)
		m3SegList([]func(s.Attr){
			settingsSelectRow("应用名称", "选择程序内和系统显示的品牌名称", func() string { return a.appDisplayName.Get() }, []selectOption{
				{"project", "Project Carminium"},
				{"zh", "茜草音乐"},
			}, pal, func(v string) {
				if v == a.appDisplayName.Peek() {
					return
				}
				a.settings.AppDisplayName = v
				a.appDisplayName.Set(v)
				a.saveSettings()
				a.refreshWindowTitle()
				a.openConfirm(
					"需要重启应用",
					"更改显示名称后需要重启，才能让任务栏、系统托盘等位置同步更新。",
					"重启应用", "稍后",
					func() { a.showToast("请重新启动 Project Carminium 以完整生效") },
				)
			}),
		})

		a.fileAssociationSettings(pal)
		settingsGroupHeader("媒体库", false, pal)
		m3SegList([]func(s.Attr){
			settingsToggleRow("自动扫描和刷新媒体库", "监视本地文件夹的变化，并定期刷新远程媒体库。此功能可能占用较多处理器、磁盘和网络资源，默认关闭。", a.autoRefresh, pal, func(v bool) {
				a.settings.LibraryAutoRefresh = v
				a.saveSettings()
				if v {
					_ = StartBackground(a)
				} else {
					StopBackground(a)
				}
			}),
			settingsTextRow("歌手分隔符", "输入的每个字符都作为分隔符；同时自动识别 feat.、ft.、vs.、with", ";", a.artistSep, 320, false, pal, func(v string) {
				a.settings.ArtistSeparators = v
				a.saveSettings()
			}),
			settingsToggleRow("智能专辑分组", "当同一张唱片因标签差异被拆分为多个艺术家时，将其合并显示。判定条件为专辑名相同且艺人集合有交集", a.albumSmartGroup, pal, func(v bool) {
				a.settings.AlbumSmartGrouping = v
				a.saveSettings()
				a.visualRev.Update(func(n int) int { return n + 1 })
			}),
			settingsToggleRow("标注中文译名", "简体中文下，到网易云音乐、QQ 音乐查询非中文曲目的中文译名，并标在标题旁。首次会在后台逐条查询，需要一点时间才会陆续出现。", a.titleTrans, pal, func(v bool) {
				a.settings.TitleTranslation = v
				a.saveSettings()
				if v {
					a.startTitleTranslationWorker()
				}
			}),
		})
	})
}

// ---------- Section 2: 外观设置 ----------

func (a *App) settingsAppearance(pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("主题与配色", true, pal)
		m3SegList([]func(s.Attr){
			settingsSelectRow("深色模式", "选择跟随系统主题，或指定应用使用的主题", func() string { return a.themeMode.Get() }, []selectOption{
				{"system", "跟随系统"},
				{"light", "浅色模式"},
				{"dark", "深色模式"},
			}, pal, func(v string) {
				a.setThemeMode(v)
			}),
			settingsSelectRow("莫奈配色方案", "从封面提取主色时所使用的调色板生成方式", func() string { return a.colorScheme.Get() }, []selectOption{
				{"tonal_spot", "重点色"},
				{"fidelity", "保真"},
				{"monochrome", "灰度单色"},
				{"neutral", "中性"},
				{"vibrant", "鲜艳"},
				{"expressive", "表现力"},
				{"content", "内容取色"},
				{"rainbow", "彩虹"},
				{"fruit_salad", "果色"},
			}, pal, func(v string) {
				a.settings.ColorScheme = v
				a.colorScheme.Set(v)
				a.refreshMonetPalette()
				a.saveSettings()
			}),
			settingsSelectRow("取色规范版本", "Material You 取色算法的版本。2025 版采用 Material 3 Expressive 规范，色彩更鲜艳，表面色阶更细致", func() string { return a.colorSpec.Get() }, []selectOption{
				{"2021", "2021（经典）"},
				{"2025", "2025（Expressive）"},
			}, pal, func(v string) {
				a.settings.ColorSpec = v
				a.colorSpec.Set(v)
				a.refreshMonetPalette()
				a.saveSettings()
			}),
			settingsSelectRow("莫奈取色来源", "动态主题色彩的提取来源", func() string { return a.monetSource.Get() }, []selectOption{
				{"album_cover", "歌曲专辑封面"},
				{"system_wallpaper", "系统壁纸"},
			}, pal, func(v string) {
				a.settings.MonetSource = v
				a.monetSource.Set(v)
				a.refreshMonetPalette()
				a.saveSettings()
			}),
			settingsToggleRow("亚克力模糊窗口背景", "使桌面透过磨砂效果的窗口背景显示，并叠加当前主题色（仅 Windows 11）。开启后，全窗口视图不再显示流体背景", a.acrylicOn, pal, func(v bool) {
				a.settings.AcrylicBackground = v
				a.applyAcrylic(v)
				a.saveSettings()
			}),
			settingsSelectRow("标题栏窗口按钮图标", "在 Windows 11 上选择最小化、最大化与关闭按钮的图标风格", func() string { return a.titlebarIconStyle.Get() }, []selectOption{
				{"segoe", "Segoe Fluent 图标（默认）"},
				{"material", "Material 图标"},
			}, pal, func(v string) {
				a.settings.TitlebarIconStyle = v
				a.titlebarIconStyle.Set(v)
				a.saveSettings()
			}),
		})

		settingsGroupHeader(a.T("settings.group.motion"), false, pal)
		m3SegList([]func(s.Attr){
			settingsToggleRow(a.T("settings.reduceMotion.label"), a.T("settings.reduceMotion.sub"), a.reduceMotion, pal, func(v bool) {
				a.settings.ReduceMotion = v
				a.saveSettings()
			}),
		})
		settingsGroupHeader(a.T("settings.group.sidebar"), false, pal)
		m3SegList([]func(s.Attr){
			settingsSelectRow(a.T("settings.sidebarPlaylists.label"), a.T("settings.sidebarPlaylists.sub"), a.navPlaylistsMode.Get, []selectOption{
				{"inline", a.T("settings.sidebarPlaylists.inline")}, {"menu", a.T("settings.sidebarPlaylists.menu")},
			}, pal, func(v string) {
				a.settings.NavPlaylistsMode = v
				a.navPlaylistsMode.Set(v)
				a.playlistsMenuOp.Set(false)
				a.saveSettings()
			}),
		})
		settingsGroupHeader("正在播放界面", false, pal)
		m3SegList([]func(s.Attr){
			settingsToggleRow("圆形专辑封面", "播放界面中的专辑封面以圆形显示", a.circularCover, pal, func(v bool) {
				a.settings.CircularCover = v
				a.saveSettings()
			}),
			settingsSelectRow("正在播放页面布局", "设置歌曲信息与专辑封面的上下排列顺序；进度条始终位于底部", func() string { return a.npInfoPos.Get() }, []selectOption{
				{"below_cover", "专辑图在上"},
				{"above_cover", "歌曲信息在上"},
			}, pal, func(v string) {
				a.settings.NowPlayingInfoPosition = v
				a.npInfoPos.Set(v)
				a.saveSettings()
			}),
			settingsSelectRow(a.T("settings.npFullscreenLayout.label"), a.T("settings.npFullscreenLayout.sub"), a.npLayout.Get, []selectOption{
				{"compact", a.T("settings.npFullscreenLayout.compact")}, {"fill", a.T("settings.npFullscreenLayout.fill")},
			}, pal, func(v string) {
				a.settings.NPFullscreenLayout = v
				a.npLayout.Set(v)
				a.saveSettings()
			}),
			settingsToggleRow("波浪进度条", "开启时进度条以波浪形态流动，关闭时为平面进度条", a.waveProgress, pal, func(v bool) {
				a.settings.WaveProgress = v
				a.saveSettings()
			}),
			settingsToggleRow("在播放控制按钮的位置显示歌词", "关闭后，底部栏中间始终显示播放控制按钮，不再显示当前歌词", a.miniLyrics, pal, func(v bool) {
				a.settings.MiniPlayerLyrics = v
				a.saveSettings()
			}),
			settingsToggleRow("显示音质标识", "在正在播放页进度条下方的时间之间显示当前曲目的音质（标准 / 无损 / 高解析度无损 / Dolby Atmos）", a.showQuality, pal, func(v bool) {
				a.settings.ShowQuality = v
				a.backend.qualityEnabled.Store(v)
				a.saveSettings()
			}),
			settingsSelectRow(a.T("settings.npBackgroundMode.label"), a.T("settings.npBackgroundMode.sub"), a.npBgMode.Get, []selectOption{
				{"cover", a.T("np.bgMode.cover")}, {"material", a.T("np.bgMode.material")},
				{"nomand", a.T("np.bgMode.nomand")}, {"solid", a.T("np.bgMode.solid")},
			}, pal, func(v string) {
				a.settings.NowPlayingBackgroundMode = v
				a.npBgMode.Set(v)
				a.saveSettings()
			}),
			settingsSelectRow(a.T("settings.nomandBgEffect.label"), a.T("settings.nomandBgEffect.sub"), a.nomandEffect.Get, []selectOption{
				{"dithering", a.T("settings.nomandBgEffect.dithering")}, {"halftone-dots", a.T("settings.nomandBgEffect.halftoneDots")},
				{"fluted-glass", a.T("settings.nomandBgEffect.flutedGlass")}, {"lens-distortion", a.T("settings.nomandBgEffect.lensDistortion")},
				{"paper-texture", a.T("settings.nomandBgEffect.paperTexture")},
			}, pal, func(v string) {
				a.settings.NomandBGEffect = v
				a.nomandEffect.Set(v)
				a.saveSettings()
			}),
			settingsToggleRow(a.T("settings.dynamicCover.label"), a.T("settings.dynamicCover.sub"), a.dynamicCover, pal, func(v bool) {
				a.settings.DynamicCover = v
				a.saveSettings()
			}),
			settingsToggleRow("视频背景", "当媒体库中存在与歌曲同名的视频文件时，使用该视频作为正在播放页面的背景（仅在全窗口视图中生效）", a.videoBg, pal, func(v bool) {
				a.settings.VideoBackground = v
				a.saveSettings()
			}),
			settingsSelectRow("默认恢复视图", "从底部栏展开时默认打开的视图", func() string { return a.npDefaultView.Get() }, []selectOption{
				{"side", "侧边视图"},
				{"fullscreen", "全窗口视图"},
			}, pal, func(v string) {
				a.settings.NowPlayingDefaultView = v
				a.npDefaultView.Set(v)
				a.saveSettings()
			}),
		})

		// Standalone .settings-row-full.settings-np-secondary card
		ui.Column().Style(
			s.Width(s.Fill), s.Margin(6, 0, 0, 0), s.Padding(14, 16), s.Gap(12),
			s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLow),
		).Children(func() {
			settingsRowLabel("正在播放功能区", "自定义正在播放界面下方显示的功能按钮，最多 5 个", pal)
			acts := a.npSecondaryActions.Get()
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				for _, id := range acts {
					for _, spec := range npSecondaryCatalog {
						if spec.id == id {
							ui.Row().Style(
								s.Height(32), s.Padding(0, 12), s.Gap(6), s.Radius(16),
								s.Align(s.Center), s.Background(pal.SecondaryContainer), s.TextColor(pal.OnSecondaryContainer),
							).Children(func() {
								ui.Icon(spec.icon).Style(s.Width(16), s.Height(16))
								ui.Text(spec.label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.NoWrap(true))
							})
							break
						}
					}
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(fmt.Sprintf("已选 %d / 5", len(acts))).Style(s.FontSize(12.5), s.TextColor(pal.OnSurfaceVariant))
				m3PillButtonPal("编辑", iconEdit, buttonOutlined, pal, func() {
					a.npActionsEditorOp.Set(true)
				})
			})
		})
	})
}

// ---------- Section 3: 字体设置 ----------

func (a *App) settingsFont(pal visualPalette) {
	customOn := a.customFont.Get()
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("自定义字体", true, pal)
		m3SegList([]func(s.Attr){
			settingsToggleRow("启用自定义字体", "总开关。开启后下方的界面字体与歌词字体设置才会生效；关闭时使用内置字体规则集", a.customFont, pal, func(v bool) {
				a.settings.CustomFontEnabled = v
				a.saveSettings()
			}),
			func(radius s.Attr) {
				// 2-column font credits table matching .settings-font-credits-grid
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(14, 16), s.Gap(8), radius,
					s.Background(pal.SurfaceContainerLow),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(20)).Children(func() {
						ui.Text("字体名称").Style(s.Width(210), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurfaceVariant))
						ui.Text("版权所属").Style(s.Grow(1), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurfaceVariant))
					})
					for _, f := range embeddedFontCredits {
						ui.Row().Style(s.Width(s.Fill), s.Gap(20)).Children(func() {
							ui.Text(f.name).Style(s.Width(210), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
							ui.Text(f.copyright).Style(s.Grow(1), s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
						})
					}
				})
			},
		})

		settingsGroupHeader("界面字体", false, pal)
		m3SegList([]func(s.Attr){
			settingsTextRow("界面字体", "设置应用界面使用的字体，多个字体用逗号分隔，按先后顺序回退；留空则使用默认字体", "Google Sans Flex, Google Sans, MiSans VF, sans-serif", a.uiFontInput, 720, !customOn, pal, func(v string) {
				a.settings.UIFont = v
				a.saveSettings()
			}),
			settingsToggleRowDisabled("日语字段使用日语字体", "界面文字（歌曲名、艺术家、专辑等）中出现假名时，使用日文歌词字体，规则与日语歌词字体相同", a.uiJpFont, !customOn, pal, func(v bool) {
				a.settings.UIJapaneseFont = v
				a.saveSettings()
			}),
		})

		settingsGroupHeader("歌词字体", false, pal)
		m3SegList([]func(s.Attr){
			settingsTextRow("标准歌词字体", "以逗号分隔的字体回退顺序，例如 'Google Sans Flex, Noto Sans SC, sans-serif'", "Google Sans Flex, Google Sans, MiSans VF, sans-serif", a.lyricsFontInput, 720, !customOn, pal, func(v string) {
				a.settings.LyricsFont = v
				a.saveSettings()
			}),
			settingsTextRow("日文歌词字体", "检测到假名时启用，例如 'Yu Gothic UI, Hiragino Kaku Gothic ProN, Meiryo, sans-serif'", "Google Sans Flex, MiSans Japanese VF, MiSans VF, sans-serif", a.lyricsJPFontInput, 720, !customOn, pal, func(v string) {
				a.settings.LyricsJapaneseFont = v
				a.saveSettings()
			}),
			settingsToggleRowDisabled("日文歌词独立字体", "检测到日文歌词时使用独立字体；关闭后始终使用标准字体", a.lyricsJPDistinct, !customOn, pal, func(v bool) {
				a.settings.LyricsJapaneseDistinct = v
				a.saveSettings()
			}),
		})
	})
}

// ---------- Section 4: 播放设置 ----------

func (a *App) settingsPlayback(pal visualPalette) {
	_ = a.visualRev.Get()
	wasapiOn := a.wasapiExclusive.Get()
	spatialOn := a.spatial.Get()

	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("播放行为", true, pal)
		m3SegList([]func(s.Attr){
			settingsToggleRow("默认随机播放", "启动应用时默认启用随机播放", a.shuffle, pal, func(v bool) {
				a.settings.Shuffle = v
				a.pl.SetShuffle(v)
				a.saveSettings()
			}),
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					settingsRowLabel("恢复播放状态", "下次启动时恢复当前的播放队列和播放进度", pal)
					resumeSig := ui.NewSignal(a.settings.ResumePlayback)
					m3Switch(resumeSig, "恢复播放状态", pal, func(v bool) {
						a.settings.ResumePlayback = v
						a.saveSettings()
					})
				})
			},
			settingsToggleRow(a.T("cm.pitchFollowSpeed"), "", a.pitchFollowSpeed, pal, a.setPitchFollowSpeed),
			settingsToggleRow("AutoMix", "分析节拍、结构、能量和低频，确定退出点、进入点及重叠方式；无法可靠交叉淡化时，在条件允许的情况下采用无缝切换", a.autoMix, pal, func(v bool) {
				a.settings.AutoMix = v
				a.saveSettings()
			}),
			settingsToggleRow("DJ 风格过渡", "延长交叉淡化时间并加强节拍匹配，使下一首曲目像 DJ 混音一样衔接。启用后会自动开启智能混音", a.radicalTrans, pal, func(v bool) {
				a.settings.RadicalTransitions = v
				if v {
					a.settings.AutoMix = true
					a.autoMix.Set(true)
				}
				a.saveSettings()
			}),
		})

		settingsGroupHeader("音频输出", false, pal)
		outputItems := []func(s.Attr){
			settingsToggleRow("Windows 音频会话 API 独占模式", "绕过 Windows 音频引擎，直接占用输出设备播放，以降低延迟并实现位完美输出。切换后立即生效，无需重启", a.wasapiExclusive, pal, func(v bool) {
				// Revert until confirmed, matching Electron confirmExclusiveSwitch
				a.wasapiExclusive.Set(!v)
				title := "切换到 WASAPI 独占模式"
				body := "独占模式会直接占用当前音频输出设备，其他应用将暂时无法发声，且部分音效将被绕过。确定切换吗？"
				if !v {
					title = "切回共享模式"
					body = "将音频输出切换回 Windows 共享混音器模式。确定切换吗？"
				}
				a.openConfirm(title, body, "切换", "取消", func() {
					a.wasapiExclusive.Set(v)
					a.settings.WasapiExclusive = v
					a.saveSettings()
					a.applyAudioOutputSettings()
					if v {
						a.showToast("已切换到 WASAPI 独占模式")
					} else {
						a.showToast("已切回共享模式")
					}
				})
			}),
		}
		if wasapiOn {
			outputItems = append(outputItems, func(radius s.Attr) {
				settingsNoticeRow(iconPriorityHigh, "独占模式下不可用的功能", []string{
					"应用内均衡器、压限器、人声优化与空间音频等 DSP 音效可能受采样率直通限制",
					"系统音量混音器与控制中心音量调节无法单独控制本应用",
					"其他应用程序在同一音频输出设备上的声音将被静音",
					"切换音频输出设备前需先退出独占模式",
				}, radius, pal)
			})
		}
		devOpts := []selectOption{{"default", "系统默认设备"}}
		for _, dev := range a.audioDevices.Get() {
			if strings.TrimSpace(dev.Name) != "" {
				devOpts = append(devOpts, selectOption{Value: dev.Name, Label: dev.Name})
			}
		}
		outputItems = append(outputItems, settingsSelectRowDisabled("输出设备", "选择当前使用的音频播放设备", func() string {
			if a.audioDevice.Get() == "" {
				return "default"
			}
			return a.audioDevice.Get()
		}, devOpts, wasapiOn, pal, func(v string) {
			if v == "default" {
				a.settings.AudioOutputDevice = ""
				a.audioDevice.Set("")
			} else {
				a.settings.AudioOutputDevice = v
				a.audioDevice.Set(v)
			}
			a.saveSettings()
			a.applyAudioOutputSettings()
		}))
		m3SegList(outputItems)

		settingsGroupHeader("音效", false, pal)
		m3SegList([]func(s.Attr){
			settingsToggleRow("均衡器", "启用 16 段图形均衡器，调整各频段增益", a.eqEnabled, pal, func(v bool) {
				a.settings.EQEnabled = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
		})

		// Standalone .settings-row-full.settings-eq-fullwidth: 16 vertical sliders (25..20k)
		ui.Row().Style(
			s.Width(s.Fill), s.Margin(6, 0, 6, 0), s.Padding(18, 16), s.Gap(4),
			s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLow), s.Align(s.Center), s.Justify(s.SpaceBetween),
		).Children(func() {
			for i := 0; i < 16; i++ {
				idx := i
				m3VerticalEQSlider(eqBandLabels[idx], a.eqBandSigs[idx], pal, func(db float64) {
					if len(a.settings.EQBands) != 16 {
						a.settings.EQBands = make([]float64, 16)
					}
					a.settings.EQBands[idx] = db
					a.pushDSPConfig()
					a.saveSettings()
				})
			}
		})

		m3SegList([]func(s.Attr){
			settingsToggleRow("二次低音补偿", "启用低频增强，将 80 Hz 以下频段的增益提高 6 dB", a.dynamicBass, pal, func(v bool) {
				a.settings.DynamicBass = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
			settingsToggleRow("压限器", "启用动态压缩，防止音频过载失真", a.compressor, pal, func(v bool) {
				a.settings.CompressorEnabled = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
			settingsToggleRow("音量标准化", "测量每首曲目的响度（EBU R128）并自动统一，避免切歌时音量忽大忽小。首次播放时将在后台分析，结果会缓存", a.volumeNorm, pal, func(v bool) {
				a.settings.VolumeNormalization = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
			settingsSelectRow("目标响度", "所有曲目统一到的目标响度，数值越小音量越低", func() string { return a.settings.VolumeNormalizationTarget }, []selectOption{
				{"-23", "-23 LUFS · 广播"},
				{"-18", "-18 LUFS · ReplayGain"},
				{"-16", "-16 LUFS · 移动端"},
				{"-14", "-14 LUFS · 流媒体"},
			}, pal, func(v string) {
				a.settings.VolumeNormalizationTarget = v
				a.pushDSPConfig()
				a.saveSettings()
				a.visualRev.Update(func(n int) int { return n + 1 })
			}),
			settingsToggleRow("听力保护", "衰减可能损伤听力的高频段，并限制最大输出音量。即使将音量调至最大，也不会损伤听力", a.hearingProtect, pal, func(v bool) {
				a.settings.HearingProtection = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
			settingsToggleRow("人声优化", "衰减中低频的浑浊感，提升人声的清晰度和高频的空气感，使人声更加清澈", a.vocalEnhance, pal, func(v bool) {
				a.settings.VocalEnhance = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
			settingsToggleRow("吉他友好", "增强拨片的冲击力和中高频的穿透力，使电吉他声音更加清晰锐利", a.guitarFriendly, pal, func(v bool) {
				a.settings.GuitarFriendly = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
			settingsToggleRow(a.T("settings.vbe.label"), a.T("settings.vbe.sub"), a.vbe, pal, func(v bool) {
				a.settings.VBEEnabled = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
			settingsSliderRow(a.T("settings.vbeAmount.label"), a.T("settings.vbeAmount.sub"), a.vbeAmount, 0, 100, 5, "%", pal, func(v float64) {
				a.settings.VBEAmount = int(math.Round(v))
				a.pushDSPConfig()
				a.saveSettings()
			}),
		})

		settingsGroupHeader(a.T("np.vocalControl"), false, pal)
		m3SegList(a.vocalRows(pal))
		settingsGroupHeader("多声道空间化", false, pal)
		spatialItems := []func(s.Attr){
			settingsToggleRow("多声道空间化", "使 5.1 / 7.1 等多声道音频在耳机上呈现头外声场；立体声和单声道音频不受影响", a.spatial, pal, func(v bool) {
				a.settings.SpatialAudio = v
				a.pushDSPConfig()
				a.saveSettings()
			}),
		}
		if spatialOn {
			spatialItems = append(spatialItems,
				func(radius s.Attr) {
					settingsNoticeRow(iconGraphicEq, "仅对多声道素材生效", []string{
						"仅当音频包含 5.1 / 7.1 等多声道轨道时启用双耳头外化渲染",
						"普通双声道立体声与单声道曲目保持原样直通，不做额外混响染色",
						"建议搭配头戴式或入耳式耳机以获得最佳声场纵深体验",
					}, radius, pal)
				},
				settingsSliderRow("空间强度", "多声道空间化处理的整体混合强度", a.spatialInt, 0, 100, 5, "%", pal, func(v float64) {
					a.settings.SpatialIntensity = int(math.Round(v))
					a.pushDSPConfig()
					a.saveSettings()
				}),
				settingsSliderRow("头外化强度", "模拟声音来自头部前方的自然听感", a.spatialExt, 0, 100, 5, "%", pal, func(v float64) {
					a.settings.SpatialExternalization = int(math.Round(v))
					a.pushDSPConfig()
					a.saveSettings()
				}),
				settingsSliderRow("声场宽度", "控制左右声像分离度与横向展宽比例", a.spatialWidth, 50, 150, 5, "%", pal, func(v float64) {
					a.settings.SpatialWidth = int(math.Round(v))
					a.pushDSPConfig()
					a.saveSettings()
				}),
				settingsSliderRow("纵深", "增强前后方声源的距离层次感", a.spatialDepth, 0, 100, 5, "%", pal, func(v float64) {
					a.settings.SpatialDepth = int(math.Round(v))
					a.pushDSPConfig()
					a.saveSettings()
				}),
				settingsSliderRow("虚拟房间大小", "调整虚拟听音空间的容积尺寸", a.spatialRoom, 0, 100, 5, "%", pal, func(v float64) {
					a.settings.SpatialRoom = int(math.Round(v))
					a.pushDSPConfig()
					a.saveSettings()
				}),
				settingsSliderRow("早期反射量", "控制墙壁一次反射声的清晰度与比例", a.spatialRefl, 0, 100, 5, "%", pal, func(v float64) {
					a.settings.SpatialReflections = int(math.Round(v))
					a.pushDSPConfig()
					a.saveSettings()
				}),
				settingsSliderRow("房间尾音", "调整后期混响衰减尾音的柔和度", a.spatialTail, 0, 100, 5, "%", pal, func(v float64) {
					a.settings.SpatialTail = int(math.Round(v))
					a.pushDSPConfig()
					a.saveSettings()
				}),
			)
		}
		m3SegList(spatialItems)
	})
}

// ---------- Section 5: 歌词设置 ----------

func (a *App) settingsLyrics(pal visualPalette) {
	dLrcOn := a.desktopLyrics.Get()
	dLrcDouble := a.dLrcDoubleLine.Get()

	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("排版与显示", true, pal)
		m3SegList([]func(s.Attr){
			settingsToggleRow("歌词渐进模糊", "距离当前播放行越远的歌词越模糊，当前行保持清晰", a.lyricsBlur, pal, func(v bool) {
				a.settings.LyricsProgressiveBlur = v
				a.saveSettings()
			}),
			settingsToggleRow("歌词居中排版", "歌词文字居中显示，关闭则左对齐", a.lyricsCenter, pal, func(v bool) {
				a.settings.LyricsCenter = v
				a.saveSettings()
			}),
			settingsToggleRow(a.T("np.toggleFurigana"), "", a.lyricsShowFurigana, pal, func(v bool) {
				a.settings.LyricsShowFurigana = v
				a.saveSettings()
				a.syncDesktopLyricsWindow()
				a.syncTaskbarLyricsWindow()
			}),
			settingsSliderRow("歌词字体大小", "调整歌词文字大小", a.lyricsFontSize, 12, 28, 1, "px", pal, func(v float64) {
				a.settings.LyricsFontSize = int(math.Round(v))
				a.saveSettings()
			}),
		})

		// Desktop Lyrics: master switch lives in titlebar overflow menu; child rows dim when off
		settingsGroupHeader("桌面歌词", false, pal)
		dlItems := []func(s.Attr){
			settingsToggleRow("启用桌面歌词", "在桌面顶层显示独立悬浮歌词窗口", a.desktopLyrics, pal, func(v bool) {
				a.settings.DesktopLyrics = v
				a.saveSettings()
				a.syncDesktopLyricsWindow()
			}),
			settingsSliderRowDisabled("字号", "桌面歌词的字号，窗口高度会随字号自动调整", a.dLrcFontSize, 24, 72, 2, "px", !dLrcOn, pal, func(v float64) {
				a.settings.DesktopLyricsFontSize = int(math.Round(v))
				a.saveSettings()
				a.syncDesktopLyricsWindow()
			}),
			settingsSliderRowDisabled("窗口宽度", "桌面歌词窗口的宽度，调整时窗口中心位置保持不变", a.dLrcWidth, 400, 1600, 20, "px", !dLrcOn, pal, func(v float64) {
				a.settings.DesktopLyricsWidth = int(math.Round(v))
				a.saveSettings()
				a.syncDesktopLyricsWindow()
			}),
			func(radius s.Attr) {
				settingsRowShell(radius, !dLrcOn, pal, func() {
					settingsRowLabel("对齐方式", "歌词文字在窗口内的水平对齐", pal)
					m3ButtonGroup(func() string { return a.settings.DesktopLyricsAlign }, []selectOption{
						{"left", "左对齐"},
						{"center", "居中"},
						{"right", "右对齐"},
					}, pal, func(v string) {
						if !dLrcOn {
							return
						}
						a.settings.DesktopLyricsAlign = v
						a.saveSettings()
						a.visualRev.Update(func(n int) int { return n + 1 })
					})
				})
			},
			settingsSliderRowDisabled("不透明度", "整个歌词窗口的不透明度", a.dLrcOpacity, 30, 100, 5, "%", !dLrcOn, pal, func(v float64) {
				a.settings.DesktopLyricsOpacity = int(math.Round(v))
				a.saveSettings()
			}),
			settingsToggleRowDisabled("双行显示", "同时显示当前歌词与翻译或下一句", a.dLrcDoubleLine, !dLrcOn, pal, func(v bool) {
				a.settings.DesktopLyricsDoubleLine = v
				a.saveSettings()
			}),
		}
		if dLrcDouble {
			dlItems = append(dlItems, settingsToggleRowDisabled("显示翻译", "有翻译歌词时在第二行显示", a.dLrcShowTrans, !dLrcOn, pal, func(v bool) {
				a.settings.DesktopLyricsTranslation = v
				a.saveSettings()
			}))
		}
		dlItems = append(dlItems,
			settingsToggleRowDisabled("逐字高亮", "有逐字时间轴时按演唱进度染色", a.dLrcWordByWord, !dLrcOn, pal, func(v bool) {
				a.settings.DesktopLyricsWordByWord = v
				a.saveSettings()
			}),
			settingsToggleRowDisabled("锁定歌词", "锁定后鼠标可以穿过歌词窗口，不会挡住桌面操作；解锁请回到这里关闭", a.dLrcLocked, !dLrcOn, pal, func(v bool) {
				a.settings.DesktopLyricsLocked = v
				a.saveSettings()
				a.syncDesktopLyricsWindow()
			}),
		)
		m3SegList(dlItems)

		settingsGroupHeader("制作信息", false, pal)
		m3SegList([]func(s.Attr){
			settingsTextRow("歌词制作信息筛选词", "以逗号分隔的关键词。歌词中的制作信息（作词、作曲等）会被提取，并按角色分类显示在歌词末尾", "作词,作曲,制作人 Producer,混音,母带,录音", a.lyricsCreditFilt, 720, false, pal, func(v string) {
				a.settings.LyricsCreditFilters = v
				a.saveSettings()
			}),
		})
	})
}

// ---------- Section 6: 快捷键设置 ----------

func (a *App) gamepadSettings(pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		settingsGroupHeader("手柄", false, pal)
		m3SegList([]func(s.Attr){
			settingsSelectRow("确认按钮", "选择确认和取消的按钮分配（仅 DualShock/DualSense）", func() string { return a.gamepadLayout.Get() }, []selectOption{
				{"eastern", "○ 确认 / ✖ 取消"},
				{"western", "✖ 确认 / ○ 取消"},
			}, pal, func(v string) {
				a.settings.GamepadButtonLayout = v
				a.gamepadLayout.Set(v)
				a.saveSettings()
			}),
		})
	})
}

// ---------- Section 7: 服务和自动化 ----------

func (a *App) settingsServices(pal visualPalette) {
	tbOn := a.taskbarLyrics.Get()
	tbAuto := a.tbAutoMaxWidth.Get()
	rpcOn := a.discordRPC.Get()
	clientID := strings.TrimSpace(a.discordClientID.Get())

	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("系统集成", true, pal)
		m3SegList([]func(s.Attr){
			settingsToggleRow("关闭窗口后在后台运行", "单击“关闭”时将窗口收入系统托盘而不退出程序，音乐继续播放。单击托盘图标可返回窗口，右键单击可打开菜单", a.bgTray, pal, func(v bool) {
				a.settings.BackgroundTray = v
				if a.tray != nil {
					_ = a.tray.SetVisible(v)
				}
				a.saveSettings()
			}),
			settingsToggleRow("控制中心歌词", "在 Windows 媒体控制中心（SMTC）的歌曲名位置显示当前歌词行，在艺术家位置显示“歌曲名 - 艺术家”", a.smtcLyrics, pal, func(v bool) {
				a.settings.SMTCLyrics = v
				a.lastSMTCLyricIx = -2
				a.saveSettings()
				a.updateSystemNowPlaying()
			}),
			settingsToggleRow("任务栏缩略图控制按钮", "在任务栏缩略图预览下方显示“上一首 / 播放·暂停 / 下一首 / 收藏”按钮（仅适用于 Windows）", a.thumbControls, pal, func(v bool) {
				a.settings.TaskbarThumbControls = v
				a.saveSettings()
				a.updateThumbBar()
			}),
			settingsToggleRow("切歌通知", "当窗口不在前台时，每次开始播放新曲目都会推送系统通知。单击通知中的“跳过”可直接切换到下一首", a.trackNotify, pal, func(v bool) {
				a.settings.TrackNotify = v
				a.saveSettings()
			}),
		})

		settingsGroupHeader("任务栏歌词", false, pal)
		tbItems := []func(s.Attr){
			settingsToggleRow("启用任务栏歌词", "在 Windows 任务栏空闲区域直接渲染同步歌词", a.taskbarLyrics, pal, func(v bool) {
				a.settings.TaskbarLyrics = v
				a.saveSettings()
				a.syncTaskbarLyricsWindow()
			}),
			settingsSelectRowDisabled("显示位置", "任务栏歌词在任务栏上的停靠方位", func() string { return a.tbPosition.Get() }, []selectOption{
				{"auto", "自动"},
				{"left", "左侧"},
				{"right", "右侧"},
			}, !tbOn, pal, func(v string) {
				a.settings.TaskbarLyricsPosition = v
				a.tbPosition.Set(v)
				a.saveSettings()
				a.syncTaskbarLyricsWindow()
			}),
			settingsToggleRowDisabled("自动最大宽度", "根据任务栏剩余可用空间自动计算最大显示宽度", a.tbAutoMaxWidth, !tbOn, pal, func(v bool) {
				a.settings.TaskbarLyricsAutoMaxWidth = v
				a.saveSettings()
				a.syncTaskbarLyricsWindow()
			}),
		}
		if tbAuto {
			tbItems = append(tbItems, settingsToggleRowDisabled("按内容收缩", "根据当前歌词文本宽度动态收缩占用区域", a.tbAutoAdjust, !tbOn, pal, func(v bool) {
				a.settings.TaskbarLyricsAutoAdjust = v
				a.saveSettings()
				a.syncTaskbarLyricsWindow()
			}))
		} else {
			tbItems = append(tbItems, settingsSliderRowDisabled("最大宽度", "手动指定任务栏歌词的最大宽度", a.tbMaxWidth, 200, 800, 20, "px", !tbOn, pal, func(v float64) {
				a.settings.TaskbarLyricsMaxWidth = int(math.Round(v))
				a.saveSettings()
				a.syncTaskbarLyricsWindow()
			}))
		}
		tbItems = append(tbItems,
			settingsSliderRowDisabled("左边距", "任务栏歌词与左侧元素之间的间距", a.tbLeftMargin, 0, 500, 5, "px", !tbOn, pal, func(v float64) {
				a.settings.TaskbarLyricsLeftMargin = int(math.Round(v))
				a.saveSettings()
				a.syncTaskbarLyricsWindow()
			}),
			settingsSliderRowDisabled("右边距", "任务栏歌词与右侧元素之间的间距", a.tbRightMargin, 0, 500, 5, "px", !tbOn, pal, func(v float64) {
				a.settings.TaskbarLyricsRightMargin = int(math.Round(v))
				a.saveSettings()
				a.syncTaskbarLyricsWindow()
			}),
			settingsSelectRowDisabled("配色模式", "任务栏歌词文字的颜色适配方式", func() string { return a.tbColorMode.Get() }, []selectOption{
				{"taskbar", "跟随任务栏"},
				{"taskbarInverse", "跟随任务栏（反色）"},
				{"light", "浅色"},
				{"dark", "深色"},
			}, !tbOn, pal, func(v string) {
				a.settings.TaskbarLyricsColorMode = v
				a.tbColorMode.Set(v)
				a.saveSettings()
			}),
			settingsToggleRowDisabled("悬停时显示背景", "鼠标移到任务栏歌词上时显示半透明背景卡片", a.tbShowBg, !tbOn, pal, func(v bool) {
				a.settings.TaskbarLyricsBackground = v
				a.saveSettings()
			}),
			settingsSliderRowDisabled("字号", "任务栏歌词字体大小", a.tbFontSize, 12, 20, 1, "px", !tbOn, pal, func(v float64) {
				a.settings.TaskbarLyricsFontSize = int(math.Round(v))
				a.saveSettings()
			}),
			settingsSliderRowDisabled("字重", "任务栏歌词字体粗细", a.tbFontWeight, 100, 900, 100, "", !tbOn, pal, func(v float64) {
				a.settings.TaskbarLyricsFontWeight = int(math.Round(v))
				a.saveSettings()
			}),
			settingsToggleRowDisabled("显示专辑封面", "在任务栏歌词左侧显示缩略专辑封面", a.tbShowCover, !tbOn, pal, func(v bool) {
				a.settings.TaskbarLyricsShowCover = v
				a.saveSettings()
			}),
			settingsToggleRowDisabled("逐字高亮", "有逐字时间轴时按演唱进度染色", a.tbWordByWord, !tbOn, pal, func(v bool) {
				a.settings.TaskbarLyricsWordByWord = v
				a.saveSettings()
			}),
			settingsToggleRowDisabled("双行显示", "同时显示当前歌词与翻译或下一句", a.tbDoubleLine, !tbOn, pal, func(v bool) {
				a.settings.TaskbarLyricsDoubleLine = v
				a.saveSettings()
			}),
			settingsToggleRowDisabled("显示翻译", "有翻译歌词时在第二行显示", a.tbShowTrans, !tbOn, pal, func(v bool) {
				a.settings.TaskbarLyricsTranslation = v
				a.saveSettings()
			}),
		)
		m3SegList(tbItems)

		settingsGroupHeader("Discord Rich Presence", false, pal)
		statusText := a.discordStatus.Get()
		statusDot := pal.Outline
		if rpcOn {
			if statusText == "已连接" {
				statusDot = pal.Primary
			} else if clientID == "" || strings.Contains(statusText, "未连接") {
				statusDot = pal.Error
			} else {
				statusDot = pal.Tertiary
			}
		}
		m3SegList([]func(s.Attr){
			settingsToggleRow("启用 Discord Rich Presence", "在 Discord 个人资料中展示当前正在收听的曲目与播放进度", a.discordRPC, pal, func(v bool) {
				if v && strings.TrimSpace(a.discordClientID.Peek()) == "" {
					a.showToast("请先填写 Discord Application ID")
				}
				a.settings.DiscordRPC = v
				a.saveSettings()
				a.syncDiscordRPC()
			}),
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					settingsRowLabel("获取 Application ID", "前往 Discord Developer Portal 创建应用并复制 Application ID", pal)
					m3PillButtonPal("打开开发者门户", iconOpenInNew, buttonOutlined, pal, func() {
						openExternalURL("https://discord.com/developers/applications")
					})
				})
			},
			settingsTextRow("Discord Application ID", "用于连接 Discord IPC 的应用 ID", "1234567890123456789", a.discordClientID, 320, false, pal, func(v string) {
				a.settings.DiscordRPCClientID = strings.TrimSpace(v)
				a.saveSettings()
				a.syncDiscordRPC()
			}),
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					settingsRowLabel("连接状态", "当前 Discord Rich Presence 连接状态", pal)
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
						ui.Box().Style(s.Size(8), s.Radius(4), s.Background(statusDot))
						ui.Text(statusText).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant))
					})
				})
			},
			settingsToggleRow("暂停时显示", "暂停播放时仍在 Discord 状态栏保留当前曲目信息", a.discordPaused, pal, func(v bool) {
				a.settings.DiscordRPCShowPaused = v
				a.saveSettings()
				a.syncDiscordRPC()
			}),
			settingsTextRow("简略状态格式", "支持 {title}、{artist}、{album_artist}、{album} 变量占位符", "{artist}", a.discordBriefFmt, 320, false, pal, func(v string) {
				a.settings.DiscordRPCBriefFormat = v
				a.saveSettings()
				a.syncDiscordRPC()
			}),
		})

		settingsGroupHeader("外部应用", false, pal)
		m3SegList([]func(s.Attr){
			func(radius s.Attr) {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), radius,
					s.Background(pal.SurfaceContainerLow),
				).Children(func() {
					settingsRowLabel("音乐标签编辑应用", "外部标签编辑器（如 Mp3tag）的可执行文件路径，用于从曲目右键菜单中调用以编辑元数据", pal)
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						m3TextField(a.tagEditorPath, `C:\Program Files\Mp3tag\Mp3tag.exe`, 520, pal, func(v string) {
							a.settings.TagEditorPath = strings.TrimSpace(v)
							a.saveSettings()
						})
						m3PillButtonPal("浏览", iconFolder, buttonOutlined, pal, func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择音乐标签编辑器"})
							if err == nil && len(paths) > 0 {
								a.tagEditorPath.Set(paths[0])
								a.settings.TagEditorPath = paths[0]
								a.saveSettings()
							}
						})
					})
				})
			},
		})
	})
}

// ---------- Section 8: 内存和存储 ----------

func (a *App) settingsSystem(pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("缓存", true, pal)
		m3SegList([]func(s.Attr){
			func(radius s.Attr) {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), radius,
					s.Background(pal.SurfaceContainerLow),
				).Children(func() {
					settingsRowLabel("缓存文件夹位置", "封面和艺术家图片等缓存文件的存放位置。默认保存在应用数据目录", pal)
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						m3TextField(a.cacheDirInput, "默认", 520, pal, func(v string) {
							a.migrateCacheDir(v)
							if a.settings.CacheDir == "" {
								a.showToast("缓存已恢复到默认位置")
							} else {
								a.showToast("缓存已移动到新位置")
							}
						})
						m3PillButtonPal("浏览", iconFolder, buttonOutlined, pal, func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择缓存目录", Directory: true})
							if err == nil && len(paths) > 0 {
								a.migrateCacheDir(paths[0])
								a.showToast("缓存已移动到新位置")
							}
						})
					})
				})
			},
			settingsToggleRow("远端流媒体库缓存", "播放远端曲目时保存到本地缓存区，再次播放无需重新下载", a.streamCacheOn, pal, func(v bool) {
				a.settings.StreamCacheEnabled = v
				a.saveSettings()
				a.cacheRev.Update(func(n int) int { return n + 1 })
			}),
			settingsSliderRow("缓存区大小上限", "超出上限后，按最久未使用的顺序自动清理", a.streamCacheMB, 128, 20480, 128, " MB", pal, func(v float64) {
				a.settings.StreamCacheLimitMB = int(math.Round(v))
				if a.streamCache != nil {
					a.streamCache.SetLimit(int64(a.settings.StreamCacheLimitMB) << 20)
				}
				a.saveSettings()
				a.cacheRev.Update(func(n int) int { return n + 1 })
			}),
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					usageSub := a.streamCacheUsageText()
					settingsRowLabel("缓存区占用", usageSub, pal)
					m3PillButtonPal("清空", iconDelete, buttonOutlined, pal, func() {
						a.openConfirm("清空流媒体缓存？", "将删除所有已缓存的远端音频和封面文件，下次播放时需要重新下载。", "清空", "取消", func() {
							a.clearStreamCache()
						})
					})
				})
			},
		})
	})
}

// ---------- Section 9: 其他设置 ----------

func (a *App) settingsOther(pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("初始设置", true, pal)
		m3SegList([]func(s.Attr){
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					settingsRowLabel("重新运行新手引导", "重新查看欢迎引导流程，调整语言、媒体库和个性化设置", pal)
					m3PillButtonPal("开始引导", iconRocket, buttonOutlined, pal, func() {
						a.startOnboarding(true)
					})
				})
			},
		})
	})
}

// ---------- Section 10: 关于与更新 (1:1 web/pages/about.js) ----------

func (a *App) aboutSectionContent(pal visualPalette) {
	devMode := a.debugUnlocked.Get()

	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("关于软件", true, pal)
		// Version card (.md-seglist single row .about-version-card, 28px monochrome logo + 7-click easter egg)
		m3SegList([]func(s.Attr){
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(14), s.Grow(1)).Children(func() {
						logoBtn := ui.ButtonBase().Label("Carminium 图标").OnClick(func() {
							now := time.Now()
							if now.Sub(a.aboutLogoClickAt) > 3*time.Second {
								a.aboutLogoClicks = 0
							}
							a.aboutLogoClickAt = now
							a.aboutLogoClicks++
							if a.aboutLogoClicks >= 7 {
								a.aboutLogoClicks = 0
								a.debugUnlocked.Set(true)
								a.showToast("调试模式已解锁")
								a.settingsSection.Set("debug")
							}
						}).Style(s.Size(32), s.Padding(0), s.Radius(16), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
						logoBtn.Children(func() {
							carminiumLogoStyled(28, true, pal.OnSurfaceVariant.Alpha(0.75), pal.SurfaceContainerLow)
						})
						settingsRowLabel("Carminium · MyGo", Version+" · "+codename+" · "+buildNumber, pal)
					})
					if devMode {
						ui.Row().Style(
							s.Height(26), s.Padding(0, 10), s.Radius(13),
							s.Align(s.Center), s.Background(pal.TertiaryContainer), s.TextColor(pal.OnTertiaryContainer),
						).Children(func() {
							ui.Text("DEV").Style(s.FontSize(11), s.FontWeight(s.Bold))
						})
					}
				})
			},
		})

		ui.Box().Style(s.Height(8))

		// 4 clickable chevron action rows matching about.js
		aboutChevronRow := func(title, sub string, subPrimary bool, onClick func()) func(s.Attr) {
			return func(radius s.Attr) {
				row := ui.ButtonBase().Label(title).OnClick(onClick).Style(
					s.Width(s.Fill), s.MinHeight(56), s.Padding(12, 16), s.Gap(12),
					radius, s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
					s.Background(pal.SurfaceContainerLow),
					s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
					ui.Animate(trSegRowMorph),
				)
				row.Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text(title).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						if sub != "" {
							scol := pal.OnSurfaceVariant
							if subPrimary {
								scol = pal.Primary
							}
							ui.Text(sub).Style(s.FontSize(12), s.TextColor(scol))
						}
					})
					ui.Icon(iconChevron).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnSurfaceVariant))
				})
			}
		}

		m3SegList([]func(s.Attr){
			aboutChevronRow(a.T("settings.section.update"), a.updateStatusText(), a.updates.available(), a.openUpdates),
			aboutChevronRow(a.T("about.whatsNew"), a.T("update.features.sub"), false, a.showWhatsNew),
			aboutChevronRow("查看 Release", "", false, func() {
				openExternalURL("https://github.com/Seirai-Haraguchi/Project-Carminium/releases")
			}),
			aboutChevronRow("问题反馈", "", false, func() {
				openExternalURL("https://github.com/Seirai-Haraguchi/Project-Carminium/issues")
			}),
			aboutChevronRow("诊断信息", "", false, func() {
				var ms runtime.MemStats
				runtime.ReadMemStats(&ms)
				cwd, _ := os.Getwd()
				host, _ := os.Hostname()
				info := fmt.Sprintf(
					"SystemOsVersion: %s\nSystemOsArch: %s\nSystemDeviceName: %s\nAppDataDirectory: %s\nAppCurrentDirectory: %s\nAppCurrentMemoryUsage: %.1f MB\nGoRuntimeVersion: %s\nLibraryTrackCount: %d",
					runtime.GOOS, runtime.GOARCH, host, a.dataDir, cwd,
					float64(ms.Alloc)/(1024*1024), runtime.Version(), len(a.tracks.Peek()),
				)
				a.openInfoDialog("诊断信息", info, true)
			}),
		})

		settingsGroupHeader("社区与资讯", false, pal)
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			linkCard := func(title string, icon *ui.SVG, url string) {
				card := ui.ButtonBase().Label(title).OnClick(func() {
					openExternalURL(url)
				}).Style(
					s.Grow(1), s.Height(64), s.Padding(0, 18), s.Gap(12),
					s.Radius(shapeLarge), s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
					s.Background(pal.SurfaceContainerLow), s.TextColor(pal.OnSurface),
					s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08))),
					ui.Animate(trSegRowMorph),
				)
				card.Children(func() {
					ui.Icon(icon).Style(s.Width(24), s.Height(24), s.TextColor(pal.OnSurface))
					ui.Text(title).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium))
				})
			}
			linkCard("GitHub 仓库", iconGitHub, "https://github.com/Seirai-Haraguchi/Project-Carminium")
			linkCard("GitLab 仓库", iconGitLab, "https://gitlab.com/Seirai-Haraguchi/carminium")
		})
	})
}

// ---------- Section 11 (Easter Egg): 调试 ----------

func (a *App) settingsDebug(pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		settingsGroupHeader("平台信息", true, pal)
		m3SegList([]func(s.Attr){
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					settingsRowLabel("显示平台信息", fmt.Sprintf("%s / %s · Go %s", runtime.GOOS, runtime.GOARCH, runtime.Version()), pal)
					m3PillButtonPal("查看", iconMemory, buttonOutlined, pal, func() {
						a.openInfoDialog("平台信息", fmt.Sprintf("OS: %s\nArch: %s\nCPUs: %d\nGo: %s\nDataDir: %s", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.Version(), a.dataDir), true)
					})
				})
			},
		})
		settingsGroupHeader("弹窗测试", false, pal)
		m3SegList([]func(s.Attr){
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					settingsRowLabel("确认弹窗", "测试 M3E 模态确认框", pal)
					m3PillButtonPal("触发", iconAbout, buttonOutlined, pal, func() {
						a.openConfirm("测试确认弹窗", "这是一个 Material 3 Expressive 确认对话框。", "确认", "取消", func() {
							a.showToast("已确认弹窗")
						})
					})
				})
			},
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					settingsRowLabel("Toast 通知", "测试底部轻量提示条", pal)
					m3PillButtonPal("发送", iconDiscover, buttonOutlined, pal, func() {
						a.showToast("这是一条测试 Toast 通知")
					})
				})
			},
		})
		settingsGroupHeader("调试控制", false, pal)
		m3SegList([]func(s.Attr){
			func(radius s.Attr) {
				settingsRowShell(radius, false, pal, func() {
					settingsRowLabel("锁定调试", "隐藏调试菜单并恢复普通模式", pal)
					m3PillButtonPal("锁定", iconClose, buttonOutlined, pal, func() {
						a.debugUnlocked.Set(false)
						a.settingsSection.Set("about")
						a.showToast("已退出调试模式")
					})
				})
			},
		})
	})
}

func (a *App) aboutPage(pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		a.aboutSectionContent(pal)
	})
}

// modalDialogsOverlay renders M3E modal dialogs (Confirm, Info, NP Secondary Actions Editor)
// and the bottom floating Snackbar Toast over the entire window.
func (a *App) modalDialogsOverlay() {
	// 1. Confirm Dialog
	ui.Show(func() bool { return a.confirmOpen.Get() }, func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.42)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.confirmOpen.Set(false)
			}).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(400), s.MaxWidth(440), s.Padding(24), s.Gap(16),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Text(a.confirmTitle.Get()).Style(s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						ui.Text(a.confirmBody.Get()).Style(s.FontSize(13.5), s.TextColor(pal.OnSurfaceVariant), s.LineHeight(1.5))
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
							m3PillButtonPal(a.confirmNoText.Get(), nil, buttonText, pal, func() {
								a.confirmOpen.Set(false)
							})
							m3PillButtonPal(a.confirmOKText.Get(), nil, buttonPrimary, pal, func() {
								cb := a.confirmOnOK
								a.confirmOpen.Set(false)
								if cb != nil {
									cb()
								}
							})
						})
					})
				})
			})
		})
	})

	// 2. Info / Diagnostic Dialog
	ui.Show(func() bool { return a.infoOpen.Get() }, func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.42)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.infoOpen.Set(false)
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(520), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Text(a.infoTitle.Get()).Style(s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						bodyFont := "Google Sans Flex"
						if a.infoMono.Get() {
							bodyFont = "Consolas"
						}
						ui.Box().Style(
							s.Width(s.Fill), s.Padding(14), s.Radius(shapeMedium),
							s.Background(pal.SurfaceContainerLowest),
						).Children(func() {
							ui.Text(a.infoBody.Get()).Style(s.Font(bodyFont), s.FontSize(12.5), s.TextColor(pal.OnSurface), s.LineHeight(1.55))
						})
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
							m3PillButtonPal("关闭", nil, buttonPrimary, pal, func() {
								a.infoOpen.Set(false)
							})
						})
					})
				})
			})
		})
	})

	// 3. NP Secondary Actions 2-column 12-action Editor Modal
	ui.Show(func() bool { return a.npActionsEditorOp.Get() }, func() {
		draft := ui.NewSignalFunc(append([]string(nil), a.npSecondaryActions.Peek()...), sameStrings)
		ui.Dynamic(func() {
			pal := a.activePalette()
			cur := draft.Get()
			has := func(id string) bool {
				for _, x := range cur {
					if x == id {
						return true
					}
				}
				return false
			}
			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.42)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.npActionsEditorOp.Set(false)
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(440), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Text("自定义正在播放功能区").Style(s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
							for _, spec := range npSecondaryCatalog {
								spec := spec
								sel := has(spec.id)
								bg := pal.SurfaceContainerLow
								fg := pal.OnSurface
								if sel {
									bg = pal.SecondaryContainer
									fg = pal.OnSecondaryContainer
								}
								item := ui.ButtonBase().Label(spec.label).OnClick(func() {
									next := append([]string(nil), draft.Peek()...)
									found := -1
									for i, x := range next {
										if x == spec.id {
											found = i
											break
										}
									}
									if found >= 0 {
										next = append(next[:found], next[found+1:]...)
									} else {
										if len(next) >= 5 {
											a.showToast("最多可选择 5 个功能按钮")
											return
										}
										next = append(next, spec.id)
									}
									draft.Set(next)
								}).Style(
									s.Width(190), s.Height(42), s.Padding(0, 12), s.Gap(8),
									s.Radius(shapeMedium), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
									s.Background(bg), s.TextColor(fg),
									ui.Animate(trControlFast),
								)
								item.Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
										ui.Icon(spec.icon).Style(s.Width(18), s.Height(18))
										ui.Text(spec.label).Style(s.FontSize(13), s.FontWeight(s.Medium), s.NoWrap(true))
									})
									if sel {
										ui.Icon(iconCheck).Style(s.Width(16), s.Height(16), s.TextColor(pal.OnSecondaryContainer))
									}
								})
							}
						})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
							ui.Text(fmt.Sprintf("已选 %d / 5", len(cur))).Style(s.Grow(1), s.FontSize(13), s.TextColor(pal.OnSurfaceVariant))
							m3PillButtonPal("恢复默认", nil, buttonText, pal, func() {
								draft.Set([]string{"shuffle", "repeat", "like", "audio_mode"})
							})
							m3PillButtonPal("取消", nil, buttonText, pal, func() {
								a.npActionsEditorOp.Set(false)
							})
							m3PillButtonPal("保存", nil, buttonPrimary, pal, func() {
								saved := append([]string(nil), draft.Peek()...)
								if len(saved) == 0 {
									saved = []string{"shuffle", "repeat", "like", "audio_mode"}
								}
								a.settings.NPSecondaryActions = saved
								a.npSecondaryActions.Set(saved)
								a.saveSettings()
								a.npActionsEditorOp.Set(false)
							})
						})
					})
				})
			})
		})
	})

	// 4. Multi-source Media Library, Sync Overlay, Prompt, Artwork Viewer, Lyrics Search, Music Filter & Artist Editors
	a.addLibraryModalOverlay()
	a.editRemoteModalOverlay()
	a.syncProgressOverlay()
	a.promptModalOverlay()
	a.artViewerOverlay()
	a.lyricsSearchOverlay()
	a.musicFilterOverlay()
	a.artistEditOverlay()
	a.artistLinkOverlay()
	a.roamDislikeOverlay()

	// 5. Bottom Floating Snackbar Toast
	ui.Show(func() bool { return a.toastMsg.Get() != "" }, func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			ui.Column().Style(
				s.Position(s.Absolute), s.Bottom(28), s.Left(0), s.Right(0),
				s.Align(s.Center), s.Justify(s.End),
			).Children(func() {
				ui.Row().Style(
					s.Padding(10, 20), s.Radius(24),
					s.Background(pal.OnSurface), s.TextColor(pal.SurfaceContainerLowest),
					s.Shadow(m3MenuShadow),
					ui.Animate(trPopoverMenu),
					s.Enter(s.Y(16), s.Opacity(0)),
					s.Exit(s.Y(12), s.Opacity(0)),
				).Children(func() {
					ui.Text(a.toastMsg.Get()).Style(s.Font("Google Sans Flex"), s.FontSize(13.5), s.FontWeight(s.Medium))
				})
			})
		})
	})
}
