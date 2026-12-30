package app

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type buttonKind uint8

const (
	buttonPrimary buttonKind = iota
	buttonTonal
	buttonText
	buttonOutlined
)

type surfaceLevel uint8

const (
	surfaceLow surfaceLevel = iota
	surfaceDefault
	surfaceHigh
)

type selectOption struct {
	Value string
	Label string
}

var (
	m3IconButtonTransition = ui.Animate(trButtonMorph)
	m3PillTransition       = ui.Animate(trButtonMorph)
	m3CardShadow           = s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.10)}
	m3RaisedShadow         = s.BoxShadow{Y: 8, Blur: 28, Color: s.RGBA(0, 0, 0, 0.22)}
	m3MenuShadow           = s.BoxShadow{Y: 10, Blur: 26, Color: s.RGBA(0, 0, 0, 0.22)}
)

// m3IconButton renders a circular Material 3 icon button matching .icon-btn
// (150ms color / 350ms radius morph to 8px on press, no hover scale).
func m3IconButton(icon *ui.SVG, size float32, label string, onClick func()) ui.Element {
	return m3IconButtonStyled(icon, size, size+18, label, s.Transparent, s.Palette.Text, s.Palette.SurfaceHover, onClick)
}

func m3IconButtonStyled(icon *ui.SVG, iconSize, boxSize float32, label string, bg, fg, hoverBg s.Color, onClick func()) ui.Element {
	button := ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Style(
		s.Width(boxSize), s.Height(boxSize), s.Padding(0), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Radius(boxSize/2), s.Cursor(s.CursorPointer),
		s.TextColor(fg), s.Background(bg),
		s.Hover(s.Background(hoverBg)),
		s.Pressed(s.Radius(shapeSmall)),
		s.Focused(s.BorderWidth(2), s.BorderColor(s.Palette.Focus)),
		m3IconButtonTransition,
	)
	button.Children(func() { ui.Icon(icon).Style(s.Width(iconSize), s.Height(iconSize)) })
	return button
}

// m3PillButton renders a Material 3 Expressive pill button matching .btn-filled / .btn-outlined
// (height 40px, padding 0 24px, pressed scale 0.97 + radius 8px, no hover lift).
func m3PillButton(label string, icon *ui.SVG, kind buttonKind, onClick func()) ui.Element {
	return m3PillButtonPal(label, icon, kind, adaptivePalette, onClick)
}

func m3PillButtonPal(label string, icon *ui.SVG, kind buttonKind, pal visualPalette, onClick func()) ui.Element {
	bg, fg := s.Transparent, pal.OnSurface
	hoverBg := pal.Hover
	var borderW float32
	borderColor := s.Transparent
	weight := s.Medium
	switch kind {
	case buttonPrimary:
		bg, fg = pal.Primary, pal.OnPrimary
		hoverBg = pal.Primary.Mix(pal.OnPrimary, 0.08)
		weight = s.Bold
	case buttonTonal:
		bg, fg = pal.SecondaryContainer, pal.OnSecondaryContainer
		hoverBg = pal.SecondaryContainer.Mix(pal.OnSecondaryContainer, 0.08)
		weight = s.Medium
	case buttonOutlined:
		bg, fg = s.Transparent, pal.Primary
		borderW = 1
		borderColor = pal.Outline
		hoverBg = pal.Primary.Alpha(0.08)
		weight = s.Bold
	}
	button := ui.ButtonBase().Label(label).OnClick(onClick).Style(
		s.Height(40), s.Padding(0, 24), s.Gap(8), s.Radius(20), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Background(bg), s.TextColor(fg),
		s.BorderWidth(borderW), s.BorderColor(borderColor),
		s.Hover(s.Background(hoverBg)),
		s.Pressed(s.Scale(0.97), s.Radius(shapeSmall)),
		s.Focused(s.BorderWidth(2), s.BorderColor(pal.Primary)),
		m3PillTransition,
	)
	button.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(18), s.Height(18))
		}
		if label != "" {
			ui.Text(label).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(weight), s.NoWrap(true))
		}
	})
	return button
}

// m3SplitButton renders the Material 3 Expressive split button ("全窗口视图 | ▾")
// matching .split-btn-main / .split-btn-drop (height 40, gap 2->8 when menu open,
// arrow rotates -180deg, no scale).
func m3SplitButton(label string, icon *ui.SVG, pal visualPalette, onMain func(), onDrop func(anchor ui.Element)) ui.Element {
	return m3SplitButtonOpen(label, icon, nil, pal, onMain, onDrop)
}

func m3SplitButtonPopover(label string, icon *ui.SVG, menuOpen *ui.Signal[bool], pal visualPalette, onMain func(), buildMenu func(panel ui.Element)) ui.Element {
	bg := pal.SecondaryContainer
	fg := pal.OnSecondaryContainer
	hoverBg := pal.SecondaryContainer.Mix(pal.OnSecondaryContainer, 0.08)
	return ui.Row().Style(s.Dynamic(func() s.Attr {
		gap := float32(2)
		if menuOpen != nil && menuOpen.Get() {
			gap = 8
		}
		return s.Of(s.Gap(gap), s.Align(s.Center), s.NoShrink(true), ui.Animate(trThemeSurface))
	})).Children(func() {
		mainBtn := ui.ButtonBase().Label(label).OnClick(onMain).Style(
			s.Height(40), s.Padding(0, 16, 0, 14), s.Gap(8), s.Cursor(s.CursorPointer),
			s.Radius(20, 4, 4, 20), s.Align(s.Center), s.Justify(s.Center),
			s.Background(bg), s.TextColor(fg),
			s.Hover(s.Background(hoverBg)),
			s.Pressed(s.Radius(shapeSmall)),
			m3PillTransition,
		)
		mainBtn.Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(18), s.Height(18))
			}
			ui.Text(label).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.NoWrap(true))
		})
		dropBtn := ui.ButtonBase().Label("更多视图").OnClick(func() {
			menuOpen.Set(!menuOpen.Peek())
		}).Style(s.Dynamic(func() s.Attr {
			rad := s.Radius(4, 20, 20, 4)
			if menuOpen != nil && menuOpen.Get() {
				rad = s.Radius(20)
			}
			return s.Of(
				s.Width(40), s.Height(40), s.Padding(0), s.Cursor(s.CursorPointer),
				rad, s.Align(s.Center), s.Justify(s.Center),
				s.Background(bg), s.TextColor(fg),
				s.Hover(s.Background(hoverBg)),
				s.Pressed(s.Radius(shapeSmall)),
				m3PillTransition,
			)
		}))
		dropBtn.Children(func() {
			ui.Icon(iconDown).Style(s.Dynamic(func() s.Attr {
				rot := float32(0)
				if menuOpen != nil && menuOpen.Get() {
					rot = -180
				}
				return s.Of(s.Width(18), s.Height(18), s.Rotate(rot), ui.Animate(trThemeSurface))
			}))
		})
		ui.PopoverBase(dropBtn, menuOpen, buildMenu, ui.Placement{Side: ui.SideBottom, Offset: 6})
	})
}

func m3SplitButtonOpen(label string, icon *ui.SVG, menuOpen *ui.Signal[bool], pal visualPalette, onMain func(), onDrop func(anchor ui.Element)) ui.Element {
	bg := pal.SecondaryContainer
	fg := pal.OnSecondaryContainer
	hoverBg := pal.SecondaryContainer.Mix(pal.OnSecondaryContainer, 0.08)
	return ui.Row().Style(s.Dynamic(func() s.Attr {
		gap := float32(2)
		if menuOpen != nil && menuOpen.Get() {
			gap = 8
		}
		return s.Of(s.Gap(gap), s.Align(s.Center), s.NoShrink(true), ui.Animate(trThemeSurface))
	})).Children(func() {
		mainBtn := ui.ButtonBase().Label(label).OnClick(onMain).Style(
			s.Height(40), s.Padding(0, 16, 0, 14), s.Gap(8), s.Cursor(s.CursorPointer),
			s.Radius(20, 4, 4, 20), s.Align(s.Center), s.Justify(s.Center),
			s.Background(bg), s.TextColor(fg),
			s.Hover(s.Background(hoverBg)),
			s.Pressed(s.Radius(shapeSmall)),
			m3PillTransition,
		)
		mainBtn.Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(18), s.Height(18))
			}
			ui.Text(label).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.NoWrap(true))
		})
		dropBtn := ui.ButtonBase().Label("更多视图").Style(s.Dynamic(func() s.Attr {
			rad := s.Radius(4, 20, 20, 4)
			if menuOpen != nil && menuOpen.Get() {
				rad = s.Radius(20)
			}
			return s.Of(
				s.Width(40), s.Height(40), s.Padding(0), s.Cursor(s.CursorPointer),
				rad, s.Align(s.Center), s.Justify(s.Center),
				s.Background(bg), s.TextColor(fg),
				s.Hover(s.Background(hoverBg)),
				s.Pressed(s.Radius(shapeSmall)),
				m3PillTransition,
			)
		}))
		dropBtn.Children(func() {
			ui.Icon(iconDown).Style(s.Dynamic(func() s.Attr {
				rot := float32(0)
				if menuOpen != nil && menuOpen.Get() {
					rot = -180
				}
				return s.Of(s.Width(18), s.Height(18), s.Rotate(rot), ui.Animate(trThemeSurface))
			}))
		})
		if onDrop != nil {
			dropBtn.OnClick(func() { onDrop(dropBtn) })
		}
	})
}

// m3Switch renders Project Carminium's exact M3E switch (56x34px, 2.5px border,
// 23px thumb expanding to 26px on press, 350ms spatial-fast thumb slide).
func m3Switch(on *ui.Signal[bool], label string, pal visualPalette, onChange func(bool)) ui.Element {
	return m3SwitchSized(on, label, 56, 34, pal, onChange)
}

func m3SwitchCompact(on *ui.Signal[bool], label string, pal visualPalette, onChange func(bool)) ui.Element {
	return m3SwitchSized(on, label, 44, 26, pal, onChange)
}

func m3SwitchSized(on *ui.Signal[bool], label string, w, h float32, pal visualPalette, onChange func(bool)) ui.Element {
	pressed := ui.NewSignal(false)
	prog := ui.AnimateTo(func() float32 {
		if on.Get() {
			return 1
		}
		return 0
	}, animSwitchSpring)
	pressExpand := ui.AnimateTo(func() float32 {
		if pressed.Get() {
			return 1
		}
		return 0
	}, animEffectsFast)

	el := ui.ToggleBase(on).Label(label).OnPress(func(down bool) {
		pressed.Set(down)
	}).Style(
		s.Width(w), s.Height(h), s.NoShrink(true), s.Radius(h/2), s.Cursor(s.CursorPointer),
	)
	if onChange != nil {
		el.OnChange(func() { onChange(on.Peek()) })
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		t := prog.Get()
		clamped := float32(clamp01(float64(t)))
		pe := pressExpand.Get()
		rad := r.H / 2
		borderW := float32(2.5)
		if r.H < 30 {
			borderW = 2.0
		}

		// Smooth track fill & border interpolation
		trackBg := pal.SurfaceContainerHigh.Mix(pal.Primary, clamped)
		p.Fill(r, trackBg, rad)
		if clamped < 0.98 {
			borderCol := pal.Outline.Mix(pal.Primary, clamped).Alpha(1 - clamped*0.95)
			p.Border(r, borderCol, borderW, rad)
		}

		// Exact thumb sizing: 23px (normal) / 20px (compact), expanding +3px on active press
		baseD := float32(23)
		if r.H < 30 {
			baseD = 20
		}
		thumbD := baseD + 3*pe
		pad := (r.H - baseD) / 2
		xOff := r.X + pad - 1.5*pe
		xOn := r.X + r.W - pad - baseD - 1.5*pe
		tx := xOff + (xOn-xOff)*t
		ty := r.Y + (r.H-thumbD)/2
		thumbRect := ui.Rect{X: tx, Y: ty, W: thumbD, H: thumbD}
		cx := tx + thumbD/2
		cy := ty + thumbD/2

		thumbCol := pal.Outline.Mix(pal.OnPrimary, clamped)
		p.Fill(thumbRect, thumbCol, thumbD/2)

		// Crossfade glyph between crisp X (off) and checkmark (on)
		if clamped > 0.35 {
			alpha := float32(clamp01(float64((clamped - 0.35) / 0.65)))
			var ck ui.Path
			u := baseD * 0.25 * (0.75 + 0.25*alpha)
			ck.MoveTo(cx-u*1.1, cy+u*0.05)
			ck.LineTo(cx-u*0.25, cy+u*0.95)
			ck.LineTo(cx+u*1.2, cy-u*0.85)
			p.StrokePath(&ck, 2.0, pal.Primary.Alpha(alpha))
		}
		if clamped < 0.65 {
			alpha := float32(clamp01(float64((0.65 - clamped) / 0.65)))
			u := baseD * 0.23 * (0.75 + 0.25*alpha)
			var x1, x2 ui.Path
			x1.MoveTo(cx-u, cy-u)
			x1.LineTo(cx+u, cy+u)
			x2.MoveTo(cx+u, cy-u)
			x2.LineTo(cx-u, cy+u)
			p.StrokePath(&x1, 1.9, pal.SurfaceContainerHigh.Alpha(alpha))
			p.StrokePath(&x2, 1.9, pal.SurfaceContainerHigh.Alpha(alpha))
		}
	})
	return el
}

// m3WaveProgress renders Project Carminium's exact wavy M3E progress bar:
//   wavelength 40px, amplitude 3px, stroke 4px, 1.5s linear wave slide while playing,
//   pauses statically at full amplitude when paused (flat only when wave_progress=false),
//   handle 4px -> 2px on active press, +4px height on hover.
func m3WaveProgress(value *ui.Signal[float64], maxVal *ui.Signal[float64], playing *ui.Signal[bool], waveEnabled func() bool, handleH float32, pal visualPalette, onSeek func(float64)) ui.Element {
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	hoverGrow := ui.AnimateTo(func() float32 {
		if hovered.Get() || pressed.Get() {
			return 4.0
		}
		return 0.0
	}, animSpatialFast)
	thumbWidth := ui.AnimateTo(func() float32 {
		if pressed.Get() {
			return 2.0
		}
		return 4.0
	}, animEffectsFast)
	waveAmp := ui.AnimateTo(func() float32 {
		if waveEnabled != nil && !waveEnabled() {
			return 0
		}
		return 3.0
	}, animSpatialGentle)

	sl := ui.SliderBase(value, 0.0, maxVal).Label("播放进度").OnHover(func(h bool) {
		hovered.Set(h)
	}).OnPress(func(down bool) {
		pressed.Set(down)
	}).Style(
		s.Grow(1), s.Height(max(handleH+6, 24)), s.Cursor(s.CursorPointer),
	)
	if onSeek != nil {
		sl.OnChange(func() { onSeek(value.Peek()) })
	}
	var lastPhase float64
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		dur := maxVal.Get()
		pos := value.Get()
		frac := float32(0)
		if dur > 0 {
			frac = float32(clamp01(pos / dur))
		}
		isPlaying := playing != nil && playing.Get()
		amp := waveAmp.Get()

		cy := r.Y + r.H/2
		tw := thumbWidth.Get()
		thumbX := r.X + 2 + frac*(max(r.W-4, 0))
		gap := float32(6)
		activeEnd := max(r.X, thumbX-gap)
		inactiveStart := min(r.X+r.W, thumbX+gap)
		stopInset := float32(8)

		if activeEnd > r.X+1 {
			if amp > 0.15 && activeEnd-r.X > 6 {
				const wavelength = 40.0
				if isPlaying && !p.ReduceMotion() {
					sec := float64(p.Now().UnixNano()) / 1e9
					lastPhase = (sec / 1.5) * 2 * math.Pi
					p.AnimationFrame()
				}
				var path ui.Path
				const step = float32(2.0)
				first := true
				for x := r.X + 2; x <= activeEnd; x += step {
					rad := float64(x-r.X)/wavelength*2*math.Pi + lastPhase
					edgeFade := float32(1)
					if d := x - (r.X + 2); d < 6 {
						edgeFade = min(edgeFade, d/6)
					}
					if d := activeEnd - x; d < 6 {
						edgeFade = min(edgeFade, d/6)
					}
					y := cy + float32(math.Sin(rad))*amp*edgeFade
					if first {
						path.MoveTo(x, y)
						first = false
					} else {
						path.LineTo(x, y)
					}
				}
				if !first {
					p.StrokePath(&path, 4.0, pal.Primary)
				}
			} else {
				p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: activeEnd - r.X, H: 4}, pal.Primary, 2)
			}
		}

		inactiveEnd := r.X + r.W - stopInset
		if inactiveEnd > inactiveStart {
			p.Fill(ui.Rect{X: inactiveStart, Y: cy - 2, W: inactiveEnd - inactiveStart, H: 4}, pal.SecondaryContainer, 2)
		}

		// Right-edge 4x4 stop dot
		p.Fill(ui.Rect{X: r.X + r.W - 4, Y: cy - 2, W: 4, H: 4}, pal.Primary, 2)

		hh := handleH
		if hh <= 0 {
			hh = 20
		}
		hh += hoverGrow.Get()
		p.Fill(ui.Rect{X: thumbX - tw/2, Y: cy - hh/2, W: tw, H: hh}, pal.Primary, tw/2)
	})
	return sl
}

// m3ThickSlider renders Project Carminium's exact M3E thick slider:
//   16px track (radius 8px), 4x44px handle (+6px hover, 2px wide on active press),
//   right stop dot 4px in OnSecondaryContainer.
func m3ThickSlider(value *ui.Signal[float64], lo, hi, step float64, trackH, handleH float32, label string, pal visualPalette, onChange func(float64)) ui.Element {
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	hoverGrow := ui.AnimateTo(func() float32 {
		if hovered.Get() || pressed.Get() {
			return 6.0
		}
		return 0.0
	}, animSpatialFast)
	thumbWidth := ui.AnimateTo(func() float32 {
		if pressed.Get() {
			return 2.0
		}
		return 4.0
	}, animEffectsFast)

	opts := ui.SliderOptions{}
	if step > 0 {
		opts.Step = step
	}
	sl := ui.SliderBase(value, lo, hi, opts).Label(label).OnHover(func(h bool) {
		hovered.Set(h)
	}).OnPress(func(down bool) {
		pressed.Set(down)
	}).Style(
		s.Grow(1), s.Height(max(handleH+6, 36)), s.Cursor(s.CursorPointer),
	)
	if onChange != nil {
		sl.OnChange(func() { onChange(value.Peek()) })
	}
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		v := value.Get()
		frac := float32(0)
		if hi > lo {
			frac = float32(clamp01((v - lo) / (hi - lo)))
		}
		cy := r.Y + r.H/2
		tw := thumbWidth.Get()
		thumbX := r.X + 2 + frac*(max(r.W-4, 0))
		gap := float32(6)
		activeEnd := max(r.X, thumbX-gap)
		inactiveStart := min(r.X+r.W, thumbX+gap)
		tr := trackH / 2
		if activeEnd > r.X+1 {
			p.Fill(ui.Rect{X: r.X, Y: cy - tr, W: activeEnd - r.X, H: trackH}, pal.Primary, tr)
		}
		if r.X+r.W > inactiveStart+1 {
			p.Fill(ui.Rect{X: inactiveStart, Y: cy - tr, W: (r.X + r.W) - inactiveStart, H: trackH}, pal.SecondaryContainer, tr)
		}
		// Right stop dot inside inactive track (OnSecondaryContainer)
		p.Fill(ui.Rect{X: r.X + r.W - 8, Y: cy - 2, W: 4, H: 4}, pal.OnSecondaryContainer.Alpha(0.65), 2)
		hh := handleH + hoverGrow.Get()
		p.Fill(ui.Rect{X: thumbX - tw/2, Y: cy - hh/2, W: tw, H: hh}, pal.Primary, tw/2)
	})
	return sl
}

// m3VerticalEQSlider renders one vertical M3E equalizer slider matching
// Project-Carminium .settings-eq-col (value readout above, 120px vertical 8px track,
// 22x4 horizontal handle, frequency label below).
func m3VerticalEQSlider(freqLabel string, value *ui.Signal[float64], pal visualPalette, onChange func(float64)) ui.Element {
	hovered := ui.NewSignal(false)
	pressed := ui.NewSignal(false)
	return ui.Column().Style(s.Grow(1), s.MinWidth(26), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(func() string {
			v := int(math.Round(value.Get()))
			if v > 0 {
				return fmt.Sprintf("+%d", v)
			}
			return fmt.Sprintf("%d", v)
		}).Style(s.Dynamic(func() s.Attr {
			v := int(math.Round(value.Get()))
			col := pal.OnSurfaceVariant.Alpha(0.65)
			if v != 0 {
				col = pal.Primary
			}
			return s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(col), s.NoWrap(true))
		}))

		// Vertical drag track (120px tall, -12 to +12 dB, step 1)
		const trackH = float32(120)
		setFromY := func(y float32) {
			frac := clamp01(1.0 - float64(y)/float64(trackH))
			db := math.Round(-12.0 + frac*24.0)
			if db < -12 {
				db = -12
			}
			if db > 12 {
				db = 12
			}
			if value.Peek() != db {
				value.Set(db)
				if onChange != nil {
					onChange(db)
				}
			}
		}
		track := ui.Box().OnHover(func(h bool) {
			hovered.Set(h)
		}).OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				pressed.Set(true)
				setFromY(ev.Y)
			case ui.PointerMove:
				if pressed.Peek() {
					setFromY(ev.Y)
				}
			case ui.PointerRelease, ui.PointerCancel:
				pressed.Set(false)
			}
		}).Style(s.Width(28), s.Height(trackH), s.Cursor(s.CursorPointer))
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			db := value.Get()
			frac := float32(clamp01((db + 12.0) / 24.0))
			cx := r.X + r.W/2
			trackW := float32(8)
			thumbY := r.Y + r.H - 4 - frac*(r.H-8)
			// Inactive upper track
			if thumbY-4 > r.Y {
				p.Fill(ui.Rect{X: cx - trackW/2, Y: r.Y, W: trackW, H: thumbY - 4 - r.Y}, pal.SecondaryContainer, 4)
			}
			// Active lower track
			if r.Y+r.H > thumbY+4 {
				p.Fill(ui.Rect{X: cx - trackW/2, Y: thumbY + 4, W: trackW, H: (r.Y + r.H) - (thumbY + 4)}, pal.Primary, 4)
			}
			// Horizontal pill thumb (22×4, grows to 26×4 on hover)
			tw := float32(22)
			th := float32(4)
			if hovered.Get() || pressed.Get() {
				tw = 26
			}
			if pressed.Get() {
				th = 3
			}
			p.Fill(ui.Rect{X: cx - tw/2, Y: thumbY - th/2, W: tw, H: th}, pal.Primary, th/2)
		})

		ui.Text(freqLabel).Style(s.FontSize(11), s.TextColor(pal.OnSurfaceVariant), s.NoWrap(true))
	})
}

func segRadius(idx, count int) s.Attr {
	const outer = shapeLarge
	const inner = shapeExtraSmall
	if count <= 1 {
		return s.Radius(outer)
	}
	if idx == 0 {
		return s.Radius(outer, outer, inner, inner)
	}
	if idx == count-1 {
		return s.Radius(inner, inner, outer, outer)
	}
	return s.Radius(inner)
}

func m3SegList(items []func(radius s.Attr)) ui.Element {
	return ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		n := len(items)
		for i, build := range items {
			build(segRadius(i, n))
		}
	})
}

// m3DropdownSelect renders Project Carminium's exact M3 Filled Field select
// (.md-dropdown: 4px top corners, SurfaceContainerHighest bg, bottom indicator
// line turning 2px Primary when open, and .mdx.md-seglist popover without checkmarks).
func m3DropdownSelect(label string, current func() string, options []selectOption, pal visualPalette, onSelect func(string)) ui.Element {
	open := ui.NewSignal(false)
	hovered := ui.NewSignal(false)
	curLabel := func() string {
		val := current()
		for _, opt := range options {
			if opt.Value == val {
				return opt.Label
			}
		}
		if len(options) > 0 {
			return options[0].Label
		}
		return val
	}
	btn := ui.ButtonBase().Label(label).OnClick(func() { open.Set(!open.Peek()) }).OnHover(func(h bool) {
		hovered.Set(h)
	}).Style(
		s.MinWidth(200), s.MaxWidth(320), s.Height(38), s.Padding(0, 14), s.Gap(8),
		s.Radius(4, 4, 0, 0), s.Align(s.Center), s.Justify(s.SpaceBetween), s.NoShrink(true),
		s.Cursor(s.CursorPointer), s.Background(pal.SurfaceContainerHighest), s.TextColor(pal.OnSurface),
		s.Hover(s.Background(pal.SurfaceContainerHighest.Mix(pal.OnSurface, 0.04))),
		ui.Animate(trControlFast),
	)
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		isOpen := open.Get()
		isHover := hovered.Get()
		lineH := float32(1)
		lineCol := pal.OnSurface.Alpha(0.38)
		if isHover {
			lineCol = pal.OnSurface
		}
		if isOpen {
			lineH = 2
			lineCol = pal.Primary
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - lineH, W: r.W, H: lineH}, lineCol, 0)
	})
	btn.Children(func() {
		ui.Text(curLabel).Style(s.Font("Google Sans Flex"), s.FontSize(13.5), s.NoWrap(true), s.Grow(1))
		ui.Icon(iconDown).Style(s.Dynamic(func() s.Attr {
			rot := float32(0)
			if open.Get() {
				rot = 180
			}
			return s.Of(
				s.Width(18), s.Height(18), s.TextColor(pal.OnSurfaceVariant),
				s.Rotate(rot), ui.Animate(trButtonMorph),
			)
		}))
	})
	ui.PopoverBase(btn, open, func(panel ui.Element) {
		panel.Style(
			s.MinWidth(200), s.MaxWidth(320), s.Padding(8), s.Gap(2),
			s.Radius(24), s.Background(pal.SurfaceContainer.Alpha(0.94)),
			s.BorderWidth(1), s.BorderColor(pal.OutlineVariant.Alpha(0.45)),
			s.Shadow(m3MenuShadow),
			motionPopoverStyle,
		)
		curVal := current()
		n := len(options)
		for i, opt := range options {
			opt := opt
			selected := opt.Value == curVal
			bg := pal.SurfaceContainerLowest.Alpha(0.90)
			fg := pal.OnSurface
			rad := segRadius(i, n)
			if selected {
				bg = pal.SecondaryContainer
				fg = pal.OnSecondaryContainer
				rad = s.Radius(shapeLarge)
			}
			row := ui.ButtonBase().Label(opt.Label).OnClick(func() {
				open.Set(false)
				if onSelect != nil {
					onSelect(opt.Value)
				}
			}).Style(
				s.Width(s.Fill), s.Height(36), s.Padding(0, 14), s.Gap(8),
				rad, s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
				s.Background(bg), s.TextColor(fg),
				s.Hover(s.Background(pal.SurfaceContainerHighest), s.Radius(shapeMedium)),
				ui.Animate(trSegRowMorph),
			)
			row.Children(func() {
				ui.Text(opt.Label).Style(s.Font("Google Sans Flex"), s.FontSize(13.5), s.FontWeight(s.Medium), s.NoWrap(true))
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Offset: 2})
	return btn
}

// m3TextField renders Project Carminium's exact M3 Filled Text Field
// (height 38px, 4px top corners, SurfaceContainerHighest bg, bottom indicator line).
func m3TextField(value *ui.Signal[string], placeholder string, maxWidth float32, pal visualPalette, onCommit func(string)) ui.Element {
	focused := ui.NewSignal(false)
	wrap := ui.Row().Style(
		s.Width(s.Fill), s.MaxWidth(maxWidth), s.Height(38), s.Padding(0, 14),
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
		inp := ui.TextInputBase(value).Placeholder(placeholder)
		if onCommit != nil {
			inp.OnSubmit(func() { onCommit(value.Peek()) })
		}
		el := inp.Style(
			s.Grow(1), s.Height(s.Fill), s.Padding(0), s.BorderWidth(0),
			s.Background(s.Transparent), s.TextColor(pal.OnSurface),
			s.Font("Google Sans Flex"), s.FontSize(13.5),
			s.Focused(s.BorderWidth(0)),
		)
		el.OnFocus(func(in bool) {
			focused.Set(in)
			if !in && onCommit != nil {
				onCommit(value.Peek())
			}
		})
	})
	return wrap
}

// m3ButtonGroup renders Project Carminium's exact .md-segbar outlined connected pill bar
// (height 40px, 1px Outline outer border & 1px dividers, SecondaryContainer selected, no checkmark).
func m3ButtonGroup(current func() string, options []selectOption, pal visualPalette, onSelect func(string)) ui.Element {
	return ui.Row().Style(
		s.Height(40), s.Radius(20), s.Overflow(s.Clip), s.Align(s.Center), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(pal.Outline), s.Gap(0),
	).Children(func() {
		n := len(options)
		for i, opt := range options {
			i, opt := i, opt
			if i > 0 {
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(pal.Outline))
			}
			var rad s.Attr
			if n == 1 {
				rad = s.Radius(20)
			} else if i == 0 {
				rad = s.Radius(20, 0, 0, 20)
			} else if i == n-1 {
				rad = s.Radius(0, 20, 20, 0)
			} else {
				rad = s.Radius(0)
			}
			btn := ui.ButtonBase().Label(opt.Label).OnClick(func() {
				if onSelect != nil {
					onSelect(opt.Value)
				}
			}).Style(s.Dynamic(func() s.Attr {
				selected := current() == opt.Value
				bg := s.Transparent
				fg := pal.OnSurface
				if selected {
					bg = pal.SecondaryContainer
					fg = pal.OnSecondaryContainer
				}
				return s.Of(
					s.Grow(1), s.Height(s.Fill), s.Padding(0, 14), rad, s.Cursor(s.CursorPointer),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(bg), s.TextColor(fg),
					s.Hover(s.Background(pal.Hover)),
					ui.Animate(trControlFast),
				)
			}))
			btn.Children(func() {
				ui.Text(opt.Label).Style(s.Font("Google Sans Flex"), s.FontSize(14), s.FontWeight(s.Medium), s.NoWrap(true))
			})
		}
	})
}

func m3Card(children func(), level surfaceLevel) ui.Element {
	bg := s.Palette.Surface
	shadow := m3CardShadow
	radius := shapeLarge
	switch level {
	case surfaceLow:
		bg = s.Palette.Background
		shadow = s.BoxShadow{}
	case surfaceHigh:
		bg = s.Palette.SurfaceHover
		shadow = m3RaisedShadow
		radius = shapeHero
	}
	return ui.Column().Style(
		s.Width(s.Fill), s.Padding(16), s.Gap(8), s.Radius(radius),
		s.Background(bg), s.Shadow(shadow), ui.Animate(trThemeSurface),
	).Children(children)
}

func m3SearchField(value *ui.Signal[string], placeholder string) ui.Element {
	return m3SearchFieldPal(value, placeholder, adaptivePalette, nil)
}

// m3SearchFieldPal matches Project-Carminium .search-bar:
// height 48px, padding 0 20px, gap 10px, translucent glass SurfaceContainer (no focus border),
// plus trailing clear button when non-empty.
func m3SearchFieldPal(value *ui.Signal[string], placeholder string, pal visualPalette, onSubmit func()) ui.Element {
	return m3SearchFieldHeight(value, placeholder, searchFieldHeight, pal, onSubmit)
}

func m3SearchFieldHeight(value *ui.Signal[string], placeholder string, h float32, pal visualPalette, onSubmit func()) ui.Element {
	field := ui.Row().Style(
		s.Width(s.Fill), s.Height(h), s.Padding(0, 20), s.Gap(10),
		s.Align(s.Center), s.Radius(h/2), s.Background(pal.SurfaceContainer.Alpha(0.55)),
		s.Hover(s.Background(pal.SurfaceContainer.Alpha(0.72))),
		s.FocusWithin(s.Background(pal.SurfaceContainerLowest.Alpha(0.82))),
		ui.Animate(trControlFast),
	)
	field.Children(func() {
		ui.Icon(iconSearch).Style(s.Width(20), s.Height(20), s.TextColor(pal.OnSurfaceVariant))
		input := ui.TextInputBase(value).Placeholder(placeholder)
		input.Style(
			s.Grow(1), s.Height(s.Fill), s.Padding(0), s.BorderWidth(0),
			s.Background(s.Transparent), s.TextColor(pal.OnSurface),
			s.Font("Google Sans Flex"), s.FontSize(14),
			s.Focused(s.BorderWidth(0)),
		)
		if onSubmit != nil {
			input.OnSubmit(onSubmit)
		}
		ui.Show(func() bool { return value.Get() != "" }, func() {
			m3IconButtonStyled(iconClose, 16, 28, "清空搜索", s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
				value.Set("")
			})
		})
	})
	return field
}

func m3ListRow(title, subtitle string, leading func(), trailing func()) ui.Element {
	row := ui.Row().Style(
		s.Width(s.Fill), s.Height(62), s.Padding(0, 16), s.Gap(12),
		s.Align(s.Center), s.Radius(shapeMedium),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		m3IconButtonTransition,
	)
	row.Children(func() {
		if leading != nil {
			ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(leading)
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			}
		})
		if trailing != nil {
			trailing()
		}
	})
	return row
}

func m3EmptyState(icon *ui.SVG, title, body string, action func()) ui.Element {
	return m3StateCard(icon, title, body, "前往设置", action, false)
}

func m3ErrorState(icon *ui.SVG, title, body string, action func()) ui.Element {
	return m3StateCard(icon, title, body, "重试", action, true)
}

func m3StateCard(icon *ui.SVG, title, body, actionLabel string, action func(), isError bool) ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill), s.Padding(40, 28), s.Gap(12), s.Align(s.Center),
		s.Justify(s.Center), s.Radius(shapeHero), s.Background(s.Palette.Surface.Alpha(0.45)),
		ui.Animate(trPageRoute),
		s.Enter(s.Scale(0.96), s.Opacity(0)),
	).Children(func() {
		if icon != nil {
			tone := s.Palette.Accent
			if isError {
				tone = s.Palette.Danger
			}
			ui.Row().Style(s.Size(64), s.Radius(32), s.Background(tone.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icon).Style(s.Width(32), s.Height(32), s.TextColor(tone))
			})
		}
		ui.Text(title).Style(s.Font("Google Sans Flex"), s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		if body != "" {
			ui.Text(body).Style(s.FontSize(13.5), s.TextColor(s.Palette.TextMuted))
		}
		if action != nil {
			lbl := actionLabel
			if lbl == "" {
				lbl = "添加目录"
			}
			m3PillButton(lbl, iconFolder, buttonTonal, action)
		}
	})
}
