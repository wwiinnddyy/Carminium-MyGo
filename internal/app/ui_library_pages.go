package app

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/i18n"
	"carminium-mygo/internal/library"
	"carminium-mygo/internal/player"
)

type albumVisualCard struct {
	keys, artists []string
	extra         int
	key           string
	name          string
	artist        string
	year          int
	tracks        []Track
	cover         Track
}

type artistVisualCard struct {
	name       string
	tracks     []Track
	albumCount int
	members    []string
	cover      Track
}

// ── Discover / Home Page (1:1 Project-Carminium/web/pages/your_mix.js) ───────

func timeGreeting() (string, string) {
	h := time.Now().Hour()
	var greeting string
	switch {
	case h >= 5 && h <= 8:
		greeting = "早上好"
	case h >= 9 && h <= 11:
		greeting = "上午好"
	case h >= 12 && h <= 13:
		greeting = "中午好"
	case h >= 14 && h <= 17:
		greeting = "下午好"
	case h >= 18 && h <= 22:
		greeting = "晚上好"
	case h == 23:
		greeting = "夜深了"
	default:
		greeting = "还在听吗"
	}
	var sub string
	switch {
	case h >= 5 && h <= 11:
		sub = "开启新一天的音乐"
	case h >= 12 && h <= 17:
		sub = "今日推荐的音乐合集"
	case h >= 18 && h <= 22:
		sub = "适合放松时聆听的音乐"
	default:
		sub = "夜深时适合聆听的曲目"
	}
	return greeting, sub
}

func sectionHeading(title, count string, pal visualPalette) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(8, 0, 4, 0)).Children(func() {
		ui.Text(title).Style(
			s.Font("Google Sans Flex"), s.FontSize(13), s.FontWeight(s.Semibold),
			s.LetterSpacing(0.5), s.TextColor(pal.OnSurfaceVariant),
		)
		if count != "" {
			ui.Text(count).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
		}
	})
}

func (a *App) homePage(pal visualPalette) {
	tracks := a.tracks.Get()
	history := a.history.Get()
	homeSearch := a.homeSearch
	greeting, sub := timeGreeting()

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(18)).Children(func() {
		// Exact .page-header-left: 28px title + 13px dynamic time subtitle aligned center
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(greeting).Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
			ui.Text(sub).Style(s.Font("Google Sans Flex"), s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.Padding(4, 0, 0, 0))
		})

		// Independent Discover search pill (submitting non-empty query navigates to Search)
		m3SearchFieldPal(homeSearch, "搜索音乐、专辑、艺术家或歌单...", pal, func() {
			q := strings.TrimSpace(homeSearch.Peek())
			if q != "" {
				a.query.Set(q)
				a.Navigate(RouteSearch)
			}
		})

		// Resonance '26 playful Material 3 Expressive banner (28px radius, TertiaryContainer radial glow)
		a.resonanceBanner(pal)

		// Featured Mixes ("今日精选")
		sectionHeading("今日精选", "根据收听记录每日生成的曲目推荐", pal)
		if len(tracks) == 0 {
			m3EmptyState(iconMusic, "还没有音乐", "在媒体库页面添加本地音乐文件夹后，这里会自动生成每日精选合集。", func() { a.Navigate(RouteFolders) })
		} else {
			a.discoverMixRow(tracks, pal)
		}

		// Recently Played ("最近播放" — up to 10 standard .track-row segmented list rows!)
		if len(history) > 0 {
			limit := min(len(history), 10)
			sectionHeading("最近播放", fmt.Sprintf("最近播放的 %d 首曲目", limit), pal)
			a.segmentedTrackList(history[:limit], false, pal)
		}

		// Listening Stats ("听歌统计")
		if len(history) > 0 {
			sectionHeading("听歌统计", "", pal)
			var totalMS int64
			uniq := map[string]bool{}
			artCount := map[string]int{}
			albCount := map[string]int{}
			for _, t := range history {
				totalMS += t.DurationMS
				uniq[t.ID] = true
				if strings.TrimSpace(t.Artist) != "" {
					artCount[t.Artist]++
				}
				if strings.TrimSpace(t.Album) != "" {
					albCount[t.Album]++
				}
			}
			hours := float64(totalMS) / 3600000.0
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
				statCard := func(lbl, val string) {
					ui.Column().Style(s.Grow(1), s.MinWidth(160), s.Padding(16), s.Gap(4), s.Radius(shapeLarge), s.Background(pal.SurfaceContainer)).Children(func() {
						ui.Text(lbl).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
						ui.Text(val).Style(s.Font("Google Sans Flex"), s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
					})
				}
				statCard("累计播放", fmt.Sprintf("%d 次", len(history)))
				statCard("收听曲目", fmt.Sprintf("%d 首", len(uniq)))
				statCard("累计时长", fmt.Sprintf("%.1f 小时", hours))
			})
		}
	})
}

func (a *App) resonanceBanner(pal visualPalette) {
	yearShort := time.Now().Year() % 100
	title := fmt.Sprintf("Resonance '%02d", yearShort)
	btn := ui.ButtonBase().Label(title).OnClick(func() {
		a.Navigate(RouteYearly)
	}).Style(
		s.Width(s.Fill), s.Height(164), s.Radius(shapeExtraLarge),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), s.Cursor(s.CursorPointer),
		ui.Animate(trControlFast),
	)
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		// Exact style.css:9410-9417: PrimaryContainer + linear TertiaryContainer + top-right radial glow
		p.FillGradient(r, ui.LinearGradient{
			From:  pal.PrimaryContainer,
			To:    pal.PrimaryContainer.Mix(pal.TertiaryContainer, 0.55),
			Angle: 118,
			Oklab: true,
		}, shapeExtraLarge)
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.88, Y: -0.10},
			Stops: []ui.GradientStop{
				{Color: pal.TertiaryContainer.Alpha(0.88), At: 0},
				{Color: pal.TertiaryContainer.Alpha(0), At: 0.62},
			},
		}, shapeExtraLarge)

		shapeColor := pal.OnPrimaryContainer.Alpha(0.18)
		sparkleColor := pal.OnPrimaryContainer.Alpha(0.28)
		drawStar := func(cx, cy, rad float32, col s.Color) {
			var path ui.Path
			for i := 0; i < 8; i++ {
				ang := float64(i) * math.Pi / 4
				rr := rad
				if i%2 == 1 {
					rr = rad * 0.36
				}
				px := cx + float32(math.Cos(ang))*rr
				py := cy + float32(math.Sin(ang))*rr
				if i == 0 {
					path.MoveTo(px, py)
				} else {
					path.LineTo(px, py)
				}
			}
			path.Close()
			p.FillPath(&path, col)
		}
		drawStar(r.X+r.W*0.06, r.Y+r.H*0.24, 30, sparkleColor)
		drawStar(r.X+r.W*0.57, r.Y+r.H*0.14, 12, sparkleColor)
		p.Transform(ui.Rotation(34).Around(r.X+r.W*0.03, r.Y+r.H*0.64), func() {
			p.Fill(ui.Rect{X: r.X + r.W*0.03 - 13, Y: r.Y + r.H*0.64 - 30, W: 26, H: 60}, shapeColor, 13)
		})
		p.Transform(ui.Rotation(45).Around(r.X+r.W*0.16, r.Y+r.H*0.76), func() {
			p.Fill(ui.Rect{X: r.X + r.W*0.16 - 16, Y: r.Y + r.H*0.76 - 16, W: 32, H: 32}, shapeColor, 8)
		})
		p.Fill(ui.Rect{X: r.X + r.W*0.32, Y: r.Y + r.H*0.10, W: 18, H: 18}, shapeColor, 9)
		p.Fill(ui.Rect{X: r.X + r.W*0.23, Y: r.Y + r.H*0.84, W: 16, H: 16}, shapeColor, 6)
		p.Fill(ui.Rect{X: r.X + r.W*0.70, Y: r.Y + r.H*0.08, W: 22, H: 22}, shapeColor, 7)
		p.Fill(ui.Rect{X: r.X + r.W*0.87, Y: r.Y + r.H*0.04, W: 76, H: 76}, shapeColor, 34)
		p.Fill(ui.Rect{X: r.X + r.W*0.91, Y: r.Y + r.H*0.22, W: 54, H: 54}, shapeColor, 24)
		p.Fill(ui.Rect{X: r.X + r.W*0.86, Y: r.Y + r.H*0.58, W: 48, H: 54}, shapeColor, 22)
		p.Fill(ui.Rect{X: r.X + r.W*0.61, Y: r.Y + r.H*0.76, W: 36, H: 36}, shapeColor, 14)

		// Subtle state-layer hover/active overlay (no card scale/lift, matching style.css:9453)
		if p.Pressed() {
			p.Fill(r, pal.OnPrimaryContainer.Alpha(0.10), shapeExtraLarge)
		} else if p.Hovered() {
			p.Fill(r, pal.OnPrimaryContainer.Alpha(0.06), shapeExtraLarge)
		}
	})
	btn.Children(func() {
		ui.Text(title).Style(
			s.Font("Google Sans Flex"), s.FontSize(36), s.FontWeight(s.Bold),
			s.TextColor(pal.OnPrimaryContainer),
		)
	})
}

func (a *App) discoverMixRow(tracks []Track, pal visualPalette) {
	type mixCard struct {
		badge  string
		title  string
		tracks []Track
		hero   bool
	}
	byGenre := make(map[string][]Track)
	for _, t := range tracks {
		g := strings.TrimSpace(t.Genre)
		if g == "" {
			g = strings.TrimSpace(t.Artist)
		}
		if g == "" {
			g = "每日合集"
		}
		byGenre[g] = append(byGenre[g], t)
	}
	keys := make([]string, 0, len(byGenre))
	for k := range byGenre {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(byGenre[keys[i]]) == len(byGenre[keys[j]]) {
			return keys[i] < keys[j]
		}
		return len(byGenre[keys[i]]) > len(byGenre[keys[j]])
	})

	mixes := []mixCard{{badge: "探索", title: "为你推荐", tracks: tracks, hero: true}}
	for _, k := range keys {
		if len(mixes) >= 6 {
			break
		}
		mixes = append(mixes, mixCard{badge: "推荐", title: k, tracks: byGenre[k]})
	}

	ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Wrap(true), s.Align(s.Start)).Children(func() {
		for _, m := range mixes {
			m := m
			var covers []*ui.Bitmap
			seen := map[string]bool{}
			for _, tr := range m.tracks {
				if len(covers) >= 4 {
					break
				}
				if tr.HasCover && !seen[tr.Album+"\x00"+tr.Artist] {
					if bm := a.trackArtwork(tr, 240); bm != nil {
						covers = append(covers, bm)
						seen[tr.Album+"\x00"+tr.Artist] = true
					}
				}
			}
			cardW := float32(188)
			playSz := float32(36)
			titleFs := float32(13.5)
			if m.hero {
				cardW = 248
				playSz = 44
				titleFs = 17
			}
			hovered := ui.NewSignal(false)
			card := ui.ButtonBase().Label(m.title).OnClick(func() {
				a.playTrackList(m.tracks, 0)
			}).OnHover(func(h bool) {
				hovered.Set(h)
			}).Style(
				s.Width(cardW), s.Direction(s.Vertical), s.Align(s.Stretch), s.Padding(0), s.Gap(0),
				s.Radius(shapeLarge), s.Background(pal.SurfaceContainer), s.Overflow(s.Clip), s.Cursor(s.CursorPointer),
				motionCardInteractive,
			)
			card.Children(func() {
				ui.ZStack().Style(s.Size(cardW)).Children(func() {
					artworkCollage(covers, cardW, 0, pal)
					badgeIcon := iconTrending
					if m.hero {
						badgeIcon = iconDiscover
					}
					ui.Row().Style(
						s.Position(s.Absolute), s.Top(10), s.Left(10),
						s.Height(22), s.Padding(0, 8), s.Gap(3),
						s.Radius(shapeFull), s.Align(s.Center),
						s.Background(pal.PrimaryContainer.Alpha(0.92)),
					).Children(func() {
						ui.Icon(badgeIcon).Style(s.Width(13), s.Height(13), s.TextColor(pal.OnPrimaryContainer))
						ui.Text(m.badge).Style(s.Font("Google Sans Flex"), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(pal.OnPrimaryContainer))
					})
					// Hover Play FAB (.ym-card-play: bottom-right 36x36 / 44x44)
					ui.Row().Style(s.Dynamic(func() s.Attr {
						op := float32(0)
						sc := float32(0.85)
						if hovered.Get() {
							op = 1
							sc = 1
						}
						return s.Of(
							s.Position(s.Absolute), s.Right(10), s.Bottom(10),
							s.Size(playSz), s.Radius(playSz/2), s.Align(s.Center), s.Justify(s.Center),
							s.Background(pal.Primary), s.TextColor(pal.OnPrimary),
							s.Opacity(op), s.Scale(sc), s.Shadow(m3CardShadow),
							ui.Animate(trButtonMorph),
						)
					})).Children(func() {
						ui.Icon(iconPlay).Style(s.Width(playSz*0.48), s.Height(playSz*0.48))
					})
				})
				ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 12, 12), s.Gap(2)).Children(func() {
					ui.Text(m.title).Style(s.Font("Google Sans Flex"), s.FontSize(titleFs), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface), s.NoWrap(true))
					ui.Textf("%d 首曲目", len(m.tracks)).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
				})
			})
		}
	})
}

// ── Roam Fallback Page (nav clicking enters roamModeStage directly) ──────────

func (a *App) roamPage(pal visualPalette) {
	tracks := a.tracks.Get()
	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(20)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("漫游").Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				ui.Text("随心发现曲库中的好声音").Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant))
			})
			m3PillButtonPal("立即漫游", iconExplore, buttonPrimary, pal, a.startRoam)
		})
		if len(tracks) == 0 {
			m3EmptyState(iconExplore, "曲库为空，无法开启漫游", "添加本地音乐文件夹后即可启动智能随机漫游。", func() { a.Navigate(RouteFolders) })
		}
	})
}

// ── All Music Page (1:1 Project-Carminium/web/pages/music.js) ────────────────

func (a *App) musicPage(pal visualPalette) {
	all := a.tracks.Get()
	query := strings.TrimSpace(a.musicQuery.Get())
	exclArtists := a.musicExclArtists.Get()
	exclAlbums := a.musicExclAlbums.Get()
	letterFilter := a.musicLetter

	artExcl := map[string]bool{}
	for _, x := range exclArtists {
		artExcl[x] = true
	}
	albExcl := map[string]bool{}
	for _, x := range exclAlbums {
		albExcl[x] = true
	}

	q := newNameQuery(query)
	sortKey := a.musicSort.Get()
	// Sort compact keys once instead of moving complete Track records and
	// lowercasing both sides at every comparison.
	type sortEntry struct {
		index int
		text  string
	}
	order := make([]sortEntry, 0, len(all))
	for i := range all {
		t := &all[i]
		if len(artExcl) > 0 && artExcl[strings.TrimSpace(t.Artist)] || len(albExcl) > 0 && albExcl[strings.TrimSpace(t.Album)] || q.raw != "" && !q.track(*t) {
			continue
		}
		var key string
		switch sortKey {
		case "artist":
			key = t.Artist
		case "album":
			key = t.Album
		case "year":
		default:
			key = t.TitleOrPath()
		}
		order = append(order, sortEntry{i, strings.ToLower(key)})
	}
	sort.SliceStable(order, func(i, j int) bool {
		if sortKey == "year" {
			return all[order[i].index].Year > all[order[j].index].Year
		}
		if sortKey == "za" {
			return order[i].text > order[j].text
		}
		return order[i].text < order[j].text
	})
	sorted := make([]Track, len(order))
	for i, entry := range order {
		sorted[i] = all[entry.index]
	}

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("所有音乐").Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				sub := fmt.Sprintf("%d 首曲目", len(sorted))
				if query != "" || len(exclArtists) > 0 || len(exclAlbums) > 0 {
					sub = fmt.Sprintf("%d / %d 首曲目", len(sorted), len(all))
				}
				ui.Text(sub).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.Padding(4, 0, 0, 0))
			})
			// Filter + Batch Multi-Select + Sort dropdown + primary "全部播放" button (matching music.js)
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				selOn := a.multiSelectOn.Get()
				selBg, selFg := s.Transparent, pal.OnSurfaceVariant
				if selOn {
					selBg, selFg = pal.PrimaryContainer, pal.OnPrimaryContainer
				}
				m3IconButtonStyled(iconCheck, 18, 40, a.T("btn.batch_select"), selBg, selFg, pal.Hover, func() {
					next := !a.multiSelectOn.Peek()
					a.multiSelectOn.Set(next)
					if !next {
						a.multiSelected.Set([]string{})
					}
				})
				filterBg, filterFg := s.Transparent, pal.OnSurfaceVariant
				if len(exclArtists)+len(exclAlbums) > 0 {
					filterBg, filterFg = pal.SecondaryContainer, pal.OnSecondaryContainer
				}
				m3IconButtonStyled(iconFilterAlt, 20, 40, a.T("btn.filter"), filterBg, filterFg, pal.Hover, func() {
					a.musicFilterOpen.Set(true)
				})
				m3DropdownSelect("排序", a.musicSort.Get, []selectOption{
					{"az", "A-Z"},
					{"za", "Z-A"},
					{"artist", "艺术家"},
					{"album", "专辑"},
					{"year", "年份"},
				}, pal, func(v string) { a.musicSort.Set(v) })
				m3PillButtonPal(a.T("btn.play_all"), iconPlay, buttonPrimary, pal, func() { a.playTrackList(sorted, 0) })
			})
		})

		// Sticky Batch Multi-Select Toolbar when batch selection is enabled
		if a.multiSelectOn.Get() {
			selIDs := a.multiSelected.Get()
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(10, 14), s.Gap(8), s.Radius(shapeLarge),
				s.Background(pal.SecondaryContainer), s.Align(s.Center), s.Wrap(true),
			).Children(func() {
				ui.Textf("已选择 %d 首曲目", len(selIDs)).Style(s.Font("Google Sans Flex"), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(pal.OnSecondaryContainer), s.Grow(1))
				m3PillButtonPal("全选", nil, buttonText, pal, func() {
					ids := make([]string, 0, len(sorted))
					for _, t := range sorted {
						ids = append(ids, t.ID)
					}
					a.multiSelected.Set(ids)
				})
				m3PillButtonPal("加入队列", iconQueue, buttonTonal, pal, func() {
					if a.pl == nil || len(selIDs) == 0 {
						return
					}
					set := map[string]bool{}
					for _, id := range selIDs {
						set[id] = true
					}
					var pts []player.Track
					for _, t := range sorted {
						if set[t.ID] {
							pts = append(pts, t.playerTrack())
						}
					}
					a.pl.AppendQueue(pts)
					a.showToast(fmt.Sprintf("已将 %d 首曲目加入播放队列", len(pts)))
				})
				m3PillButtonPal("批量喜爱", iconHeart, buttonTonal, pal, func() {
					set := map[string]bool{}
					for _, id := range selIDs {
						set[id] = true
					}
					n := 0
					for _, t := range sorted {
						if set[t.ID] && !t.Liked {
							a.setLiked(t, true)
							n++
						}
					}
					a.showToast(fmt.Sprintf("已收藏 %d 首曲目", n))
				})
				m3PillButtonPal("新建歌单", iconPlaylist, buttonTonal, pal, func() {
					if len(selIDs) == 0 || a.lib == nil {
						return
					}
					idsCopy := append([]string(nil), selIDs...)
					a.openPrompt("从所选曲目创建歌单", "", "输入歌单名称", func(name string) {
						pl, err := a.lib.CreatePlaylist(context.Background(), name)
						if err != nil {
							a.showToast("创建失败：" + err.Error())
							return
						}
						added, _ := a.lib.AddPlaylistTracks(context.Background(), pl.ID, idsCopy)
						a.refreshPlaylists()
						a.multiSelectOn.Set(false)
						a.multiSelected.Set([]string{})
						a.showToast(fmt.Sprintf("已创建歌单「%s」（%d 首）", pl.Name, added))
					})
				})
				m3PillButtonPal("取消", nil, buttonText, pal, func() {
					a.multiSelectOn.Set(false)
					a.multiSelected.Set([]string{})
				})
			})
		}

		m3SearchFieldPal(a.musicQuery, "在所有音乐中搜索...", pal, nil)

		// Active exclusion filter chips
		if len(exclArtists) > 0 || len(exclAlbums) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6), s.Align(s.Center)).Children(func() {
				removeFrom := func(sig *ui.Signal[[]string], target string) {
					cur := sig.Peek()
					next := make([]string, 0, len(cur))
					for _, x := range cur {
						if x != target {
							next = append(next, x)
						}
					}
					sig.Set(next)
				}
				for _, ar := range exclArtists {
					ar := ar
					chip := ui.ButtonBase().Label("移除排除 "+ar).OnClick(func() { removeFrom(a.musicExclArtists, ar) }).Style(
						s.Height(28), s.Padding(0, 10), s.Gap(4), s.Radius(14), s.Align(s.Center),
						s.Background(pal.ErrorContainer), s.TextColor(pal.OnErrorContainer), s.Cursor(s.CursorPointer),
					)
					chip.Children(func() {
						ui.Text("排除艺人: "+ar).Style(s.FontSize(12), s.FontWeight(s.Medium))
						ui.Icon(iconClose).Style(s.Width(14), s.Height(14))
					})
				}
				for _, al := range exclAlbums {
					al := al
					chip := ui.ButtonBase().Label("移除排除 "+al).OnClick(func() { removeFrom(a.musicExclAlbums, al) }).Style(
						s.Height(28), s.Padding(0, 10), s.Gap(4), s.Radius(14), s.Align(s.Center),
						s.Background(pal.ErrorContainer), s.TextColor(pal.OnErrorContainer), s.Cursor(s.CursorPointer),
					)
					chip.Children(func() {
						ui.Text("排除专辑: "+al).Style(s.FontSize(12), s.FontWeight(s.Medium))
						ui.Icon(iconClose).Style(s.Width(14), s.Height(14))
					})
				}
			})
		}

		// A-Z quick-jump index bar when library has multiple items
		if len(sorted) > 12 {
			letters := []string{"全部", "#", "A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z"}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(2), s.Align(s.Center)).Children(func() {
				for _, lt := range letters {
					lt := lt
					val := lt
					if val == "全部" {
						val = ""
					}
					btn := ui.ButtonBase().Label(lt).OnClick(func() { letterFilter.Set(val) }).Style(s.Dynamic(func() s.Attr {
						active := letterFilter.Get() == val
						bg, fg := s.Transparent, pal.OnSurfaceVariant
						if active {
							bg, fg = pal.SecondaryContainer, pal.OnSecondaryContainer
						}
						return s.Of(
							s.MinWidth(24), s.Height(24), s.Padding(0, 6), s.Radius(12),
							s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
							s.Background(bg), s.TextColor(fg), s.Hover(s.Background(pal.Hover)),
						)
					}))
					btn.Children(func() {
						ui.Text(lt).Style(s.FontSize(11), s.FontWeight(s.Semibold))
					})
				}
			})
		}

		ui.Dynamic(func() {
			lt := letterFilter.Get()
			shown := sorted
			if lt != "" {
				shown = make([]Track, 0, len(sorted))
				for _, t := range sorted {
					title := strings.TrimSpace(t.TitleOrPath())
					first := "#"
					if title != "" {
						ch := strings.ToUpper(string([]rune(title)[0]))
						if ch >= "A" && ch <= "Z" {
							first = ch
						}
					}
					if first == lt {
						shown = append(shown, t)
					}
				}
			}
			if len(shown) == 0 {
				m3EmptyState(iconMusic, "没有匹配的音乐", "尝试调整关键词、排除条件或在媒体库中扫描新文件夹。", func() { a.Navigate(RouteFolders) })
				return
			}
			a.segmentedTrackList(shown, false, pal)
		})
	})
}

// segmentedTrackList renders Project Carminium's exact .track-row segmented list:
//   - 40x40px cover (8px radius), no inline heart button (actions in rich ContextMenu)
//   - Playing row morphs all 4 corners to 16px, Primary 12% tint, Semibold Primary title
//   - Numbered rows swap track number for graphic_eq icon when playing
//   - Clickable Artist & Album navigation links in subtitle!
func (a *App) segmentedTrackList(items []Track, numbered bool, pal visualPalette) {
	a.segmentedTrackListRemovable(items, numbered, pal, nil)
}

func (a *App) segmentedTrackListRemovable(items []Track, numbered bool, pal visualPalette, onRemove func(Track)) {
	a.trackRows(items, numbered, pal, onRemove, nil)
}

func (a *App) trackRows(items []Track, numbered bool, pal visualPalette, onRemove func(Track), lyricMatches map[string]library.LyricMatch) {
	n := len(items)
	renderRow := func(idx int) {
		t := items[idx]
		baseRad := segRadius(idx, n)
		match := lyricMatches[t.ID]
		rowHeight := trackRowHeight
		if match.Line != "" {
			rowHeight += 18
		}
		if match.Translation != "" {
			rowHeight += 18
		}
		row := ui.Row().Style(s.Dynamic(func() s.Attr {
			active := a.selected.Get() == t.ID
			bg := pal.SurfaceContainerLow
			rad := baseRad
			if active {
				bg = pal.Primary.Alpha(0.12).Over(pal.SurfaceContainerLow)
				rad = s.Radius(shapeLarge)
			}
			return s.Of(
				s.Width(s.Fill), s.Height(rowHeight), s.Padding(0, 16), s.Gap(12),
				rad, s.Align(s.Center), s.Background(bg), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
				ui.Animate(trSegRowMorph),
			)
		}))
		row.ContextMenu(func(m *ui.Menu) {
			m.Item("立即播放").OnClick(func() { a.playTrackList(items, idx) })
			m.Item("下一首播放").OnClick(func() {
				if a.pl != nil {
					a.pl.AddNext(t.playerTrack())
				}
				a.showToast("已添加到下一首播放：" + t.TitleOrPath())
			})
			m.Item("添加到播放队列").OnClick(func() {
				if a.pl != nil {
					a.pl.AppendTrack(t.playerTrack())
				}
				a.showToast("已添加到播放队列：" + t.TitleOrPath())
			})
			if t.Liked {
				m.Item("取消喜爱").OnClick(func() { a.setLiked(t, false) })
			} else {
				m.Item("添加到喜爱").OnClick(func() { a.setLiked(t, true) })
			}
			if a.lib != nil {
				m.Submenu("添加到歌单", func(sub *ui.Menu) {
					cachedPlaylists := a.sidebarPlaylists.Peek()
					for _, pl := range cachedPlaylists {
						pl := pl
						if pl.Source != "" && pl.Source != "local" {
							if belongsToPlaylist(t, pl) {
								sub.Item(pl.Name + " · " + pl.ServerName).OnClick(func() { a.addToRemotePlaylist(pl, t) })
							}
							continue
						}
						sub.Item(pl.Name).OnClick(func() {
							added, err := a.lib.AddPlaylistTracks(context.Background(), pl.ID, []string{t.ID})
							if err != nil {
								a.showToast("添加失败：" + err.Error())
							} else if added == 0 {
								a.showToast("曲目已在歌单「" + pl.Name + "」中")
							} else {
								a.remoteRev.Update(func(v int) int { return v + 1 })
								a.refreshPlaylists()
								a.showToast("已添加到歌单「" + pl.Name + "」")
							}
						})
					}
					if len(cachedPlaylists) > 0 {
						sub.Separator()
					}
					sub.Item("新建歌单…").OnClick(func() {
						a.openPrompt("新建歌单并添加曲目", "", "输入歌单名称", func(name string) {
							pl, err := a.lib.CreatePlaylist(context.Background(), name)
							if err != nil {
								a.showToast("创建歌单失败：" + err.Error())
								return
							}
							_, _ = a.lib.AddPlaylistTracks(context.Background(), pl.ID, []string{t.ID})
							a.refreshPlaylists()
							a.showToast("已创建歌单「" + pl.Name + "」并添加曲目")
						})
					})
				})
			}
			m.Separator()
			if t.Album != "" {
				m.Item("查看专辑").OnClick(func() {
					a.detailAlbumKey.Set(trackAlbumKey(t))
					a.Navigate(RouteAlbums)
				})
			}
			if t.Artist != "" {
				m.Item("查看艺术家").OnClick(func() {
					a.detailArtistName.Set(t.Artist)
					a.Navigate(RouteArtists)
				})
			}
			if t.HasCover {
				m.Item("查看专辑封面").OnClick(func() { a.openArtworkViewer(t.ID) })
			}
			m.Separator()
			m.Item("在文件资源管理器中显示").OnClick(func() { a.revealInExplorer(t.Path) })
			m.Item("编辑标签").OnClick(func() { a.openTagEditor(t.Path) })
			m.Item("文件信息").OnClick(func() {
				src := t.Source
				if src == "" {
					src = "local"
				}
				info := fmt.Sprintf("标题: %s\n艺术家: %s\n专辑: %s\n来源: %s\n时长: %s\n格式: %s\n路径: %s",
					t.TitleOrPath(), t.Artist, t.Album, src, formatDuration(t.DurationMS), t.Format, t.Path)
				a.openInfoDialog("文件信息", info, true)
			})
		})
		row.OnClick(func() {
			if a.multiSelectOn.Peek() {
				cur := append([]string(nil), a.multiSelected.Peek()...)
				found := -1
				for i, id := range cur {
					if id == t.ID {
						found = i
						break
					}
				}
				if found >= 0 {
					cur = append(cur[:found], cur[found+1:]...)
				} else {
					cur = append(cur, t.ID)
				}
				a.multiSelected.Set(cur)
				return
			}
			a.playTrackList(items, idx)
		})
		row.Children(func() {
			ui.Show(a.multiSelectOn.Get, func() {
				ui.Dynamic(func() {
					sel := false
					for _, id := range a.multiSelected.Get() {
						if id == t.ID {
							sel = true
							break
						}
					}
					cbBg := s.Transparent
					cbBorder := pal.Outline
					if sel {
						cbBg = pal.Primary
						cbBorder = pal.Primary
					}
					ui.Row().Style(
						s.Size(20), s.Radius(6), s.NoShrink(true),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(cbBg), s.BorderWidth(1.5), s.BorderColor(cbBorder),
					).Children(func() {
						if sel {
							ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(pal.OnPrimary))
						}
					})
				})
			})
			if numbered {
				num := t.TrackNum
				if num <= 0 {
					num = idx + 1
				}
				ui.Row().Style(s.Width(32), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					ui.Dynamic(func() {
						if a.selected.Get() == t.ID {
							ui.Icon(iconGraphicEq).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
						} else {
							ui.Textf("%d", num).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant))
						}
					})
				})
			} else {
				artworkElementRounded(a.trackArtwork(t, 80), 40, 8, pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(func() string {
					dispTitle := t.TitleOrPath()
					if a.titleTrans.Get() {
						if alias := a.trackTitleAlias(t); alias != "" {
							dispTitle += " (" + alias + ")"
						}
					}
					return dispTitle
				}).Style(s.Dynamic(func() s.Attr {
					active := a.selected.Get() == t.ID
					fg := pal.OnSurface
					fw := s.Medium
					if active {
						fg = pal.Primary
						fw = s.Semibold
					}
					return s.Of(
						s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(fw),
						s.TextColor(fg), s.NoWrap(true), ui.Animate(trControlFast),
					)
				}))
				// Clickable Artist & Album links matching utils.js:764-785
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Overflow(s.Clip)).Children(func() {
					if strings.TrimSpace(t.Artist) != "" {
						artLnk := ui.ButtonBase().Label(t.Artist).OnClick(func() {
							a.detailArtistName.Set(t.Artist)
							a.Navigate(RouteArtists)
						}).Style(
							s.Padding(0), s.Background(s.Transparent), s.TextColor(pal.OnSurfaceVariant),
							s.Hover(s.TextColor(pal.Primary)), s.Cursor(s.CursorPointer),
						)
						artLnk.Children(func() {
							ui.Text(t.Artist).Style(s.FontSize(12), s.NoWrap(true))
						})
					}
					if !numbered && strings.TrimSpace(t.Artist) != "" && strings.TrimSpace(t.Album) != "" {
						ui.Text("·").Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
					}
					if !numbered && strings.TrimSpace(t.Album) != "" {
						albLnk := ui.ButtonBase().Label(t.Album).OnClick(func() {
							a.detailAlbumKey.Set(trackAlbumKey(t))
							a.Navigate(RouteAlbums)
						}).Style(
							s.Padding(0), s.Background(s.Transparent), s.TextColor(pal.OnSurfaceVariant),
							s.Hover(s.TextColor(pal.Primary)), s.Cursor(s.CursorPointer),
						)
						albLnk.Children(func() {
							ui.Text(t.Album).Style(s.FontSize(12), s.NoWrap(true))
						})
					}
				})
				if match.Line != "" {
					lineColor, translationColor := pal.Primary, pal.OnSurfaceVariant
					if match.Source == "translation" {
						lineColor, translationColor = translationColor, lineColor
					}
					ui.Text(match.Line).Style(s.FontSize(12), s.TextColor(lineColor), s.NoWrap(true))
					if match.Translation != "" {
						ui.Text(match.Translation).Style(s.FontSize(12), s.TextColor(translationColor), s.NoWrap(true))
					}
				}
			})
			ui.Text(formatDuration(t.DurationMS)).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
			if onRemove != nil {
				m3IconButtonStyled(iconPlaylistRem, 18, 34, "从歌单移除", s.Transparent, pal.OnSurfaceVariant, pal.ErrorContainer, func() {
					onRemove(t)
				})
			}
		})
	}
	libraryRows(n, trackRowHeight, 2, len(lyricMatches) > 0, renderRow)
}

func libraryRows(n int, height, gap float32, variable bool, renderRow func(int)) {
	if n <= 24 && height < 100 {
		ui.Column().Style(s.Width(s.Fill), s.Gap(gap)).Children(func() {
			for i := range n {
				renderRow(i)
			}
		})
		return
	}
	// Pages scroll as a whole. Keep every row reachable beyond the toolkit's
	// unbounded-list limit, mounting artwork and controls only near the viewport.
	indices := rowIndices(min(n, 2048))
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		for start := 0; start < n; start += len(indices) {
			block := indices[:min(len(indices), n-start)]
			list := ui.List(block, rowKey, func(i int, _ ui.ListRow) { renderRow(start + i) }).
				MadeWhileShown(func(int) bool { return true }).RowStyle(s.Of(s.Padding(0, 0, gap, 0), s.Background(s.Transparent)))
			if variable {
				list.EstimatedRowHeight(height + gap)
			} else {
				list.RowHeight(height + gap)
			}
			list.Style(s.Width(s.Fill), s.NoShrink(true), s.Grow(0), s.Background(s.Transparent))
		}
	})
}

// ── Albums Grid & Detail (1:1 Project-Carminium/web/pages/albums.js) ─────────

func (a *App) albumsPageHost() {
	ui.Show(func() bool { return a.detailAlbumKey.Get() == "" }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			ui.Dynamic(func() { a.albumsGridView(a.activePalette()) })
		})
	})
	ui.Show(func() bool { return a.detailAlbumKey.Get() != "" }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			ui.Dynamic(func() {
				pal := a.activePalette()
				albums := a.albumCards()
				key := a.detailAlbumKey.Get()
				for _, alb := range albums {
					if slices.Contains(alb.keys, key) {
						a.albumDetailPage(alb, pal)
						return
					}
				}
				// Older saved navigation keys use the song credit rather than album artist.
				for _, alb := range albums {
					for _, t := range alb.tracks {
						if t.Album+"\x00"+t.Artist == key {
							a.albumDetailPage(alb, pal)
							return
						}
					}
				}
				a.albumsGridView(pal)
			})
		})
	})
}

func (a *App) albumCardItem(alb albumVisualCard, cardW float32, pal visualPalette) {
	bm := a.trackArtwork(alb.cover, 240)
	card := ui.ButtonBase().Label(alb.name).OnClick(func() {
		a.detailAlbumKey.Set(alb.key)
		if a.route.Peek() != RouteAlbums {
			a.Navigate(RouteAlbums)
		}
	}).Style(
		s.Width(cardW), s.Direction(s.Vertical), s.Padding(0), s.Gap(0),
		s.Radius(shapeLarge), s.Background(pal.SurfaceContainer), s.Overflow(s.Clip),
		s.Align(s.Stretch), s.Cursor(s.CursorPointer),
		motionCardInteractive,
	)
	card.ContextMenu(func(m *ui.Menu) {
		m.Item("播放专辑").OnClick(func() { a.playTrackList(alb.tracks, 0) })
		m.Item("查看艺术家").OnClick(func() {
			a.detailArtistName.Set(alb.artist)
			a.Navigate(RouteArtists)
		})
	})
	card.Children(func() {
		// Full-bleed edge-to-edge 1:1 artwork at top of card (matching style.css:1628-1696)
		artworkElementRounded(bm, cardW, 0, pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 12, 12), s.Gap(2)).Children(func() {
			ui.Text(alb.name).Style(s.Font("Google Sans Flex"), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface), s.NoWrap(true))
			yr := "?"
			if alb.year > 0 {
				yr = fmt.Sprintf("%d", alb.year)
			}
			ui.Textf("%s · %s · %d 首", a.albumCredit(alb), yr, len(alb.tracks)).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
		})
	})
}

func (a *App) albumsGridView(pal visualPalette) {
	all := a.albumCards()
	q := newNameQuery(a.albumsQuery.Get())
	filtered := make([]albumVisualCard, 0, len(all))
	for _, alb := range all {
		if q.album(alb) {
			filtered = append(filtered, alb)
		}
	}
	sortKey := a.albumsSort.Get()
	sort.SliceStable(filtered, func(i, j int) bool {
		switch sortKey {
		case "za":
			return strings.ToLower(filtered[i].name) > strings.ToLower(filtered[j].name)
		case "artist":
			return strings.ToLower(filtered[i].artist) < strings.ToLower(filtered[j].artist)
		case "year":
			return filtered[i].year > filtered[j].year
		default:
			return strings.ToLower(filtered[i].name) < strings.ToLower(filtered[j].name)
		}
	})

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("专辑").Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				ui.Textf("%d 张专辑", len(filtered)).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.Padding(4, 0, 0, 0))
			})
			m3DropdownSelect("专辑排序", a.albumsSort.Get, []selectOption{
				{"az", "A-Z"},
				{"za", "Z-A"},
				{"artist", "艺术家"},
				{"year", "年份"},
			}, pal, func(v string) { a.albumsSort.Set(v) })
		})

		m3SearchFieldPal(a.albumsQuery, "搜索专辑或艺术家...", pal, nil)

		if len(filtered) == 0 {
			m3EmptyState(iconAlbum, "暂无专辑", "扫描包含音频标签的文件夹后，专辑会自动分组展示。", func() { a.Navigate(RouteFolders) })
			return
		}
		grid := ui.Column().Label("专辑网格").Style(s.Width(s.Fill))
		grid.Children(func() {
			cards := func(items []albumVisualCard) {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(16), s.Align(s.Start)).Children(func() {
					for _, alb := range items {
						a.albumCardItem(alb, 168, pal)
					}
				})
			}
			if len(filtered) <= 24 {
				cards(filtered)
				return
			}
			size := grid.Size()
			columns := ui.NewMemo(func() int { return max(1, int((size.Get().Width+16)/184)) })
			ui.Dynamic(func() {
				cols := columns.Get()
				libraryRows((len(filtered)+cols-1)/cols, 224, 16, true, func(i int) {
					cards(filtered[i*cols : min((i+1)*cols, len(filtered))])
				})
			})
		})
	})
}

func (a *App) albumDetailPage(alb albumVisualCard, pal visualPalette) {
	bm := a.trackArtwork(alb.cover, 480)
	albumLiked := false
	likedName, likedArtist := alb.name, alb.artist
	if a.lib != nil {
		for _, key := range alb.keys {
			name, artist, _ := strings.Cut(key, "\x00")
			if ok, _ := a.lib.IsAlbumLiked(context.Background(), name, artist); ok {
				albumLiked = true
				likedName, likedArtist = name, artist
				break
			}
		}
	}
	likedSig := ui.NewSignal(albumLiked)

	ui.Column().Style(s.Width(s.Fill), s.Padding(16, pageInset, 36, pageInset), s.Gap(20)).Children(func() {
		// Exact .detail-header: 208px cover + blurred halo, bottom-aligned text + 48px actions, bottom divider
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(12, 8, 24, 8), s.Gap(28), s.Align(s.Stretch),
		).Children(func() {
			// 208x208 cover with adaptive blurred halo behind it (.detail-cover-blur)
			ui.ZStack().Style(s.Size(208), s.NoShrink(true)).Children(func() {
				if bm != nil {
					ui.Box().Style(s.Position(s.Absolute), s.Insets(-10), s.Blur(28), s.Opacity(0.55), s.Radius(24)).Children(func() {
						ui.Image(func() ui.ImageSource { return bm }).Fit(ui.Cover).Style(s.Size(228), s.Radius(24))
					})
				}
				ui.Box().Style(s.Radius(24), s.Shadow(m3RaisedShadow)).Children(func() {
					artworkElementRounded(bm, 208, 24, pal.SurfaceContainerHigh, pal.Primary)
				})
			})

			// Bottom-aligned metadata + actions (.detail-meta-stacked)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.End), s.Gap(6)).Children(func() {
				ui.Text(alb.name).Style(s.Font("Google Sans Flex"), s.FontSize(30), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				artistBtn := ui.ButtonBase().Label(alb.artist).OnClick(func() {
					a.detailArtistName.Set(alb.artist)
					a.Navigate(RouteArtists)
				}).Style(s.Padding(0), s.Justify(s.Start), s.Background(s.Transparent), s.Cursor(s.CursorPointer))
				artistBtn.Children(func() {
					ui.Text(a.albumCredit(alb)).Style(s.Font("Google Sans Flex"), s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(pal.Primary))
				})
				meta := fmt.Sprintf("%d 首", len(alb.tracks))
				if alb.year > 0 {
					meta = fmt.Sprintf("%d · %d 首", alb.year, len(alb.tracks))
				}
				ui.Text(meta).Style(s.FontSize(12.5), s.TextColor(pal.OnSurfaceVariant))

				ui.Row().Style(s.Gap(12), s.Padding(18, 0, 0, 0), s.Align(s.Center)).Children(func() {
					playBtn := ui.ButtonBase().Label("播放").OnClick(func() {
						a.playTrackList(alb.tracks, 0)
					}).Style(
						s.Height(48), s.Padding(0, 28), s.Gap(8), s.Radius(24), s.Cursor(s.CursorPointer),
						s.Align(s.Center), s.Justify(s.Center), s.Background(pal.Primary), s.TextColor(pal.OnPrimary),
						s.Hover(s.Background(pal.Primary.Mix(pal.OnPrimary, 0.08))),
						s.Pressed(s.Scale(0.97), s.Radius(shapeSmall)),
						ui.Animate(trButtonMorph),
					)
					playBtn.Children(func() {
						ui.Icon(iconPlay).Style(s.Width(20), s.Height(20))
						ui.Text("播放").Style(s.Font("Google Sans Flex"), s.FontSize(15), s.FontWeight(s.Bold))
					})

					likeBtn := ui.ButtonBase().Label("收藏专辑").OnClick(func() {
						next := !likedSig.Peek()
						likedSig.Set(next)
						if a.lib != nil {
							_ = a.lib.SetAlbumLiked(context.Background(), likedName, likedArtist, next)
						}
					}).Style(s.Dynamic(func() s.Attr {
						isL := likedSig.Get()
						bg := pal.SurfaceContainerHigh
						fg := pal.OnSurface
						if isL {
							bg = pal.ErrorContainer
							fg = pal.Error
						}
						return s.Of(
							s.Size(48), s.Radius(24), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
							s.Background(bg), s.TextColor(fg), s.Pressed(s.Radius(shapeSmall)),
							ui.Animate(trButtonMorph),
						)
					}))
					likeBtn.Children(func() {
						ui.Icon(func() *ui.SVG {
							if likedSig.Get() {
								return iconHeartFilled
							}
							return iconHeart
						}).Style(s.Width(22), s.Height(22))
					})
				})
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.OutlineVariant))

		a.segmentedTrackList(alb.tracks, true, pal)
	})
}

// ── Artists Segmented List & Hero Detail (1:1 Project-Carminium/web/pages/artists.js)

func (a *App) artistsPageHost() {
	ui.Show(func() bool { return a.detailArtistName.Get() == "" }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			ui.Dynamic(func() { a.artistsListView(a.activePalette()) })
		})
	})
	ui.Show(func() bool { return a.detailArtistName.Get() != "" }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			ui.Dynamic(func() {
				_ = a.artistRev.Get()
				pal := a.activePalette()
				var links []library.ArtistLink
				if a.lib != nil {
					links, _ = a.lib.ListArtistLinks(context.Background())
				}
				artists := groupArtistsSmart(a.tracks.Get(), a.artistSep.Get(), links)
				name := a.detailArtistName.Get()
				for _, art := range artists {
					if strings.EqualFold(art.name, name) || slices.ContainsFunc(art.members, func(member string) bool { return strings.EqualFold(member, name) }) {
						a.artistDetailPage(art, pal)
						return
					}
				}
				a.artistsListView(pal)
			})
		})
	})
}

// artistsListView matches Project Carminium's exact .artist-list M3E segmented list
// (64px rows, 44x44 circular avatar, album & track counts, trailing chevron, sort & search).
func (a *App) artistAvatarBitmap(name string, fallback Track, maxSide int) *ui.Bitmap {
	if a.lib != nil && strings.TrimSpace(name) != "" {
		if ov, ok := a.lib.GetArtistOverride(context.Background(), name); ok && strings.TrimSpace(ov.ImagePath) != "" {
			if bm := loadFileBitmap(ov.ImagePath, a.artwork, maxSide); bm != nil {
				return bm
			}
		}
	}
	return a.trackArtwork(fallback, maxSide)
}

func (a *App) artistsListView(pal visualPalette) {
	_ = a.artistRev.Get()
	var links []library.ArtistLink
	if a.lib != nil {
		links, _ = a.lib.ListArtistLinks(context.Background())
	}
	all := groupArtistsSmart(a.tracks.Get(), a.artistSep.Get(), links)
	q := newNameQuery(a.artistsQuery.Get())
	filtered := make([]artistVisualCard, 0, len(all))
	for _, art := range all {
		if q.artist(art) {
			filtered = append(filtered, art)
		}
	}
	sortKey := a.artistsSort.Get()
	sort.SliceStable(filtered, func(i, j int) bool {
		switch sortKey {
		case "za":
			return strings.ToLower(filtered[i].name) > strings.ToLower(filtered[j].name)
		case "albums":
			return filtered[i].albumCount > filtered[j].albumCount
		case "tracks":
			return len(filtered[i].tracks) > len(filtered[j].tracks)
		default:
			return strings.ToLower(filtered[i].name) < strings.ToLower(filtered[j].name)
		}
	})

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("艺术家").Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				ui.Textf("%d 位艺术家", len(filtered)).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.Padding(4, 0, 0, 0))
			})
			m3DropdownSelect("艺术家排序", a.artistsSort.Get, []selectOption{
				{"az", "A-Z"},
				{"za", "Z-A"},
				{"albums", "按专辑数"},
				{"tracks", "按曲目数"},
			}, pal, func(v string) { a.artistsSort.Set(v) })
		})

		m3SearchFieldPal(a.artistsQuery, "搜索艺术家...", pal, nil)

		if len(filtered) == 0 {
			m3EmptyState(iconArtist, "暂无艺术家", "扫描媒体库后即可按艺术家浏览。", func() { a.Navigate(RouteFolders) })
			return
		}
		libraryRows(len(filtered), 64, 2, false, func(i int) {
			art := filtered[i]
			radius := segRadius(i, len(filtered))
			bm := a.artistAvatarBitmap(art.name, art.cover, 96)
			row := ui.ButtonBase().Label(art.name).OnClick(func() {
				a.detailArtistTab.Set("songs")
				a.detailArtistName.Set(art.name)
			}).Style(
				s.Width(s.Fill), s.Height(64), s.Padding(0, 16), s.Gap(14), radius,
				s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
				s.Background(pal.SurfaceContainerLow),
				s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
				ui.Animate(trSegRowMorph),
			)
			row.Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(14)).Children(func() {
					artworkElementRounded(bm, 44, 22, pal.SecondaryContainer, pal.OnSecondaryContainer)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(art.name).Style(s.Font("Google Sans Flex"), s.FontSize(14.5), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface), s.NoWrap(true))
						ui.Textf("%d 张专辑 · %d 首曲目", art.albumCount, len(art.tracks)).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
					})
				})
				ui.Icon(iconChevron).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnSurfaceVariant))
			})
		})
	})
}

func (a *App) artistDetailPage(art artistVisualCard, pal visualPalette) {
	bm := a.artistAvatarBitmap(art.name, art.cover, 640)
	artistLiked := false
	if a.lib != nil {
		artistLiked, _ = a.lib.IsArtistLiked(context.Background(), art.name)
	}
	likedSig := ui.NewSignal(artistLiked)
	moreOpen := a.artistMoreOpen

	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		// Full-bleed Hero Banner
		ui.ZStack().Style(s.Width(s.Fill), s.Height(320), s.Overflow(s.Clip)).Children(func() {
			if bm != nil {
				ui.Image(func() ui.ImageSource { return bm }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.PrimaryContainer))
			}
			ui.Box().Style(s.Position(s.Absolute), s.Insets(0)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{
					Angle: 180,
					Stops: []ui.GradientStop{
						{Color: s.RGBA(0, 0, 0, 0.10), At: 0},
						{Color: s.RGBA(0, 0, 0, 0.42), At: 0.65},
						{Color: pal.SurfaceContainerLowest, At: 1.0},
					},
				}, 0)
			})

			ui.Row().Style(
				s.Position(s.Absolute), s.Left(pageInset), s.Right(pageInset), s.Bottom(26),
				s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(16),
			).Children(func() {
				ui.Text(art.name).Style(
					s.Font("Google Sans Flex"), s.FontSize(40), s.FontWeight(s.Bold),
					s.TextColor(s.Hex("#FFFFFF")), s.Grow(1),
				)
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					moreBtn := m3IconButtonStyled(iconMoreVert, 20, 48, "更多艺术家操作", pal.SurfaceContainerHigh.Alpha(0.90), pal.OnSurface, pal.SurfaceContainerHighest, func() {
						moreOpen.Set(!moreOpen.Peek())
					})
					ui.PopoverBase(moreBtn, moreOpen, func(panel ui.Element) {
						panel.Style(
							s.Width(196), s.Padding(8), s.Gap(2), s.Radius(24),
							s.Background(pal.SurfaceContainer.Alpha(0.96)), s.Shadow(m3MenuShadow),
							motionPopoverStyle,
						)
						actBtn := func(lbl string, ic *ui.SVG, fn func()) {
							b := ui.ButtonBase().Label(lbl).OnClick(func() {
								moreOpen.Set(false)
								fn()
							}).Style(
								s.Width(s.Fill), s.Height(38), s.Padding(0, 12), s.Gap(10), s.Radius(shapeMedium),
								s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
								s.Background(pal.SurfaceContainerLowest), s.TextColor(pal.OnSurface),
								s.Hover(s.Background(pal.SurfaceContainerHighest)),
							)
							b.Children(func() {
								ui.Icon(ic).Style(s.Width(18), s.Height(18))
								ui.Text(lbl).Style(s.FontSize(13), s.FontWeight(s.Medium))
							})
						}
						actBtn("随机播放全部", iconShuffle, func() {
							if a.pl != nil {
								a.pl.SetShuffle(true)
								a.shuffle.Set(true)
							}
							a.playTrackList(art.tracks, 0)
						})
						actBtn("编辑艺术家信息", iconEdit, func() {
							a.artistEditName.Set(art.name)
							a.artistEditOpen.Set(true)
						})
						actBtn("关联 / 合并艺术家", iconArtist, func() {
							a.artistLinkOpen.Set(true)
						})
						actBtn("艺人统计信息", iconAbout, func() {
							a.openInfoDialog(art.name, fmt.Sprintf("曲库收录曲目: %d 首\n专辑数: %d 张", len(art.tracks), art.albumCount), false)
						})
					}, ui.Placement{Side: ui.SideBottom, Offset: 4})

					playBtn := ui.ButtonBase().Label("播放全部").OnClick(func() {
						a.playTrackList(art.tracks, 0)
					}).Style(
						s.Height(48), s.Padding(0, 28), s.Gap(8), s.Radius(24), s.Cursor(s.CursorPointer),
						s.Align(s.Center), s.Justify(s.Center), s.Background(pal.Primary), s.TextColor(pal.OnPrimary),
						s.Hover(s.Background(pal.Primary.Mix(pal.OnPrimary, 0.08))),
						s.Pressed(s.Scale(0.97), s.Radius(shapeSmall)),
						ui.Animate(trButtonMorph),
					)
					playBtn.Children(func() {
						ui.Icon(iconPlay).Style(s.Width(20), s.Height(20))
						ui.Text("播放全部").Style(s.Font("Google Sans Flex"), s.FontSize(15), s.FontWeight(s.Bold))
					})

					likeBtn := ui.ButtonBase().Label("喜爱艺术家").OnClick(func() {
						next := !likedSig.Peek()
						likedSig.Set(next)
						if a.lib != nil {
							_ = a.lib.SetArtistLiked(context.Background(), art.name, next)
						}
					}).Style(s.Dynamic(func() s.Attr {
						isL := likedSig.Get()
						bg := pal.SurfaceContainerHigh.Alpha(0.90)
						fg := pal.OnSurface
						if isL {
							bg = pal.ErrorContainer
							fg = pal.Error
						}
						return s.Of(
							s.Size(48), s.Radius(24), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
							s.Background(bg), s.TextColor(fg), s.Pressed(s.Radius(shapeSmall)),
							ui.Animate(trButtonMorph),
						)
					}))
					likeBtn.Children(func() {
						ui.Icon(func() *ui.SVG {
							if likedSig.Get() {
								return iconHeartFilled
							}
							return iconHeart
						}).Style(s.Width(22), s.Height(22))
					})
				})
			})
		})

		// Tabs & content body
		ui.Column().Style(s.Width(s.Fill), s.Padding(16, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					tabs := []struct{ id, label string }{
						{"songs", "歌曲"},
						{"albums", "专辑"},
						{"bio", "简介"},
					}
					for _, tb := range tabs {
						tb := tb
						btn := ui.ButtonBase().Label(tb.label).OnClick(func() {
							a.detailArtistTab.Set(tb.id)
						}).Style(s.Dynamic(func() s.Attr {
							cur := a.detailArtistTab.Get()
							if cur == "" {
								cur = "songs"
							}
							active := cur == tb.id
							bg := s.Transparent
							fg := pal.OnSurfaceVariant
							if active {
								bg = pal.SecondaryContainer
								fg = pal.OnSecondaryContainer
							}
							return s.Of(
								s.Height(36), s.Padding(0, 18), s.Radius(18), s.Cursor(s.CursorPointer),
								s.Align(s.Center), s.Justify(s.Center), s.Background(bg), s.TextColor(fg),
								s.Hover(s.Background(pal.Hover)), ui.Animate(trPivotTab),
							)
						}))
						btn.Children(func() {
							ui.Text(tb.label).Style(s.Font("Google Sans Flex"), s.FontSize(13.5), s.FontWeight(s.Semibold))
						})
					}
				})
				ui.Textf("%d 张专辑 · %d 首曲目", art.albumCount, len(art.tracks)).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
			})

			ui.Show(func() bool {
				tb := a.detailArtistTab.Get()
				return tb == "" || tb == "songs"
			}, func() {
				ui.Column().Style(s.Width(s.Fill), motionNPContentStyle).Children(func() {
					a.segmentedTrackList(art.tracks, false, pal)
				})
			})
			ui.Show(func() bool { return a.detailArtistTab.Get() == "albums" }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Wrap(true), motionNPContentStyle).Children(func() {
					for _, alb := range groupAlbumsSmart(art.tracks, a.albumSmartGroup.Get(), a.artistSep.Get(), a.artistLinks()...) {
						a.albumCardItem(alb, 168, pal)
					}
				})
			})
			ui.Show(func() bool { return a.detailArtistTab.Get() == "bio" }, func() {
				var ov library.ArtistOverride
				if a.lib != nil {
					ov, _ = a.lib.GetArtistOverride(context.Background(), art.name)
				}
				ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(10), s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLow), motionNPContentStyle).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(art.name).Style(s.Font("Google Sans Flex"), s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
						m3PillButtonPal("编辑简介", iconEdit, buttonOutlined, pal, func() {
							a.artistEditName.Set(art.name)
							a.artistEditOpen.Set(true)
						})
					})
					if ov.Aliases != "" {
						ui.Text("别名："+ov.Aliases).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(pal.Primary))
					}
					bioTxt := strings.TrimSpace(ov.Bio)
					if bioTxt == "" {
						bioTxt = fmt.Sprintf("当前媒体库共收录 %d 张专辑、%d 首曲目。点击右上角「编辑简介」可自定义艺人介绍、别名或头像。", art.albumCount, len(art.tracks))
					}
					ui.Text(bioTxt).Style(s.FontSize(14), s.TextColor(pal.OnSurfaceVariant), s.LineHeight(1.8))
				})
			})
		})
	})
}

// ── Media Library / Folders (1:1 Project-Carminium/web/pages/folders.js) ─────

func (a *App) foldersPage(pal visualPalette) {
	_ = a.foldersRev.Get()
	_ = a.remoteRev.Get()
	q := strings.ToLower(strings.TrimSpace(a.foldersQuery.Get()))

	chip := func(txt string, bg, fg s.Color) {
		ui.Row().Style(s.Height(22), s.Padding(0, 8), s.Radius(11), s.Background(bg), s.Align(s.Center)).Children(func() {
			ui.Text(txt).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(fg), s.NoWrap(true))
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("媒体库").Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				ui.Text("管理本地、osu!、Subsonic、Jellyfin、Emby、WebDAV 与 NAS 曲库").Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.Padding(4, 0, 0, 0))
			})
			m3PillButtonPal("添加媒体库", iconAdd, buttonPrimary, pal, func() {
				a.openAddLibraryModal("local")
			})
		})

		m3SearchFieldPal(a.foldersQuery, "搜索文件夹或流媒体库...", pal, nil)

		if a.lib == nil {
			m3ErrorState(iconError, "数据库不可用", "媒体库数据库尚未初始化。", nil)
			return
		}
		folders, err := a.lib.GetFolders(context.Background())
		if err != nil {
			m3ErrorState(iconError, "媒体库读取失败", err.Error(), nil)
			return
		}
		remotes, _ := a.lib.ListRemoteSources(context.Background())

		filteredFolders := make([]library.Folder, 0, len(folders))
		for _, f := range folders {
			if q == "" || strings.Contains(strings.ToLower(f.Path), q) || strings.Contains(strings.ToLower(f.Kind), q) {
				filteredFolders = append(filteredFolders, f)
			}
		}
		filteredRemotes := make([]library.RemoteSource, 0, len(remotes))
		for _, r := range remotes {
			hay := strings.ToLower(r.Name + " " + r.ServerURL + " " + r.Host + " " + r.ShareName + " " + r.Kind + " " + r.ProtocolMode)
			if q == "" || strings.Contains(hay, q) {
				filteredRemotes = append(filteredRemotes, r)
			}
		}

		if len(filteredFolders) == 0 && len(filteredRemotes) == 0 {
			m3EmptyState(iconFolder, "还没有添加任何媒体库", "点击右上角「添加媒体库」添加本地文件夹、osu! 曲库、媒体服务器或网络共享。", func() {
				a.openAddLibraryModal("local")
			})
			return
		}

		// Local Folders section
		if len(filteredFolders) > 0 {
			sectionHeading("本地文件夹", fmt.Sprintf("%d 个目录", len(filteredFolders)), pal)
			rows := make([]func(s.Attr), 0, len(filteredFolders))
			for _, f := range filteredFolders {
				f := f
				cnt, _ := a.lib.CountFolderTracks(context.Background(), f.ID)
				rows = append(rows, func(radius s.Attr) {
					settingsRowShell(radius, false, pal, func() {
						ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(12), s.Align(s.Center)).Children(func() {
							isOsu := f.Kind == "osu"
							ic := iconFolder
							icBg, icFg := pal.SecondaryContainer, pal.OnSecondaryContainer
							if isOsu {
								ic = iconGamepad
								icBg, icFg = pal.TertiaryContainer, pal.OnTertiaryContainer
							}
							ui.Row().Style(s.Size(42), s.Radius(shapeMedium), s.Background(icBg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
								ui.Icon(ic).Style(s.Width(20), s.Height(20), s.TextColor(icFg))
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(f.Path).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface), s.NoWrap(true))
								ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
									if isOsu {
										chip("osu! 游戏曲库", pal.TertiaryContainer, pal.OnTertiaryContainer)
									} else {
										chip("本地目录", pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
									}
									chip(fmt.Sprintf("%d 首曲目", cnt), pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
									chip("最近扫描："+formatUnix(f.LastScan), pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
								})
							})
						})
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							m3IconButtonStyled(iconRefresh, 18, 36, "重新扫描", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
								go a.scanFolder(f.Path)
							})
							m3IconButtonStyled(iconDelete, 18, 36, "移除文件夹", s.Transparent, pal.Error, pal.ErrorContainer, func() {
								a.openConfirm("移除媒体库文件夹？", fmt.Sprintf("将从曲库中移除 %s 及其曲目索引（不会删除磁盘上的音频文件）。", f.Path), "移除", "取消", func() {
									if err := a.lib.RemoveFolder(context.Background(), f.ID); err != nil {
										a.showToast("移除失败：" + err.Error())
										return
									}
									_ = a.refreshTracks(context.Background())
									a.foldersRev.Update(func(v int) int { return v + 1 })
									a.showToast("已移除文件夹")
								})
							})
						})
					})
				})
			}
			m3SegList(rows)
		}

		// Remote Streaming Sources section (Subsonic / WebDAV / NAS SMB)
		if len(filteredRemotes) > 0 {
			sectionHeading("流媒体库与网络共享", fmt.Sprintf("%d 个源", len(filteredRemotes)), pal)
			rows := make([]func(s.Attr), 0, len(filteredRemotes))
			for _, r := range filteredRemotes {
				r := r
				cnt, _ := a.lib.CountRemoteTracks(context.Background(), r.Kind, r.ID)
				rows = append(rows, func(radius s.Attr) {
					settingsRowShell(radius, false, pal, func() {
						ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(12), s.Align(s.Center)).Children(func() {
							badge := mediaLabel(r.ProtocolMode)
							endpoint := r.ServerURL
							if r.Kind == "webdav" {
								badge = "WebDAV"
							} else if r.Kind == "smb" {
								badge = "NAS / SMB"
								endpoint = `\\` + r.Host + `\` + r.ShareName
							}
							ui.Row().Style(s.Size(42), s.Radius(shapeMedium), s.Background(pal.PrimaryContainer), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
								ui.Icon(iconCloud).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnPrimaryContainer))
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
								ui.Text(r.Name).Style(s.Font("Google Sans Flex"), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface), s.NoWrap(true))
								ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
									chip(badge, pal.PrimaryContainer, pal.OnPrimaryContainer)
									if endpoint != "" {
										chip(endpoint, pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
									}
									chip(fmt.Sprintf("%d 首曲目", cnt), pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
									chip(formatSyncTime(r.LastSync), pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
								})
							})
						})
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							m3IconButtonStyled(iconRefresh, 18, 36, "同步媒体库", s.Transparent, pal.Primary, pal.PrimaryContainer, func() {
								a.syncRemoteSource(r.Kind, r.ID, r.Name)
							})
							m3IconButtonStyled(iconEdit, 18, 36, "编辑配置", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
								a.openEditRemoteModal(r)
							})
							m3IconButtonStyled(iconDelete, 18, 36, "移除媒体源", s.Transparent, pal.Error, pal.ErrorContainer, func() {
								a.openConfirm("移除远程媒体源？", fmt.Sprintf("确定要移除「%s」及其本地同步索引吗？", r.Name), "移除", "取消", func() {
									if err := a.lib.RemoveRemoteSource(context.Background(), r.Kind, r.ID); err != nil {
										a.showToast("移除失败：" + err.Error())
										return
									}
									a.invalidateRemoteSource(r.Kind, r.ID)
									_ = a.refreshTracks(context.Background())
									a.showToast("已移除远程媒体源：" + r.Name)
								})
							})
						})
					})
				})
			}
			m3SegList(rows)
		}
	})
}

// ── History (1:1 Project-Carminium/web/pages/history.js) ─────────────────────

func (a *App) historyPage(pal visualPalette) {
	all := a.history.Get()
	items := filterTracksByQuery(all, strings.TrimSpace(a.historyQuery.Get()))

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("播放历史").Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				ui.Textf("%d 首曲目", len(items)).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.Padding(4, 0, 0, 0))
			})
			if len(all) > 0 {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					m3PillButtonPal("清空", iconDelete, buttonOutlined, pal, func() {
						a.openConfirm("清空播放历史？", "此操作将清除所有最近播放记录，无法恢复。", "清空", "取消", func() {
							if a.lib != nil {
								_, _ = a.lib.Exec(context.Background(), "DELETE FROM play_history")
							}
							a.history.Set([]Track{})
							a.showToast("播放历史已清空")
						})
					})
					m3PillButtonPal("全部播放", iconPlay, buttonPrimary, pal, func() { a.playTrackList(items, 0) })
				})
			}
		})

		m3SearchFieldPal(a.historyQuery, "搜索历史曲目...", pal, nil)

		if len(items) == 0 {
			m3EmptyState(iconHistory, "暂无播放历史", "播放过的曲目会按时间倒序记录在这里。", nil)
			return
		}
		a.segmentedTrackList(items, false, pal)
	})
}

// ── Liked (1:1 Project-Carminium/web/pages/liked.js: 3 pivot tabs + search) ──

func (a *App) likedPage(pal visualPalette) {
	tab := a.likedTab.Get()
	if tab == "" {
		tab = "tracks"
	}
	q := strings.TrimSpace(a.likedQuery.Get())
	likedTracks := filterTracksByQuery(filterLiked(a.tracks.Get()), q)

	allAlbums := a.albumCards()
	var likedAlbums []albumVisualCard
	if a.lib != nil {
		if rows, err := a.lib.GetLikedAlbums(context.Background()); err == nil {
			set := map[string]bool{}
			for _, r := range rows {
				set[r.Album+"\x00"+r.AlbumArtist] = true
			}
			ql := newNameQuery(q)
			for _, alb := range allAlbums {
				if slices.ContainsFunc(alb.keys, func(k string) bool { return set[k] }) && ql.album(alb) {
					likedAlbums = append(likedAlbums, alb)
				}
			}
		}
	}

	var links []library.ArtistLink
	if a.lib != nil {
		links, _ = a.lib.ListArtistLinks(context.Background())
	}
	allArtists := groupArtistsSmart(a.tracks.Get(), a.artistSep.Get(), links)
	var likedArtists []artistVisualCard
	if a.lib != nil {
		if rows, err := a.lib.GetLikedArtists(context.Background()); err == nil {
			set := map[string]bool{}
			for _, r := range rows {
				set[r.Name] = true
			}
			ql := newNameQuery(q)
			for _, art := range allArtists {
				if set[art.name] && ql.artist(art) {
					likedArtists = append(likedArtists, art)
				}
			}
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("喜爱的音乐").Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				countLbl := fmt.Sprintf("%d 首曲目", len(likedTracks))
				if tab == "albums" {
					countLbl = fmt.Sprintf("%d 张专辑", len(likedAlbums))
				} else if tab == "artists" {
					countLbl = fmt.Sprintf("%d 位艺术家", len(likedArtists))
				}
				ui.Text(countLbl).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.Padding(4, 0, 0, 0))
			})
			m3PillButtonPal("全部播放", iconPlay, buttonPrimary, pal, func() {
				switch tab {
				case "albums":
					var ts []Track
					for _, alb := range likedAlbums {
						ts = append(ts, alb.tracks...)
					}
					a.playTrackList(ts, 0)
				case "artists":
					var ts []Track
					for _, art := range likedArtists {
						ts = append(ts, art.tracks...)
					}
					a.playTrackList(ts, 0)
				default:
					a.playTrackList(likedTracks, 0)
				}
			})
		})

		// 3 pivot tabs: 曲目 / 专辑 / 艺术家
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			for _, tb := range []struct{ id, lbl string }{
				{"tracks", "曲目"},
				{"albums", "专辑"},
				{"artists", "艺术家"},
			} {
				tb := tb
				active := tab == tb.id
				bg, fg := s.Transparent, pal.OnSurfaceVariant
				if active {
					bg, fg = pal.SecondaryContainer, pal.OnSecondaryContainer
				}
				b := ui.ButtonBase().Label(tb.lbl).OnClick(func() { a.likedTab.Set(tb.id) }).Style(
					s.Height(34), s.Padding(0, 16), s.Radius(17), s.Cursor(s.CursorPointer),
					s.Align(s.Center), s.Justify(s.Center), s.Background(bg), s.TextColor(fg),
					s.Hover(s.Background(pal.Hover)), ui.Animate(trPivotTab),
				)
				b.Children(func() {
					ui.Text(tb.lbl).Style(s.Font("Google Sans Flex"), s.FontSize(13), s.FontWeight(s.Semibold))
				})
			}
		})

		ph := "搜索喜爱的曲目..."
		if tab == "albums" {
			ph = "搜索喜爱的专辑..."
		} else if tab == "artists" {
			ph = "搜索喜爱的艺术家..."
		}
		m3SearchFieldPal(a.likedQuery, ph, pal, nil)

		switch tab {
		case "albums":
			if len(likedAlbums) == 0 {
				m3EmptyState(iconAlbum, "还没有喜爱的专辑", "在专辑详情页点击心形按钮即可收藏。", nil)
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(16)).Children(func() {
				for _, alb := range likedAlbums {
					a.albumCardItem(alb, 168, pal)
				}
			})
		case "artists":
			if len(likedArtists) == 0 {
				m3EmptyState(iconArtist, "还没有喜爱的艺术家", "在艺术家详情页点击心形按钮即可收藏。", nil)
				return
			}
			rows := make([]func(s.Attr), 0, len(likedArtists))
			for _, art := range likedArtists {
				art := art
				rows = append(rows, func(radius s.Attr) {
					bm := a.artistAvatarBitmap(art.name, art.cover, 96)
					row := ui.ButtonBase().Label(art.name).OnClick(func() {
						a.detailArtistName.Set(art.name)
						a.Navigate(RouteArtists)
					}).Style(
						s.Width(s.Fill), s.Height(64), s.Padding(0, 16), s.Gap(14), radius,
						s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
						s.Background(pal.SurfaceContainerLow),
						s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
						ui.Animate(trSegRowMorph),
					)
					row.Children(func() {
						ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(14)).Children(func() {
							artworkElementRounded(bm, 44, 22, pal.SecondaryContainer, pal.OnSecondaryContainer)
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text(art.name).Style(s.FontSize(14.5), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
								ui.Textf("%d 张专辑 · %d 首曲目", art.albumCount, len(art.tracks)).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
							})
						})
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							m3IconButtonStyled(iconHeartFilled, 18, 34, "取消喜爱艺术家", s.Transparent, pal.Error, pal.ErrorContainer, func() {
								if a.lib != nil {
									_ = a.lib.SetArtistLiked(context.Background(), art.name, false)
									a.artistRev.Update(func(v int) int { return v + 1 })
									a.remoteRev.Update(func(v int) int { return v + 1 })
								}
							})
							ui.Icon(iconChevron).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnSurfaceVariant))
						})
					})
				})
			}
			m3SegList(rows)
		default:
			if len(likedTracks) == 0 {
				m3EmptyState(iconHeart, "还没有喜爱的曲目", "点击播放栏或右键菜单中的收藏即可添加到这里。", nil)
				return
			}
			a.segmentedTrackListRemovable(likedTracks, false, pal, func(t Track) {
				a.setLiked(t, false)
				a.showToast("已取消喜爱：" + t.TitleOrPath())
			})
		}
	})
}

// ── Playlists List & Full Playlist Detail (1:1 Project-Carminium/web/pages/playlists.js)

func (a *App) playlistsPageHost() {
	ui.Show(func() bool { return a.detailPlaylist.Get() == "" }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			ui.Dynamic(func() { a.playlistsPage(a.activePalette()) })
		})
	})
	ui.Show(func() bool { return a.detailPlaylist.Get() != "" }, func() {
		ui.Column().Style(s.Width(s.Fill), motionPageStyle).Children(func() {
			ui.Dynamic(func() {
				_ = a.remoteRev.Get()
				_ = a.playlists.Get()
				a.playlistDetailPage(a.detailPlaylist.Get(), a.activePalette())
			})
		})
	})
}

func (a *App) playlistsPage(pal visualPalette) {
	name := a.newPlaylistName
	_ = a.playlists.Get()
	_ = a.remoteRev.Get()
	allPls := a.sidebarPlaylists.Get()
	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		ui.Text(a.T("page.playlists")).Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
		m3SegList([]func(s.Attr){
			func(radius s.Attr) {
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(10), radius, s.Align(s.Center), s.Background(pal.SurfaceContainerLow)).Children(func() {
					m3TextField(name, "输入新歌单名称...", 420, pal, func(_ string) { a.createPlaylist(name) })
					m3PillButtonPal(a.T("btn.new_playlist"), iconAdd, buttonPrimary, pal, func() { a.createPlaylist(name) })
				})
			},
		})
		if len(allPls) == 0 {
			m3EmptyState(iconPlaylist, "暂无歌单", "在上方输入名称创建本地歌单，或在媒体库同步媒体服务器歌单。", nil)
			return
		}
		rows := make([]func(s.Attr), 0, len(allPls))
		for _, pl := range allPls {
			pl := pl
			isRemote := pl.Source != "" && pl.Source != "local"
			rows = append(rows, func(radius s.Attr) {
				row := ui.ButtonBase().Label(pl.Name).OnClick(func() {
					a.playlistQuery.Set("")
					a.detailPlaylist.Set(strconv.FormatInt(pl.ID, 10))
				}).Style(
					s.Width(s.Fill), s.Height(64), s.Padding(0, 16), s.Gap(12), radius,
					s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
					s.Background(pal.SurfaceContainerLow),
					s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
					ui.Animate(trSegRowMorph),
				)
				row.Children(func() {
					ui.Row().Style(s.Grow(1), s.Gap(12), s.Align(s.Center)).Children(func() {
						ic := iconPlaylist
						bg, fg := pal.SecondaryContainer, pal.OnSecondaryContainer
						if isRemote {
							ic = iconCloud
							bg, fg = pal.PrimaryContainer, pal.OnPrimaryContainer
						}
						ui.Row().Style(s.Size(42), s.Radius(shapeMedium), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(ic).Style(s.Width(20), s.Height(20), s.TextColor(fg))
						})
						ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
							ui.Text(pl.Name).Style(s.Font("Google Sans Flex"), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface))
							srcLbl := "本地歌单"
							if isRemote {
								srcLbl = mediaPlaylistLabel(pl)
							}
							ui.Textf("%s · %d 首曲目", srcLbl, pl.TrackCount).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
						})
					})
					ui.Icon(iconChevron).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnSurfaceVariant))
				})
			})
		}
		m3SegList(rows)
	})
}

func (a *App) playlistDetailPage(playlistRef string, pal visualPalette) {
	var pl library.Playlist
	var found bool
	var plTracks []Track
	likedMap := map[string]bool{}
	for _, tr := range a.tracks.Peek() {
		if tr.Liked {
			likedMap[tr.ID] = true
		}
	}
	if a.lib != nil {
		if rows := a.sidebarPlaylists.Get(); len(rows) > 0 {
			if targetID, err := strconv.ParseInt(playlistRef, 10, 64); err == nil {
				for _, p := range rows {
					if p.ID == targetID {
						pl = p
						found = true
						break
					}
				}
			}
			if !found {
				for _, p := range rows {
					if p.Name == playlistRef {
						pl = p
						found = true
						break
					}
				}
			}
		}
		if found && pl.ID > 0 {
			if pts, err := a.lib.GetPlaylistTracks(context.Background(), pl.ID); err == nil {
				for _, pt := range pts {
					tr := appTrack(pt.Track)
					tr.Liked = likedMap[tr.ID]
					plTracks = append(plTracks, tr)
				}
			}
		}
	}
	if !found {
		a.detailPlaylist.Set("")
		return
	}
	isRemote := pl.Source != "" && pl.Source != "local"
	plQuery := a.playlistQuery
	var coverBM *ui.Bitmap
	if len(plTracks) > 0 {
		coverBM = a.trackArtwork(plTracks[0], 480)
	}

	ui.Column().Style(s.Width(s.Fill), s.Padding(16, pageInset, 36, pageInset), s.Gap(18)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(12, 8, 24, 8), s.Gap(28), s.Align(s.Stretch),
		).Children(func() {
			ui.ZStack().Style(s.Size(208), s.NoShrink(true)).Children(func() {
				if coverBM != nil {
					ui.Box().Style(s.Position(s.Absolute), s.Insets(-10), s.Blur(28), s.Opacity(0.50), s.Radius(24)).Children(func() {
						ui.Image(func() ui.ImageSource { return coverBM }).Fit(ui.Cover).Style(s.Size(228), s.Radius(24))
					})
				}
				artworkElementRounded(coverBM, 208, 24, pal.SecondaryContainer, pal.OnSecondaryContainer)
			})
			ui.Column().Style(s.Grow(1), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Text(pl.Name).Style(s.Font("Google Sans Flex"), s.FontSize(30), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
				srcLbl := "本地歌单"
				if isRemote {
					srcLbl = mediaPlaylistLabel(pl)
				}
				ui.Textf("%s · %d 首曲目", srcLbl, len(plTracks)).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant))
				ui.Row().Style(s.Gap(10), s.Padding(14, 0, 0, 0), s.Align(s.Center)).Children(func() {
					m3PillButtonPal("播放", iconPlay, buttonPrimary, pal, func() {
						a.playTrackList(plTracks, 0)
					})
					if isRemote {
						m3PillButtonPal("同步媒体库", iconRefresh, buttonOutlined, pal, func() {
							if a.lib != nil && pl.ServerID != nil {
								a.syncRemoteSource(pl.Source, *pl.ServerID, pl.Name)
							} else {
								a.Navigate(RouteFolders)
							}
						})
					} else {
						m3PillButtonPal("重命名", iconEdit, buttonOutlined, pal, func() {
							a.openPrompt("重命名歌单", pl.Name, "输入新的歌单名称", func(newName string) {
								if a.lib != nil && pl.ID > 0 {
									if err := a.lib.RenamePlaylist(context.Background(), pl.ID, newName); err != nil {
										a.showToast("重命名失败：" + err.Error())
										return
									}
									a.refreshPlaylists()
									a.remoteRev.Update(func(v int) int { return v + 1 })
									a.showToast("已重命名为：" + newName)
								}
							})
						})
						m3PillButtonPal("删除", iconDelete, buttonOutlined, pal, func() {
							a.openConfirm("删除歌单？", fmt.Sprintf("确定要删除歌单「%s」吗？", pl.Name), "删除", "取消", func() {
								if a.lib != nil {
									if err := a.lib.DeletePlaylist(context.Background(), pl.ID); err != nil {
										a.showToast("删除失败：" + err.Error())
										return
									}
								}
								a.refreshPlaylists()
								a.detailPlaylist.Set("")
								a.showToast("已删除歌单：" + pl.Name)
							})
						})
					}
				})
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.OutlineVariant))

		m3SearchFieldPal(plQuery, "搜索歌单内曲目...", pal, nil)

		ui.Dynamic(func() {
			shown := filterTracksByQuery(plTracks, strings.TrimSpace(plQuery.Get()))
			if len(shown) == 0 {
				m3EmptyState(iconPlaylist, "歌单为空", "在曲目右键菜单中可将歌曲加入此歌单。", nil)
				return
			}
			var removeFn func(Track)
			if !isRemote {
				removeFn = func(t Track) {
					if a.lib != nil && pl.ID > 0 {
						if err := a.lib.RemovePlaylistTrack(context.Background(), pl.ID, t.ID); err != nil {
							a.showToast("移除失败：" + err.Error())
							return
						}
						a.remoteRev.Update(func(n int) int { return n + 1 })
						a.refreshPlaylists()
						a.showToast("已从歌单移除：" + t.TitleOrPath())
					}
				}
			}
			a.segmentedTrackListRemovable(shown, false, pal, removeFn)
		})
	})
}

// ── Search Page (1:1 Project-Carminium/web/pages/search.js: 5 Scope Chips) ───

func (a *App) searchPage(pal visualPalette) {
	query := strings.TrimSpace(a.query.Get())
	scope := a.searchScope.Get()
	if scope == "" {
		scope = "all"
	}
	var tracks []Track
	var albums []albumVisualCard
	var artists []artistVisualCard
	var pls []library.Playlist
	var snippets map[string]library.LyricMatch
	var loading bool
	if query != "" {
		q := newNameQuery(query)
		all := a.tracks.Get()
		var links []library.ArtistLink
		if scope != "playlists" {
			links = a.artistLinks()
		}
		if scope == "all" || scope == "tracks" {
			snippets, loading = a.lyricResults(q.raw, all)
			tracks = a.searchSongs(all, q, links, snippets)
		}
		if scope == "all" || scope == "albums" {
			for _, alb := range groupAlbumsSmart(all, a.albumSmartGroup.Get(), a.artistSep.Get(), links...) {
				if q.album(alb) {
					albums = append(albums, alb)
				}
			}
			prefixFirst(albums, q.raw, func(alb albumVisualCard) string { return alb.name })
		}
		if scope == "all" || scope == "artists" {
			for _, art := range groupArtistsSmart(all, a.artistSep.Get(), links) {
				if q.artist(art) {
					artists = append(artists, art)
				}
			}
			prefixFirst(artists, q.raw, func(art artistVisualCard) string { return art.name })
		}
		if scope == "all" || scope == "playlists" {
			for _, p := range a.sidebarPlaylists.Get() {
				if q.matches(p.Name) {
					pls = append(pls, p)
				}
			}
			prefixFirst(pls, q.raw, func(p library.Playlist) string { return p.Name })
		}
	}
	totalCount := len(tracks) + len(albums) + len(artists) + len(pls)
	section := func(title, scopeID string, count, preview int) int {
		limit := count
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			sectionHeading(a.T(title), strconv.Itoa(count), pal)
			if scope == "all" && count > preview {
				limit = preview
				m3PillButtonPal(a.T("search.seeAll"), iconChevron, buttonText, pal, func() { a.searchScope.Set(scopeID) })
			} else if scope == "tracks" {
				limit = min(count, 300)
				m3PillButtonPal(a.T("btn.play_all"), iconPlay, buttonPrimary, pal, func() { a.playTrackList(tracks[:limit], 0) })
			}
		})
		return limit
	}

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(a.T("search.title")).Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
			if totalCount > 0 {
				ui.Text(i18n.Tf(a.lang.Get(), "search.count", map[string]string{"count": strconv.Itoa(totalCount)})).Style(s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.Padding(4, 0, 0, 0))
			}
		})

		// Hero 52px search bar
		m3SearchFieldHeight(a.query, a.T("search.placeholder"), 52, pal, nil)

		// 5 Scope Filter Chips (.search-scope)
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
			for _, sc := range []struct{ id, lbl string }{
				{"all", a.T("search.all")},
				{"tracks", a.T("search.music")},
				{"albums", a.T("search.albums")},
				{"artists", a.T("search.artists")},
				{"playlists", a.T("search.playlists")},
			} {
				sc := sc
				active := scope == sc.id
				bg, fg := pal.SurfaceContainerHigh, pal.OnSurfaceVariant
				if active {
					bg, fg = pal.SecondaryContainer, pal.OnSecondaryContainer
				}
				c := ui.ButtonBase().Label(sc.lbl).OnClick(func() { a.searchScope.Set(sc.id) }).Style(
					s.Height(32), s.Padding(0, 14), s.Radius(16), s.Cursor(s.CursorPointer),
					s.Align(s.Center), s.Justify(s.Center), s.Background(bg), s.TextColor(fg),
					s.Hover(s.Background(pal.SurfaceContainerHighest)), ui.Animate(trControlFast),
				)
				c.Children(func() {
					ui.Text(sc.lbl).Style(s.FontSize(13), s.FontWeight(s.Medium))
				})
			}
		})

		if query == "" {
			m3EmptyState(iconSearch, a.T("search.emptyTitle"), a.T("search.emptyHint"), nil)
			return
		}
		if totalCount == 0 {
			if loading {
				ui.Text(a.T("search.lyricLoading")).Style(s.TextColor(pal.OnSurfaceVariant))
				return
			}
			m3EmptyState(iconSearch, i18n.Tf(a.lang.Get(), "search.noResults", map[string]string{"query": query}), "", nil)
			return
		}

		if (scope == "all" || scope == "tracks") && len(tracks) > 0 {
			limit := section("search.songs", "tracks", len(tracks), 6)
			a.trackRows(tracks[:limit], false, pal, nil, snippets)
			if scope == "tracks" && len(tracks) > limit {
				ui.Text(i18n.Tf(a.lang.Get(), "search.truncated", map[string]string{"count": strconv.Itoa(limit)})).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
			}
		}
		if (scope == "all" || scope == "albums") && len(albums) > 0 {
			limit := section("search.albums", "albums", len(albums), 8)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(16)).Children(func() {
				for _, alb := range albums[:limit] {
					a.albumCardItem(alb, 168, pal)
				}
			})
		}
		if (scope == "all" || scope == "artists") && len(artists) > 0 {
			limit := section("search.artists", "artists", len(artists), 6)
			rows := make([]func(s.Attr), 0, limit)
			for _, art := range artists[:limit] {
				art := art
				rows = append(rows, func(radius s.Attr) {
					bm := a.artistAvatarBitmap(art.name, art.cover, 88)
					r := ui.ButtonBase().Label(art.name).OnClick(func() {
						a.detailArtistName.Set(art.name)
						a.Navigate(RouteArtists)
					}).Style(
						s.Width(s.Fill), s.Height(60), s.Padding(0, 16), s.Gap(12), radius,
						s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
						s.Background(pal.SurfaceContainerLow),
						s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
						ui.Animate(trSegRowMorph),
					)
					r.Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
							artworkElementRounded(bm, 40, 20, pal.SecondaryContainer, pal.OnSecondaryContainer)
							ui.Text(art.name).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						})
						ui.Icon(iconChevron).Style(s.Width(18), s.Height(18), s.TextColor(pal.OnSurfaceVariant))
					})
				})
			}
			m3SegList(rows)
		}
		if (scope == "all" || scope == "playlists") && len(pls) > 0 {
			limit := section("search.playlists", "playlists", len(pls), 6)
			rows := make([]func(s.Attr), 0, limit)
			for _, p := range pls[:limit] {
				rows = append(rows, func(radius s.Attr) {
					r := ui.ButtonBase().Label(p.Name).OnClick(func() {
						a.playlistQuery.Set("")
						a.detailPlaylist.Set(strconv.FormatInt(p.ID, 10))
						a.Navigate(RoutePlaylists)
					}).Style(
						s.Width(s.Fill), s.Height(56), s.Padding(0, 16), s.Gap(12), radius,
						s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
						s.Background(pal.SurfaceContainerLow),
						s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
						ui.Animate(trSegRowMorph),
					)
					r.Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
							ui.Icon(iconPlaylist).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
							ui.Text(p.Name).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						})
						ui.Icon(iconChevron).Style(s.Width(18), s.Height(18), s.TextColor(pal.OnSurfaceVariant))
					})
				})
			}
			m3SegList(rows)
		}
	})
}

// ── Yearly Report (1:1 Project-Carminium/web/pages/yearly_report.js) ─────────

func (a *App) yearlyReportPage(pal visualPalette) {
	_ = a.history.Get()
	year := time.Now().Year()

	ui.Column().Style(s.Width(s.Fill), s.Padding(24, pageInset, 36, pageInset), s.Gap(18)).Children(func() {
		ui.Text("年度回顾").Style(s.Font("Google Sans Flex"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
		a.resonanceBanner(pal)

		if a.lib == nil {
			m3ErrorState(iconError, "数据库不可用", "年度报告暂时无法读取。", nil)
			return
		}
		report, err := a.lib.GetYearlyReport(context.Background(), year)
		if err != nil {
			m3ErrorState(iconError, "年度数据读取失败", err.Error(), nil)
			return
		}
		summary := report.Summary
		if summary.TotalPlays == 0 {
			m3EmptyState(iconHistory, fmt.Sprintf("%d 年暂无收听统计", summary.Year), "开始聆听后，你的年度音乐旅程会呈现在这里。", nil)
			return
		}

		tracksByID := make(map[string]Track)
		artistCover := make(map[string]Track)
		for _, tr := range a.tracks.Peek() {
			tracksByID[tr.ID] = tr
			if tr.Artist != "" {
				if prev, ok := artistCover[tr.Artist]; !ok || (!prev.HasCover && tr.HasCover) {
					artistCover[tr.Artist] = tr
				}
			}
		}

		if len(report.Artists) > 0 {
			sectionHeading("最常听的艺术家", "", pal)
			rows := make([]func(s.Attr), 0, len(report.Artists))
			for idx, r := range report.Artists {
				idx, r := idx, r
				cov := artistCover[r.Name]
				rows = append(rows, func(radius s.Attr) {
					btn := ui.ButtonBase().Label(r.Name).OnClick(func() {
						a.detailArtistName.Set(r.Name)
						a.Navigate(RouteArtists)
					}).Style(
						s.Width(s.Fill), s.Height(60), s.Padding(0, 16), s.Gap(12), radius,
						s.Align(s.Center), s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer),
						s.Background(pal.SurfaceContainerLow),
						s.Hover(s.Background(pal.SurfaceContainerLow.Mix(pal.OnSurface, 0.08)), s.Radius(shapeMedium)),
						ui.Animate(trSegRowMorph),
					)
					btn.Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
							ui.Textf("%d", idx+1).Style(s.Width(20), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(pal.Primary))
							artworkElementRounded(a.artistAvatarBitmap(r.Name, cov, 80), 40, 20, pal.SecondaryContainer, pal.OnSecondaryContainer)
							ui.Text(r.Name).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface))
						})
						ui.Textf("%d 次播放", r.Count).Style(s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
					})
				})
			}
			m3SegList(rows)
		}

		if len(report.Albums) > 0 {
			sectionHeading("最常听的专辑", "", pal)
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
				for _, alb := range report.Albums {
					alb := alb
					cov := tracksByID[alb.ID]
					card := ui.ButtonBase().Label(alb.Name).OnClick(func() {
						a.detailAlbumKey.Set(alb.Name + "\x00" + alb.Sub)
						a.Navigate(RouteAlbums)
					}).Style(
						s.Width(152), s.Direction(s.Vertical), s.Padding(0), s.Gap(0),
						s.Radius(shapeLarge), s.Background(pal.SurfaceContainer), s.Overflow(s.Clip),
						s.Cursor(s.CursorPointer), motionCardInteractive,
					)
					card.Children(func() {
						artworkElementRounded(a.trackArtwork(cov, 200), 152, 0, pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
						ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12, 12, 12), s.Gap(2)).Children(func() {
							ui.Text(alb.Name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(pal.OnSurface), s.NoWrap(true))
							ui.Textf("%s · %d 次", alb.Sub, alb.Count).Style(s.FontSize(11.5), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
						})
					})
				}
			})
		}

		if len(report.Tracks) > 0 {
			sectionHeading("最常听的歌曲", "", pal)
			var ts []Track
			for _, r := range report.Tracks {
				if tr, ok := tracksByID[r.ID]; ok {
					ts = append(ts, tr)
				}
			}
			if len(ts) > 0 {
				a.segmentedTrackList(ts, false, pal)
			}
		}

		if len(report.Genres) > 0 {
			sectionHeading("最常听的流派", "", pal)
			maxG := report.Genres[0].Count
			if maxG < 1 {
				maxG = 1
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(16), s.Gap(10), s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLow)).Children(func() {
				for _, g := range report.Genres {
					frac := float32(g.Count) / float32(maxG)
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Text(g.Name).Style(s.Width(120), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface), s.NoWrap(true))
						ui.Box().Style(s.Grow(1), s.Height(10), s.Radius(5), s.Background(pal.SurfaceContainerHighest), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
							p.Fill(ui.Rect{X: r.X, Y: r.Y, W: max(8, r.W*frac), H: r.H}, pal.Primary, 5)
						})
						ui.Textf("%d 次", g.Count).Style(s.Width(56), s.FontSize(12), s.TextColor(pal.OnSurfaceVariant), s.TextAlign(s.End))
					})
				}
			})
		}

		// 12-Month Activity Bar Chart
		maxM := 1
		for _, c := range report.Monthly {
			if c > maxM {
				maxM = c
			}
		}
		sectionHeading("月度聆听分布", "", pal)
		ui.Row().Style(s.Width(s.Fill), s.Height(132), s.Padding(16), s.Gap(8), s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLow), s.Align(s.End)).Children(func() {
			for m := 0; m < 12; m++ {
				cnt := report.Monthly[m]
				h := float32(4)
				if cnt > 0 {
					h = max(8, float32(cnt)/float32(maxM)*78)
				}
				col := pal.SurfaceContainerHighest
				if cnt > 0 {
					col = pal.Primary
				}
				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(6)).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.MaxWidth(28), s.Height(h), s.Radius(6), s.Background(col))
					ui.Textf("%d月", m+1).Style(s.FontSize(10.5), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
				})
			}
		})

		// 5 Annual Stat Cards (matching yearly_report.js: minutes, artists, tracks, albums, plays)
		sectionHeading("年度数据", "", pal)
		minutes := summary.TotalDurationMS / 60000
		stats := []struct {
			icon  *ui.SVG
			label string
			val   string
		}{
			{iconHistory, "收听时长", fmt.Sprintf("%d 分钟", minutes)},
			{iconArtist, "艺术家", fmt.Sprintf("%d 位", summary.Artists)},
			{iconMusic, "曲目", fmt.Sprintf("%d 首", summary.UniqueTracks)},
			{iconAlbum, "专辑", fmt.Sprintf("%d 张", summary.Albums)},
			{iconPlay, "播放次数", fmt.Sprintf("%d 次", summary.TotalPlays)},
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Wrap(true)).Children(func() {
			for _, st := range stats {
				ui.Column().Style(s.Grow(1), s.MinWidth(148), s.Padding(18), s.Gap(8), s.Radius(shapeLarge), s.Background(pal.SurfaceContainerLow)).Children(func() {
					ui.Icon(st.icon).Style(s.Width(20), s.Height(20), s.TextColor(pal.Primary))
					ui.Text(st.val).Style(s.Font("Google Sans Flex"), s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface))
					ui.Text(st.label).Style(s.FontSize(12.5), s.TextColor(pal.OnSurfaceVariant))
				})
			}
		})

		// Giant Year Footer Card (.yr-footer)
		ui.ZStack().Style(
			s.Width(s.Fill), s.Height(240), s.Radius(shapeExtraLarge), s.Overflow(s.Clip),
			s.Background(pal.PrimaryContainer),
		).Children(func() {
			ui.Text(fmt.Sprintf("'%02d", year%100)).Style(
				s.Position(s.Absolute), s.Right(24), s.Bottom(-26),
				s.Font("Google Sans Flex"), s.FontSize(172), s.FontWeight(s.Bold),
				s.TextColor(pal.OnPrimaryContainer.Alpha(0.14)),
			)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(28), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					ui.Text("年度回顾").Style(s.Font("Google Sans Flex"), s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(pal.OnPrimaryContainer))
					ui.Textf("%d 年共陪伴你聆听 %d 次 · %d 分钟", year, summary.TotalPlays, minutes).Style(s.FontSize(14), s.TextColor(pal.OnPrimaryContainer.Alpha(0.85)))
				})
				if len(report.Tracks) > 0 && a.lib != nil {
					ui.Row().Style(s.Gap(10)).Children(func() {
						m3PillButtonPal("生成年度回忆歌单", iconPlaylist, buttonPrimary, pal, func() {
							plName := fmt.Sprintf("%d 音乐回忆", year)
							pl, err := a.lib.CreatePlaylist(context.Background(), plName)
							if err != nil {
								a.showToast("创建歌单失败：" + err.Error())
								return
							}
							ids := make([]string, 0, len(report.Tracks))
							for _, r := range report.Tracks {
								ids = append(ids, r.ID)
							}
							added, _ := a.lib.AddPlaylistTracks(context.Background(), pl.ID, ids)
							a.refreshPlaylists()
							a.remoteRev.Update(func(v int) int { return v + 1 })
							a.showToast(fmt.Sprintf("已创建歌单「%s」（%d 首）", plName, added))
						})
					})
				}
			})
		})
	})
}

// ── Library Helpers ──────────────────────────────────────────────────────────

func (a *App) setLiked(t Track, liked bool) {
	if a.lib == nil {
		return
	}
	if err := a.lib.SetTrackLiked(context.Background(), t.ID, liked); err != nil {
		a.status.Set("收藏操作失败：" + err.Error())
		return
	}
	items := append([]Track(nil), a.tracks.Peek()...)
	for i := range items {
		if items[i].ID == t.ID {
			items[i].Liked = liked
		}
	}
	a.tracks.Set(items)
	if a.selected.Peek() == t.ID {
		a.liked.Set(liked)
	}
}

func (a *App) loadHistory() {
	if a.lib == nil {
		return
	}
	rows, err := a.lib.GetHistory(context.Background(), 200)
	if err != nil {
		a.status.Set("历史读取失败：" + err.Error())
		return
	}
	items := make([]Track, 0, len(rows))
	for _, row := range rows {
		tr := appTrack(row.Track)
		if original, ok := a.trackByID(tr.ID); ok {
			tr.Liked = original.Liked
		}
		items = append(items, tr)
	}
	a.history.Set(items)
}

func appTrack(t library.Track) Track {
	var duration int64
	if t.DurationMS != nil {
		duration = *t.DurationMS
	}
	var year, trackNum, discNum int
	if t.DiscNumber != nil {
		discNum = *t.DiscNumber
	}
	if t.Year != nil {
		year = *t.Year
	}
	if t.TrackNumber != nil {
		trackNum = *t.TrackNumber
	}
	return Track{
		ID: t.ID, Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album,
		Genre: t.Genre, Year: year, TrackNum: trackNum, Format: t.Suffix, DiscNum: discNum, AlbumArtist: t.AlbumArtist,
		DurationMS: duration, HasCover: t.HasCover, Lyrics: t.Lyrics,
		AliasTitle: t.AliasTitle, Source: t.Source, ServerID: t.ServerID,
		SubsonicID: t.SubsonicID, CoverID: t.CoverID, Suffix: t.Suffix, WebDAVPath: t.WebDAVPath,
	}
}

func (a *App) refreshPlaylists() {
	if a.lib == nil {
		return
	}
	rows, err := a.lib.ListPlaylists(context.Background())
	if err != nil {
		a.status.Set("歌单读取失败：" + err.Error())
		return
	}
	names := make([]string, 0, len(rows))
	for _, p := range rows {
		names = append(names, p.Name)
	}
	a.sidebarPlaylists.Set(rows)
	a.playlists.Set(names)
}

func (a *App) createPlaylist(name *ui.Signal[string]) {
	if a.lib == nil || name == nil {
		return
	}
	n := strings.TrimSpace(name.Peek())
	if n == "" {
		a.status.Set("歌单名称不能为空")
		return
	}
	if _, err := a.lib.CreatePlaylist(context.Background(), n); err != nil {
		a.status.Set("创建歌单失败：" + err.Error())
		return
	}
	name.Set("")
	a.refreshPlaylists()
}

func (a *App) deletePlaylist(name string) {
	if a.lib == nil || strings.TrimSpace(name) == "" {
		return
	}
	rows, err := a.lib.ListPlaylists(context.Background())
	if err != nil {
		a.status.Set("歌单读取失败：" + err.Error())
		return
	}
	for _, p := range rows {
		if (p.Source == "local" || p.Source == "") && p.Name == name {
			if err := a.lib.DeletePlaylist(context.Background(), p.ID); err != nil {
				a.status.Set("删除歌单失败：" + err.Error())
				return
			}
			a.refreshPlaylists()
			return
		}
	}
}

func filterTracksByQuery(items []Track, query string) []Track {
	q := newNameQuery(query)
	if q.raw == "" {
		return items
	}
	var out []Track
	for _, t := range items {
		if q.track(t) {
			out = append(out, t)
		}
	}
	return out
}

func formatUnix(value *float64) string {
	if value == nil || *value <= 0 {
		return "未扫描"
	}
	return time.Unix(int64(*value), 0).Format("2006-01-02 15:04")
}
