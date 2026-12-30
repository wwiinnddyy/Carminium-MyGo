package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type obWelcomeLocale struct {
	greeting string
	nextText string
}

var obWelcomeLocales = []obWelcomeLocale{
	{"欢迎使用", "下一步"},
	{"歡迎使用", "下一步"},
	{"歡迎使用", "下一步"},
	{"ようこそ", "次へ"},
	{"환영합니다", "다음"},
	{"Welcome", "Next"},
	{"Bienvenue", "Suivant"},
	{"Добро пожаловать", "Далее"},
}

var obLanguageOptions = []struct {
	code   string
	native string
	sub    string
}{
	{"zh-CN", "简体中文", "Simplified Chinese"},
	{"zh-TW", "繁體中文（台灣）", "Traditional Chinese (Taiwan)"},
	{"zh-HK", "繁體中文（香港）", "Traditional Chinese (Hong Kong)"},
	{"ja", "日本語", "Japanese"},
	{"ko", "한국어", "Korean"},
	{"en", "English", "English"},
	{"fr", "Français", "French"},
	{"ru", "Русский", "Russian"},
}

// startOnboarding opens Project Carminium's exact 7-step onboarding wizard.
// When restarted from Settings, finishing returns to Settings; otherwise Discover.
func (a *App) startOnboarding(isRestart bool) {
	a.onboardingRestart = isRestart
	a.onboardingStep.Set(0)
	a.npFullscreen.Set(false)
	a.npLogoEgg.Set(false)
	a.roamActive.Set(false)
	a.onboardingActive.Set(true)
}

func (a *App) finishOnboarding() {
	a.settings.OnboardingComplete = true
	a.markWhatsNewSeen()
	a.saveSettings()
	wasRestart := a.onboardingRestart
	a.onboardingRestart = false
	a.onboardingActive.Set(false)
	if wasRestart {
		a.Navigate(RouteSettings)
	} else {
		a.Navigate(RouteYourMix)
	}
}

// onboardingOverlay implements Project-Carminium/web/onboarding.js 1:1
// (7 steps: welcome -> language -> library -> personalize -> audio -> automation -> start).
func (a *App) onboardingOverlay() {
	const totalSteps = 7

	// Welcome typewriter state driven by a lightweight goroutine only while step 0 is open
	typedText := ui.NewSignal("欢迎使用")
	nextBtnText := ui.NewSignal("下一步")
	cursorOn := ui.NewSignal(true)

	ui.Effect(func() {
		active := a.onboardingActive.Get()
		step := a.onboardingStep.Get()
		if !active || step != 0 || a.reduceMotion.Get() {
			return
		}
		stop := make(chan struct{})
		ui.OnCleanup(func() { close(stop) })
		// Blink cursor every 400ms (0.8s cycle matching ob-blink)
		go func() {
			tk := time.NewTicker(400 * time.Millisecond)
			defer tk.Stop()
			on := true
			for {
				select {
				case <-stop:
					return
				case <-tk.C:
					on = !on
					v := on
					a.post(func() { cursorOn.Set(v) })
				}
			}
		}()
		// Typewriter loop matching web/onboarding.js timings:
		// initial 400ms, type 130ms/char, hold 1500ms, erase 60ms/char, pause 300ms
		go func() {
			sleep := func(d time.Duration) bool {
				t := time.NewTimer(d)
				defer t.Stop()
				select {
				case <-stop:
					return false
				case <-t.C:
					return true
				}
			}
			if !sleep(400 * time.Millisecond) {
				return
			}
			idx := 0
			for {
				loc := obWelcomeLocales[idx]
				runes := []rune(loc.greeting)
				nxt := loc.nextText
				a.post(func() { nextBtnText.Set(nxt) })
				for i := 1; i <= len(runes); i++ {
					txt := string(runes[:i])
					a.post(func() { typedText.Set(txt) })
					if !sleep(130 * time.Millisecond) {
						return
					}
				}
				if !sleep(1500 * time.Millisecond) {
					return
				}
				for i := len(runes) - 1; i >= 0; i-- {
					txt := string(runes[:i])
					a.post(func() { typedText.Set(txt) })
					if !sleep(60 * time.Millisecond) {
						return
					}
				}
				if !sleep(300 * time.Millisecond) {
					return
				}
				idx = (idx + 1) % len(obWelcomeLocales)
			}
		}()
	})

	ui.Column().Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		return s.Of(
			s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill),
			s.Background(pal.ShellSurface), s.Gap(0), s.Overflow(s.Clip),
			motionFullscreenStyle,
		)
	})).Children(func() {
		// Minimal titlebar (only drag bar + native caption buttons, matching body.onboarding-active)
		a.titleBar(true)

		// Main rounded onboarding island (margin: 4px 8px 8px 8px, dual radial-gradient wash)
		ui.ZStack().Style(s.Dynamic(func() s.Attr {
			pal := a.activePalette()
			return s.Of(
				s.Grow(1), s.Width(s.Fill), s.Margin(4, 8, 8, 8),
				s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLowest),
				s.Overflow(s.Clip),
			)
		})).Children(func() {
			// Exact .onboarding-page::before dual radial-gradient overlay
			ui.Box().Style(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				pal := a.activePalette()
				p.FillRadialGradient(r, ui.RadialGradient{
					Center: ui.Point{X: 0.12, Y: 0.08},
					Stops: []ui.GradientStop{
						{Color: pal.PrimaryContainer.Alpha(0.34), At: 0},
						{Color: pal.PrimaryContainer.Alpha(0), At: 0.62},
					},
				}, 0)
				p.FillRadialGradient(r, ui.RadialGradient{
					Center: ui.Point{X: 0.88, Y: 0.92},
					Stops: []ui.GradientStop{
						{Color: pal.TertiaryContainer.Alpha(0.22), At: 0},
						{Color: pal.TertiaryContainer.Alpha(0), At: 0.62},
					},
				}, 0)
			})

			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Gap(0)).Children(func() {
				// Top 7-dot animated progress bar (#ob-progress)
				ui.Row().Style(
					s.Width(s.Fill), s.MaxWidth(680), s.Padding(20, 28, 8, 28), s.Gap(6),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					for i := 0; i < totalSteps; i++ {
						idx := i
						ui.Box().Style(s.Dynamic(func() s.Attr {
							pal := a.activePalette()
							cur := a.onboardingStep.Get()
							grow := float32(1.0)
							h := float32(5)
							bg := pal.OutlineVariant.Alpha(0.55)
							if idx < cur {
								bg = pal.Primary.Alpha(0.55)
							} else if idx == cur {
								grow = 1.8
								h = 6
								bg = pal.Primary
							}
							return s.Of(
								s.Grow(grow), s.Height(h), s.Radius(3), s.Background(bg),
								ui.Animate(trButtonMorph),
							)
						}))
					}
				})

				// Scrollable centered stage (.onboarding-scroll > .onboarding-stage)
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Background(s.Transparent)).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill), s.MinHeight(560), s.Align(s.Center), s.Justify(s.Center),
						s.Padding(20, 32, 32, 32),
					).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MaxWidth(640), s.Gap(20)).Children(func() {
							stepWrap := func(stepIdx int, build func(visualPalette)) {
								ui.Show(func() bool { return a.onboardingStep.Get() == stepIdx }, func() {
									ui.Column().Style(
										s.Width(s.Fill), s.Gap(18),
										ui.Animate(trPageRoute),
										s.Enter(s.Y(10), s.Opacity(0), s.Blur(4)),
										s.Exit(s.Y(-8), s.Opacity(0)),
									).Children(func() {
										ui.Dynamic(func() {
											build(a.activePalette())
										})
									})
								})
							}

							// Step 0: Welcome (centered 5-locale typewriter + blinking cursor)
							stepWrap(0, func(pal visualPalette) {
								ui.Column().Style(
									s.Width(s.Fill), s.Padding(80, 0, 80, 0), s.Gap(18),
									s.Align(s.Center), s.Justify(s.Center),
								).Children(func() {
									carminiumLogo(64)
									ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.MinHeight(64)).Children(func() {
										ui.Text(func() string { return typedText.Get() }).Style(
											s.Font("Google Sans Flex"), s.FontSize(46), s.FontWeight(s.Bold),
											s.TextColor(pal.OnSurface),
										)
										ui.Box().Style(s.Dynamic(func() s.Attr {
											op := float32(0)
											if cursorOn.Get() {
												op = 1
											}
											return s.Of(s.Width(3), s.Height(42), s.Radius(1.5), s.Background(pal.Primary), s.Opacity(op))
										}))
									})
								})
							})

							// Step 1: Language
							stepWrap(1, func(pal visualPalette) {
								obStepHeader("选择语言", "所选语言将应用于整个界面，之后可在设置中更改。", pal)
								curLang := a.lang.Get()
								if curLang == "" {
									curLang = "zh-CN"
								}
								rows := make([]func(s.Attr), 0, len(obLanguageOptions))
								for _, opt := range obLanguageOptions {
									opt := opt
									selected := curLang == opt.code
									rows = append(rows, func(radius s.Attr) {
										bg := pal.SurfaceContainerLow
										fg := pal.OnSurface
										rad := radius
										if selected {
											bg = pal.SecondaryContainer
											fg = pal.OnSecondaryContainer
											rad = s.Radius(shapeLarge)
										}
										btn := ui.ButtonBase().Label(opt.native).OnClick(func() {
											a.setLanguage(opt.code)
										}).Style(
											s.Width(s.Fill), s.Height(62), s.Padding(0, 18), s.Gap(12), rad,
											s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
											s.Background(bg), s.TextColor(fg),
											s.Hover(s.Background(bg.Mix(pal.OnSurface, 0.06)), s.Radius(shapeMedium)),
											ui.Animate(trSegRowMorph),
										)
										btn.Children(func() {
											ui.Column().Style(s.Gap(2)).Children(func() {
												ui.Text(opt.native).Style(s.Font("Google Sans Flex"), s.FontSize(14.5), s.FontWeight(s.Medium), s.TextColor(fg))
												ui.Text(opt.sub).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
											})
											if selected {
												ui.Icon(iconCheck).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
											}
										})
									})
								}
								m3SegList(rows)
							})

							// Step 2: Media Library (Local + Streaming + Current List)
							stepWrap(2, func(pal visualPalette) {
								_ = a.foldersRev.Get()
								_ = a.remoteRev.Get()
								scanning := a.onboardingScanning.Get()
								obStepHeader("添加媒体库", "添加本地音乐文件夹或流媒体库，即可开始播放音乐。", pal)

								settingsGroupHeader("添加媒体库", true, pal)
								m3SegList([]func(s.Attr){
									func(radius s.Attr) {
										b := ui.ButtonBase().Label("添加本地文件夹").OnClick(func() {
											a.onboardingScanning.Set(true)
											a.chooseFolderWithCallback(func() {
												a.onboardingScanning.Set(false)
											})
										}).Style(
											s.Width(s.Fill), s.MinHeight(64), s.Padding(12, 16), s.Gap(14), radius,
											s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
											s.Background(pal.SurfaceContainerLow),
											s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
											ui.Animate(trSegRowMorph),
										)
										b.Children(func() {
											ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(14)).Children(func() {
												ui.Row().Style(s.Size(40), s.Radius(shapeMedium), s.Background(pal.SecondaryContainer), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
													ic := iconFolder
													if scanning {
														ic = iconRefresh
													}
													ui.Icon(ic).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnSecondaryContainer))
												})
												sub := "扫描本地磁盘上的音乐文件"
												if scanning {
													sub = "正在扫描音乐文件…"
												}
												settingsRowLabel("添加本地文件夹", sub, pal)
											})
											ui.Icon(iconChevron).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnSurfaceVariant))
										})
									},
									func(radius s.Attr) {
										b := ui.ButtonBase().Label("添加流媒体库").OnClick(func() {
											a.openAddLibraryModal("streaming")
										}).Style(
											s.Width(s.Fill), s.MinHeight(64), s.Padding(12, 16), s.Gap(14), radius,
											s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
											s.Background(pal.SurfaceContainerLow),
											s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
											ui.Animate(trSegRowMorph),
										)
										b.Children(func() {
											ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(14)).Children(func() {
												ui.Row().Style(s.Size(40), s.Radius(shapeMedium), s.Background(pal.TertiaryContainer), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
													ui.Icon(iconCloud).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnTertiaryContainer))
												})
												settingsRowLabel("添加流媒体库", "连接 Subsonic / OpenSubsonic、WebDAV 或 NAS / SMB 服务器", pal)
											})
											ui.Icon(iconChevron).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnSurfaceVariant))
										})
									},
								})

								settingsGroupHeader("当前媒体库", false, pal)
								var listRows []func(s.Attr)
								if a.lib != nil {
									if folders, err := a.lib.GetFolders(context.Background()); err == nil {
										for _, f := range folders {
											f := f
											listRows = append(listRows, func(radius s.Attr) {
												settingsRowShell(radius, false, pal, func() {
													ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(12)).Children(func() {
														ic := iconFolder
														if f.Kind == "osu" {
															ic = iconGamepad
														}
														ui.Icon(ic).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
														sub := "上次扫描：" + formatUnix(f.LastScan)
														if f.Kind == "osu" {
															sub = "osu! 曲库 · " + sub
														}
														settingsRowLabel(f.Path, sub, pal)
													})
												})
											})
										}
									}
									if remotes, err := a.lib.ListRemoteSources(context.Background()); err == nil {
										for _, r := range remotes {
											r := r
											listRows = append(listRows, func(radius s.Attr) {
												settingsRowShell(radius, false, pal, func() {
													ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(12)).Children(func() {
														ui.Icon(iconCloud).Style(s.Width(20), s.Height(20), s.TextColor(pal.Tertiary))
														ep := r.ServerURL
														if r.Kind == "smb" {
															ep = `\\` + r.Host + `\` + r.ShareName
														}
														settingsRowLabel(r.Name, fmt.Sprintf("%s · %s", strings.ToUpper(r.Kind), ep), pal)
													})
												})
											})
										}
									}
								}
								if len(listRows) == 0 {
									m3SegList([]func(s.Attr){
										func(radius s.Attr) {
											ui.Row().Style(
												s.Width(s.Fill), s.Padding(18, 16), s.Gap(10), radius,
												s.Align(s.Center), s.Justify(s.Center), s.Background(pal.SurfaceContainerLow),
											).Children(func() {
												ui.Icon(iconFolder).Style(s.Width(18), s.Height(18), s.TextColor(pal.OnSurfaceVariant))
												ui.Text("尚未添加媒体库").Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant))
											})
										},
									})
								} else {
									m3SegList(listRows)
								}
							})

							// Step 3: Personalize (theme, color_scheme, color_spec)
							stepWrap(3, func(pal visualPalette) {
								obStepHeader("设置外观", "选择主题模式和动态配色方案，界面会立即更新。", pal)
								settingsGroupHeader("全局", true, pal)
								m3SegList([]func(s.Attr){
									settingsSelectRow("深色模式", "选择跟随系统主题，或指定应用使用的主题", a.themeMode.Get, []selectOption{
										{"system", "跟随系统"},
										{"light", "浅色模式"},
										{"dark", "深色模式"},
									}, pal, func(v string) { a.setThemeMode(v) }),
									settingsSelectRow("莫奈配色方案", "从封面提取主色时所使用的调色板生成方式", a.colorScheme.Get, []selectOption{
										{"tonal_spot", "重点色"},
										{"fidelity", "保真"},
										{"monochrome", "灰度单色"},
										{"neutral", "中性"},
										{"vibrant", "鲜艳"},
										{"expressive", "表现力"},
										{"content", "内容取色"},
										{"rainbow", "彩虹"},
										{"fruit_salad", "果色"},
									}, pal, func(v string) { a.setColorScheme(v) }),
									settingsSelectRow("取色规范版本", "Material You 取色算法的版本。2025 版采用 Material 3 Expressive 规范，色彩更鲜艳，表面色阶更细致", a.colorSpec.Get, []selectOption{
										{"2021", "2021（经典）"},
										{"2025", "2025（Expressive）"},
									}, pal, func(v string) { a.setColorSpec(v) }),
								})
							})

							// Step 4: Audio (5 toggles)
							stepWrap(4, func(pal visualPalette) {
								obStepHeader("音频设置", "设置音频输出模式和音效。", pal)
								settingsGroupHeader("音频", true, pal)
								m3SegList([]func(s.Attr){
									settingsToggleRow("Windows 音频会话 API 独占模式", "绕过 Windows 音频引擎，直接占用输出设备播放，以降低延迟并实现位完美输出。切换后立即生效，无需重启", a.wasapiExclusive, pal, func(v bool) {
										a.settings.WasapiExclusive = v
										a.applyAudioOutputSettings()
										a.saveSettings()
									}),
									settingsToggleRow("均衡器", "启用 16 段图形均衡器，调整各频段增益", a.eqEnabled, pal, func(v bool) {
										a.settings.EQEnabled = v
										a.pushDSPConfig()
										a.saveSettings()
									}),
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
									settingsToggleRow("人声优化", "衰减中低频的浑浊感，提升人声的清晰度和高频的空气感，使人声更加清澈", a.vocalEnhance, pal, func(v bool) {
										a.settings.VocalEnhance = v
										a.pushDSPConfig()
										a.saveSettings()
									}),
								})
							})

							// Step 5: Automation (3 toggles)
							stepWrap(5, func(pal visualPalette) {
								obStepHeader("自动化设置", "设置播放过渡方式和系统控制行为。", pal)
								settingsGroupHeader("自动化", true, pal)
								m3SegList([]func(s.Attr){
									settingsToggleRow("默认随机播放", "启动应用时默认启用随机播放", a.shuffle, pal, func(v bool) {
										a.settings.Shuffle = v
										a.pl.SetShuffle(v)
										a.saveSettings()
									}),
									settingsToggleRow("AutoMix", "分析节拍、结构、能量和低频，确定退出点、进入点及重叠方式；无法可靠交叉淡化时，在条件允许的情况下采用无缝切换", a.autoMix, pal, func(v bool) {
										a.settings.AutoMix = v
										a.saveSettings()
									}),
									settingsToggleRow("控制中心歌词", "在 Windows 媒体控制中心（SMTC）的歌曲名位置显示当前歌词行，在艺术家位置显示“歌曲名 - 艺术家”", a.smtcLyrics, pal, func(v bool) {
										a.settings.SMTCLyrics = v
										a.saveSettings()
									}),
								})
							})

							// Step 6: Start / Summary
							stepWrap(6, func(pal visualPalette) {
								obStepHeader("准备就绪", "初始设置已完成，现在可以开始播放音乐。", pal)
								settingsGroupHeader("配置摘要", true, pal)
								langName := "简体中文"
								for _, l := range obLanguageOptions {
									if l.code == a.settings.Language {
										langName = l.native
										break
									}
								}
								libCount := 0
								if a.lib != nil {
									if fs, err := a.lib.GetFolders(context.Background()); err == nil {
										libCount += len(fs)
									}
									if rs, err := a.lib.ListRemoteSources(context.Background()); err == nil {
										libCount += len(rs)
									}
								}
								themeLbl := map[string]string{"system": "跟随系统", "light": "浅色模式", "dark": "深色模式"}[a.themeMode.Get()]
								if themeLbl == "" {
									themeLbl = "跟随系统"
								}
								schemeLbl := map[string]string{
									"tonal_spot": "重点色", "fidelity": "保真", "monochrome": "灰度单色",
									"neutral": "中性", "vibrant": "鲜艳", "expressive": "表现力",
									"content": "内容取色", "rainbow": "彩虹", "fruit_salad": "果色",
								}[a.colorScheme.Get()]
								if schemeLbl == "" {
									schemeLbl = "重点色"
								}
								specLbl := "2021（经典）"
								if a.colorSpec.Get() == "2025" {
									specLbl = "2025（Expressive）"
								}
								m3SegList([]func(s.Attr){
									func(radius s.Attr) {
										settingsRowShell(radius, false, pal, func() {
											ui.Row().Style(s.Align(s.Center), s.Gap(14)).Children(func() {
												ui.Icon(iconTranslate).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
												settingsRowLabel("语言", langName, pal)
											})
										})
									},
									func(radius s.Attr) {
										settingsRowShell(radius, false, pal, func() {
											ui.Row().Style(s.Align(s.Center), s.Gap(14)).Children(func() {
												ui.Icon(iconFolder).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
												settingsRowLabel("媒体库", fmt.Sprintf("已添加 %d 个媒体库", libCount), pal)
											})
										})
									},
									func(radius s.Attr) {
										settingsRowShell(radius, false, pal, func() {
											ui.Row().Style(s.Align(s.Center), s.Gap(14)).Children(func() {
												ui.Icon(iconPalette).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
												settingsRowLabel("个性化", fmt.Sprintf("%s · %s · %s", themeLbl, schemeLbl, specLbl), pal)
											})
										})
									},
								})
							})
						})
					})
				})

				// Sticky frosted bottom bar (.onboarding-actions)
				ui.Row().Style(s.Dynamic(func() s.Attr {
					pal := a.activePalette()
					return s.Of(
						s.Width(s.Fill), s.Height(72), s.Padding(0, 28), s.Align(s.Center), s.Justify(s.SpaceBetween),
						s.Background(pal.SurfaceContainerLow.Alpha(0.88)),
						s.NoShrink(true),
					)
				})).Children(func() {
					ui.Dynamic(func() {
						pal := a.activePalette()
						step := a.onboardingStep.Get()
						// Left: Skip (shown on steps 1..5)
						if step > 0 && step < totalSteps-1 {
							m3PillButtonPal("跳过", nil, buttonText, pal, func() {
								a.finishOnboarding()
							})
						} else {
							ui.Box().Style(s.Width(1))
						}
						// Right: Back + Next / Finish
						ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
							if step > 0 {
								m3PillButtonPal("上一步", iconBack, buttonOutlined, pal, func() {
									if cur := a.onboardingStep.Peek(); cur > 0 {
										a.onboardingStep.Set(cur - 1)
									}
								})
							}
							if step < totalSteps-1 {
								lbl := "下一步"
								if step == 0 {
									lbl = nextBtnText.Get()
								}
								m3PillButtonPal(lbl, iconForward, buttonPrimary, pal, func() {
									if cur := a.onboardingStep.Peek(); cur < totalSteps-1 {
										a.onboardingStep.Set(cur + 1)
									}
								})
							} else {
								m3PillButtonPal("开始使用", iconPlay, buttonPrimary, pal, func() {
									a.finishOnboarding()
								})
							}
						})
					})
				})
			})
		})
	})
}

func obStepHeader(title, subtitle string, pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(0, 4, 4, 4)).Children(func() {
		ui.Text(title).Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
		if subtitle != "" {
			ui.Text(subtitle).Style(s.FontSize(13.5), s.TextColor(pal.OnSurfaceVariant), s.LineHeight(1.45))
		}
	})
}
