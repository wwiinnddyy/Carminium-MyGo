package app

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/player"
)

func TestNaturalEndClosesNativePlayback(t *testing.T) {
	native := filepath.Join("..", "..", ".mygo", "native", "windows-amd64", "carminium_audio.dll")
	if _, err := os.Stat(native); err != nil {
		t.Skip("native audio not installed")
	}
	t.Setenv("MYGO_NATIVE_CARMINIUM_AUDIO", native)
	dir := t.TempDir()
	path := filepath.Join(dir, "short.wav")
	// A short silent PCM recording exercises the real pipe, ring and device.
	const frames = 12000
	wav := make([]byte, 44+4*frames)
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEfmt ")
	copy(wav[36:], "data")
	le := binary.LittleEndian
	le.PutUint32(wav[4:], uint32(len(wav)-8))
	le.PutUint32(wav[16:], 16)
	le.PutUint16(wav[20:], 1)
	le.PutUint16(wav[22:], 2)
	le.PutUint32(wav[24:], 48000)
	le.PutUint32(wav[28:], 192000)
	le.PutUint16(wav[32:], 4)
	le.PutUint16(wav[34:], 16)
	le.PutUint32(wav[40:], frames*4)
	if err := os.WriteFile(path, wav, 0600); err != nil {
		t.Fatal(err)
	}
	a := New(dir)
	defer a.Close()
	a.backend.Configure(filepath.Join("..", "..", "resources", "windows"))
	a.pushDSPConfig()
	states := make(chan player.PlayerState, 4)
	errs := make(chan error, 4)
	a.pl = player.NewPlayer(a.cast, player.Callbacks{OnState: func(st player.PlayerState) { states <- st }, OnError: func(err error) { errs <- err }})
	next := func(want string) {
		t.Helper()
		select {
		case st := <-states:
			if st.State != want {
				t.Fatalf("expected %s, got %s", want, st.State)
			}
		case err := <-errs:
			t.Fatal(err)
		case <-time.After(4 * time.Second):
			t.Fatalf("timeout waiting for %s", want)
		}
	}
	for round := range 2 {
		if round == 0 {
			a.pl.PlayTracks([]player.Track{{ID: "local", Path: path, DurationMS: 250}})
		} else {
			a.pl.Play()
		}
		next("playing")
		next("stopped")
		if a.backend.output.IsReady() || a.pl.Position() != 0 {
			t.Fatal("device or playback clock still active after natural EOF")
		}
		a.backend.dspMu.Lock()
		retained := a.backend.chain != nil || a.backend.tp != nil || a.backend.vbe != nil
		a.backend.dspMu.Unlock()
		if retained {
			t.Fatal("decoder retained per-stream effects after natural EOF")
		}
	}
}

func TestArtworkMemoryFallsAfterPlayback(t *testing.T) {
	a := New(t.TempDir())
	var before, after runtime.MemStats
	for i := range 16 {
		img := image.NewRGBA(image.Rect(0, 0, 640, 640))
		a.artwork.setBitmap(fmt.Sprint(i), ui.NewBitmap(img))
	}
	if a.artwork.bitmapBytes > artworkBitmapBudget {
		t.Fatal("decoded image byte budget exceeded")
	}
	if _, ok := a.artwork.bitmap("15"); !ok {
		t.Fatal("active cover evicted before older covers")
	}
	runtime.GC()
	runtime.ReadMemStats(&before)
	usage := a.artwork.bitmapBytes
	a.playback.state = "playing"
	a.applyPlaybackState(player.PlayerState{State: "stopped"})
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("decoded LRU %d -> %d bytes, test Go live heap after GC %d -> %d bytes", usage, a.artwork.bitmapBytes, before.HeapAlloc, after.HeapAlloc)
	if a.artwork.bitmapBytes > artworkIdleBudget {
		t.Fatal("idle artwork retained active budget")
	}
	if _, ok := a.artwork.bitmap("15"); !ok {
		t.Fatal("idle trim discarded the most recently used cover")
	}
	if _, ok := a.artwork.bitmap("8"); ok {
		t.Fatal("idle trim retained stale cover")
	}
}

func TestLibraryVirtualRowsAndAnimatedPlayback(t *testing.T) {
	a := New(t.TempDir())
	tracks := make([]Track, 4200)
	for i := range tracks {
		name := fmt.Sprintf("Track %04d", i)
		tracks[i] = Track{ID: name, Title: name, Artist: "Artist", Album: fmt.Sprintf("Collection %03d", i/10), DurationMS: 180000}
	}
	tracks[0].Lyrics = "[00:00.00]First line\n[00:02.00]Second line"
	a.tracks.Set(tracks)
	a.selected.Set(tracks[0].ID)
	a.durationSeconds.Set(180)
	a.Navigate(RouteMusic)
	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{ReduceMotion: false})
	defer tt.Close()
	tt.Advance(time.Second)
	if !tt.HasExactText("Track 0001") || tt.HasExactText("Track 4199") {
		t.Fatal("music rows not virtualized at start")
	}
	tt.Scroll(ui.Point{X: 620, Y: 450}, 0, 500000)
	tt.Advance(time.Second)
	if !tt.HasExactText("Track 4199") {
		t.Fatal("cannot scroll beyond 4096 rows")
	}
	a.Navigate(RouteAlbums)
	tt.Advance(time.Second)
	if !tt.HasExactText("Collection 000") || tt.HasExactText("Collection 419") {
		t.Fatalf("album viewport missing initial rows or mounted final rows: %v", tt.Texts())
	}
	tt.Resize(960, 560)
	tt.Advance(time.Second)
	tt.Scroll(ui.Point{X: 600, Y: 290}, 0, 500000)
	tt.Advance(time.Second)
	if !tt.HasExactText("Collection 419") {
		t.Fatal("album grid lost the last card after resize")
	}
	a.playing.Set(true)
	a.Navigate(RouteNowPlaying)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("fullscreen animation disabled")
	}
	tt.Advance(time.Second)
	if !tt.HasExactText("First line") {
		t.Fatal("missing lyrics after transition")
	}
	a.npLogoEgg.Set(true)
	tt.Advance(200 * time.Millisecond)
	if !a.backend.spectrumEnabled.Load() || !tt.Animating() {
		t.Fatal("active visualizer has no animation or spectrum")
	}
	a.npLogoEgg.Set(false)
	a.playing.Set(false)
	tt.Advance(time.Second)
	if a.backend.spectrumEnabled.Load() {
		t.Fatal("invisible visualizer still requesting FFT")
	}
	assertReactiveClean(t, tt)
}
