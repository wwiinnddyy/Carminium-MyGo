package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/library"
)

// openAddLibraryModal opens the unified Add Media Library dialog matching Project-Carminium/web/pages/folders.js.
func (a *App) openAddLibraryModal(initialMainTab string) {
	if initialMainTab != "streaming" {
		initialMainTab = "local"
	}
	a.addLibMainTab.Set(initialMainTab)
	a.addLibOpen.Set(true)
}

func (a *App) openEditRemoteModal(src library.RemoteSource) {
	a.editRemoteKind.Set(src.Kind)
	a.editRemoteID.Set(src.ID)
	a.editRemoteOpen.Set(true)
}

func (a *App) openPrompt(title, initial, hint string, onOK func(string)) {
	a.promptTitle.Set(title)
	a.promptValue.Set(initial)
	a.promptHint.Set(hint)
	a.promptOnOK = onOK
	a.promptOpen.Set(true)
}

func (a *App) openArtworkViewer(trackID string) {
	if strings.TrimSpace(trackID) == "" {
		return
	}
	a.artViewerTrackID.Set(trackID)
	a.artViewerOpen.Set(true)
}

func m3FormInput(label string, sig *ui.Signal[string], placeholder string, secret bool, pal visualPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(label).Style(s.Font("Google Sans Flex"), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant))
		focused := ui.NewSignal(false)
		wrap := ui.Row().Style(
			s.Width(s.Fill), s.Height(38), s.Padding(0, 12),
			s.Align(s.Center), s.Radius(4, 4, 0, 0),
			s.Background(pal.SurfaceContainerHighest),
			ui.Animate(trControlFast),
		)
		wrap.Draw(func(p *ui.Painter, r ui.Rect) {
			lineH := float32(1)
			lineCol := pal.OnSurface.Alpha(0.38)
			if focused.Get() {
				lineH = 2
				lineCol = pal.Primary
			}
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - lineH, W: r.W, H: lineH}, lineCol, 0)
		})
		wrap.Children(func() {
			inp := ui.TextInputBase(sig).Placeholder(placeholder)
			if secret {
				inp = inp.Password(true)
			}
			el := inp.Style(
				s.Grow(1), s.Height(s.Fill), s.Padding(0), s.BorderWidth(0),
				s.Background(s.Transparent), s.TextColor(pal.OnSurface),
				s.Font("Google Sans Flex"), s.FontSize(13.5),
				s.Focused(s.BorderWidth(0)),
			)
			el.OnFocus(func(in bool) { focused.Set(in) })
		})
	})
}

var mediaProtocols = []selectOption{
	{"subsonic", "Subsonic 1.16"}, {"opensubsonic", "OpenSubsonic"}, {"airsonic", "Airsonic"}, {"gonic", "Gonic"}, {"lms", "LMS"}, {"jellyfin", "Jellyfin"}, {"emby", "Emby"},
}

func mediaLabel(mode string) string {
	for _, p := range mediaProtocols {
		if strings.EqualFold(p.Value, mode) {
			return p.Label
		}
	}
	return "Subsonic"
}

func (a *App) mediaProtocolSelect(mode, state, message *ui.Signal[string], pal visualPalette) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(a.T("folders.serverType")).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant))
		m3DropdownSelect(a.T("folders.serverType"), mode.Get, mediaProtocols, pal, func(v string) { mode.Set(v); state.Set(""); message.Set("") })
	})
}

func (a *App) mediaInputError(in library.RemoteSourceInput) string {
	if in.Kind != "subsonic" {
		return ""
	}
	switch {
	case in.Name == "":
		return a.T("folders.errName")
	case in.ServerURL == "":
		return a.T("folders.errUrl")
	case in.Username == "":
		return a.T("folders.errUser")
	case in.ID == 0 && in.Password == "":
		return a.T("folders.errPass")
	}
	return ""
}
func (a *App) addLibraryModalOverlay() {
	ui.Show(func() bool { return a.addLibOpen.Get() }, func() {
		localPathSig := ui.NewSignal("")
		mode := ui.NewSignal("subsonic")
		nameSig := ui.NewSignal("")
		urlSig := ui.NewSignal("")
		userSig := ui.NewSignal("")
		passSig := ui.NewSignal("")
		hostSig := ui.NewSignal("")
		shareSig := ui.NewSignal("")
		domainSig := ui.NewSignal("")
		testState := ui.NewSignal("") // "" | "testing" | "ok" | "err"
		testMsg := ui.NewSignal("")

		buildInput := func() library.RemoteSourceInput {
			kind := a.addLibStreamTab.Peek()
			in := library.RemoteSourceInput{
				Kind:      kind,
				Name:      strings.TrimSpace(nameSig.Peek()),
				ServerURL: strings.TrimSpace(urlSig.Peek()),
				Username:  strings.TrimSpace(userSig.Peek()),
				Password:  passSig.Peek(),
				Host:      strings.TrimSpace(hostSig.Peek()),
				ShareName: strings.TrimSpace(shareSig.Peek()),
				Domain:    strings.TrimSpace(domainSig.Peek()),
			}
			if kind == "subsonic" {
				in.ProtocolMode = mode.Peek()
			}
			if in.Name == "" {
				switch kind {
				case "webdav":
					in.Name = firstNonEmpty(in.ServerURL, "WebDAV 媒体库")
				case "smb":
					in.Name = firstNonEmpty(in.Host+"/"+in.ShareName, "NAS / SMB 共享")
				}
			}
			return in
		}

		runTest := func() {
			in := buildInput()
			if msg := a.mediaInputError(in); msg != "" {
				testState.Set("err")
				testMsg.Set(msg)
				return
			}
			testState.Set("testing")
			testMsg.Set("正在测试连接…")
			go func() {
				detail, _, err := testRemoteConnection(context.Background(), in)
				a.post(func() {
					if in != buildInput() {
						testState.Set("")
						testMsg.Set("")
						return
					}
					if err != nil {
						testState.Set("err")
						testMsg.Set("连接失败：" + err.Error())
					} else {
						testState.Set("ok")
						testMsg.Set(detail)
					}
				})
			}()
		}

		submitRemote := func() {
			if a.lib == nil {
				return
			}
			in := buildInput()
			if msg := a.mediaInputError(in); msg != "" {
				testState.Set("err")
				testMsg.Set(msg)
				return
			}
			switch in.Kind {
			case "subsonic", "webdav":
				if in.ServerURL == "" {
					testState.Set("err")
					testMsg.Set("请填写服务器地址")
					return
				}
			case "smb":
				if in.Host == "" || in.ShareName == "" {
					testState.Set("err")
					testMsg.Set("请填写主机地址和共享名")
					return
				}
			}
			created, err := a.lib.AddRemoteSource(context.Background(), in)
			if err != nil {
				testState.Set("err")
				testMsg.Set("添加失败：" + err.Error())
				return
			}
			a.remoteRev.Update(func(v int) int { return v + 1 })
			a.addLibOpen.Set(false)
			a.showToast("已添加媒体源：" + created.Name)
			a.syncRemoteSource(created.Kind, created.ID, created.Name)
		}

		ui.Dynamic(func() {
			pal := a.activePalette()
			mainTab := a.addLibMainTab.Get()
			streamTab := a.addLibStreamTab.Get()

			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.44)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.addLibOpen.Set(false)
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(540), s.MaxWidth(560), s.Padding(24), s.Gap(16),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						// Modal header
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(iconFolder).Style(s.Width(22), s.Height(22), s.TextColor(pal.Primary))
							ui.Text("添加媒体库").Style(s.Grow(1), s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
							m3IconButtonStyled(iconClose, 18, 34, "关闭", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
								a.addLibOpen.Set(false)
							})
						})

						// Main 2 tabs: 本地文件夹 | 流媒体库
						m3ButtonGroup(func() string { return a.addLibMainTab.Get() }, []selectOption{
							{Value: "local", Label: "本地文件夹"},
							{Value: "streaming", Label: "流媒体库"},
						}, pal, func(v string) {
							a.addLibMainTab.Set(v)
							testState.Set("")
							testMsg.Set("")
						})

						if mainTab == "local" {
							// Card 1: Standard local folder
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(14, 16), s.Gap(14), s.Radius(shapeLarge),
								s.Align(s.Center), s.Background(pal.SurfaceContainerLow),
							).Children(func() {
								ui.Row().Style(s.Size(44), s.Radius(14), s.Background(pal.PrimaryContainer), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
									ui.Icon(iconFolder).Style(s.Width(22), s.Height(22), s.TextColor(pal.OnPrimaryContainer))
								})
								ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
									ui.Text("本地音乐文件夹").Style(s.Font("Google Sans Flex"), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
									ui.Text("扫描本地目录中的 FLAC / MP3 / OGG / WAV / M4A / OPUS 音频与封面").Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
								})
								m3PillButtonPal("选择文件夹…", iconAdd, buttonPrimary, pal, func() {
									a.addLibOpen.Set(false)
									a.chooseFolderWithCallback(nil)
								})
							})

							// Card 2: osu! beatmaps library
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(14, 16), s.Gap(14), s.Radius(shapeLarge),
								s.Align(s.Center), s.Background(pal.SurfaceContainerLow),
							).Children(func() {
								ui.Row().Style(s.Size(44), s.Radius(14), s.Background(pal.TertiaryContainer), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
									ui.Icon(iconGamepad).Style(s.Width(22), s.Height(22), s.TextColor(pal.OnTertiaryContainer))
								})
								ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
										ui.Text("osu! 游戏曲库").Style(s.Font("Google Sans Flex"), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
										ui.Row().Style(s.Padding(2, 8), s.Radius(10), s.Background(pal.TertiaryContainer)).Children(func() {
											ui.Text("osu!").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(pal.OnTertiaryContainer))
										})
									})
									ui.Text("选择 osu! 的 Songs 目录，自动读取 .osu 谱面标题、曲师与封面").Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
								})
								m3PillButtonPal("添加 osu!", iconFolder, buttonTonal, pal, func() {
									a.addLibOpen.Set(false)
									a.chooseOsuFolder(nil)
								})
							})

							// Direct path input
							ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
								m3TextField(localPathSig, `或直接输入路径，例如 D:\Music`, 380, pal, func(v string) {
									if strings.TrimSpace(v) != "" {
										a.addLibOpen.Set(false)
										a.addLocalFolderPath(v, "folder", nil)
									}
								})
								m3PillButtonPal("添加路径", nil, buttonOutlined, pal, func() {
									val := strings.TrimSpace(localPathSig.Peek())
									if val == "" {
										return
									}
									a.addLibOpen.Set(false)
									a.addLocalFolderPath(val, "folder", nil)
								})
							})
						} else {
							// Streaming sub-tabs: Subsonic | WebDAV | NAS / SMB
							m3ButtonGroup(func() string { return a.addLibStreamTab.Get() }, []selectOption{
								{Value: "subsonic", Label: a.T("folders.tabMediaServer")},
								{Value: "webdav", Label: "WebDAV"},
								{Value: "smb", Label: "NAS / SMB"},
							}, pal, func(v string) {
								a.addLibStreamTab.Set(v)
								testState.Set("")
								testMsg.Set("")
							})

							if streamTab == "subsonic" {
								a.mediaProtocolSelect(mode, testState, testMsg, pal)
							}
							namePH := map[string]string{
								"subsonic": "例如：我的 Jellyfin / Emby / Navidrome",
								"webdav":   "例如：家庭 WebDAV 曲库",
								"smb":      "例如：群晖 NAS 音乐",
							}[streamTab]
							m3FormInput("显示名称", nameSig, namePH, false, pal)

							if streamTab == "smb" {
								m3FormInput("服务器主机 / IP", hostSig, "例如：192.168.1.100 或 NAS.local", false, pal)
								m3FormInput("共享目录名", shareSig, "例如：music", false, pal)
								ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
									ui.Column().Style(s.Grow(1)).Children(func() {
										m3FormInput("用户名（可选）", userSig, "SMB 用户名", false, pal)
									})
									ui.Column().Style(s.Grow(1)).Children(func() {
										m3FormInput("域（可选）", domainSig, "WORKGROUP", false, pal)
									})
								})
								m3FormInput("密码（可选）", passSig, "SMB 登录密码", true, pal)
							} else {
								urlPH := "https://music.example.com"
								if streamTab == "webdav" {
									urlPH = "https://dav.example.com/music"
								}
								m3FormInput("服务器地址", urlSig, urlPH, false, pal)
								ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
									ui.Column().Style(s.Grow(1)).Children(func() {
										m3FormInput("用户名", userSig, "登录用户名", false, pal)
									})
									ui.Column().Style(s.Grow(1)).Children(func() {
										m3FormInput("密码", passSig, "登录密码", true, pal)
									})
								})
							}

							// Test connection status banner
							ui.Dynamic(func() {
								msg := testMsg.Get()
								if msg == "" {
									return
								}
								st := testState.Get()
								bg, fg, ic := pal.SurfaceContainerHighest, pal.OnSurfaceVariant, iconRefresh
								if st == "ok" {
									bg, fg, ic = pal.PrimaryContainer, pal.OnPrimaryContainer, iconCheck
								} else if st == "err" {
									bg, fg, ic = pal.ErrorContainer, pal.OnErrorContainer, iconError
								}
								ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Radius(shapeMedium), s.Align(s.Center), s.Background(bg)).Children(func() {
									ui.Icon(ic).Style(s.Width(16), s.Height(16), s.TextColor(fg), s.NoShrink(true))
									ui.Text(msg).Style(s.Grow(1), s.FontSize(12.5), s.TextColor(fg))
								})
							})

							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(4, 0, 0, 0)).Children(func() {
								m3PillButtonPal("测试连接", iconRefresh, buttonOutlined, pal, runTest)
								ui.Spacer()
								m3PillButtonPal("取消", nil, buttonText, pal, func() { a.addLibOpen.Set(false) })
								m3PillButtonPal("添加并同步", iconAdd, buttonPrimary, pal, submitRemote)
							})
						}
					})
				})
			})
		})
	})
}

// editRemoteModalOverlay retains the saved password unless a replacement is entered.
func (a *App) editRemoteModalOverlay() {
	ui.Show(func() bool { return a.editRemoteOpen.Get() }, func() {
		kind := a.editRemoteKind.Peek()
		id := a.editRemoteID.Peek()
		var initial library.RemoteSource
		if a.lib != nil {
			if list, err := a.lib.ListRemoteSources(context.Background()); err == nil {
				for _, r := range list {
					if r.Kind == kind && r.ID == id {
						initial = r
						break
					}
				}
			}
		}
		nameSig := ui.NewSignal(initial.Name)
		mode := ui.NewSignal(firstNonEmpty(initial.ProtocolMode, "subsonic"))
		urlSig := ui.NewSignal(initial.ServerURL)
		userSig := ui.NewSignal(initial.Username)
		passSig := ui.NewSignal("")
		hostSig := ui.NewSignal(initial.Host)
		shareSig := ui.NewSignal(initial.ShareName)
		domainSig := ui.NewSignal(initial.Domain)
		testState := ui.NewSignal("")
		testMsg := ui.NewSignal("")

		buildTestInput := func() library.RemoteSourceInput {
			pw := passSig.Peek()
			if pw == "" && a.lib != nil {
				if sec, err := a.lib.GetRemoteSourceSecret(context.Background(), kind, id); err == nil {
					pw = sec.Password
				}
			}
			return library.RemoteSourceInput{
				Kind: kind, ID: id, ProtocolMode: mode.Peek(),
				Name:      strings.TrimSpace(nameSig.Peek()),
				ServerURL: strings.TrimSpace(urlSig.Peek()),
				Username:  strings.TrimSpace(userSig.Peek()),
				Password:  pw,
				Host:      strings.TrimSpace(hostSig.Peek()),
				ShareName: strings.TrimSpace(shareSig.Peek()),
				Domain:    strings.TrimSpace(domainSig.Peek()),
			}
		}

		ui.Dynamic(func() {
			title := map[string]string{
				"subsonic": a.T("folders.editServerTitle"),
				"webdav":   "编辑 WebDAV 媒体库",
				"smb":      "编辑 NAS / SMB 共享",
			}[kind]
			pal := a.activePalette()
			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.44)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.editRemoteOpen.Set(false)
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(500), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(iconEdit).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
							ui.Text(title).Style(s.Grow(1), s.Font("Google Sans Flex"), s.FontSize(19), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
							m3IconButtonStyled(iconClose, 18, 34, "关闭", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
								a.editRemoteOpen.Set(false)
							})
						})

						if kind == "subsonic" {
							a.mediaProtocolSelect(mode, testState, testMsg, pal)
						}
						m3FormInput("显示名称", nameSig, "名称", false, pal)
						if kind == "smb" {
							m3FormInput("服务器主机 / IP", hostSig, "192.168.1.100", false, pal)
							m3FormInput("共享目录名", shareSig, "music", false, pal)
							ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
								ui.Column().Style(s.Grow(1)).Children(func() { m3FormInput("用户名", userSig, "用户名", false, pal) })
								ui.Column().Style(s.Grow(1)).Children(func() { m3FormInput("域", domainSig, "WORKGROUP", false, pal) })
							})
							m3FormInput("新密码（留空保持不变）", passSig, "留空保持原密码", true, pal)
						} else {
							m3FormInput("服务器地址", urlSig, "https://...", false, pal)
							ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
								ui.Column().Style(s.Grow(1)).Children(func() { m3FormInput("用户名", userSig, "用户名", false, pal) })
								ui.Column().Style(s.Grow(1)).Children(func() { m3FormInput("新密码（留空保持不变）", passSig, "留空保持原密码", true, pal) })
							})
						}

						ui.Dynamic(func() {
							msg := testMsg.Get()
							if msg == "" {
								return
							}
							bg, fg := pal.SurfaceContainerHighest, pal.OnSurfaceVariant
							if testState.Get() == "ok" {
								bg, fg = pal.PrimaryContainer, pal.OnPrimaryContainer
							} else if testState.Get() == "err" {
								bg, fg = pal.ErrorContainer, pal.OnErrorContainer
							}
							ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(shapeMedium), s.Background(bg)).Children(func() {
								ui.Text(msg).Style(s.FontSize(12.5), s.TextColor(fg))
							})
						})

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(4, 0, 0, 0)).Children(func() {
							m3PillButtonPal("测试连接", iconRefresh, buttonOutlined, pal, func() {
								in := buildTestInput()
								if msg := a.mediaInputError(in); msg != "" {
									testState.Set("err")
									testMsg.Set(msg)
									return
								}
								testState.Set("testing")
								testMsg.Set("正在测试连接…")
								go func() {
									detail, _, err := testRemoteConnection(context.Background(), in)
									a.post(func() {
										if in != buildTestInput() {
											testState.Set("")
											testMsg.Set("")
											return
										}
										if err != nil {
											testState.Set("err")
											testMsg.Set("连接失败：" + err.Error())
										} else {
											testState.Set("ok")
											testMsg.Set(detail)
										}
									})
								}()
							})
							ui.Spacer()
							m3PillButtonPal("取消", nil, buttonText, pal, func() { a.editRemoteOpen.Set(false) })
							m3PillButtonPal("保存", iconCheck, buttonPrimary, pal, func() {
								if a.lib == nil {
									return
								}
								saveIn := library.RemoteSourceInput{
									Kind: kind, ID: id, ProtocolMode: mode.Peek(),
									Name:      strings.TrimSpace(nameSig.Peek()),
									ServerURL: strings.TrimSpace(urlSig.Peek()),
									Username:  strings.TrimSpace(userSig.Peek()),
									Password:  passSig.Peek(),
									Host:      strings.TrimSpace(hostSig.Peek()),
									ShareName: strings.TrimSpace(shareSig.Peek()),
									Domain:    strings.TrimSpace(domainSig.Peek()),
								}
								if msg := a.mediaInputError(saveIn); msg != "" {
									testState.Set("err")
									testMsg.Set(msg)
									return
								}
								if err := a.lib.UpdateRemoteSource(context.Background(), saveIn); err != nil {
									testState.Set("err")
									testMsg.Set("保存失败：" + err.Error())
									return
								}
								changed := saveIn.ServerURL != initial.ServerURL || saveIn.Username != initial.Username || saveIn.ProtocolMode != initial.ProtocolMode || saveIn.Host != initial.Host || saveIn.ShareName != initial.ShareName
								if changed {
									a.invalidateRemoteSource(kind, id)
								} else {
									a.refreshPlaylists()
									a.remoteRev.Update(func(v int) int { return v + 1 })
								}
								a.editRemoteOpen.Set(false)
								if kind == "subsonic" && (changed || saveIn.Password != "") {
									a.syncRemoteSource(kind, id, saveIn.Name)
								}
								a.showToast("已保存媒体源配置")
							})
						})
					})
				})
			})
		})
	})
}

// syncProgressOverlay renders the live remote sync modal matching Project-Carminium's .sync-overlay.
func (a *App) syncProgressOverlay() {
	ui.Show(func() bool { return a.syncOverlayOpen.Get() }, func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			done := a.syncDone.Get()
			errMsg := a.syncError.Get()
			pct := a.syncProgress.Get()
			if pct < 0.03 {
				pct = 0.03
			}
			if pct > 1 {
				pct = 1
			}
			title := "正在同步媒体库"
			ic := iconRefresh
			icCol := pal.Primary
			if done && errMsg != "" {
				title = "同步失败"
				ic = iconError
				icCol = pal.Error
			} else if done {
				title = "同步完成"
				ic = iconCheck
				icCol = pal.Primary
			}
			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.44)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().Style(
						s.Width(460), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
							ui.Icon(ic).Style(s.Width(24), s.Height(24), s.TextColor(icCol))
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text(title).Style(s.Font("Google Sans Flex"), s.FontSize(19), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
								ui.Text(a.syncServerName.Get()).Style(s.FontSize(12.5), s.TextColor(pal.OnSurfaceVariant))
							})
						})

						// Linear progress bar
						barCol := pal.Primary
						if errMsg != "" {
							barCol = pal.Error
						}
						ui.Box().Style(
							s.Width(s.Fill), s.Height(6), s.Radius(3),
							s.Background(pal.SurfaceContainerHighest), s.Overflow(s.Clip),
						).Draw(func(p *ui.Painter, r ui.Rect) {
							p.Fill(r, pal.SurfaceContainerHighest, 3)
							p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(pct), H: r.H}, barCol, 3)
						})

						ui.Text(a.syncPhaseText.Get()).Style(s.FontSize(13.5), s.TextColor(pal.OnSurface))
						if errMsg != "" {
							ui.Box().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(shapeMedium), s.Background(pal.ErrorContainer)).Children(func() {
								ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(pal.OnErrorContainer))
							})
						} else if cur := a.syncCurrentItem.Get(); cur != "" {
							ui.Text(cur).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
						}

						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(4, 0, 0, 0)).Children(func() {
							if done {
								m3PillButtonPal("完成", iconCheck, buttonPrimary, pal, func() {
									a.syncOverlayOpen.Set(false)
								})
							} else {
								m3PillButtonPal("后台继续", nil, buttonText, pal, func() {
									a.syncOverlayOpen.Set(false)
								})
							}
						})
					})
				})
			})
		})
	})
}

// promptModalOverlay renders a reusable M3E single-input prompt (e.g. Rename Playlist, Create Playlist).
func (a *App) promptModalOverlay() {
	ui.Show(func() bool { return a.promptOpen.Get() }, func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			commit := func() {
				val := strings.TrimSpace(a.promptValue.Peek())
				cb := a.promptOnOK
				a.promptOpen.Set(false)
				if cb != nil && val != "" {
					cb(val)
				}
			}
			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.42)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.promptOpen.Set(false)
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(420), s.Padding(24), s.Gap(16),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Text(a.promptTitle.Get()).Style(s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						m3TextField(a.promptValue, a.promptHint.Get(), 372, pal, func(string) { commit() })
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
							m3PillButtonPal("取消", nil, buttonText, pal, func() { a.promptOpen.Set(false) })
							m3PillButtonPal("确定", nil, buttonPrimary, pal, commit)
						})
					})
				})
			})
		})
	})
}

// artViewerOverlay renders the HD Album Artwork Viewer modal.
func (a *App) artViewerOverlay() {
	ui.Show(func() bool { return a.artViewerOpen.Get() }, func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			tid := a.artViewerTrackID.Get()
			var tr Track
			for _, t := range a.tracks.Peek() {
				if t.ID == tid {
					tr = t
					break
				}
			}
			bmp := a.trackArtwork(tr, 1024)
			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.78)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.artViewerOpen.Set(false)
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(16)).Children(func() {
					ui.Box().OnClick(func() {}).Style(
						s.Size(460), s.Radius(shapeHero), s.Overflow(s.Clip),
						s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						if bmp != nil {
							ui.Image(func() ui.ImageSource { return bmp }).Fit(ui.Cover).Style(s.Size(460))
						} else {
							ui.Column().Style(s.Size(460), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Icon(iconAlbum).Style(s.Width(96), s.Height(96), s.TextColor(pal.OnSurfaceVariant))
							})
						}
					})
					ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(tr.TitleOrPath()).Style(s.Font("Google Sans Flex"), s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#FFFFFF")))
						sub := strings.TrimSpace(tr.Artist)
						if tr.Album != "" {
							if sub != "" {
								sub += " · "
							}
							sub += tr.Album
						}
						if sub != "" {
							ui.Text(sub).Style(s.FontSize(13), s.TextColor(s.Hex("#FFFFFF").Alpha(0.75)))
						}
					})
					m3PillButtonPal("关闭", iconClose, buttonTonal, pal, func() {
						a.artViewerOpen.Set(false)
					})
				})
			})
		})
	})
}

func formatSyncTime(ts *float64) string {
	if ts == nil || *ts <= 0 {
		return "尚未同步"
	}
	t := time.Unix(int64(*ts), 0)
	diff := time.Since(t)
	switch {
	case diff < time.Minute:
		return "刚刚同步"
	case diff < time.Hour:
		return fmt.Sprintf("%d 分钟前同步", int(diff.Minutes()))
	case diff < 24*time.Hour:
		return fmt.Sprintf("%d 小时前同步", int(diff.Hours()))
	default:
		return t.Format("2006-01-02 15:04")
	}
}
