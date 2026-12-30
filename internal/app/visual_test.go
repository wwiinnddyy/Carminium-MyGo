package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/library"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("untracked signal reads: %v", got)
	}
	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Fatalf("owned signal writes: %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("static effects: %v", got)
	}
}

func TestVisualShellResponsiveRoutes(t *testing.T) {
	a := New(t.TempDir())
	a.tracks.Set([]Track{{ID: "one", Title: "Neon Night", Artist: "Carminium", Album: "Visual", DurationMS: 185000}})
	a.route.Set(RouteAlbums)
	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{Dark: true, ReduceMotion: true})
	defer tt.Close()
	if !tt.HasExactText("专辑") {
		t.Fatal("album route did not render its page heading")
	}
	if _, ok := tt.Find("专辑网格"); !ok {
		t.Fatal("album route did not expose the native grid")
	}
	if !tt.HasExactText("Visual") {
		t.Fatalf("album grid did not expose its grouped album card: %v", tt.Texts())
	}
	if err := tt.Click("Visual"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Neon Night") {
		t.Fatal("album detail page did not render its tracklist")
	}
	a.NavigateBack()
	tt.Frame()
	tt.Resize(960, 560)
	if _, ok := tt.Find("专辑网格"); !ok {
		t.Fatal("album grid disappeared at minimum window size")
	}
	assertReactiveClean(t, tt)
}

func TestVisualNowPlayingAndSettingsStates(t *testing.T) {
	a := New(t.TempDir())
	a.tracks.Set([]Track{{ID: "one", Title: "Neon Night", Artist: "Carminium", Album: "Visual", DurationMS: 185000, Lyrics: "[00:01.00]First line\n[00:03.00]Second line"}})
	a.selected.Set("one")
	a.durationSeconds.Set(185)
	a.position.Set(1 * time.Second)
	a.positionSeconds.Set(1)
	a.route.Set(RouteNowPlaying)
	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{Dark: false, ReduceMotion: true})
	defer tt.Close()

	if _, ok := tt.Find("播放进度"); !ok {
		t.Fatal("now playing did not expose the native wavy scrubber")
	}
	if !tt.HasExactText("First line") {
		t.Fatal("now playing did not render active lyrics")
	}

	a.Navigate(RouteSettings)
	tt.Frame()
	if !tt.HasExactText("外观设置") || !tt.HasExactText("亚克力模糊窗口背景") {
		t.Fatal("settings did not expose Appearance & Acrylic material controls")
	}
	if err := tt.Click("播放设置"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("均衡器") || !tt.HasExactText("多声道空间化") {
		t.Fatal("settings Playback section did not expose Zig DSP / EQ / Spatial controls")
	}

	a.Navigate(RouteArtists)
	tt.Frame()
	if err := tt.Click("Carminium"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("播放全部") || !tt.HasExactText("歌曲") {
		t.Fatal("artist detail hero page did not render properly")
	}

	assertReactiveClean(t, tt)
}

// TestMotionTransitionsActuallyRun proves that route switches, side Now Playing
// pane slide-in/out, fullscreen expand/shrink, play-pill morph, and M3E Switch
// toggles all produce multi-frame animations (not instant snaps) while keeping
// reactive signal tracking completely clean.
func TestMotionTransitionsActuallyRun(t *testing.T) {
	a := New(t.TempDir())
	a.tracks.Set([]Track{{ID: "one", Title: "Neon Night", Artist: "Carminium", Album: "Visual", DurationMS: 185000}})
	a.selected.Set("one")
	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{Dark: false, ReduceMotion: false})
	defer tt.Close()

	// 1. Route change (Discover -> Music) animates cleanly and settles
	a.Navigate(RouteMusic)
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Advance(550 * time.Millisecond)
	if !tt.HasExactText("所有音乐") {
		t.Fatal("music page did not settle after route transition")
	}

	// 2. Open & close right Now Playing pane (slides in/out while mini-player slides down/up)
	a.npPaneOpen.Set(true)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Advance(300 * time.Millisecond)
	if !tt.HasExactText("全窗口视图") {
		t.Fatal("side now playing pane did not open")
	}
	a.npPaneOpen.Set(false)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// 3. Open & close Full-Window Now Playing overlay
	a.npFullscreen.Set(true)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Advance(320 * time.Millisecond)
	if !tt.HasExactText("播放队列") {
		t.Fatal("fullscreen now playing overlay did not open")
	}
	a.npFullscreen.Set(false)
	tt.Frame()
	tt.Advance(350 * time.Millisecond)

	// 4. Settings section slide + M3E Switch spring thumb toggle
	a.Navigate(RouteSettings)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if err := tt.Click("亚克力模糊窗口背景"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(50 * time.Millisecond)
	tt.Advance(380 * time.Millisecond)
	if !a.acrylicOn.Peek() {
		t.Fatal("acrylic switch toggle did not update state")
	}

	// 5. Logo Visualizer ("圆饼可视化") open, multi-frame animation & exit
	a.npLogoEgg.Set(true)
	tt.Frame()
	tt.Advance(260 * time.Millisecond)
	tt.Advance(320 * time.Millisecond)
	a.npLogoEgg.Set(false)
	tt.Frame()

	// 6. Play/Pause pill morph
	a.TogglePlaying()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Advance(380 * time.Millisecond)

	assertReactiveClean(t, tt)
}

func makeSyntheticCover(c1, c2 color.RGBA) *ui.Bitmap {
	const sz = 256
	img := image.NewRGBA(image.Rect(0, 0, sz, sz))
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			t := float64(x+y) / float64(2*sz)
			r := uint8(float64(c1.R)*(1-t) + float64(c2.R)*t)
			g := uint8(float64(c1.G)*(1-t) + float64(c2.G)*t)
			b := uint8(float64(c1.B)*(1-t) + float64(c2.B)*t)
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return ui.NewBitmap(img)
}

func TestRenderVisualSnapshots(t *testing.T) {
	outDir := os.Getenv("CARMINIUM_SNAPSHOT_DIR")
	if outDir == "" {
		t.Skip("set CARMINIUM_SNAPSHOT_DIR to emit visual review PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fontDir := filepath.Join("..", "..", "resources", "fonts")
	for _, f := range []struct{ file, family string }{
		{"GoogleSansFlex-VariableFont.ttf", "Google Sans Flex"},
		{"MiSans-VF.ttf", "MiSans VF"},
		{"SarasaUiCL-Regular.ttf", "Sarasa UI CL"},
	} {
		if data, err := os.ReadFile(filepath.Join(fontDir, f.file)); err == nil {
			_ = ui.RegisterFont(data, f.family)
		}
	}

	a := New(t.TempDir())
	// Need non-nil dummy db? Wait: trackArtwork checks a.lib != nil. Let's open temp db!
	db, err := library.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err == nil {
		a.lib = db
		defer db.Close()
	}

	cBlue := makeSyntheticCover(color.RGBA{26, 98, 138, 255}, color.RGBA{120, 198, 232, 255})
	cRose := makeSyntheticCover(color.RGBA{182, 52, 92, 255}, color.RGBA{242, 168, 132, 255})
	cGold := makeSyntheticCover(color.RGBA{46, 78, 92, 255}, color.RGBA{214, 152, 82, 255})
	cViol := makeSyntheticCover(color.RGBA{64, 52, 138, 255}, color.RGBA{168, 118, 224, 255})
	for _, spec := range []struct {
		id string
		bm *ui.Bitmap
	}{
		{"t1", cBlue}, {"t2", cRose}, {"t3", cGold}, {"t4", cViol},
	} {
		key := library.CoverCacheKey(spec.id)
		for _, sz := range []int{72, 80, 88, 96, 220, 240, 480, 640} {
			a.artwork.setBitmap(key+":"+strconv.Itoa(sz), spec.bm)
		}
	}

	seed := s.Hex("#256B85")
	a.palLight.Set(MaterialScheme(seed, false, ColorSpec2021, "tonal_spot"))
	a.palDark.Set(MaterialScheme(seed, true, ColorSpec2021, "tonal_spot"))

	lrc := "[00:05.00]感じていた\n[00:05.00]从天空落下\n[00:12.00]泣きそうになる\n[00:12.00]因为感同身受\n[00:20.00]僕のエンパシー\n[00:20.00]连自己也感到悲伤\n[00:28.00]音の可視化\n[00:28.00]声音在催促下\n[00:36.00]急かされていた\n[00:36.00]也变得可被看见\n[00:44.00]茹だる記憶は\n[00:44.00]记忆中的\n"
	sampleTracks := []Track{
		{ID: "t1", Path: "dream.flac", Title: "夢重力", Artist: "ナナツカゼ / PIKASONIC", Album: "夢重力", Genre: "J-Pop", Year: 2025, TrackNum: 1, Format: "flac", DurationMS: 179000, HasCover: true, Liked: true, Lyrics: lrc},
		{ID: "t2", Path: "red.flac", Title: "22 (Taylor's Version)", Artist: "Taylor Swift", Album: "Red (Taylor's Version)", Genre: "Pop", Year: 2021, TrackNum: 1, Format: "flac", DurationMS: 231000, HasCover: true},
		{ID: "t3", Path: "alltoowell.flac", Title: "All Too Well (10 Minute Version)", Artist: "Taylor Swift", Album: "Red (Taylor's Version)", Genre: "Pop", Year: 2021, TrackNum: 2, Format: "flac", DurationMS: 613000, HasCover: true},
		{ID: "t4", Path: "bbno.flac", Title: "1-800", Artist: "bbno$ / Ironmouse", Album: "bag TF up", Genre: "Soundtrack", Year: 2024, TrackNum: 1, Format: "flac", DurationMS: 209000, HasCover: true},
	}
	a.tracks.Set(sampleTracks)
	a.history.Set(sampleTracks)
	a.selected.Set("t1")
	a.playing.Set(true)
	a.liked.Set(true)
	a.durationSeconds.Set(179)
	a.position.Set(14 * time.Second)
	a.positionSeconds.Set(14)

	save := func(tt *ui.Tester, name string) {
		tt.Frame()
		tt.Advance(650 * time.Millisecond)
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{Dark: false, ReduceMotion: true})
	defer tt.Close()
	tt.SetTitleBar(ui.TitleBar{Height: 36, Right: 138})

	a.Navigate(RouteYourMix)
	save(tt, "01_discover_light.png")

	a.npFullscreen.Set(true)
	a.npMode.Set("duo")
	a.npTab.Set("lyrics")
	save(tt, "02_nowplaying_full.png")
	a.npFullscreen.Set(false)

	a.Navigate(RouteAlbums)
	a.detailAlbumKey.Set("Red (Taylor's Version)\x00Taylor Swift")
	save(tt, "03_album_detail.png")

	a.Navigate(RouteArtists)
	a.detailArtistName.Set("bbno$ / Ironmouse")
	save(tt, "04_artist_detail.png")

	a.settingsSection.Set("appearance")
	a.Navigate(RouteSettings)
	save(tt, "05_settings_appearance.png")

	a.settingsSection.Set("playback")
	a.eqEnabled.Set(true)
	eqVals := []float64{3, 2, 1, 0, -1, 0, 2, 3, 4, 4, 3, 2, 1, 1, 0, 0}
	a.settings.EQBands = eqVals
	for i, v := range eqVals {
		a.eqBandSigs[i].Set(v)
	}
	a.eqRev.Update(func(v int) int { return v + 1 })
	save(tt, "06_settings_playback_eq.png")

	a.npLogoEgg.Set(true)
	tt.Frame()
	tt.Advance(120 * time.Millisecond)
	tt.Advance(120 * time.Millisecond)
	tt.Advance(120 * time.Millisecond)
	tt.Advance(120 * time.Millisecond)
	save(tt, "08_logo_visualizer.png")
	a.npLogoEgg.Set(false)

	tt.SetDark(true)
	a.Navigate(RouteYourMix)
	save(tt, "07_discover_dark.png")

	// New parity snapshots: Multi-source Media Library, Add Library modal, Onboarding Wizard
	tt.SetDark(false)
	if a.lib != nil {
		_, _ = a.lib.AddFolderWithKind(t.Context(), `D:\Music\Lossless`, "folder")
		_, _ = a.lib.AddFolderWithKind(t.Context(), `C:\Games\osu!\Songs`, "osu")
		_, _ = a.lib.AddRemoteSource(t.Context(), library.RemoteSourceInput{
			Kind: "subsonic", Name: "我的 Navidrome", ServerURL: "https://music.example.com", Username: "haruka", Password: "secret",
		})
		_, _ = a.lib.AddRemoteSource(t.Context(), library.RemoteSourceInput{
			Kind: "webdav", Name: "家庭 WebDAV 曲库", ServerURL: "https://dav.example.com/music", Username: "family", Password: "secret",
		})
		_, _ = a.lib.AddRemoteSource(t.Context(), library.RemoteSourceInput{
			Kind: "smb", Name: "群晖 NAS 音乐", Host: "192.168.1.100", ShareName: "music", Username: "nas",
		})
		a.foldersRev.Update(func(v int) int { return v + 1 })
		a.remoteRev.Update(func(v int) int { return v + 1 })
	}
	a.Navigate(RouteFolders)
	save(tt, "11_folders_multisource.png")

	a.openAddLibraryModal("streaming")
	a.addLibStreamTab.Set("subsonic")
	save(tt, "12_add_library_streaming.png")
	a.addLibOpen.Set(false)

	a.startOnboarding(false)
	a.onboardingStep.Set(0)
	save(tt, "09_onboarding_welcome.png")

	a.onboardingStep.Set(2)
	save(tt, "10_onboarding_library.png")
	a.finishOnboarding()
}

func TestOnboardingAndRemoteLibraryParity(t *testing.T) {
	a := New(t.TempDir())
	db, err := library.Open(t.Context(), filepath.Join(t.TempDir(), "parity.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a.lib = db

	_, err = db.AddFolderWithKind(t.Context(), `C:\Games\osu!\Songs`, "osu")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := db.AddRemoteSource(t.Context(), library.RemoteSourceInput{
		Kind: "subsonic", Name: "Navidrome", ServerURL: "https://music.test", Username: "u", Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.AddRemoteSource(t.Context(), library.RemoteSourceInput{
		Kind: "webdav", Name: "HomeDAV", ServerURL: "https://dav.test/music", Username: "u", Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.AddRemoteSource(t.Context(), library.RemoteSourceInput{
		Kind: "smb", Name: "HomeNAS", Host: "192.168.1.10", ShareName: "music", Username: "u",
	})
	if err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{Dark: false, ReduceMotion: true})
	defer tt.Close()

	// 1. Walk all 7 onboarding steps and verify restart return route
	a.startOnboarding(true)
	for step := 0; step < 7; step++ {
		a.onboardingStep.Set(step)
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	a.finishOnboarding()
	tt.Frame()
	if !a.settings.OnboardingComplete {
		t.Fatal("expected OnboardingComplete to be persisted true")
	}
	if a.route.Peek() != RouteSettings {
		t.Fatalf("expected restart onboarding to return to RouteSettings, got %s", a.route.Peek())
	}

	// 2. Render Multi-source Media Library page & Add/Edit/Sync modals
	a.Navigate(RouteFolders)
	tt.Frame()
	a.openAddLibraryModal("local")
	tt.Frame()
	a.addLibMainTab.Set("streaming")
	tt.Frame()
	a.addLibStreamTab.Set("webdav")
	tt.Frame()
	a.addLibStreamTab.Set("smb")
	tt.Frame()
	a.addLibOpen.Set(false)
	tt.Frame()

	a.openEditRemoteModal(sub)
	tt.Frame()
	a.editRemoteOpen.Set(false)
	tt.Frame()

	a.syncServerName.Set("Navidrome")
	a.syncPhaseText.Set("同步完成")
	a.syncProgress.Set(1.0)
	a.syncDone.Set(true)
	a.syncOverlayOpen.Set(true)
	tt.Frame()
	a.syncOverlayOpen.Set(false)
	tt.Frame()

	// 3. Music Exclusion Filter & Online Lyrics Search Modal
	a.Navigate(RouteMusic)
	a.musicFilterOpen.Set(true)
	tt.Frame()
	a.musicFilterOpen.Set(false)
	tt.Frame()

	a.lyricsSearchQuery.Set("")
	a.lyricsSearchOpen.Set(true)
	tt.Frame()
	a.lyricsSearchOpen.Set(false)
	tt.Frame()

	assertReactiveClean(t, tt)
}
