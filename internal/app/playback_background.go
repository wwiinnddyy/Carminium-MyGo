package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
)

// npBackdrop is mounted only for the lifetime of a visible pane. The UI owns
// the bitmap; the worker owns the original cover and the expensive static
// filters. Video supersedes every background, including solid.
func (a *App) npBackdrop(full bool) {
	window := ui.Current()
	layer := s.Of(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill))
	ui.Dynamic(func() {
		pal := a.activePalette()
		acrylic, mode := a.acrylicOn.Get(), a.npBgMode.Get()
		if full {
			ui.Box().Style(layer, s.Background(pal.npFullscreenBg(acrylic)))
		} else if mode != "nomand" {
			return
		}
		if a.npLogoEgg.Get() || !a.visuals.visibleSignal().Get() {
			return
		}
		if full && a.videoBg.Get() {
			if video := a.videoFrame.Get(); video != nil {
				ui.Image(func() ui.ImageSource { return video }).Fit(ui.Cover).Style(layer, s.Opacity(0.60))
				return
			}
		}
		if acrylic || mode == "solid" {
			return
		}
		material, nomand := mode == "material", mode == "nomand"
		track := a.currentTrack()
		if !track.HasCover || a.lib == nil || a.artwork == nil {
			return
		}
		effect := ""
		if nomand {
			effect = a.nomandEffect.Get()
		}
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		album := ui.NewSignal[*image.RGBA](nil)
		db, cache, dir := a.lib, a.artwork.cache, a.coverCacheDir()
		go func() {
			raw, err := db.ReadCover(ctx, track.ID, cache, dir)
			if err != nil || ctx.Err() != nil {
				return
			}
			src, _, err := image.Decode(bytes.NewReader(raw))
			if err != nil || ctx.Err() != nil {
				return
			}
			size := 10
			if nomand {
				size = 512
			}
			texture := squareCover(src, size)
			if nomand && ctx.Err() == nil {
				texture = nomandTexture(texture, effect, pal)
			}
			if ctx.Err() == nil {
				a.post(func() {
					if ctx.Err() == nil {
						album.Set(texture)
					}
				})
			}
		}()
		ui.Dynamic(func() {
			src := album.Get()
			if src == nil {
				return
			}
			if nomand {
				bm := ui.NewBitmap(src)
				if effect == "dithering" {
					bm.Pixelated()
				}
				ui.Image(func() ui.ImageSource { return bm }).Fit(ui.Cover).Style(layer, s.Opacity(0.15))
				return
			}
			// The mesh is deliberately small: the native compositor interpolates
			// it across the viewport. Keep a front and a back surface so the
			// renderer never reads pixels while they are being changed.
			front, back := image.NewRGBA(image.Rect(0, 0, 128, 80)), image.NewRGBA(image.Rect(0, 0, 128, 80))
			paintMesh(front, src, 0, 0, material)
			bm := ui.NewBitmap(front)
			if material {
				bm.Pixelated()
			}
			ui.Image(func() ui.ImageSource { return bm }).Fit(ui.Cover).Style(layer, s.Opacity(0.46))
			var phase, pulse float64
			var shapes ui.Element
			if material {
				shapes = ui.Box().Style(layer).Draw(func(p *ui.Painter, r ui.Rect) { paintMaterialShapes(p, r, pal, phase, pulse) })
			}
			ui.Effect(func() {
				if a.reduceMotion.Get() || window.Preferences().ReduceMotion || !a.playing.Get() {
					return
				}
				a.useSpectrum()
				start, base := time.Now(), phase
				var next func()
				var tick func()
				tick = func() {
					phase = base + time.Since(start).Seconds()
					pulse *= 0.74
					if a.backend != nil {
						if _, beat, active := a.backend.SpectrumSnapshot(); active {
							pulse = max(pulse, clamp01(float64(beat)))
						}
					}
					paintMesh(back, src, phase, pulse, material)
					bm.Update(back)
					front, back = back, front
					if material {
						shapes.Repaint()
					}
					next = window.After(time.Second/16, tick)
				}
				next = window.After(time.Second/16, tick)
				ui.OnCleanup(func() { next() })
			})
		})
	})
}

func squareCover(src image.Image, n int) *image.RGBA {
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	x, y := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	dst := image.NewRGBA(image.Rect(0, 0, n, n))
	xdraw.BiLinear.Scale(dst, dst.Rect, src, image.Rect(x, y, x+side, y+side), xdraw.Src, nil)
	return dst
}

// Ordered 8x8 Bayer matrix, generated from the interleaved low bits rather
// than storing a noise texture. Its high bits also supply the material grain.
func bayer8(x, y int) int {
	n := 0
	for range 3 {
		n = n*4 + ((x^y)&1)*2 + (y & 1)
		x, y = x>>1, y>>1
	}
	return n
}

func paintMesh(dst, src *image.RGBA, seconds, beat float64, material bool) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	size := float64(src.Rect.Dx() - 1)
	zoom := 0.70 - 0.08*beat
	// Warp the UV grid with independent control waves, then bilinearly
	// sample the averaged cover. Only the control points need trig.
	var vertical [128]float64
	for x := range w {
		vertical[x] = 0.14 * math.Cos(float64(x)*6/float64(w)+seconds*0.26)
	}
	for y := range h {
		u := 0.5 + 0.14*math.Sin(float64(y)*5/float64(h)-seconds*0.23)
		v := 0.5 + (float64(y)/float64(h)-0.5)*zoom
		for x := range w {
			fx, fy := (u+(float64(x)/float64(w)-0.5)*zoom)*size, (v+vertical[x])*size
			ix, iy := int(fx), int(fy)
			fx, fy = fx-float64(ix), fy-float64(iy)
			i, j := iy*src.Stride+ix*4, y*dst.Stride+x*4
			grain := 0.0
			if material {
				grain = float64(bayer8(x, y)-32) * 0.72
			}
			for k := range 3 {
				p := src.Pix[i+k:]
				a := float64(p[0])*(1-fx) + float64(p[4])*fx
				b := float64(p[src.Stride])*(1-fx) + float64(p[src.Stride+4])*fx
				dst.Pix[j+k] = uint8(clamp(a+(b-a)*fy+grain, 0, 255))
			}
			dst.Pix[j+3] = 255
		}
	}
}

func paintMaterialShapes(p *ui.Painter, r ui.Rect, pal visualPalette, phase, beat float64) {
	slots := [...]struct{ x, y, d float64 }{{14, 20, 46}, {86, 26, 40}, {52, 90, 50}, {10, 68, 24}, {90, 68, 26}, {38, 10, 20}, {68, 86, 22}, {30, 36, 11}, {72, 42, 13}, {22, 88, 10}, {82, 10, 12}, {58, 28, 8}}
	colors := [...]s.Color{pal.Primary, pal.Secondary, pal.Tertiary}
	unit := float64(min(r.W, r.H)) / 100
	for i, slot := range slots {
		t := phase*0.22 + float64(i)*2.4
		cx := r.X + float32(slot.x)*r.W/100 + float32(2*unit*math.Sin(t))
		cy := r.Y + float32(slot.y)*r.H/100 + float32(2*unit*math.Cos(t*1.27))
		radius := unit * slot.d * (0.46 + 0.02*beat + 0.012*math.Sin(2*t))
		lobes := float64(3 + i%6)
		var path ui.Path
		for j := range 96 {
			angle := math.Pi * 2 * float64(j) / 96
			rad := radius * (1 + 0.12*math.Cos(angle*lobes+t*0.5))
			x, y := cx+float32(rad*math.Cos(angle)), cy+float32(rad*math.Sin(angle))
			if j == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		path.Close()
		p.FillPath(&path, colors[i%3].Alpha(0.13+0.01*float32(i)))
	}
}

func nomandTexture(src *image.RGBA, effect string, pal visualPalette) *image.RGBA {
	dst := image.NewRGBA(src.Rect)
	n := src.Rect.Dx()
	mid := float64(n-1) * 0.5
	daylight := int(pal.Background.R)+int(pal.Background.G)+int(pal.Background.B) > 382
	sample := func(x, y int) color.RGBA { return src.RGBAAt(max(0, min(n-1, x)), max(0, min(n-1, y))) }
	luma := func(c color.RGBA) float64 {
		v := (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
		if daylight {
			return 1 - v
		}
		return v
	}
	ink := func(v float64) s.Color { return pal.Background.Mix(pal.Primary, float32(clamp01(v))) }
	var seed uint32 = 1729
	noise := func() float64 {
		seed = seed*1664525 + 1013904223
		return float64(seed>>8)/16777216 - 0.5
	}
	for y := range n {
		fiber := noise()
		for x := range n {
			var c s.Color
			switch effect {
			case "halftone-dots":
				// Stagger alternate rows; size each printed dot by local lightness.
				cy := y/7*7 + 3
				shift := (y / 7 % 2) * 4
				cx := (x+shift)/8*8 + 4 - shift
				r2 := float64((x-cx)*(x-cx) + (y-cy)*(y-cy))
				c = ink(0.5 + (luma(sample(cx, cy))*29-r2)*0.4 + noise()*0.12)
			case "fluted-glass":
				u := float64(x%24)/24 - 0.5
				px := int(mid + (float64(x)-mid)*0.95 + u*17)
				base := sample(px, y)
				edge := sample(px+2, y)
				c = s.RGB(base.R, base.G, base.B).Mix(s.RGB(edge.R, edge.G, edge.B), 0.22)
				c = c.Mix(pal.Secondary, float32(0.25*(0.5-u))).Mix(pal.Primary, float32(0.1*(0.5+u)))
			case "lens-distortion":
				dx, dy := float64(x)-mid, float64(y)-mid
				r2 := (dx*dx + dy*dy) / (2 * mid * mid)
				factor := 0.67 + 0.30*r2
				spread := 0.029 * r2
				lens := func(k float64) color.RGBA { return sample(int(mid+dx*k), int(mid+dy*k)) }
				c = s.RGB(lens(factor+spread).R, lens(factor).G, lens(factor-spread).B)
			case "paper-texture":
				fiber = 0.87*fiber + noise()*0.3
				grain := noise()*0.42 + fiber*0.30
				v := luma(sample(x+int(grain*12), y+int(noise()*4)))
				c = ink(0.5 + (v-0.5)*1.32 + grain)
			default:
				v := luma(sample(x, y))
				level := math.Floor(3*v + (float64(bayer8(x, y))+0.5)/64)
				if level == 3 {
					c = pal.Tertiary
				} else {
					c = ink(level / 2)
				}
			}
			dst.SetRGBA(x, y, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
		}
	}
	return dst
}
