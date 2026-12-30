package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/library"
	"carminium-mygo/internal/sources"
)

type mediaClient interface {
	PingInfo(context.Context) (string, bool, error)
	Albums(context.Context) ([]sources.Album, error)
	Browse(context.Context, string) ([]sources.Track, error)
	GetPlaylists(context.Context) ([]sources.Playlist, error)
	GetPlaylist(context.Context, string) (sources.Playlist, error)
	AddToPlaylist(context.Context, string, []string) error
	Lyrics(context.Context, sources.Track) (sources.Lyrics, error)
}

// Share one authenticated session per saved server, never across edited credentials.
type mediaSessions struct {
	mu                       sync.Mutex
	clients                  map[int64]mediaSession
	jobs                     map[string]*mediaJob
	lyricCancel, titleCancel context.CancelFunc
	lyrics                   *ui.Signal[mediaLyric]
	titles                   map[string]string
}

type mediaLyric struct{ id, text string }

type mediaJob struct{ cancel context.CancelFunc }

// Cancel application-owned network activity as well as the scheduled scans.
func (s *mediaSessions) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, job := range s.jobs {
		job.cancel()
	}
	if s.lyricCancel != nil {
		s.lyricCancel()
	}
	if s.titleCancel != nil {
		s.titleCancel()
	}
	clear(s.clients)
}

// Only one scan of a server or download of the same cache entry can be active.
func (s *mediaSessions) begin(ctx context.Context, key string, timeout time.Duration) (context.Context, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs == nil {
		s.jobs = make(map[string]*mediaJob)
	}
	if s.jobs[key] != nil {
		return nil, nil
	}
	if strings.HasPrefix(key, "cache:") {
		n := 0
		for k := range s.jobs {
			if strings.HasPrefix(k, "cache:") {
				n++
			}
		}
		if n >= 2 {
			return nil, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	job := &mediaJob{cancel: cancel}
	s.jobs[key] = job
	return ctx, func() {
		cancel()
		s.mu.Lock()
		if s.jobs[key] == job {
			delete(s.jobs, key)
		}
		s.mu.Unlock()
	}
}

type mediaSession struct {
	src    library.RemoteSourceInput
	client *sources.JellyfinClient
}

func (s *mediaSessions) client(in library.RemoteSourceInput) mediaClient {
	if !sources.IsJellyfin(in.ProtocolMode) {
		return sources.NewSubsonic(in.ServerURL, in.Username, in.Password)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if saved, ok := s.clients[in.ID]; ok && saved.src == in {
		return saved.client
	}
	c := sources.NewJellyfin(in.ProtocolMode, in.ServerURL, in.Username, in.Password)
	if s.clients == nil {
		s.clients = make(map[int64]mediaSession)
	}
	s.clients[in.ID] = mediaSession{in, c}
	return c
}

func (a *App) invalidateRemoteSource(kind string, id int64) {
	if kind == "subsonic" {
		a.mediaSessions.mu.Lock()
		delete(a.mediaSessions.clients, id)
		key := fmt.Sprintf("scan:%d", id)
		if job := a.mediaSessions.jobs[key]; job != nil {
			job.cancel()
			delete(a.mediaSessions.jobs, key)
		}
		a.mediaSessions.mu.Unlock()
	}
	sid := strconv.FormatInt(id, 10)
	dir := a.coverCacheDir()
	seen := make(map[string]bool)
	for _, t := range a.tracks.Peek() {
		if t.Source != kind || t.ServerID != sid {
			continue
		}
		if a.streamCache != nil {
			key := kind + "_" + t.ID
			a.mediaSessions.mu.Lock()
			if job := a.mediaSessions.jobs["cache:"+key]; job != nil {
				job.cancel()
			}
			a.mediaSessions.mu.Unlock()
			if _, ok := a.streamCache.Get(key); ok {
				a.streamCache.Remove(key)
			}
		}
		if dir != "" && t.CoverID != "" && !seen[t.CoverID] {
			seen[t.CoverID] = true
			_ = os.Remove(filepath.Join(dir, library.CoverCacheKey(library.RemoteCoverKey(kind, sid, t.CoverID))))
		}
	}
	a.artwork.clear()
	a.refreshPlaylists()
	a.remoteRev.Update(func(v int) int { return v + 1 })
}

func mediaPlaylistLabel(p library.Playlist) string {
	if p.ProtocolMode == "" || p.ProtocolMode == "subsonic" {
		return strings.ToUpper(p.Source) + " 远端歌单"
	}
	return mediaLabel(p.ProtocolMode) + " 远端歌单"
}

func belongsToPlaylist(t Track, p library.Playlist) bool {
	return p.Source == "subsonic" && p.ServerID != nil && p.RemoteID != "" && t.Source == p.Source && t.ServerID == strconv.FormatInt(*p.ServerID, 10) && t.SubsonicID != ""
}

func (a *App) addToRemotePlaylist(p library.Playlist, t Track) {
	if !belongsToPlaylist(t, p) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cfg, err := a.lib.GetRemoteSourceSecret(ctx, p.Source, *p.ServerID)
		if err == nil {
			err = a.mediaSessions.client(cfg).AddToPlaylist(ctx, p.RemoteID, []string{t.SubsonicID})
		}
		if err == nil {
			_, err = a.lib.AddPlaylistTracks(ctx, p.ID, []string{t.ID})
		}
		a.post(func() {
			if err != nil {
				a.showToast("添加失败：" + err.Error())
				return
			}
			a.refreshPlaylists()
			a.showToast("已添加到歌单「" + p.Name + "」")
		})
	}()
}

func (a *App) withMediaLyrics(t Track, reactive bool) Track {
	if t.Source != "subsonic" || t.Lyrics != "" {
		return t
	}
	if a.mediaSessions.lyrics == nil {
		a.mediaSessions.lyrics = ui.NewSignal(mediaLyric{})
	}
	var l mediaLyric
	if reactive {
		l = a.mediaSessions.lyrics.Get()
	} else {
		l = a.mediaSessions.lyrics.Peek()
	}
	if l.id == t.ID {
		t.Lyrics = l.text
	}
	return t
}

func (a *App) requestMediaLyrics(ctx context.Context, id string, remote bool) {
	s := &a.mediaSessions
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lyricCancel != nil {
		s.lyricCancel()
		s.lyricCancel = nil
	}
	if !remote {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	s.lyricCancel = cancel
	go func() {
		defer cancel()
		text := a.loadMediaLyrics(ctx, id)
		if text == "" || ctx.Err() != nil {
			return
		}
		a.post(func() {
			if a.selected.Peek() != id {
				return
			}
			if s.lyrics == nil {
				s.lyrics = ui.NewSignal(mediaLyric{})
			}
			s.lyrics.Set(mediaLyric{id, text})
			a.lyricSearch = lyricSearchState{}
		})
	}()
}

func (a *App) loadMediaLyrics(ctx context.Context, id string) string {
	rows, err := a.lib.GetTracksWhere(ctx, `id=? AND source='subsonic'`, []any{id})
	if err != nil || len(rows) == 0 {
		return ""
	}
	t := rows[0]
	if t.Lyrics != "" {
		return t.Lyrics
	}
	sid, err := strconv.ParseInt(t.ServerID, 10, 64)
	if err != nil || t.SubsonicID == "" {
		return ""
	}
	src, err := a.lib.GetRemoteSourceSecret(ctx, "subsonic", sid)
	if err != nil {
		return ""
	}
	l, err := a.mediaSessions.client(src).Lyrics(ctx, sources.Track{ID: t.SubsonicID, Title: t.Title, Artist: t.Artist})
	if err != nil || strings.TrimSpace(l.Text) == "" {
		return ""
	}
	// A manual lyrics selection made while the request was in flight wins.
	r, err := a.lib.Exec(ctx, `UPDATE tracks SET lyrics=? WHERE id=? AND COALESCE(lyrics,'')=''`, l.Text, id)
	if err != nil || r.Changes == 0 {
		return ""
	}
	return l.Text
}

type mediaProgress func(float64, string, string)

// A failed page or album must not make the stale-track cleanup delete live songs.
func (a *App) syncMedia(ctx context.Context, src library.RemoteSourceInput, progress mediaProgress) (int, int, error) {
	ctx, done := a.mediaSessions.begin(ctx, fmt.Sprintf("scan:%d", src.ID), 10*time.Minute)
	if done == nil {
		return 0, 0, errors.New("此媒体服务器正在同步")
	}
	defer done()
	client := a.mediaSessions.client(src)
	version, open, err := client.PingInfo(ctx)
	if err != nil {
		return 0, 0, err
	}
	if progress != nil {
		progress(.15, fmt.Sprintf("已连接 (%s %s)，正在拉取专辑列表…", mediaLabel(src.ProtocolMode), version), "")
	}
	albums, err := client.Albums(ctx)
	if err != nil {
		return 0, 0, err
	}
	if len(albums) == 0 && sources.IsJellyfin(src.ProtocolMode) {
		// Libraries without album tags may still have playable loose audio.
		albums = []sources.Album{{}}
	}
	sid := strconv.FormatInt(src.ID, 10)
	bySong := make(map[string]string)
	var tracks []library.Track
	addTrack := func(song sources.Track, album sources.Album) string {
		if id := bySong[song.ID]; id != "" {
			return id
		}
		id := library.PathID("subsonic:" + sid + ":" + song.ID)
		bySong[song.ID] = id
		cover := firstNonEmpty(song.CoverArtID, album.CoverArtID)
		duration, size := song.Duration.Milliseconds(), song.Size
		track, disc, year := song.TrackNumber, song.DiscNumber, song.Year
		if year == 0 {
			year = album.Year
		}
		tracks = append(tracks, library.Track{
			ID: id, Path: "subsonic://" + sid + "/" + song.ID,
			Title: firstNonEmpty(song.Title, "未知曲目"), Artist: firstNonEmpty(song.Artist, album.Artist),
			Album: firstNonEmpty(song.Album, album.Name), AlbumArtist: firstNonEmpty(song.AlbumArtist, album.Artist),
			TrackNumber: &track, DiscNumber: &disc, Year: &year, DurationMS: &duration, FileSize: &size,
			HasCover: cover != "", Genre: song.Genre, Source: "subsonic", ServerID: sid,
			SubsonicID: song.ID, CoverID: cover, Suffix: song.Suffix,
		})
		return id
	}
	err = readAlbums(ctx, client, albums, func(album sources.Album, songs []sources.Track, done int) {
		for _, song := range songs {
			if song.ID != "" {
				addTrack(song, album)
			}
		}
		if progress != nil && (done%4 == 0 || done == len(albums)) {
			progress(.2+.6*float64(done)/float64(len(albums)), fmt.Sprintf("正在同步专辑 %d / %d（已索引 %d 首）", done, len(albums), len(tracks)), album.Name)
		}
	})
	if err != nil {
		return 0, 0, err
	}
	if len(tracks) == 0 {
		return 0, 0, errors.New("服务器未返回任何可播放曲目，请检查音乐库访问权限")
	}
	if progress != nil {
		progress(.82, "正在同步远程歌单…", "")
	}
	var playlists []library.RemotePlaylist
	list, playlistErr := client.GetPlaylists(ctx)
	if playlistErr == nil {
		playlists = make([]library.RemotePlaylist, 0, len(list))
		for _, p := range list {
			full, e := client.GetPlaylist(ctx, p.ID)
			if e != nil {
				playlistErr = e
				playlists = nil
				break
			}
			ids := make([]string, 0, len(full.Tracks))
			for _, song := range full.Tracks {
				if song.ID != "" {
					ids = append(ids, addTrack(song, sources.Album{}))
				}
			}
			playlists = append(playlists, library.RemotePlaylist{ID: p.ID, Name: firstNonEmpty(p.Name, full.Name, "未命名"), TrackIDs: ids})
		}
	}
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	if progress != nil {
		progress(.92, fmt.Sprintf("正在写入本地索引（共 %d 首曲目）…", len(tracks)), "")
	}
	added, removed, err := a.lib.SyncMediaSnapshot(ctx, src, tracks, playlists)
	if err != nil {
		return 0, 0, err
	}
	if open && src.ProtocolMode == "subsonic" {
		_ = a.lib.UpdateSubsonicProtocol(ctx, src.ID, "opensubsonic")
	}
	if playlistErr != nil {
		a.post(func() { a.showToast("远程歌单同步失败：" + playlistErr.Error()) })
	}
	if sources.IsJellyfin(src.ProtocolMode) && a.artwork != nil {
		if progress != nil {
			progress(.96, "正在缓存专辑封面…", "")
		}
		a.prefetchMediaCovers(ctx, tracks)
	}
	return added, removed, nil
}

func readAlbums(ctx context.Context, c mediaClient, albums []sources.Album, visit func(sources.Album, []sources.Track, int)) error {
	ctx, cancel := context.WithCancel(ctx)
	type result struct {
		album sources.Album
		songs []sources.Track
		err   error
	}
	out := make(chan result)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	workers := min(4, len(albums))
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < len(albums); i += workers {
				album := albums[i]
				songs, err := c.Browse(ctx, album.ID)
				select {
				case out <- result{album, songs, err}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	for done := range albums {
		select {
		case r := <-out:
			if r.err != nil {
				return r.err
			}
			visit(r.album, r.songs, done+1)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (a *App) prefetchMediaCovers(ctx context.Context, tracks []library.Track) {
	dir := a.coverCacheDir()
	if dir == "" {
		return
	}
	seen := make(map[string]bool)
	jobs := make(chan string)
	var wg sync.WaitGroup
	for range min(len(tracks), 4) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				_, _ = a.lib.ReadCover(ctx, id, a.artwork.cache, dir)
			}
		}()
	}
	for _, t := range tracks {
		if ctx.Err() != nil {
			break
		}
		if t.CoverID != "" && !seen[t.CoverID] {
			seen[t.CoverID] = true
			key := library.RemoteCoverKey(t.Source, t.ServerID, t.CoverID)
			if info, e := os.Stat(filepath.Join(dir, library.CoverCacheKey(key))); e == nil && info.Size() > 0 {
				continue
			}
			jobs <- t.ID
		}
	}
	close(jobs)
	wg.Wait()
}
