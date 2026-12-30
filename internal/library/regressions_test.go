package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRemovePlaylistTrackAnd23ColumnRoundtrip(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	yr, trNum, dNum := 2025, 3, 2
	dur := int64(210000)
	sz := int64(987654)
	src, err := db.AddRemoteSource(ctx, RemoteSourceInput{Kind: "subsonic", Name: "Navidrome", ServerURL: "https://example.com", Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = db.UpsertRemoteTracks(ctx, "subsonic", src.ID, []Track{
		{
			ID: "sub-1", Path: "subsonic://1/s1", Title: "Song A", Artist: "Artist A", Album: "Album A",
			AlbumArtist: "AA", TrackNumber: &trNum, DiscNumber: &dNum, Year: &yr, DurationMS: &dur,
			FileSize: &sz, HasCover: true, AliasTitle: "别名A", Genre: "Electronic", Source: "subsonic",
			ServerID: "1", SubsonicID: "s1", CoverID: "cov1", Suffix: "flac", WebDAVPath: "/a.flac",
		},
		{ID: "sub-2", Path: "subsonic://1/s2", Title: "Song B", Artist: "Artist A", Album: "Album A", DurationMS: &dur, Source: "subsonic", ServerID: "1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	pl, err := db.CreatePlaylist(ctx, "Mix")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddPlaylistTracks(ctx, pl.ID, []string{"sub-1", "sub-2"}); err != nil {
		t.Fatal(err)
	}
	pts, err := db.GetPlaylistTracks(ctx, pl.ID)
	if err != nil || len(pts) != 2 {
		t.Fatalf("GetPlaylistTracks len=%d err=%v", len(pts), err)
	}
	got := pts[0].Track
	if got.Genre != "Electronic" || got.Source != "subsonic" || got.SubsonicID != "s1" || got.CoverID != "cov1" || got.Suffix != "flac" || got.WebDAVPath != "/a.flac" || got.AliasTitle != "别名A" {
		t.Fatalf("23-column roundtrip lost fields: %+v", got)
	}

	if err := db.RemovePlaylistTrack(ctx, pl.ID, "sub-1"); err != nil {
		t.Fatal(err)
	}
	pts, err = db.GetPlaylistTracks(ctx, pl.ID)
	if err != nil || len(pts) != 1 || pts[0].Track.ID != "sub-2" || pts[0].Position != 0 {
		t.Fatalf("RemovePlaylistTrack did not delete/renumber: %+v err=%v", pts, err)
	}

	// History roundtrip + YearlyReport >200 plays
	year := time.Now().Year()
	ts := float64(time.Date(year, 3, 15, 12, 0, 0, 0, time.Local).Unix())
	for i := 0; i < 205; i++ {
		if _, err := db.Exec(ctx, `INSERT INTO play_history(track_id,played_at) VALUES(?,?)`, "sub-1", ts+float64(i)); err != nil {
			t.Fatal(err)
		}
	}
	hist, err := db.GetHistory(ctx, 10)
	if err != nil || len(hist) != 1 || hist[0].Track.Genre != "Electronic" || hist[0].Track.SubsonicID != "s1" {
		t.Fatalf("GetHistory 23-column mismatch: %+v err=%v", hist, err)
	}
	rep, err := db.GetYearlyReport(ctx, year)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Summary.TotalPlays != 205 || len(rep.Artists) == 0 || len(rep.Albums) == 0 || len(rep.Genres) == 0 || rep.Monthly[2] != 205 {
		t.Fatalf("GetYearlyReport unexpected aggregation: %+v", rep)
	}
}

func TestArtistLinksJSONAndLegacyAndCleanupOrphans(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.SaveArtistLink(ctx, "YOASOBI", []string{"Ayase", "ikura"}); err != nil {
		t.Fatal(err)
	}
	// Insert legacy newline format directly
	if _, err := db.Exec(ctx, `INSERT INTO artist_links(name,members,created_at,updated_at) VALUES('Duo','A\nB',1,1)`); err != nil {
		t.Fatal(err)
	}
	links, err := db.ListArtistLinks(ctx)
	if err != nil || len(links) != 2 {
		t.Fatalf("ListArtistLinks = %+v err=%v", links, err)
	}

	// Orphan remote track should be removed by CleanupOrphans
	if _, err := db.Exec(ctx, `INSERT INTO tracks(id,path,title,source,server_id,added_at) VALUES('orph','subsonic://999/x','Orphan','subsonic','999',1)`); err != nil {
		t.Fatal(err)
	}
	if err := db.CleanupOrphans(ctx); err != nil {
		t.Fatal(err)
	}
	r, err := db.Query(ctx, `SELECT COUNT(*) FROM tracks WHERE id='orph'`)
	if err != nil || asID(r.Values[0][0]) != 0 {
		t.Fatalf("CleanupOrphans did not remove orphan track: %+v err=%v", r, err)
	}
}

func TestParseOsuFileStrictSections(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "map.osu")
	content := "\xEF\xBB\xBFosu file format v14\n[General]\nAudioFilename: audio.mp3\n[Metadata]\nTitle:My Song\nArtist:My Artist\n[Events]\n0,0,\"bg.jpg\",0,0\nSample,1000,0,\"hit.wav\",100\n"
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	m := parseOsuFile(p)
	if m.audioFile != "audio.mp3" || m.title != "My Song" || m.artist != "My Artist" || m.bgFile != "bg.jpg" {
		t.Fatalf("unexpected osu parse: %+v", m)
	}
}
