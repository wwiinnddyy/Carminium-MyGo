package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/library"
	"carminium-mygo/internal/player"
)

func TestAppTrackCopiesAllFieldsAndPlaylistRemoteReadOnly(t *testing.T) {
	yr, tn := 2024, 5
	dur := int64(200000)
	lt := library.Track{
		ID: "x1", Path: "subsonic://2/s9", Title: "T", Artist: "A", Album: "B",
		Genre: "Jazz", Year: &yr, TrackNumber: &tn, DurationMS: &dur, HasCover: true,
		AliasTitle: "别名", Source: "subsonic", ServerID: "2", SubsonicID: "s9",
		CoverID: "c9", Suffix: "flac", WebDAVPath: "/j/t.flac",
	}
	tr := appTrack(lt)
	if tr.Genre != "Jazz" || tr.Year != 2024 || tr.TrackNum != 5 || tr.AliasTitle != "别名" ||
		tr.Source != "subsonic" || tr.ServerID != "2" || tr.SubsonicID != "s9" ||
		tr.CoverID != "c9" || tr.Suffix != "flac" || tr.Format != "flac" || tr.WebDAVPath != "/j/t.flac" {
		t.Fatalf("appTrack stripped fields: %+v", tr)
	}

	// Render remote playlist detail and verify read-only controls
	ctx := context.Background()
	a := New(t.TempDir())
	db, err := library.Open(ctx, filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a.lib = db
	src, err := db.AddRemoteSource(ctx, library.RemoteSourceInput{Kind: "subsonic", Name: "Nav", ServerURL: "https://ex.com", Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _ = db.UpsertRemoteTracks(ctx, "subsonic", src.ID, []library.Track{lt})
	_ = db.UpsertRemotePlaylist(ctx, "subsonic", src.ID, "rp1", "Remote Mix", []string{"x1"})
	pls, _ := db.ListPlaylists(ctx)
	if len(pls) != 1 {
		t.Fatalf("expected 1 remote playlist, got %d", len(pls))
	}
	a.tracks.Set([]Track{tr})
	a.refreshPlaylists()
	a.detailPlaylist.Set("1")
	a.route.Set(RoutePlaylists)

	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{Dark: false, ReduceMotion: true})
	defer tt.Close()
	if !tt.HasExactText("SUBSONIC 远端歌单 · 1 首曲目") {
		t.Fatalf("remote playlist label missing: %v", tt.Texts())
	}
	if tt.HasExactText("删除") || tt.HasExactText("重命名") {
		t.Fatal("remote playlist exposed local Rename/Delete buttons")
	}
	assertReactiveClean(t, tt)
}

func TestYearlyReportAndRoamDislikeAndLyricsCredits(t *testing.T) {
	ctx := context.Background()
	a := New(t.TempDir())
	db, err := library.Open(ctx, filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a.lib = db

	dur := int64(180000)
	folder, err := db.AddFolder(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `INSERT INTO tracks(id,path,folder_id,title,artist,album,genre,duration_ms,lyrics,added_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		"t1", "a.flac", folder.ID, "Alpha", "Singer One, Singer Two", "Alb X", "Pop", dur,
		"[00:01.00]作词：Test\n[00:04.00]Hello lyric", 1.0)
	_, _ = db.Exec(ctx, `INSERT INTO tracks(id,path,folder_id,title,artist,album,genre,duration_ms,added_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		"t2", "b.flac", folder.ID, "Beta", "Singer One", "Alb Y", "Rock", dur, 1.0)
	yr := time.Now().Year()
	ts := float64(time.Date(yr, 5, 1, 12, 0, 0, 0, time.Local).Unix())
	_, _ = db.Exec(ctx, `INSERT INTO play_history(track_id,played_at) VALUES('t1',?)`, ts)
	_ = a.refreshTracks(ctx)
	a.selected.Set("t1")
	a.route.Set(RouteYearly)

	tt := ui.NewTesterWith(a.view, 1152, 864, ui.TesterOptions{Dark: true, ReduceMotion: true})
	defer tt.Close()
	if !tt.HasExactText("最常听的专辑") || !tt.HasExactText("最常听的流派") || !tt.HasExactText("生成年度回忆歌单") {
		t.Fatalf("yearly report missing SQL-aggregated sections: %v", tt.Texts())
	}

	// Verify Roam 4-kind dislike picker prunes matching upcoming tracks
	a.pl = player.New(nil)
	a.pl.PlayTracksAt([]player.Track{
		{ID: "t1", Path: "a.flac", Title: "Alpha", Artist: "Singer One, Singer Two", Album: "Alb X"},
		{ID: "t2", Path: "b.flac", Title: "Beta", Artist: "Singer One", Album: "Alb Y"},
	}, 0)
	var t1 Track
	for _, tr := range a.tracks.Peek() {
		if tr.ID == "t1" {
			t1 = tr
			break
		}
	}
	a.roamDislikeTrack = t1
	a.roamDislikeOpen.Set(true)
	tt.Frame()
	if err := tt.Click("屏蔽该艺术家 Singer One"); err != nil {
		t.Fatalf("roam dislike option click failed: %v (texts=%v)", err, tt.Texts())
	}
	if len(a.pl.Queue()) != 1 {
		t.Fatalf("roam dislike did not prune matching upcoming track: %+v", a.pl.Queue())
	}
	dis, _ := db.ListRoamDislikes(ctx)
	if len(dis) != 1 || dis[0].Kind != "artist" || dis[0].Name != "singer one" {
		t.Fatalf("unexpected roam_dislikes row: %+v", dis)
	}

	// Verify lyrics credit footer separation
	main, creds := a.splitLyricLines(t1)
	if len(main) != 1 || main[0].Text != "Hello lyric" || len(creds) != 1 {
		t.Fatalf("splitLyricLines failed: main=%+v creds=%+v", main, creds)
	}
	assertReactiveClean(t, tt)
}
