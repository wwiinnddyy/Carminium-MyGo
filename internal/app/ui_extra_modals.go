package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/library"
	lyricspkg "carminium-mygo/internal/lyrics"
)

// Only the UI thread owns this one-track document. Readers share its immutable
// slices; a track switch replaces the snapshot instead of recycling its storage.
type lyricDocumentKey struct {
	trackID, source, onlineTID, embedded, online, translation, filters string
}

type parsedLyricCache struct {
	key           lyricDocumentKey
	main, credits []lyricspkg.Line
	request       context.Context
	cancel        context.CancelFunc
}

func (a *App) clearLyricCache() {
	if a.lyricCache.cancel != nil {
		a.lyricCache.cancel()
	}
	a.lyricCache = parsedLyricCache{}
}

func (c *parsedLyricCache) split(key lyricDocumentKey) ([]lyricspkg.Line, []lyricspkg.Line) {
	if key == c.key {
		return c.main, c.credits
	}
	var lines []lyricspkg.Line
	if key.source != "embedded" && key.online != "" && key.onlineTID == key.trackID {
		lines = lyricspkg.Build(key.online, key.translation)
	}
	if len(lines) == 0 && key.embedded != "" {
		lines = lyricspkg.Build(key.embedded, "")
	}
	c.key, c.main, c.credits = key, lines, nil
	if len(lines) > 0 && key.filters != "" {
		filter := lyricspkg.CompileCreditFilter(key.filters)
		// Compact the privately owned parse before publishing it. With no
		// matches there is no second full-song line array to allocate.
		kept := 0
		for i := range lines {
			if filter.Matches(lines[i].Text) {
				c.credits = append(c.credits, lines[i])
			} else {
				if kept != i {
					lines[kept] = lines[i]
				}
				kept++
			}
		}
		if kept == 0 {
			c.credits = nil
		} else {
			clear(lines[kept:])
			c.main = lines[:kept:kept]
		}
	}
	return c.main, c.credits
}

func (a *App) splitLyricLines(t Track) ([]lyricspkg.Line, []lyricspkg.Line) {
	return a.lyricCache.split(lyricDocumentKey{t.ID, a.lyricsSource.Get(), a.lyricsOnlineTID, t.Lyrics, a.lyricsOnlineText.Get(), a.lyricsOnlineTrans.Get(), strings.TrimSpace(a.lyricsCreditFilt.Get())})
}

func (a *App) activeLyricLines(t Track) []lyricspkg.Line {
	lines, _ := a.splitLyricLines(t)
	return lines
}

func (a *App) activeLyricLinesPeek(t Track) []lyricspkg.Line {
	lines, _ := a.lyricCache.split(lyricDocumentKey{t.ID, a.lyricsSource.Peek(), a.lyricsOnlineTID, t.Lyrics, a.lyricsOnlineText.Peek(), a.lyricsOnlineTrans.Peek(), strings.TrimSpace(a.lyricsCreditFilt.Peek())})
	return lines
}

// Results from a canceled selection must not overwrite a later selection,
// including when the user switches away from and back to the same track.
func (a *App) beginLyricFetch() context.Context {
	c := &a.lyricCache
	if c.cancel != nil {
		c.cancel()
	}
	c.request, c.cancel = context.WithTimeout(context.Background(), 12*time.Second)
	return c.request
}

func (a *App) finishLyricFetch(ctx context.Context, id string) bool {
	c := &a.lyricCache
	if c.request != ctx {
		return false
	}
	c.cancel()
	c.request, c.cancel = nil, nil
	return a.currentTrackPeek().ID == id
}

func (a *App) fetchOnlineLyrics(source string, t Track) {
	if t.ID == "" || source == "embedded" {
		a.clearLyricCache()
		a.lyricsOnlineTID = ""
		a.lyricsOnlineText.Set("")
		a.lyricsOnlineTrans.Set("")
		return
	}
	q := strings.TrimSpace(t.Title + " " + t.Artist)
	if q == "" {
		return
	}
	a.showToast("正在从在线源获取歌词…")
	ctx := a.beginLyricFetch()
	id := t.ID
	go func() {
		prov := lyricspkg.Provider(source)
		res, err := lyricspkg.Select(ctx, []lyricspkg.Source{prov}, q)
		a.post(func() {
			if !a.finishLyricFetch(ctx, id) || a.lyricsSource.Peek() != source {
				return
			}
			if err != nil || res.Status != lyricspkg.StatusOK || len(res.Lines) == 0 {
				a.showToast("未找到匹配歌词，可点击搜索图标手动检索")
				return
			}
			a.lyricsOnlineTID = id
			a.lyricsOnlineTrans.Set("")
			a.lyricsOnlineText.Set(res.Raw)
			a.showToast("已加载在线歌词（" + prov.Name() + "）")
		})
	}()
}

func (a *App) openLyricsSearchModal() {
	t := a.currentTrackPeek()
	q := strings.TrimSpace(t.Title)
	if t.Artist != "" {
		q = strings.TrimSpace(q + " " + t.Artist)
	}
	a.lyricsSearchQuery.Set(q)
	a.lyricsSearchOpen.Set(true)
}

// lyricsSearchOverlay renders the online lyrics manual search & apply dialog.
func (a *App) lyricsSearchOverlay() {
	ui.Show(func() bool { return a.lyricsSearchOpen.Get() }, func() {
		provSig := ui.NewSignal(func() string {
			cur := a.lyricsSource.Peek()
			if cur == "" || cur == "embedded" {
				return "lrclib"
			}
			return cur
		}())
		hitsSig := ui.NewSignalFunc([]lyricspkg.SearchHit{}, func(_, _ []lyricspkg.SearchHit) bool { return false })
		errSig := ui.NewSignal("")
		searchGen := 0
		var cancelSearch context.CancelFunc
		var pending context.Context
		ui.OnCleanup(func() {
			searchGen++
			if cancelSearch != nil {
				cancelSearch()
			}
			if pending != nil && a.lyricCache.request == pending {
				a.lyricCache.cancel()
				a.lyricCache.request, a.lyricCache.cancel = nil, nil
			}
			a.lyricsSearchBusy.Set(false)
		})

		doSearch := func() {
			q := strings.TrimSpace(a.lyricsSearchQuery.Peek())
			if q == "" {
				return
			}
			searchGen++
			myGen := searchGen
			provID := provSig.Peek()
			a.lyricsSearchBusy.Set(true)
			errSig.Set("")
			if cancelSearch != nil {
				cancelSearch()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			cancelSearch = cancel
			go func() {
				defer cancel()
				prov := lyricspkg.Provider(provID)
				hits, err := prov.Search(ctx, q)
				a.post(func() {
					if myGen != searchGen {
						return
					}
					a.lyricsSearchBusy.Set(false)
					if err != nil {
						errSig.Set("搜索失败：" + err.Error())
						hitsSig.Set(nil)
						return
					}
					if len(hits) == 0 {
						errSig.Set("未找到匹配的歌词结果")
					}
					hitsSig.Set(hits)
				})
			}()
		}

		// Auto-run search once after mount when query is pre-filled.
		if strings.TrimSpace(a.lyricsSearchQuery.Peek()) != "" {
			doSearch()
		}

		ui.Dynamic(func() {
			pal := a.activePalette()
			busy := a.lyricsSearchBusy.Get()
			hits := hitsSig.Get()
			errTxt := errSig.Get()

			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.45)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.lyricsSearchOpen.Set(false)
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(540), s.MaxHeight(620), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(iconLyrics).Style(s.Width(22), s.Height(22), s.TextColor(pal.Primary))
							ui.Text("搜索在线歌词").Style(s.Grow(1), s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
							m3IconButtonStyled(iconClose, 18, 34, "关闭", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
								a.lyricsSearchOpen.Set(false)
							})
						})

						m3ButtonGroup(provSig.Get, []selectOption{
							{Value: "lrclib", Label: "LRCLIB"},
							{Value: "ncm", Label: "网易云"},
							{Value: "kugou", Label: "酷狗"},
							{Value: "qqmusic", Label: "QQ 音乐"},
							{Value: "amll", Label: "AMLL"},
						}, pal, func(v string) {
							provSig.Set(v)
							doSearch()
						})

						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							m3TextField(a.lyricsSearchQuery, "输入曲名、艺术家搜索歌词…", 410, pal, func(string) { doSearch() })
							m3PillButtonPal("搜索", iconSearch, buttonPrimary, pal, doSearch)
						})

						ui.ScrollView().Style(s.Width(s.Fill), s.Height(320), s.Background(s.Transparent)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								if busy {
									ui.Row().Style(s.Width(s.Fill), s.Padding(40, 0), s.Justify(s.Center)).Children(func() {
										ui.Text("正在检索在线歌词…").Style(s.FontSize(13.5), s.TextColor(pal.OnSurfaceVariant))
									})
									return
								}
								if errTxt != "" {
									ui.Row().Style(s.Width(s.Fill), s.Padding(40, 0), s.Justify(s.Center)).Children(func() {
										ui.Text(errTxt).Style(s.FontSize(13.5), s.TextColor(pal.OnSurfaceVariant))
									})
									return
								}
								for i, h := range hits {
									h := h
									row := ui.ButtonBase().Label(h.Title).OnClick(func() {
										t := a.currentTrackPeek()
										provID := provSig.Peek()
										a.lyricsSearchBusy.Set(true)
										ctx := a.beginLyricFetch()
										pending = ctx
										myGen := searchGen
										go func() {
											prov := lyricspkg.Provider(provID)
											res, err := prov.Fetch(ctx, h)
											a.post(func() {
												valid := a.finishLyricFetch(ctx, t.ID)
												if myGen != searchGen || pending != ctx {
													return
												}
												a.lyricsSearchBusy.Set(false)
												if !valid {
													return
												}
												if err != nil || res.Status != lyricspkg.StatusOK || len(res.Lines) == 0 {
													a.showToast("获取该歌词失败")
													return
												}
												combined := res.Raw
												a.lyricsOnlineTID = t.ID
												a.lyricsOnlineTrans.Set("")
												a.lyricsOnlineText.Set(combined)
												a.lyricsSource.Set(provID)
												if a.lib != nil && t.ID != "" {
													_ = a.lib.UpdateTrackLyrics(context.Background(), t.ID, combined)
													items := append([]Track(nil), a.tracks.Peek()...)
													for ti := range items {
														if items[ti].ID == t.ID {
															items[ti].Lyrics = combined
														}
													}
													a.tracks.Set(items)
												}
												a.lyricsSearchOpen.Set(false)
												a.showToast("已应用歌词：" + h.Title)
											})
										}()
									}).Style(
										s.Width(s.Fill), s.MinHeight(54), s.Padding(8, 14), s.Gap(10), segRadius(i, len(hits)),
										s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
										s.Background(pal.SurfaceContainerLow),
										s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)),
										ui.Animate(trSegRowMorph),
									)
									row.Children(func() {
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
											ui.Text(h.Title).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface), s.NoWrap(true))
											sub := h.Artist
											if h.Album != "" {
												if sub != "" {
													sub += " · "
												}
												sub += h.Album
											}
											ui.Text(sub).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
										})
										if h.Duration > 0 {
											ui.Text(formatDuration(h.Duration.Milliseconds())).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
										}
									})
								}
							})
						})
					})
				})
			})
		})
	})
}

// musicFilterOverlay renders the Exclusion Filter modal matching Project-Carminium/web/pages/music.js.
func (a *App) musicFilterOverlay() {
	ui.Show(func() bool { return a.musicFilterOpen.Get() }, func() {
		tabSig := ui.NewSignal("artists")
		filterQ := ui.NewSignal("")

		ui.Dynamic(func() {
			pal := a.activePalette()
			tab := tabSig.Get()
			q := strings.ToLower(strings.TrimSpace(filterQ.Get()))
			exclArtists := a.musicExclArtists.Get()
			exclAlbums := a.musicExclAlbums.Get()

			hasStr := func(list []string, v string) bool {
				for _, x := range list {
					if x == v {
						return true
					}
				}
				return false
			}
			toggleStr := func(sig *ui.Signal[[]string], v string) {
				cur := append([]string(nil), sig.Peek()...)
				idx := -1
				for i, x := range cur {
					if x == v {
						idx = i
						break
					}
				}
				if idx >= 0 {
					cur = append(cur[:idx], cur[idx+1:]...)
				} else {
					cur = append(cur, v)
				}
				sig.Set(cur)
			}

			// Collect unique artists & albums
			artSet := map[string]bool{}
			albSet := map[string]bool{}
			for _, t := range a.tracks.Peek() {
				if ar := strings.TrimSpace(t.Artist); ar != "" {
					artSet[ar] = true
				}
				if al := strings.TrimSpace(t.Album); al != "" {
					albSet[al] = true
				}
			}
			var items []string
			if tab == "albums" {
				for k := range albSet {
					if q == "" || strings.Contains(strings.ToLower(k), q) {
						items = append(items, k)
					}
				}
			} else {
				for k := range artSet {
					if q == "" || strings.Contains(strings.ToLower(k), q) {
						items = append(items, k)
					}
				}
			}
			sort.Strings(items)

			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.44)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() {
				a.musicFilterOpen.Set(false)
			}).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(480), s.MaxHeight(600), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(iconFilterAlt).Style(s.Width(22), s.Height(22), s.TextColor(pal.Primary))
							ui.Text("筛选排除").Style(s.Grow(1), s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
							m3IconButtonStyled(iconClose, 18, 34, "关闭", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
								a.musicFilterOpen.Set(false)
							})
						})

						m3ButtonGroup(tabSig.Get, []selectOption{
							{Value: "artists", Label: fmt.Sprintf("排除艺术家 (%d)", len(exclArtists))},
							{Value: "albums", Label: fmt.Sprintf("排除专辑 (%d)", len(exclAlbums))},
						}, pal, func(v string) { tabSig.Set(v) })

						m3SearchFieldPal(filterQ, "筛选名称…", pal, nil)

						ui.ScrollView().Style(s.Width(s.Fill), s.Height(280), s.Background(s.Transparent)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								for i, name := range items {
									name := name
									excluded := false
									if tab == "albums" {
										excluded = hasStr(exclAlbums, name)
									} else {
										excluded = hasStr(exclArtists, name)
									}
									bg := pal.SurfaceContainerLow
									fg := pal.OnSurface
									if excluded {
										bg = pal.ErrorContainer
										fg = pal.OnErrorContainer
									}
									btn := ui.ButtonBase().Label(name).OnClick(func() {
										if tab == "albums" {
											toggleStr(a.musicExclAlbums, name)
										} else {
											toggleStr(a.musicExclArtists, name)
										}
									}).Style(
										s.Width(s.Fill), s.Height(40), s.Padding(0, 14), segRadius(i, len(items)),
										s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
										s.Background(bg), s.TextColor(fg),
										s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)),
										ui.Animate(trSegRowMorph),
									)
									btn.Children(func() {
										ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.NoWrap(true))
										if excluded {
											ui.Text("已排除").Style(s.FontSize(11.5), s.FontWeight(s.Bold))
										}
									})
								}
							})
						})

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							m3PillButtonPal("清除全部排除", nil, buttonText, pal, func() {
								a.musicExclArtists.Set([]string{})
								a.musicExclAlbums.Set([]string{})
							})
							m3PillButtonPal("完成", iconCheck, buttonPrimary, pal, func() {
								a.musicFilterOpen.Set(false)
							})
						})
					})
				})
			})
		})
	})
}

// artistEditOverlay edits artist_overrides (aliases, bio, custom cover image).
func (a *App) artistEditOverlay() {
	ui.Show(func() bool { return a.artistEditOpen.Get() }, func() {
		name := a.artistEditName.Peek()
		var ov library.ArtistOverride
		if a.lib != nil && name != "" {
			ov, _ = a.lib.GetArtistOverride(context.Background(), name)
		}
		aliasSig := ui.NewSignal(ov.Aliases)
		bioSig := ui.NewSignal(ov.Bio)
		imgSig := ui.NewSignal(ov.ImagePath)

		ui.Dynamic(func() {
			pal := a.activePalette()
			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.44)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() { a.artistEditOpen.Set(false) }).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(500), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(iconEdit).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
							ui.Text("编辑艺术家："+name).Style(s.Grow(1), s.Font("Google Sans Flex"), s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
							m3IconButtonStyled(iconClose, 18, 34, "关闭", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
								a.artistEditOpen.Set(false)
							})
						})

						m3FormInput("别名（逗号分隔）", aliasSig, "例如：中文名, 罗马音", false, pal)
						m3FormInput("艺人简介", bioSig, "输入自定义艺术家简介…", false, pal)
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.End)).Children(func() {
							ui.Column().Style(s.Grow(1)).Children(func() {
								m3FormInput("自定义头像图片路径", imgSig, "本地 PNG / JPG 图片路径", false, pal)
							})
							m3PillButtonPal("浏览", iconFolder, buttonOutlined, pal, func() {
								paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择艺术家图片"})
								if err == nil && len(paths) > 0 {
									imgSig.Set(paths[0])
								}
							})
						})

						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(4, 0, 0, 0)).Children(func() {
							m3PillButtonPal("取消", nil, buttonText, pal, func() { a.artistEditOpen.Set(false) })
							m3PillButtonPal("保存", iconCheck, buttonPrimary, pal, func() {
								if a.lib != nil {
									_ = a.lib.SaveArtistOverride(context.Background(), library.ArtistOverride{
										Name:      name,
										Aliases:   strings.TrimSpace(aliasSig.Peek()),
										Bio:       strings.TrimSpace(bioSig.Peek()),
										ImagePath: strings.TrimSpace(imgSig.Peek()),
									})
								}
								a.artistRev.Update(func(v int) int { return v + 1 })
								a.artistEditOpen.Set(false)
								a.showToast("已保存艺术家信息")
							})
						})
					})
				})
			})
		})
	})
}

// artistLinkOverlay manages artist_links (merge multiple artist names into one unified artist).
func (a *App) artistLinkOverlay() {
	ui.Show(func() bool { return a.artistLinkOpen.Get() }, func() {
		canonSig := ui.NewSignal(a.detailArtistName.Peek())
		membersSig := ui.NewSignal("")

		ui.Dynamic(func() {
			_ = a.artistRev.Get()
			pal := a.activePalette()
			var links []library.ArtistLink
			if a.lib != nil {
				links, _ = a.lib.ListArtistLinks(context.Background())
			}

			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.44)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() { a.artistLinkOpen.Set(false) }).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(500), s.MaxHeight(600), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Icon(iconArtist).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
							ui.Text("艺术家关联与合并").Style(s.Grow(1), s.Font("Google Sans Flex"), s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
							m3IconButtonStyled(iconClose, 18, 34, "关闭", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
								a.artistLinkOpen.Set(false)
							})
						})

						m3FormInput("合并后的主名称", canonSig, "例如：YOASOBI", false, pal)
						m3FormInput("要合并的关联艺人名（英文逗号分隔）", membersSig, "例如：Ayase, ikura", false, pal)
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
							m3PillButtonPal("添加关联", iconAdd, buttonPrimary, pal, func() {
								cn := strings.TrimSpace(canonSig.Peek())
								var mems []string
								for _, p := range strings.Split(membersSig.Peek(), ",") {
									if s := strings.TrimSpace(p); s != "" {
										mems = append(mems, s)
									}
								}
								if cn == "" || len(mems) == 0 {
									a.showToast("请填写主名称与至少一个关联艺人名")
									return
								}
								if a.lib != nil {
									_ = a.lib.SaveArtistLink(context.Background(), cn, mems)
								}
								membersSig.Set("")
								a.artistRev.Update(func(v int) int { return v + 1 })
								a.showToast("已添加艺术家关联：" + cn)
							})
						})

						if len(links) > 0 {
							ui.ScrollView().Style(s.Width(s.Fill), s.Height(180), s.Background(s.Transparent)).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									for _, lk := range links {
										lk := lk
										ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(shapeMedium), s.Background(pal.SurfaceContainerLow), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
											ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
												ui.Text(lk.Name).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
												ui.Text(strings.Join(lk.Members, " · ")).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
											})
											m3IconButtonStyled(iconDelete, 16, 30, "删除关联", s.Transparent, pal.Error, pal.ErrorContainer, func() {
												if a.lib != nil {
													_ = a.lib.DeleteArtistLink(context.Background(), lk.ID)
												}
												a.artistRev.Update(func(v int) int { return v + 1 })
											})
										})
									}
								})
							})
						}
					})
				})
			})
		})
	})
}

// roamDislikeOverlay mirrors Project-Carminium/web/pages/roam.js askDislike():
// lets users exclude by song, artist(s), album, or genre(s), saves to roam_dislikes,
// prunes matching upcoming tracks from the active queue, and skips the current track.
func (a *App) roamDislikeOverlay() {
	type dislikeOpt struct {
		kind  string
		label string
		name  string
		icon  *ui.SVG
	}
	splitMulti := func(raw string) []string {
		var out []string
		seen := map[string]bool{}
		parts := strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == ';' || r == '/' || r == '|' || r == '、' || r == '，' || r == '；'
		})
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" && !seen[strings.ToLower(p)] {
				seen[strings.ToLower(p)] = true
				out = append(out, p)
			}
		}
		return out
	}

	ui.Show(func() bool { return a.roamDislikeOpen.Get() }, func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			tr := a.roamDislikeTrack
			var opts []dislikeOpt
			if title := strings.TrimSpace(tr.TitleOrPath()); title != "" {
				opts = append(opts, dislikeOpt{kind: "song", label: "屏蔽这首歌曲", name: title, icon: iconMusic})
			}
			for _, ar := range splitMulti(tr.Artist) {
				opts = append(opts, dislikeOpt{kind: "artist", label: "屏蔽该艺术家", name: ar, icon: iconArtist})
			}
			if alb := strings.TrimSpace(tr.Album); alb != "" {
				opts = append(opts, dislikeOpt{kind: "album", label: "屏蔽该专辑", name: alb, icon: iconAlbum})
			}
			for _, g := range splitMulti(tr.Genre) {
				opts = append(opts, dislikeOpt{kind: "genre", label: "屏蔽该流派", name: g, icon: iconGraphicEq})
			}

			applyDislike := func(opt dislikeOpt) {
				norm := strings.ToLower(strings.TrimSpace(opt.name))
				if a.lib != nil && norm != "" {
					_ = a.lib.AddRoamDislike(context.Background(), opt.kind, norm, opt.name)
					a.roamDislikeRev.Update(func(v int) int { return v + 1 })
				}
				removed := 0
				if a.pl != nil {
					queue := a.pl.Queue()
					curIdx := a.pl.CurrentIndex()
					for i := len(queue) - 1; i > curIdx; i-- {
						qt := queue[i]
						match := false
						switch opt.kind {
						case "song":
							match = strings.ToLower(strings.TrimSpace(qt.Title)) == norm
						case "artist":
							for _, ar := range splitMulti(qt.Artist) {
								if strings.ToLower(ar) == norm {
									match = true
									break
								}
							}
						case "album":
							match = strings.ToLower(strings.TrimSpace(qt.Album)) == norm
						case "genre":
							tm, _ := a.trackByID(qt.ID)
							for _, g := range splitMulti(tm.Genre) {
								if strings.ToLower(g) == norm {
									match = true
									break
								}
							}
						}
						if match {
							_ = a.pl.RemoveFromQueue(i)
							removed++
						}
					}
					a.queueRev.Update(func(v int) int { return v + 1 })
				}
				a.roamDislikeOpen.Set(false)
				a.Next()
				if removed > 0 {
					a.showToast(fmt.Sprintf("已屏蔽「%s」，并从队列移除 %d 首", opt.name, removed))
				} else {
					a.showToast("已屏蔽：" + opt.name)
				}
			}

			ui.ZStack().Style(
				s.Position(s.Absolute), s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.44)),
				ui.Animate(trControlFast),
				s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).OnClick(func() { a.roamDislikeOpen.Set(false) }).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Column().OnClick(func() {}).Style(
						s.Width(420), s.Padding(24), s.Gap(14),
						s.Radius(shapeHero), s.Background(pal.SurfaceContainerHigh), s.Shadow(m3RaisedShadow),
						motionPopoverStyle,
					).Children(func() {
						ui.Text(a.T("roam.dislikeTitle")).Style(s.Font("Google Sans Flex"), s.FontSize(20), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
						rows := make([]func(s.Attr), 0, len(opts))
						for _, opt := range opts {
							opt := opt
							rows = append(rows, func(rad s.Attr) {
								b := ui.ButtonBase().Label(opt.label+" "+opt.name).OnClick(func() { applyDislike(opt) }).Style(
									s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), rad, s.Align(s.Center), s.Justify(s.Start),
									s.Background(pal.SurfaceContainerLow), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)),
									ui.Animate(trSegRowMorph),
								)
								b.Children(func() {
									ui.Icon(opt.icon).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Text(opt.label).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
										ui.Text(opt.name).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
									})
								})
							})
						}
						m3SegList(rows)
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
							m3PillButtonPal(a.T("btn.cancel"), nil, buttonText, pal, func() { a.roamDislikeOpen.Set(false) })
						})
					})
				})
			})
		})
	})
}
