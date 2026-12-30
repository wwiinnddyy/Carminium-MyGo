package app

import (
	"bytes"
	"container/list"
	"context"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strconv"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"

	"carminium-mygo/internal/library"
)

const (
	artworkFallbackHex  = "#0061A4"
	artworkMaxBitmaps   = 192
	artworkBitmapBudget = 24 << 20
	artworkIdleBudget   = 4 << 20
	artworkMaxSeeds     = 512
	artworkMissingTTL   = 24 * time.Hour
)

type artworkBitmapEntry struct {
	key   string
	bm    *ui.Bitmap
	bytes int64
}

type artworkState struct {
	mu          sync.Mutex
	cache       *library.ArtworkCache
	bitmaps     map[string]*list.Element
	bitmapOrder *list.List
	bitmapBytes int64
	missing     map[string]time.Time
	seeds       map[string]s.Color
}

func newArtworkState(maxBytes int64) *artworkState {
	return &artworkState{
		cache:       library.NewArtworkCache(maxBytes),
		bitmaps:     make(map[string]*list.Element),
		bitmapOrder: list.New(),
		missing:     make(map[string]time.Time),
		seeds:       make(map[string]s.Color),
	}
}

func (state *artworkState) clear() {
	if state == nil {
		return
	}
	state.mu.Lock()
	state.bitmaps = make(map[string]*list.Element)
	state.bitmapOrder.Init()
	state.bitmapBytes = 0
	state.missing = make(map[string]time.Time)
	state.seeds = make(map[string]s.Color)
	state.mu.Unlock()
	if state.cache != nil {
		state.cache.Clear()
	}
}

func loadArtwork(ctx context.Context, db *library.DB, trackID string, state *artworkState, dir string, maxSide int) (*ui.Bitmap, error) {
	if state == nil {
		state = newArtworkState(0)
	}
	key := library.CoverCacheKey(trackID)
	if maxSide <= 0 {
		maxSide = 256
	}
	bitmapKey := key + ":" + strconv.Itoa(maxSide)

	if bm, ok := state.bitmap(bitmapKey); ok {
		return bm, nil
	}
	if db == nil || trackID == "" {
		state.rememberMissing(bitmapKey)
		return nil, nil
	}

	data, err := db.ReadCover(ctx, trackID, state.cache, dir)
	if err != nil || len(data) == 0 {
		state.rememberMissing(bitmapKey)
		return nil, nil
	}
	bitmap, err := ui.DecodeBitmapScaled(data, maxSide)
	if err != nil {
		state.rememberMissing(bitmapKey)
		return nil, nil
	}
	state.setBitmap(bitmapKey, bitmap)
	return bitmap, nil
}

func (state *artworkState) rememberMissing(key string) {
	state.mu.Lock()
	if len(state.missing) > 4096 {
		state.missing = make(map[string]time.Time)
	}
	state.missing[key] = time.Now().Add(artworkMissingTTL)
	state.mu.Unlock()
}

func (state *artworkState) bitmap(key string) (*ui.Bitmap, bool) {
	state.mu.Lock()
	defer state.mu.Unlock()
	if el := state.bitmaps[key]; el != nil {
		state.bitmapOrder.MoveToFront(el)
		return el.Value.(artworkBitmapEntry).bm, true
	}
	if exp, ok := state.missing[key]; ok {
		if time.Now().Before(exp) {
			return nil, true
		}
		delete(state.missing, key)
	}
	return nil, false
}

func (state *artworkState) setBitmap(key string, bm *ui.Bitmap) {
	if state == nil || bm == nil {
		return
	}
	w, h := bm.Size()
	size := int64(w) * int64(h) * 4
	state.mu.Lock()
	defer state.mu.Unlock()
	delete(state.missing, key)
	if el := state.bitmaps[key]; el != nil {
		state.removeBitmap(el)
	}
	if size > artworkBitmapBudget {
		return
	}
	state.bitmaps[key] = state.bitmapOrder.PushFront(artworkBitmapEntry{key: key, bm: bm, bytes: size})
	state.bitmapBytes += size
	state.trimLocked(artworkBitmapBudget)
}

func (state *artworkState) removeBitmap(el *list.Element) {
	entry := state.bitmapOrder.Remove(el).(artworkBitmapEntry)
	delete(state.bitmaps, entry.key)
	state.bitmapBytes -= entry.bytes
}

func (state *artworkState) trimLocked(budget int64) {
	for state.bitmapOrder.Len() > artworkMaxBitmaps || state.bitmapBytes > budget {
		state.removeBitmap(state.bitmapOrder.Back())
	}
}

// Visible image nodes own their bitmaps independently. Dropping only cache
// references preserves active transitions, artwork resolution and GPU uploads.
func (state *artworkState) trimIdle() {
	state.mu.Lock()
	state.trimLocked(artworkIdleBudget)
	state.mu.Unlock()
	state.cache.Trim(artworkIdleBudget)
}

func loadFileBitmap(path string, state *artworkState, maxSide int) *ui.Bitmap {
	if path == "" || state == nil {
		return nil
	}
	if maxSide <= 0 {
		maxSide = 256
	}
	bitmapKey := "file:" + path + ":" + strconv.Itoa(maxSide)
	if bm, ok := state.bitmap(bitmapKey); ok {
		return bm
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		state.rememberMissing(bitmapKey)
		return nil
	}
	bm, err := ui.DecodeBitmapScaled(data, maxSide)
	if err != nil {
		state.rememberMissing(bitmapKey)
		return nil
	}
	state.setBitmap(bitmapKey, bm)
	return bm
}

func seedArtwork(data []byte) s.Color {
	fallback := s.Hex(artworkFallbackHex)
	if len(data) == 0 {
		return SeedFromArtwork(nil, fallback)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return SeedFromArtwork(nil, fallback)
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return SeedFromArtwork(nil, fallback)
	}
	const maxSamples = 256
	step := 1
	for ((width+step-1)/step)*((height+step-1)/step) > maxSamples {
		step++
	}
	pixels := make([]color.Color, 0, maxSamples)
	for y := bounds.Min.Y; y < bounds.Max.Y; y += step {
		for x := bounds.Min.X; x < bounds.Max.X; x += step {
			pixels = append(pixels, color.NRGBAModel.Convert(img.At(x, y)))
		}
	}
	return SeedFromArtwork(pixels, fallback)
}

// artworkElement renders a square cover image or crisp Material placeholder
// with sensible proportional rounding (never oversized 48px corners).
func artworkElement(bitmap *ui.Bitmap, size float32) ui.Element {
	radius := min(shapeLarge, max(shapeSmall, size*0.14))
	return artworkElementRounded(bitmap, size, radius, adaptivePalette.SurfaceContainerHigh, adaptivePalette.OnSurfaceVariant)
}

func artworkElementRounded(bitmap *ui.Bitmap, size, radius float32, bg, iconFg s.Color) ui.Element {
	well := ui.Row().Style(
		s.Size(size), s.Radius(radius), s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), s.NoShrink(true),
	)
	well.Children(func() {
		if bitmap == nil {
			ui.Icon(iconMusic).Style(s.Size(max(18, size*0.36)), s.TextColor(iconFg.Alpha(0.65)))
			return
		}
		ui.Image(func() ui.ImageSource { return bitmap }).Fit(ui.Cover).Style(s.Size(size), s.Radius(radius))
	})
	return well
}

// artworkCollage renders Project Carminium's .ym-mosaic-cover with exact 2px seams
// and proper 1, 2 (side-by-side), 3 (left full + right 2 stacked), and 4 (2×2) layouts.
func artworkCollage(bitmaps []*ui.Bitmap, size, radius float32, pal visualPalette) ui.Element {
	if len(bitmaps) == 0 {
		return artworkElementRounded(nil, size, radius, pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
	}
	if len(bitmaps) == 1 {
		return artworkElementRounded(bitmaps[0], size, radius, pal.SurfaceContainerHigh, pal.OnSurfaceVariant)
	}
	const seam = float32(2)
	half := (size - seam) / 2
	tile := func(bm *ui.Bitmap, w, h float32) {
		box := ui.Row().Style(s.Width(w), s.Height(h), s.Background(pal.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip))
		box.Children(func() {
			if bm != nil {
				ui.Image(func() ui.ImageSource { return bm }).Fit(ui.Cover).Style(s.Width(w), s.Height(h))
			} else {
				ui.Icon(iconMusic).Style(s.Size(min(w, h)*0.36), s.TextColor(pal.OnSurfaceVariant.Alpha(0.45)))
			}
		})
	}
	if len(bitmaps) == 2 {
		return ui.Row().Style(s.Size(size), s.Radius(radius), s.Overflow(s.Clip), s.Gap(seam), s.Background(pal.SurfaceContainerLowest), s.NoShrink(true)).Children(func() {
			tile(bitmaps[0], half, size)
			tile(bitmaps[1], half, size)
		})
	}
	if len(bitmaps) == 3 {
		return ui.Row().Style(s.Size(size), s.Radius(radius), s.Overflow(s.Clip), s.Gap(seam), s.Background(pal.SurfaceContainerLowest), s.NoShrink(true)).Children(func() {
			tile(bitmaps[0], half, size)
			ui.Column().Style(s.Width(half), s.Height(size), s.Gap(seam)).Children(func() {
				tile(bitmaps[1], half, half)
				tile(bitmaps[2], half, half)
			})
		})
	}
	return ui.Column().Style(s.Size(size), s.Radius(radius), s.Overflow(s.Clip), s.Gap(seam), s.Background(pal.SurfaceContainerLowest), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(size), s.Height(half), s.Gap(seam)).Children(func() {
			tile(bitmaps[0], half, half)
			tile(bitmaps[1], half, half)
		})
		ui.Row().Style(s.Width(size), s.Height(half), s.Gap(seam)).Children(func() {
			tile(bitmaps[2], half, half)
			tile(bitmaps[3], half, half)
		})
	})
}
