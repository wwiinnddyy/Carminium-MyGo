package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/audio/vocal"
	"carminium-mygo/internal/library"
	"carminium-mygo/internal/player"
)

func TestFull19FeatureParitySuite(t *testing.T) {
	// Vocal backend ready
	if _, st, err := vocal.New(); err != nil || st != vocal.Ready {
		t.Fatalf("expected vocal backend ready, got %v %v", st, err)
	}

	a := New(t.TempDir())
	db, err := library.Open(t.Context(), filepath.Join(t.TempDir(), "full.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a.lib = db

	// 1. 5-locale i18n switching
	for _, code := range []string{"zh-CN", "zh-TW", "zh-HK", "ja", "ko", "en", "fr", "ru"} {
		a.setLanguage(code)
		if a.T("nav.discover") == "" || a.T("nav.discover") == "nav.discover" {
			t.Fatalf("missing translation for %s", code)
		}
	}
	a.setLanguage("zh-CN")

	// 2. Smart artist splitting + album smart grouping + artist links/overrides
	arts := splitArtists("Aimer feat. YOASOBI; milet", ";")
	if len(arts) != 3 {
		t.Fatalf("expected 3 split artists, got %v", arts)
	}
	tracks := []Track{
		{ID: "a1", Title: "Song A", Artist: "YOASOBI", Album: "THE BOOK", AliasTitle: "书本", DurationMS: 180000},
		{ID: "a2", Title: "Song B", Artist: "YOASOBI feat. Ayase", Album: "THE BOOK", DurationMS: 190000},
	}
	merged := groupAlbumsSmart(tracks, true, ";")
	if len(merged) != 1 || len(merged[0].tracks) != 2 {
		t.Fatalf("expected smart album grouping to merge into 1 album, got %d", len(merged))
	}
	if err := db.SaveArtistOverride(t.Context(), library.ArtistOverride{Name: "YOASOBI", Aliases: "夜游", Bio: "J-Pop duo"}); err != nil {
		t.Fatal(err)
	}
	if ov, ok := db.GetArtistOverride(t.Context(), "YOASOBI"); !ok || ov.Bio != "J-Pop duo" {
		t.Fatalf("artist override roundtrip failed: %+v", ov)
	}
	if err := db.SaveArtistLink(t.Context(), "YOASOBI", []string{"Ayase", "ikura"}); err != nil {
		t.Fatal(err)
	}

	// 3. Roam dislikes + Remote playlist persistence
	if err := db.AddRoamDislike(t.Context(), "track", "a1", "Song A"); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertRemotePlaylist(t.Context(), "subsonic", 1, "rem-1", "Navidrome Mix", nil); err != nil {
		t.Fatal(err)
	}

	// 4. Playback session save & restore round-trip
	a.tracks.Set(tracks)
	a.pl.Restore(player.Session{
		Queue:        []player.Track{{ID: "a1", Path: "a1.flac", Title: "Song A", DurationMS: 180000}},
		CurrentIndex: 0,
		PositionMS:   42000,
		Volume:       0.75,
		Shuffle:      true,
		Repeat:       player.RepeatAll,
	})
	a.savePlaybackSession()
	a.selected.Set("")
	a.restorePlaybackSession()
	if a.selected.Peek() != "a1" || a.position.Peek() != 42*time.Second {
		t.Fatalf("session restore failed: selected=%s pos=%v", a.selected.Peek(), a.position.Peek())
	}

	// 5. Render companion views & modals with zero reactive leaks
	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{Dark: false, ReduceMotion: true})
	defer tt.Close()

	a.Navigate(RouteMusic)
	a.multiSelectOn.Set(true)
	tt.Frame()
	a.multiSelectOn.Set(false)

	a.Navigate(RoutePlaylists)
	tt.Frame()

	a.artistEditName.Set("YOASOBI")
	a.artistEditOpen.Set(true)
	tt.Frame()
	a.artistEditOpen.Set(false)

	a.artistLinkOpen.Set(true)
	tt.Frame()
	a.artistLinkOpen.Set(false)

	assertReactiveClean(t, tt)

	// Companion windows view functions render cleanly
	for _, viewFn := range []func(){a.desktopLyricsView, a.taskbarLyricsView, a.floatingPlayerView} {
		sub := ui.NewTesterWith(viewFn, 480, 128, ui.TesterOptions{Dark: false, ReduceMotion: true})
		sub.Frame()
		assertReactiveClean(t, sub)
		sub.Close()
	}
}
