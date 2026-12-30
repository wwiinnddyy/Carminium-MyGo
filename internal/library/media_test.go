package library

import (
	"context"
	"testing"
)

func TestMediaServerSnapshotIsolation(t *testing.T) {
	db := openTestDB(t)
	ctx := t.Context()
	in := RemoteSourceInput{Kind: "subsonic", Name: "Library", ServerURL: "https://example.invalid", Username: "me", Password: "pw", ProtocolMode: "Jellyfin"}
	s, err := db.AddRemoteSource(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	in.ID = s.ID
	in.Password = ""
	in.ProtocolMode = "emby"
	if err := db.UpdateRemoteSource(ctx, in); err != nil {
		t.Fatal(err)
	}
	sec, err := db.GetRemoteSourceSecret(ctx, s.Kind, s.ID)
	if err != nil || sec.Password != "pw" || sec.ProtocolMode != "emby" {
		t.Fatalf("mode or stored password lost: %v", err)
	}
	tracks := []Track{{ID: "a", Path: "subsonic://1/a", CoverID: "cover", HasCover: true}, {ID: "b", Path: "subsonic://1/b", CoverID: "cover", HasCover: true}}
	pl := []RemotePlaylist{{ID: "p", Name: "Mix", TrackIDs: []string{"b", "a"}}}
	if _, _, err = db.SyncMediaSnapshot(ctx, sec, tracks, pl); err != nil {
		t.Fatal(err)
	}
	calls := 0
	db.SetCoverFetcher(func(context.Context, string, string, string, string) ([]byte, error) {
		calls++
		return []byte("cover"), nil
	})
	cache := NewArtworkCache(512)
	for _, tr := range tracks {
		if b, e := db.ReadCover(ctx, tr.ID, cache, ""); e != nil || string(b) != "cover" {
			t.Fatalf("cover: %s %v", b, e)
		}
	}
	if calls != 1 {
		t.Fatalf("album artwork fetched %d times", calls)
	}
	if _, _, err = db.SyncMediaSnapshot(ctx, sec, tracks[:1], nil); err != nil {
		t.Fatal(err)
	}
	rows, err := db.ListPlaylists(ctx)
	if err != nil || len(rows) != 1 || rows[0].ProtocolMode != "emby" || rows[0].ServerName != "Library" {
		t.Fatalf("remote playlist lost: %v %v", rows, err)
	}
	items, err := db.GetPlaylistTracks(ctx, rows[0].ID)
	if err != nil || len(items) != 2 || items[0].ID != "b" || items[1].ID != "a" {
		t.Fatalf("playlist order: %v %v", items, err)
	}
	if _, removed, e := db.SyncMediaSnapshot(ctx, sec, tracks[:1], []RemotePlaylist{}); e != nil || removed != 1 {
		t.Fatalf("stale removal: %d %v", removed, e)
	}
	if rows, e := db.ListPlaylists(ctx); e != nil || len(rows) != 0 {
		t.Fatalf("stale playlists: %v %v", rows, e)
	}
	if e := db.RemoveRemoteSource(ctx, s.Kind, s.ID); e != nil {
		t.Fatal(e)
	}
	if _, _, e := db.SyncMediaSnapshot(ctx, sec, tracks, pl); e == nil {
		t.Fatal("in-flight scan recreated a removed server")
	}
	if n, e := db.CountRemoteTracks(ctx, s.Kind, s.ID); e != nil || n != 0 {
		t.Fatalf("orphaned tracks: %d %v", n, e)
	}
}

func TestLyricsLiteralAndTranslatedMatches(t *testing.T) {
	db := openTestDB(t)
	ctx := t.Context()
	for id, lrc := range map[string]string{"a": "[00:01.50]Original\n[00:01.50]100%_翻译", "b": "plain 100xx\nПрИвЕт"} {
		if _, err := db.Exec(ctx, `INSERT INTO tracks(id,path,lyrics,added_at) VALUES(?,?,?,0)`, id, id, lrc); err != nil {
			t.Fatal(err)
		}
	}
	matches, err := db.SearchTracksByLyric(ctx, " %_ ")
	if err != nil || len(matches) != 1 || matches["a"].Source != "translation" || matches["a"].Line != "Original" {
		t.Fatalf("literal translation: %+v %v", matches, err)
	}
	matches, err = db.SearchTracksByLyric(ctx, "привет")
	if err != nil || matches["b"].Line != "ПрИвЕт" {
		t.Fatalf("case folding: %v %v", matches, err)
	}
	matches, err = db.SearchTracksByLyric(ctx, "00:01")
	if err != nil || len(matches) != 0 {
		t.Fatalf("matched a timestamp: %v %v", matches, err)
	}
}

func TestLinkedAlbumArtistMetadata(t *testing.T) {
	db := openTestDB(t)
	ctx := t.Context()
	if err := db.SaveArtistLink(ctx, "Band", []string{"Old", "New"}); err != nil {
		t.Fatal(err)
	}
	for id, credit := range []string{"Old", "New", "New / Guest"} {
		if _, err := db.Exec(ctx, `INSERT INTO tracks(id,path,artist,album,album_artist,year,has_cover,added_at) VALUES(?,?,?,'Record',?,2024,?,0)`, id, id, "Old / New", credit, id%2); err != nil {
			t.Fatal(err)
		}
	}
	a, e := db.GetAlbums(ctx)
	if e != nil || len(a) != 1 || a[0].AlbumArtist != "Band" || a[0].ExtraArtistCount != 1 || a[0].TrackCount != 3 || a[0].Year != 2024 {
		t.Fatalf("album grouping: %+v %v", a, e)
	}
	artists, e := db.GetArtists(ctx)
	if e != nil || len(artists) != 1 || artists[0].TrackCount != 3 || artists[0].AlbumCount != 1 || artists[0].CoverTrackID != "1" || len(artists[0].MemberNames) != 2 {
		t.Fatalf("linked artist duplicate: %+v %v", artists, e)
	}
}
