package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/desktop"
	lyricspkg "carminium-mygo/internal/lyrics"
	"carminium-mygo/internal/settings"
)

// ── #5 Desktop Lyrics Floating Window ────────────────────────────────────────

var dLrcSaveTimer *time.Timer

func desktopLyricsHeight(fs float64, doubleLine bool) int {
	if fs < 14 {
		fs = 26
	}
	h := int(fs*1.65) + 56
	if doubleLine {
		h += int(fs * 0.9)
	}
	if h < 110 {
		h = 110
	}
	if h > 280 {
		h = 280
	}
	return h
}

func (a *App) syncDesktopLyricsWindow() {
	if a.win == nil {
		return
	}
	if !a.desktopLyrics.Peek() {
		if a.desktopLrcWin != nil {
			old := a.desktopLrcWin
			a.desktopLrcWin = nil
			old.Close()
		}
		return
	}
	w := int(a.dLrcWidth.Peek())
	if w < 320 {
		w = 680
	}
	h := desktopLyricsHeight(a.dLrcFontSize.Peek(), a.dLrcDoubleLine.Peek())
	if a.desktopLrcWin != nil {
		cur := a.desktopLrcWin.Bounds()
		cx := cur.X + cur.Width/2
		cy := cur.Y + cur.Height/2
		a.desktopLrcWin.SetPosition(cx-w/2, cy-h/2)
		a.desktopLrcWin.SetSize(w, h)
		a.desktopLrcWin.SetIgnoreMouseEvents(a.dLrcLocked.Peek())
		a.desktopLrcWin.ShowInactive()
		return
	}
	opts := mygo.WindowOptions{
		Title:        "Desktop Lyrics",
		Width:        w,
		Height:       h,
		Frameless:    true,
		Transparent:  true,
		AlwaysOnTop:  true,
		SkipTaskbar:  true,
		DisableFocus: a.dLrcLocked.Peek(),
		Content:      ui.View(a.desktopLyricsView),
	}
	if b := a.settings.DesktopLyricsBounds; b != nil && b.Width >= 240 && b.Height >= 60 {
		opts.Width = int(b.Width)
		opts.Height = h
		pos := mygo.Point{X: int(b.X), Y: int(b.Y)}
		opts.Position = &pos
	}
	win := mygo.NewWindow(opts)
	win.SetAlwaysOnTop(true)
	win.SetSkipTaskbar(true)
	win.SetIgnoreMouseEvents(a.dLrcLocked.Peek())
	win.OnMove(func() {
		r := win.Bounds()
		a.settings.DesktopLyricsBounds = &settings.Bounds{
			X: float64(r.X), Y: float64(r.Y), Width: float64(r.Width), Height: float64(r.Height),
		}
		if dLrcSaveTimer != nil {
			dLrcSaveTimer.Stop()
		}
		dLrcSaveTimer = time.AfterFunc(400*time.Millisecond, func() {
			a.post(a.saveSettings)
		})
	})
	win.OnClosed(func() {
		// Guard against async OnClosed from a replaced window instance.
		if a.desktopLrcWin != win {
			return
		}
		a.desktopLrcWin = nil
		if a.desktopLyrics.Peek() {
			a.desktopLyrics.Set(false)
			a.settings.DesktopLyrics = false
			a.saveSettings()
		}
	})
	a.desktopLrcWin = win
}

func (a *App) bindOverlayMotion() {
	ctx := ui.Current()
	ui.Effect(func() {
		motion := ui.MotionSystem
		if a.reduceMotion.Get() {
			motion = ui.MotionReduced
		}
		ctx.SetMotion(motion)
	})
}

var overlaySwap = &ui.Transition{
	Animation: ui.Animation{Duration: 280 * time.Millisecond, Ease: animSpatialDefault.Ease},
	Opacity:   true, Pose: true, ExitDuration: 100 * time.Millisecond, ExitEase: easeEmphasizedAccel,
}

// Track/document changes recreate this memo; position ticks only propagate to
// layout when a different lyric becomes current.
func (a *App) overlayIndex(lines []lyricspkg.Line) *ui.Memo[int] {
	return ui.NewMemo(func() int {
		if len(lines) == 0 {
			return -1
		}
		return lyricspkg.Index(lines, a.position.Get()+time.Duration(a.lyricsOffsetMS.Get())*time.Millisecond)
	})
}

func (a *App) overlayText(t Track, lines []lyricspkg.Line, idx int, trans, double, wordTiming bool, fg s.Color) (ui.Element, string, string) {
	if idx < 0 {
		sub := ""
		if double {
			sub = t.Artist
		}
		return ui.Text(t.TitleOrPath()), t.TitleOrPath(), sub
	}
	l := &lines[idx]
	sub := ""
	switch {
	case double && trans && l.Translation != "":
		sub = l.Translation
	case double && a.lyricsShowFurigana.Get() && l.Furigana != "":
		sub = l.Furigana
	case double && idx+1 < len(lines):
		sub = lines[idx+1].Text
	}
	if !wordTiming || len(l.Words) < 2 || l.End <= l.At {
		return ui.Text(l.Text), l.Text, sub
	}
	started := ui.NewMemo(func() int {
		pos := a.position.Get() + time.Duration(a.lyricsOffsetMS.Get())*time.Millisecond
		return sort.Search(len(l.Words), func(i int) bool { return l.Words[i].Start > pos })
	})
	// A single paragraph preserves shaping and clipping across word boundaries.
	// Only its two colour runs change, never the window or artwork tree.
	return ui.Spans(func() []ui.Span {
		count := started.Get()
		var done, future strings.Builder
		for i, w := range l.Words {
			if i < count {
				done.WriteString(w.Text)
			} else {
				future.WriteString(w.Text)
			}
		}
		return []ui.Span{{Text: done.String()}, {Text: future.String(), Style: s.TextColor(fg.Alpha(0.48))}}
	}), l.Text, sub
}

func (a *App) desktopLyricsView() {
	a.bindOverlayMotion()
	hovered := ui.NewSignal(false)
	ui.Column().OnHover(func(h bool) { hovered.Set(h) }).DragWindow().Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		op := float32(clamp01(a.dLrcOpacity.Get() / 100.0))
		bg := pal.SurfaceContainerHigh.Alpha(0.76 * op)
		if !hovered.Get() {
			bg = pal.SurfaceContainerHigh.Alpha(0.28 * op)
		}
		align := s.Center
		switch a.settings.DesktopLyricsAlign {
		case "left":
			align = s.Start
		case "right":
			align = s.End
		}
		return s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Padding(10, 20), s.Gap(6),
			s.Radius(20), s.Background(bg), s.Align(align), s.Justify(s.Center),
			ui.Animate(trControlFast),
		)
	})).Children(func() {
		ui.Show(func() bool { return hovered.Get() && !a.dLrcLocked.Get() }, func() {
			ui.Dynamic(func() {
				pal := a.activePalette()
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					m3IconButtonStyled(iconPrevious, 15, 26, "上一首", s.Transparent, pal.OnSurface, pal.Hover, a.Previous)
					playIc := iconPlay
					if a.playing.Get() {
						playIc = iconPause
					}
					m3IconButtonStyled(playIc, 15, 26, "播放/暂停", s.Transparent, pal.Primary, pal.Hover, a.TogglePlaying)
					m3IconButtonStyled(iconNext, 15, 26, "下一首", s.Transparent, pal.OnSurface, pal.Hover, a.Next)
					m3IconButtonStyled(iconLock, 14, 26, "锁定桌面歌词", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
						a.dLrcLocked.Set(true)
						a.settings.DesktopLyricsLocked = true
						a.saveSettings()
						a.syncDesktopLyricsWindow()
					})
					m3IconButtonStyled(iconSettings, 14, 26, "歌词设置", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
						a.settingsSection.Set("lyrics")
						a.Navigate(RouteSettings)
						a.ShowMain()
					})
					m3IconButtonStyled(iconClose, 14, 26, "关闭桌面歌词", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
						a.desktopLyrics.Set(false)
						a.settings.DesktopLyrics = false
						a.saveSettings()
						a.syncDesktopLyricsWindow()
					})
				})
			})
		})

		ui.Dynamic(func() {
			_ = a.visualRev.Get()
			pal := a.activePalette()
			op := float32(clamp01(a.dLrcOpacity.Get() / 100.0))
			if op < 0.15 {
				op = 0.15
			}
			t := a.currentTrack()
			lines := a.activeLyricLines(t)
			index := a.overlayIndex(lines)
			fs := float32(a.dLrcFontSize.Get())
			if fs < 14 {
				fs = 26
			}
			textAlign := s.Center
			switch a.settings.DesktopLyricsAlign {
			case "left":
				textAlign = s.Start
			case "right":
				textAlign = s.End
			}
			ui.Dynamic(func() {
				fg := pal.Primary.Alpha(op)
				main, text, sub := a.overlayText(t, lines, index.Get(), a.dLrcShowTrans.Get(), a.dLrcDoubleLine.Get(), a.dLrcWordByWord.Get(), fg)
				main.Style(s.Font(a.resolvedLyricsFont(text)), s.FontSize(fs), s.FontWeight(s.Bold), s.TextColor(fg), s.NoWrap(true), s.TextAlign(textAlign), ui.Animate(overlaySwap), s.Enter(s.Opacity(0), s.Y(6)), s.Exit(s.Opacity(0), s.Y(-6)))
				if sub != "" {
					ui.Text(sub).Style(s.Font(a.resolvedLyricsFont(sub)), s.FontSize(max(12, fs*0.62)), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface.Alpha(0.85*op)), s.NoWrap(true), s.TextAlign(textAlign), ui.Animate(overlaySwap), s.Enter(s.Opacity(0), s.Y(4)), s.Exit(s.Opacity(0), s.Y(-4)))
				}
			})
		})
	})
}

// ── #6 Windows Taskbar Lyrics Overlay Window ─────────────────────────────────

func (a *App) syncTaskbarLyricsWindow() {
	if a.win == nil {
		return
	}
	if !a.taskbarLyrics.Peek() {
		if a.taskbarLrcWin != nil {
			old := a.taskbarLrcWin
			a.taskbarLrcWin = nil
			old.Close()
		}
		return
	}
	maxW := int(a.tbMaxWidth.Peek())
	if maxW < 180 {
		maxW = 360
	}
	reg, ok := desktop.ProbeTaskbarRegion(a.tbPosition.Peek(), maxW, int(a.tbLeftMargin.Peek()), int(a.tbRightMargin.Peek()))
	if !ok {
		b := a.win.Bounds()
		reg = desktop.TaskbarRegion{X: max(8, b.X), Y: max(8, b.Y+b.Height-48), Width: maxW, Height: 48}
	}
	if a.taskbarLrcWin != nil {
		a.taskbarLrcWin.SetPosition(reg.X, reg.Y)
		a.taskbarLrcWin.SetSize(reg.Width, reg.Height)
		a.taskbarLrcWin.ShowInactive()
		return
	}
	pos := mygo.Point{X: reg.X, Y: reg.Y}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:        "Taskbar Lyrics",
		Width:        reg.Width,
		Height:       reg.Height,
		Position:     &pos,
		Frameless:    true,
		Transparent:  true,
		AlwaysOnTop:  true,
		SkipTaskbar:  true,
		DisableFocus: true,
		Content:      ui.View(a.taskbarLyricsView),
	})
	win.SetResizable(false)
	win.SetAlwaysOnTop(true)
	win.SetSkipTaskbar(true)
	win.OnClosed(func() {
		if a.taskbarLrcWin == win {
			a.taskbarLrcWin = nil
		}
	})
	a.taskbarLrcWin = win
}

func (a *App) taskbarLyricsView() {
	a.bindOverlayMotion()
	hovered := ui.NewSignal(false)
	ui.Row().OnHover(func(h bool) { hovered.Set(h) }).OnClick(a.TogglePlaying).Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		bg := s.Transparent
		if hovered.Get() && a.tbShowBg.Get() {
			bg = pal.SurfaceContainerHigh.Alpha(0.86)
		}
		return s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Padding(2, 10), s.Gap(8),
			s.Radius(8), s.Background(bg), s.Align(s.Center), s.Cursor(s.CursorPointer),
			ui.Animate(trControlFast),
		)
	})).Children(func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			t := a.currentTrack()
			if a.tbShowCover.Get() {
				artworkElementRounded(a.trackArtwork(t, 64), 30, 6, pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
			}
			lines := a.activeLyricLines(t)
			index := a.overlayIndex(lines)
			fs := float32(a.tbFontSize.Get())
			if fs < 11 {
				fs = 13
			}
			fw := s.Semibold
			if wt := a.tbFontWeight.Get(); wt >= 700 {
				fw = s.Bold
			} else if wt > 0 && wt <= 400 {
				fw = s.Regular
			} else if wt > 400 && wt < 600 {
				fw = s.Medium
			}
			fg := pal.OnSurface
			switch a.tbColorMode.Get() {
			case "light":
				fg = s.Hex("#FFFFFF")
			case "dark":
				fg = s.Hex("#1A1C1E")
			case "taskbar":
				if desktop.TaskbarIsLightTheme() {
					fg = s.Hex("#1A1C1E")
				} else {
					fg = s.Hex("#FFFFFF")
				}
			case "taskbarInverse":
				if desktop.TaskbarIsLightTheme() {
					fg = s.Hex("#FFFFFF")
				} else {
					fg = s.Hex("#1A1C1E")
				}
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1), s.Justify(s.Center)).Children(func() {
				ui.Dynamic(func() {
					main, text, sub := a.overlayText(t, lines, index.Get(), a.tbShowTrans.Get(), a.tbDoubleLine.Get(), a.tbWordByWord.Get(), fg)
					main.Style(s.Font(a.resolvedLyricsFont(text)), s.FontSize(fs), s.FontWeight(fw), s.TextColor(fg), s.NoWrap(true), ui.Animate(overlaySwap), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
					if sub != "" {
						ui.Text(sub).Style(s.Font(a.resolvedLyricsFont(sub)), s.FontSize(max(10, fs-2)), s.TextColor(fg.Alpha(0.75)), s.NoWrap(true))
					}
				})
			})
		})
	})
}

// ── #7 Mini Floating / PiP Player Window ─────────────────────────────────────

func (a *App) toggleFloatingWindow() {
	if a.win == nil {
		return
	}
	if a.floatingWin != nil {
		old := a.floatingWin
		a.floatingWin = nil
		a.visualRev.Update(func(v int) int { return v + 1 })
		old.Close()
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:       "Carminium Mini",
		Width:       420,
		Height:      191,
		Frameless:   true,
		Transparent: true,
		AlwaysOnTop: true,
		SkipTaskbar: false,
		Content:     ui.View(a.floatingPlayerView),
	})
	win.SetResizable(false)
	win.SetAlwaysOnTop(true)
	win.OnClosed(func() {
		if a.floatingWin == win {
			a.floatingWin = nil
			a.visualRev.Update(func(v int) int { return v + 1 })
		}
	})
	a.floatingWin = win
	a.visualRev.Update(func(v int) int { return v + 1 })
}

func (a *App) floatingPlayerView() {
	a.bindOverlayMotion()
	ui.Column().DragWindow().Style(s.Dynamic(func() s.Attr {
		pal := a.activePalette()
		return s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 18), s.Gap(12),
			s.Radius(24), s.Background(pal.SurfaceContainerHigh.Alpha(0.95)),
			s.BorderWidth(1), s.BorderColor(pal.OutlineVariant.Alpha(0.55)),
			s.Shadow(m3RaisedShadow), s.Justify(s.SpaceBetween),
		)
	})).Children(func() {
		ui.Dynamic(func() {
			pal := a.activePalette()
			t := a.currentTrack()
			bm := a.trackArtwork(t, 160)
			ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center), ui.Animate(overlaySwap), s.Enter(s.Y(6), s.Opacity(0)), s.Exit(s.Y(-6), s.Opacity(0))).Children(func() {
				artworkElementRounded(bm, 84, 16, pal.SurfaceContainerHighest, pal.Primary)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(t.TitleOrPath()).Style(s.Font(a.resolvedUIFont()), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(pal.OnSurface), s.NoWrap(true))
					ui.Text(t.Artist).Style(s.Font(a.resolvedUIFont()), s.FontSize(13), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(6, 0, 0, 0)).Children(func() {
						m3IconButtonStyled(iconPrevious, 18, 32, "上一首", s.Transparent, pal.OnSurface, pal.Hover, a.Previous)
						ic := iconPlay
						if a.playing.Get() {
							ic = iconPause
						}
						m3IconButtonStyled(ic, 20, 38, "播放/暂停", pal.Primary, pal.OnPrimary, pal.Primary, a.TogglePlaying)
						m3IconButtonStyled(iconNext, 18, 32, "下一首", s.Transparent, pal.OnSurface, pal.Hover, a.Next)
						likeIc := iconHeart
						likeFg := pal.OnSurfaceVariant
						if a.liked.Get() {
							likeIc = iconHeartFilled
							likeFg = pal.Error
						}
						m3IconButtonStyled(likeIc, 16, 30, "喜爱", s.Transparent, likeFg, pal.Hover, a.ToggleLiked)
						ui.Spacer()
						m3IconButtonStyled(iconOpenInNew, 15, 28, "返回主窗口", s.Transparent, pal.OnSurfaceVariant, pal.Hover, a.ShowMain)
						m3IconButtonStyled(iconClose, 15, 28, "关闭浮窗", s.Transparent, pal.OnSurfaceVariant, pal.Hover, a.toggleFloatingWindow)
					})
				})
			})
			// Seekable progress slider + elapsed/remaining times
			elapsed := ui.NewMemo(func() int64 { return int64(a.positionSeconds.Get()) })
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(18), s.Align(s.Center)).Children(func() {
					m3WaveProgress(a.positionSeconds, a.durationSeconds, a.playing, func() bool { return !a.reduceMotion.Get() && a.waveProgress.Get() }, 14, pal, func(sec float64) {
						a.Seek(time.Duration(sec * float64(time.Second)))
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(func() string { return formatDuration(elapsed.Get() * 1000) }).Style(s.FontSize(11), s.TextColor(pal.OnSurfaceVariant))
					ui.Text(func() string {
						return "-" + formatDuration(max(0, int64(a.durationSeconds.Get()*1000)-elapsed.Get()*1000))
					}).Style(s.FontSize(11), s.TextColor(pal.OnSurfaceVariant))
				})
			})
		})
	})
}

// ── #8 Discord RPC Sync (race-free mutex + generation guard) ─────────────────

var (
	discordMu  sync.Mutex
	discordGen atomic.Uint64
)

func (a *App) syncDiscordRPC() {
	gen := discordGen.Add(1)
	if !a.settings.DiscordRPC {
		go func() {
			discordMu.Lock()
			defer discordMu.Unlock()
			if a.discordClient != nil {
				_ = a.discordClient.Clear()
				a.discordClient.Close()
				a.discordClient = nil
			}
		}()
		a.discordStatus.Set("未启用")
		return
	}
	cid := strings.TrimSpace(a.settings.DiscordRPCClientID)
	if cid == "" {
		a.discordStatus.Set("请填写 Application ID")
		return
	}
	t := a.currentTrackPeek()
	playing := a.playing.Peek()
	showPaused := a.settings.DiscordRPCShowPaused
	briefFmt := a.settings.DiscordRPCBriefFormat
	pos := a.position.Peek()
	dur := time.Duration(t.DurationMS) * time.Millisecond

	go func() {
		discordMu.Lock()
		defer discordMu.Unlock()
		if discordGen.Load() != gen {
			return
		}
		if a.discordClient == nil {
			a.discordClient = desktop.NewDiscordRPC()
		}
		if !a.discordClient.Connected() {
			if err := a.discordClient.Connect(cid); err != nil {
				if discordGen.Load() == gen {
					a.post(func() { a.discordStatus.Set("未连接到 Discord") })
				}
				return
			}
		}
		if discordGen.Load() != gen {
			return
		}
		if t.ID != "" {
			coverURL := desktop.GetCachedDiscordCover(t.TitleOrPath(), t.Artist, t.Album)
			if err := a.discordClient.SetActivityWithCover(t.TitleOrPath(), t.Artist, "", t.Album, briefFmt, coverURL, playing, showPaused, pos, dur); err != nil {
				if discordGen.Load() == gen {
					a.post(func() { a.discordStatus.Set("未连接到 Discord") })
				}
				return
			}
			if coverURL == "" {
				desktop.LookupDiscordCoverAsync(t.TitleOrPath(), t.Artist, t.Album, func(_ string) {
					if discordGen.Load() == gen {
						a.post(a.syncDiscordRPC)
					}
				})
			}
		}
		if discordGen.Load() == gen {
			a.post(func() { a.discordStatus.Set("已连接") })
		}
	}()
}

// ── #9 Windows Taskbar ThumbBar Controls (deduped + light/dark aware) ────────

var lastThumbKey string

func (a *App) updateThumbBar() {
	if a.win == nil {
		return
	}
	if !a.settings.TaskbarThumbControls {
		if lastThumbKey != "off" {
			lastThumbKey = "off"
			if err := desktop.ClearThumbBar(a.win, 4); err != nil {
				log.Printf("carminium: clear thumbbar: %v", err)
			}
		}
		return
	}
	playing := a.playing.Peek()
	liked := a.liked.Peek()
	lightBar := desktop.TaskbarIsLightTheme()
	key := "on"
	if playing {
		key += ":p"
	} else {
		key += ":s"
	}
	if liked {
		key += ":l"
	} else {
		key += ":u"
	}
	if lightBar {
		key += ":lt"
	} else {
		key += ":dk"
	}
	if key == lastThumbKey {
		return
	}
	lastThumbKey = key
	playTip := "播放"
	playKind := "play"
	if playing {
		playTip = "暂停"
		playKind = "pause"
	}
	likeTip := "喜爱"
	likeKind := "heart"
	if liked {
		likeTip = "取消喜爱"
		likeKind = "heart_fill"
	}
	if err := desktop.SetThumbBar(a.win, []desktop.ThumbBarButton{
		{Icon: thumbGlyphPNG(likeKind, lightBar), ToolTip: likeTip, Click: a.ToggleLiked},
		{Icon: thumbGlyphPNG("prev", lightBar), ToolTip: "上一首", Click: a.Previous},
		{Icon: thumbGlyphPNG(playKind, lightBar), ToolTip: playTip, Click: a.PlayPause},
		{Icon: thumbGlyphPNG("next", lightBar), ToolTip: "下一首", Click: a.Next},
	}); err != nil {
		log.Printf("carminium: set thumbbar: %v", err)
	}
}

func thumbGlyphPNG(kind string, lightBar bool) []byte {
	const sz = 32
	img := image.NewRGBA(image.Rect(0, 0, sz, sz))
	fg := color.RGBA{255, 255, 255, 255}
	if lightBar {
		fg = color.RGBA{26, 28, 30, 255}
	}
	if kind == "heart_fill" {
		fg = color.RGBA{235, 87, 108, 255}
	}
	set := func(x, y int) {
		if x >= 0 && x < sz && y >= 0 && y < sz {
			img.SetRGBA(x, y, fg)
		}
	}
	switch kind {
	case "play":
		for y := 6; y <= 25; y++ {
			half := int(math.Abs(float64(y) - 15.5))
			for x := 9; x <= 25-half; x++ {
				set(x, y)
			}
		}
	case "pause":
		for y := 6; y <= 25; y++ {
			for x := 8; x <= 13; x++ {
				set(x, y)
			}
			for x := 18; x <= 23; x++ {
				set(x, y)
			}
		}
	case "next":
		for y := 8; y <= 23; y++ {
			half := int(math.Abs(float64(y) - 15.5))
			for x := 6; x <= 19-half; x++ {
				set(x, y)
			}
			for x := 21; x <= 25; x++ {
				set(x, y)
			}
		}
	case "prev":
		for y := 8; y <= 23; y++ {
			half := int(math.Abs(float64(y) - 15.5))
			for x := 6; x <= 10; x++ {
				set(x, y)
			}
			for x := 12 + half; x <= 25; x++ {
				set(x, y)
			}
		}
	default: // heart / heart_fill
		for y := 6; y <= 25; y++ {
			for x := 4; x <= 27; x++ {
				nx := (float64(x) - 15.5) / 9.0
				ny := (15.5 - float64(y)) / 9.0
				eq := math.Pow(nx*nx+ny*ny-1, 3) - nx*nx*ny*ny*ny
				if eq <= 0 {
					set(x, y)
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
