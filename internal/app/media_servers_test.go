package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"carminium-mygo/internal/library"
	"carminium-mygo/internal/player"
)

func TestMediaServerSilentSyncAndPlayback(t *testing.T) {
	var albumFailed atomic.Bool
	var covers atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Users/AuthenticateByName" {
			fmt.Fprint(w, `{"AccessToken":"session","User":{"Id":"u"}}`)
			return
		}
		if r.Header.Get("X-Emby-Token") != "session" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/System/Info":
			fmt.Fprint(w, `{"Version":"4.8"}`)
		case "/Items":
			switch r.URL.Query().Get("IncludeItemTypes") {
			case "MusicAlbum":
				fmt.Fprint(w, `{"Items":[{"Id":"album","Name":"Release"}]}`)
			case "Audio":
				if albumFailed.Load() {
					w.WriteHeader(503)
					return
				}
				fmt.Fprint(w, `{"Items":[{"Id":"one","Name":"Title","AlbumId":"album","AlbumArtist":"Group","ParentIndexNumber":2,"RunTimeTicks":10000000}]}`)
			case "Playlist":
				fmt.Fprint(w, `{"Items":[{"Id":"p","Name":"Playlist"}]}`)
			}
		case "/Playlists/p/Items":
			fmt.Fprint(w, `{"Items":[{"Id":"two","Name":"Single","Type":"Audio","AlbumId":"album"},{"Id":"one","Type":"Audio"}]}`)
		case "/Items/album/Images/Primary":
			covers.Add(1)
			fmt.Fprint(w, "fixture-cover")
		case "/Audio/one/stream":
			if r.Method != "HEAD" {
				t.Error("expected only stream metadata")
			}
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ctx := t.Context()
	app := New(t.TempDir())
	db, err := library.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app.lib = db
	db.SetCoverFetcher(app.fetchRemoteCover)
	in := library.RemoteSourceInput{Kind: "subsonic", ProtocolMode: "emby", Name: "Test", ServerURL: srv.URL, Username: "test", Password: "pw"}
	if detail, _, err := testRemoteConnection(ctx, in); err != nil || !strings.Contains(detail, "Emby 4.8") {
		t.Fatalf("connection: %s %v", detail, err)
	}
	src, err := db.AddRemoteSource(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.syncRemoteSourceSilent(ctx, src); err != nil {
		t.Fatal(err)
	}
	app.refreshPlaylists()
	if err := app.refreshTracks(ctx); err != nil {
		t.Fatal(err)
	}
	lists := app.sidebarPlaylists.Peek()
	if len(lists) != 1 || lists[0].TrackCount != 2 || lists[0].ProtocolMode != "emby" {
		t.Fatalf("sidebar playlists: %+v", lists)
	}
	tracks, err := db.GetPlaylistTracks(ctx, lists[0].ID)
	if err != nil || len(tracks) != 2 || tracks[0].SubsonicID != "two" || tracks[1].AlbumArtist != "Group" || appTrack(tracks[1].Track).DiscNum != 2 {
		t.Fatalf("remote playlist: %+v %v", tracks, err)
	}
	one := appTrack(tracks[1].Track)
	if !belongsToPlaylist(one, lists[0]) || belongsToPlaylist(Track{Source: "subsonic", ServerID: "99", SubsonicID: "one"}, lists[0]) {
		t.Fatal("remote playlist server ownership mismatch")
	}
	if _, err = db.ReadCover(ctx, one.ID, nil, app.coverCacheDir()); err != nil || covers.Load() != 1 {
		t.Fatalf("cover cache: %v, requests=%d", err, covers.Load())
	}
	app.settings.StreamCacheEnabled = false
	u, _, err := app.resolvePlaybackSource(ctx, player.Track{ID: one.ID, Path: one.Path, Source: one.Source})
	if err != nil || u != srv.URL+"/Audio/one/stream?static=true&api_key=session" {
		t.Fatalf("playback: %s %v", u, err)
	}
	albumFailed.Store(true)
	if err := app.syncRemoteSourceSilent(ctx, src); err == nil {
		t.Fatal("partial scan succeeded")
	}
	if n, e := db.CountRemoteTracks(ctx, "subsonic", src.ID); e != nil || n != 2 {
		t.Fatalf("partial scan lost tracks: %d %v", n, e)
	}
}

func TestLyricResultsMergeAndAlbumCredits(t *testing.T) {
	a := New(t.TempDir())
	all := []Track{{ID: "a", Title: "Other", Artist: "New", Album: "X", AlbumArtist: "Band", DiscNum: 2}, {ID: "b", Title: "Alpha", Artist: "B", Album: "X", AlbumArtist: "Band", DiscNum: 1}, {ID: "c", Title: "Song", Artist: "C", Album: "Y"}}
	links := []library.ArtistLink{{Name: "Group", Members: []string{"Alpha", "New"}}}
	matches := map[string]library.LyricMatch{"b": {Line: "Alpha"}, "c": {Line: "Alpha"}}
	got := a.searchSongs(all, newNameQuery("alpha"), links, matches)
	if len(got) != 3 || got[0].ID != "b" || got[1].ID != "a" || got[2].ID != "c" {
		t.Fatalf("prefix/linked/lyrics order: %+v", got)
	}
	albums := groupAlbumsSmart(all, true, ";")
	if len(albums) != 2 || albums[0].artist != "Band" || len(albums[0].tracks) != 2 || albums[0].tracks[0].ID != "b" {
		t.Fatalf("album artist or disc ordering: %+v", albums)
	}
}
