package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

// Playlist is the stable local playlist record. Source is "local" for
// playlists created by this package and may identify an imported playlist.
type Playlist struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	CreatedAt    float64 `json:"created_at"`
	UpdatedAt    float64 `json:"updated_at"`
	Source       string  `json:"source"`
	ServerID     *int64  `json:"server_id,omitempty"`
	RemoteID     string  `json:"remote_id,omitempty"`
	TrackCount   int     `json:"track_count"`
	ProtocolMode string  `json:"protocol_mode,omitempty"`
	ServerName   string  `json:"server_name,omitempty"`
}

type PlaylistTrack struct {
	Track
	Position        int     `json:"position"`
	PlaylistAddedAt float64 `json:"playlist_added_at"`
}

type HistoryEntry struct {
	Track
	PlayedAt float64 `json:"played_at"`
}

type YearlySummary struct {
	Year            int   `json:"year"`
	TotalPlays      int   `json:"total_plays"`
	UniqueTracks    int   `json:"unique_tracks"`
	TotalDurationMS int64 `json:"total_duration_ms"`
	Artists         int   `json:"artists"`
	Albums          int   `json:"albums"`
	Genres          int   `json:"genres"`
}

type LikedAlbum struct {
	Album       string  `json:"album"`
	AlbumArtist string  `json:"album_artist"`
	LikedAt     float64 `json:"liked_at"`
}

type LikedArtist struct {
	Name    string  `json:"name"`
	LikedAt float64 `json:"liked_at"`
}

// RemoteSourceInput contains credentials and is for backend operations only.
type RemoteSourceInput struct {
	ProtocolMode string `json:"protocol_mode,omitempty"`
	Kind         string `json:"kind"`
	ID           int64  `json:"id,omitempty"`
	Name         string `json:"name"`
	ServerURL    string `json:"server_url,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"-"`
	Host         string `json:"host,omitempty"`
	ShareName    string `json:"share_name,omitempty"`
	Domain       string `json:"domain,omitempty"`
}

type RemoteSource struct {
	Kind         string   `json:"kind"`
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	ServerURL    string   `json:"server_url,omitempty"`
	Username     string   `json:"username,omitempty"`
	Host         string   `json:"host,omitempty"`
	ShareName    string   `json:"share_name,omitempty"`
	Domain       string   `json:"domain,omitempty"`
	ProtocolMode string   `json:"protocol_mode,omitempty"`
	AddedAt      float64  `json:"added_at"`
	LastSync     *float64 `json:"last_sync,omitempty"`
}

// RemoteSourceSummary is safe to use in diagnostics and settings views. It
// contains no password or credential material.
type RemoteSourceSummary struct {
	ProtocolMode string   `json:"protocol_mode,omitempty"`
	Kind         string   `json:"kind"`
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Endpoint     string   `json:"endpoint"`
	Username     string   `json:"username,omitempty"`
	Configured   bool     `json:"configured"`
	LastSync     *float64 `json:"last_sync,omitempty"`
}

func nowSeconds() float64 { return float64(time.Now().UnixMilli()) / 1000 }

func (db *DB) GetFolders(ctx context.Context) ([]Folder, error) {
	rows, err := db.Query(ctx, `SELECT id,path,added_at,last_scan,COALESCE(kind,'folder') FROM folders ORDER BY path COLLATE NOCASE,id`)
	if err != nil {
		return nil, err
	}
	out := make([]Folder, 0, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) < 2 {
			continue
		}
		f := Folder{ID: asID(r[0]), Path: asString(r[1]), Kind: asString(r[4])}
		f.AddedAt = asFloat(r[2])
		if x, ok := asNumber(r[3]); ok {
			f.LastScan = &x
		}
		out = append(out, f)
	}
	return out, nil
}

func (db *DB) AddFolder(ctx context.Context, path string) (Folder, error) {
	return db.AddFolderWithKind(ctx, path, "folder")
}

func (db *DB) AddFolderWithKind(ctx context.Context, path, kind string) (Folder, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Folder{}, errors.New("library: folder path is empty")
	}
	if strings.TrimSpace(kind) == "" {
		kind = "folder"
	}
	now := nowSeconds()
	var f Folder
	err := db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(`INSERT INTO folders(path,added_at,kind) VALUES(?,?,?) ON CONFLICT(path) DO UPDATE SET kind=excluded.kind`, path, now, kind); err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT id,path,added_at,last_scan,COALESCE(kind,'folder') FROM folders WHERE path=?`, path)
		if err != nil {
			return err
		}
		if len(rows.Values) != 1 {
			return errors.New("library: folder was not created")
		}
		f = folderFromRow(rows.Values[0])
		return nil
	})
	if err != nil {
		return Folder{}, fmt.Errorf("library: add folder: %w", err)
	}
	return f, nil
}

func (db *DB) CountFolderTracks(ctx context.Context, folderID int64) (int, error) {
	rows, err := db.Query(ctx, `SELECT COUNT(*) FROM tracks WHERE folder_id=?`, folderID)
	if err != nil || len(rows.Values) == 0 {
		return 0, err
	}
	return int(asID(rows.Values[0][0])), nil
}

func (db *DB) RemoveFolder(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("library: invalid folder id")
	}
	_, err := db.Exec(ctx, `DELETE FROM folders WHERE id=?`, id)
	return err
}

func (db *DB) RecordPlay(ctx context.Context, trackID string, playedAt ...float64) error {
	if strings.TrimSpace(trackID) == "" {
		return errors.New("library: track id is empty")
	}
	t := nowSeconds()
	if len(playedAt) > 0 {
		t = playedAt[0]
	}
	err := db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(`INSERT INTO play_history(track_id,played_at) VALUES(?,?)`, trackID, t); err != nil {
			return err
		}
		_, err := tx.Execute(`DELETE FROM play_history WHERE id NOT IN (SELECT id FROM play_history ORDER BY played_at DESC,id DESC LIMIT 500)`)
		return err
	})
	return err
}

func (db *DB) GetHistory(ctx context.Context, limit int) ([]HistoryEntry, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := db.Query(ctx, `SELECT t.id,t.path,t.folder_id,t.title,t.artist,t.album,t.album_artist,t.track_number,t.disc_number,t.year,t.duration_ms,t.file_size,t.has_cover,t.lyrics,t.alias_title,t.added_at,COALESCE(t.genre,''),COALESCE(t.source,'local'),COALESCE(t.server_id,''),COALESCE(t.subsonic_id,''),COALESCE(t.cover_id,''),COALESCE(t.suffix,''),COALESCE(t.webdav_path,''),h.played_at FROM tracks t JOIN (SELECT track_id,MAX(played_at) played_at FROM play_history GROUP BY track_id) h ON h.track_id=t.id ORDER BY h.played_at DESC,t.id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	out := make([]HistoryEntry, 0, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) >= 24 {
			out = append(out, HistoryEntry{Track: trackFromRow(r[:23]), PlayedAt: asFloat(r[23])})
		}
	}
	return out, nil
}

func (db *DB) PlayCount(ctx context.Context, trackID string) (int, error) {
	rows, err := db.Query(ctx, `SELECT COUNT(*) FROM play_history WHERE track_id=?`, trackID)
	if err != nil {
		return 0, err
	}
	if len(rows.Values) == 0 {
		return 0, nil
	}
	return int(asID(rows.Values[0][0])), nil
}

func (db *DB) YearlySummary(ctx context.Context, year int) (YearlySummary, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	start := float64(time.Date(year, 1, 1, 0, 0, 0, 0, time.Local).Unix())
	end := float64(time.Date(year+1, 1, 1, 0, 0, 0, 0, time.Local).Unix())
	rows, err := db.Query(ctx, `SELECT COUNT(*),COUNT(DISTINCT h.track_id),COALESCE(SUM(t.duration_ms),0),COUNT(DISTINCT NULLIF(t.artist,'')),COUNT(DISTINCT CASE WHEN t.album IS NOT NULL AND t.album!='' THEN t.album||char(0)||COALESCE(t.album_artist,t.artist,'') END),COUNT(DISTINCT NULLIF(t.genre,'')) FROM play_history h JOIN tracks t ON t.id=h.track_id WHERE h.played_at>=? AND h.played_at<?`, start, end)
	if err != nil {
		return YearlySummary{}, err
	}
	s := YearlySummary{Year: year}
	if len(rows.Values) > 0 {
		r := rows.Values[0]
		s.TotalPlays = int(asID(r[0]))
		s.UniqueTracks = int(asID(r[1]))
		s.TotalDurationMS = asID(r[2])
		s.Artists = int(asID(r[3]))
		s.Albums = int(asID(r[4]))
		s.Genres = int(asID(r[5]))
	}
	return s, nil
}

func (db *DB) SetArtistLiked(ctx context.Context, name string, liked bool) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("library: artist name is empty")
	}
	if liked {
		_, err := db.Exec(ctx, `INSERT INTO liked_artists(name,liked_at) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET liked_at=excluded.liked_at`, name, nowSeconds())
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM liked_artists WHERE name=?`, name)
	return err
}
func (db *DB) SetAlbumLiked(ctx context.Context, album, artist string, liked bool) error {
	album = strings.TrimSpace(album)
	if album == "" {
		return errors.New("library: album name is empty")
	}
	if liked {
		_, err := db.Exec(ctx, `INSERT INTO liked_albums(album,album_artist,liked_at) VALUES(?,?,?) ON CONFLICT(album,album_artist) DO UPDATE SET liked_at=excluded.liked_at`, album, artist, nowSeconds())
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM liked_albums WHERE album=? AND album_artist=?`, album, artist)
	return err
}
func (db *DB) GetLikedArtists(ctx context.Context) ([]LikedArtist, error) {
	rows, e := db.Query(ctx, `SELECT name,liked_at FROM liked_artists ORDER BY name COLLATE NOCASE`)
	if e != nil {
		return nil, e
	}
	out := make([]LikedArtist, 0, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) >= 2 {
			out = append(out, LikedArtist{Name: asString(r[0]), LikedAt: asFloat(r[1])})
		}
	}
	return out, nil
}
func (db *DB) GetLikedAlbums(ctx context.Context) ([]LikedAlbum, error) {
	rows, e := db.Query(ctx, `SELECT album,album_artist,liked_at FROM liked_albums ORDER BY album COLLATE NOCASE,album_artist COLLATE NOCASE`)
	if e != nil {
		return nil, e
	}
	out := make([]LikedAlbum, 0, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) >= 3 {
			out = append(out, LikedAlbum{Album: asString(r[0]), AlbumArtist: asString(r[1]), LikedAt: asFloat(r[2])})
		}
	}
	return out, nil
}
func (db *DB) IsArtistLiked(ctx context.Context, name string) (bool, error) {
	return db.exists(ctx, `SELECT 1 FROM liked_artists WHERE name=?`, name)
}
func (db *DB) IsAlbumLiked(ctx context.Context, album, artist string) (bool, error) {
	return db.exists(ctx, `SELECT 1 FROM liked_albums WHERE album=? AND album_artist=?`, album, artist)
}
func (db *DB) ToggleLikedArtist(ctx context.Context, name string, liked bool) error {
	return db.SetArtistLiked(ctx, name, liked)
}
func (db *DB) ToggleLikedAlbum(ctx context.Context, album, artist string, liked bool) error {
	return db.SetAlbumLiked(ctx, album, artist, liked)
}
func (db *DB) exists(ctx context.Context, q string, args ...any) (bool, error) {
	r, e := db.Query(ctx, q, args...)
	return len(r.Values) > 0, e
}

func (db *DB) ListPlaylists(ctx context.Context) ([]Playlist, error) {
	rows, e := db.Query(ctx, `SELECT p.id,p.name,p.created_at,p.updated_at,COALESCE(p.source,'local'),p.server_id,p.remote_id,(SELECT COUNT(*) FROM playlist_tracks pt WHERE pt.playlist_id=p.id),s.protocol_mode,s.name FROM playlists p LEFT JOIN subsonic_sources s ON p.source='subsonic' AND p.server_id=s.id ORDER BY p.updated_at DESC,p.id`)
	if e != nil {
		return nil, e
	}
	out := make([]Playlist, 0, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) >= 10 {
			p := Playlist{ID: asID(r[0]), Name: asString(r[1]), CreatedAt: asFloat(r[2]), UpdatedAt: asFloat(r[3]), Source: asString(r[4]), RemoteID: asString(r[6]), TrackCount: int(asID(r[7])), ProtocolMode: asString(r[8]), ServerName: asString(r[9])}
			if x, ok := asInt(r[5]); ok {
				p.ServerID = &x
			}
			out = append(out, p)
		}
	}
	return out, nil
}
func (db *DB) CreatePlaylist(ctx context.Context, name string) (Playlist, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Playlist{}, errors.New("library: playlist name is empty")
	}
	now := nowSeconds()
	var p Playlist
	err := db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		r, e := tx.Execute(`INSERT INTO playlists(name,created_at,updated_at,source) VALUES(?,?,?,'local')`, name, now, now)
		if e != nil {
			return e
		}
		p = Playlist{ID: r.LastInsertID, Name: name, CreatedAt: now, UpdatedAt: now, Source: "local"}
		return nil
	})
	return p, err
}
func (db *DB) RenamePlaylist(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if id <= 0 || name == "" {
		return errors.New("library: invalid playlist")
	}
	_, e := db.Exec(ctx, `UPDATE playlists SET name=?,updated_at=? WHERE id=?`, name, nowSeconds(), id)
	return e
}
func (db *DB) DeletePlaylist(ctx context.Context, id int64) error {
	_, e := db.Exec(ctx, `DELETE FROM playlists WHERE id=?`, id)
	return e
}
func (db *DB) GetPlaylistTracks(ctx context.Context, id int64) ([]PlaylistTrack, error) {
	rows, e := db.Query(ctx, `SELECT t.id,t.path,t.folder_id,t.title,t.artist,t.album,t.album_artist,t.track_number,t.disc_number,t.year,t.duration_ms,t.file_size,t.has_cover,t.lyrics,t.alias_title,t.added_at,COALESCE(t.genre,''),COALESCE(t.source,'local'),COALESCE(t.server_id,''),COALESCE(t.subsonic_id,''),COALESCE(t.cover_id,''),COALESCE(t.suffix,''),COALESCE(t.webdav_path,''),pt.position,pt.added_at FROM tracks t JOIN playlist_tracks pt ON pt.track_id=t.id WHERE pt.playlist_id=? ORDER BY pt.position,pt.track_id`, id)
	if e != nil {
		return nil, e
	}
	out := make([]PlaylistTrack, 0, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) >= 25 {
			out = append(out, PlaylistTrack{Track: trackFromRow(r[:23]), Position: int(asID(r[23])), PlaylistAddedAt: asFloat(r[24])})
		}
	}
	return out, nil
}
func (db *DB) AddPlaylistTracks(ctx context.Context, id int64, trackIDs []string) (int, error) {
	now := nowSeconds()
	added := 0
	err := db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		r, e := tx.Query(`SELECT COALESCE(MAX(position),-1) FROM playlist_tracks WHERE playlist_id=?`, id)
		if e != nil {
			return e
		}
		pos := int(asID(r.Values[0][0])) + 1
		for _, tid := range trackIDs {
			tid = strings.TrimSpace(tid)
			if tid == "" {
				continue
			}
			x, e := tx.Execute(`INSERT OR IGNORE INTO playlist_tracks(playlist_id,track_id,position,added_at) SELECT ?,?,?,? WHERE EXISTS(SELECT 1 FROM playlists WHERE id=?) AND EXISTS(SELECT 1 FROM tracks WHERE id=?)`, id, tid, pos, now, id, tid)
			if e != nil {
				return e
			}
			if x.Changes > 0 {
				added++
				pos++
			}
		}
		_, e = tx.Execute(`UPDATE playlists SET updated_at=? WHERE id=?`, now, id)
		return e
	})
	return added, err
}
func (db *DB) RemovePlaylistTrack(ctx context.Context, id int64, trackID string) error {
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(`DELETE FROM playlist_tracks WHERE playlist_id=? AND track_id=?`, id, trackID); err != nil {
			return err
		}
		r, e := tx.Query(`SELECT track_id FROM playlist_tracks WHERE playlist_id=? ORDER BY position,track_id`, id)
		if e != nil {
			return e
		}
		ids := make([]string, 0, len(r.Values))
		for _, v := range r.Values {
			if len(v) > 0 {
				ids = append(ids, asString(v[0]))
			}
		}
		for i, x := range ids {
			if _, e = tx.Execute(`UPDATE playlist_tracks SET position=? WHERE playlist_id=? AND track_id=?`, -(i + 1), id, x); e != nil {
				return e
			}
		}
		for i, x := range ids {
			if _, e = tx.Execute(`UPDATE playlist_tracks SET position=? WHERE playlist_id=? AND track_id=?`, i, id, x); e != nil {
				return e
			}
		}
		_, e = tx.Execute(`UPDATE playlists SET updated_at=? WHERE id=?`, nowSeconds(), id)
		return e
	})
}
func (db *DB) MovePlaylistTrack(ctx context.Context, id int64, trackID string, newPosition int) error {
	return db.reorderPlaylist(ctx, id, func(ids []string) []string {
		idx := -1
		for i, x := range ids {
			if x == trackID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return ids
		}
		if newPosition < 0 {
			newPosition = 0
		}
		if newPosition >= len(ids) {
			newPosition = len(ids) - 1
		}
		x := ids[idx]
		ids = append(ids[:idx], ids[idx+1:]...)
		ids = append(ids, "")
		copy(ids[newPosition+1:], ids[newPosition:])
		ids[newPosition] = x
		return ids
	})
}
func (db *DB) reorderPlaylist(ctx context.Context, id int64, fn func([]string) []string) error {
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		r, e := tx.Query(`SELECT track_id FROM playlist_tracks WHERE playlist_id=? ORDER BY position,track_id`, id)
		if e != nil {
			return e
		}
		ids := make([]string, 0, len(r.Values))
		for _, v := range r.Values {
			if len(v) > 0 {
				ids = append(ids, asString(v[0]))
			}
		}
		ids = fn(ids)
		for i, x := range ids {
			if _, e = tx.Execute(`UPDATE playlist_tracks SET position=?*-1-1 WHERE playlist_id=? AND track_id=?`, i, id, x); e != nil {
				return e
			}
		}
		for i, x := range ids {
			if _, e = tx.Execute(`UPDATE playlist_tracks SET position=? WHERE playlist_id=? AND track_id=?`, i, id, x); e != nil {
				return e
			}
		}
		_, e = tx.Execute(`UPDATE playlists SET updated_at=? WHERE id=?`, nowSeconds(), id)
		return e
	})
}

func mediaMode(mode string) string {
	return strings.ToLower(strings.TrimSpace(mode))
}

func (db *DB) AddRemoteSource(ctx context.Context, in RemoteSourceInput) (RemoteSource, error) {
	k, e := sourceKind(in.Kind)
	if e != nil {
		return RemoteSource{}, e
	}
	if strings.TrimSpace(in.Name) == "" {
		return RemoteSource{}, errors.New("library: source name is empty")
	}
	now := nowSeconds()
	var s RemoteSource
	err := db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		var r sqlite.Result
		var e error
		switch k {
		case "subsonic":
			in.ProtocolMode = mediaMode(in.ProtocolMode)
			if in.ProtocolMode == "" {
				in.ProtocolMode = k
			}
			r, e = tx.Execute(`INSERT INTO subsonic_sources(name,server_url,username,password,protocol_mode,added_at) VALUES(?,?,?,?,?,?)`, in.Name, in.ServerURL, in.Username, in.Password, in.ProtocolMode, now)
		case "webdav":
			r, e = tx.Execute(`INSERT INTO webdav_sources(name,server_url,username,password,added_at) VALUES(?,?,?,?,?)`, in.Name, in.ServerURL, in.Username, in.Password, now)
		case "smb":
			r, e = tx.Execute(`INSERT INTO smb_sources(name,host,share_name,username,password,domain,added_at) VALUES(?,?,?,?,?,?,?)`, in.Name, in.Host, in.ShareName, in.Username, in.Password, in.Domain, now)
		}
		if e != nil {
			return fmt.Errorf("library: add remote source failed: %w", e)
		}
		s = RemoteSource{Kind: k, ID: r.LastInsertID, Name: in.Name, ServerURL: in.ServerURL, Username: in.Username, Host: in.Host, ShareName: in.ShareName, Domain: in.Domain, ProtocolMode: in.ProtocolMode, AddedAt: now}
		return nil
	})
	return s, err
}

func (db *DB) UpdateRemoteSource(ctx context.Context, in RemoteSourceInput) error {
	k, e := sourceKind(in.Kind)
	if e != nil {
		return e
	}
	if in.ID <= 0 {
		return errors.New("library: invalid source id")
	}
	var q string
	var args []any
	switch k {
	case "subsonic":
		q = `UPDATE subsonic_sources SET name=?,server_url=?,username=?,password=COALESCE(NULLIF(?,''),password),protocol_mode=COALESCE(NULLIF(?,''),protocol_mode) WHERE id=?`
		args = []any{in.Name, in.ServerURL, in.Username, in.Password, mediaMode(in.ProtocolMode), in.ID}
	case "webdav":
		q = `UPDATE webdav_sources SET name=?,server_url=?,username=?,password=CASE WHEN ?='' THEN password ELSE ? END WHERE id=?`
		args = []any{in.Name, in.ServerURL, in.Username, in.Password, in.Password, in.ID}
	case "smb":
		q = `UPDATE smb_sources SET name=?,host=?,share_name=?,username=?,password=CASE WHEN ?='' THEN password ELSE ? END,domain=? WHERE id=?`
		args = []any{in.Name, in.Host, in.ShareName, in.Username, in.Password, in.Password, in.Domain, in.ID}
	}
	_, e = db.Exec(ctx, q, args...)
	return e
}
func (db *DB) RemoveRemoteSource(ctx context.Context, kind string, id int64) error {
	k, e := sourceKind(kind)
	if e != nil {
		return e
	}
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(`DELETE FROM tracks WHERE source=? AND server_id=?`, k, fmt.Sprint(id)); err != nil {
			return err
		}
		if _, err := tx.Execute(`DELETE FROM playlists WHERE source=? AND server_id=?`, k, id); err != nil {
			return err
		}
		_, err := tx.Execute(`DELETE FROM `+k+`_sources WHERE id=?`, id)
		return err
	})
}

// GetRemoteSourceSecret loads credentials for backend sync/stream operations only.
func (db *DB) GetRemoteSourceSecret(ctx context.Context, kind string, id int64) (RemoteSourceInput, error) {
	k, e := sourceKind(kind)
	if e != nil {
		return RemoteSourceInput{}, e
	}
	var rows sqlite.Rows
	switch k {
	case "subsonic":
		rows, e = db.Query(ctx, `SELECT id,name,server_url,username,password,COALESCE(protocol_mode,'subsonic') FROM subsonic_sources WHERE id=?`, id)
		if e != nil {
			return RemoteSourceInput{}, e
		}
		if len(rows.Values) == 0 {
			return RemoteSourceInput{}, errors.New("library: remote source not found")
		}
		r := rows.Values[0]
		return RemoteSourceInput{Kind: k, ID: asID(r[0]), Name: asString(r[1]), ServerURL: asString(r[2]), Username: asString(r[3]), Password: asString(r[4]), ProtocolMode: mediaMode(asString(r[5]))}, nil
	case "webdav":
		rows, e = db.Query(ctx, `SELECT id,name,server_url,username,password FROM webdav_sources WHERE id=?`, id)
		if e != nil {
			return RemoteSourceInput{}, e
		}
		if len(rows.Values) == 0 {
			return RemoteSourceInput{}, errors.New("library: remote source not found")
		}
		r := rows.Values[0]
		return RemoteSourceInput{Kind: k, ID: asID(r[0]), Name: asString(r[1]), ServerURL: asString(r[2]), Username: asString(r[3]), Password: asString(r[4])}, nil
	case "smb":
		rows, e = db.Query(ctx, `SELECT id,name,host,share_name,username,password,domain FROM smb_sources WHERE id=?`, id)
		if e != nil {
			return RemoteSourceInput{}, e
		}
		if len(rows.Values) == 0 {
			return RemoteSourceInput{}, errors.New("library: remote source not found")
		}
		r := rows.Values[0]
		return RemoteSourceInput{Kind: k, ID: asID(r[0]), Name: asString(r[1]), Host: asString(r[2]), ShareName: asString(r[3]), Username: asString(r[4]), Password: asString(r[5]), Domain: asString(r[6])}, nil
	}
	return RemoteSourceInput{}, errors.New("library: unsupported remote source kind")
}

func (db *DB) UpdateSubsonicProtocol(ctx context.Context, id int64, mode string) error {
	if mode == "" {
		mode = "subsonic"
	}
	_, e := db.Exec(ctx, `UPDATE subsonic_sources SET protocol_mode=? WHERE id=? AND protocol_mode IN ('subsonic','opensubsonic')`, mode, id)
	return e
}

func (db *DB) DeleteRemoteSourceTracks(ctx context.Context, kind string, sourceID int64) error {
	k, e := sourceKind(kind)
	if e != nil {
		return e
	}
	_, e = db.Exec(ctx, `DELETE FROM tracks WHERE source=? AND server_id=?`, k, fmt.Sprintf("%d", sourceID))
	return e
}

func (db *DB) CountRemoteTracks(ctx context.Context, kind string, sourceID int64) (int, error) {
	k, e := sourceKind(kind)
	if e != nil {
		return 0, e
	}
	rows, e := db.Query(ctx, `SELECT COUNT(*) FROM tracks WHERE source=? AND server_id=?`, k, fmt.Sprintf("%d", sourceID))
	if e != nil || len(rows.Values) == 0 {
		return 0, e
	}
	return int(asID(rows.Values[0][0])), nil
}

// UpsertRemoteTracks stores synced remote tracks and removes stale tracks from the same server.
func (db *DB) UpsertRemoteTracks(ctx context.Context, kind string, sourceID int64, tracks []Track) (added, removed int, err error) {
	return db.syncSnapshot(ctx, kind, sourceID, tracks, nil, nil)
}

type RemotePlaylist struct {
	ID, Name string
	TrackIDs []string
}

// SyncMediaSnapshot applies a complete server scan atomically. A nil playlists
// slice means playlist access was unavailable, not that all playlists were deleted.
func (db *DB) SyncMediaSnapshot(ctx context.Context, src RemoteSourceInput, tracks []Track, playlists []RemotePlaylist) (int, int, error) {
	return db.syncSnapshot(ctx, "subsonic", src.ID, tracks, &src, playlists)
}

func (db *DB) syncSnapshot(ctx context.Context, kind string, sourceID int64, tracks []Track, src *RemoteSourceInput, playlists []RemotePlaylist) (added, removed int, err error) {
	k, e := sourceKind(kind)
	if e != nil {
		return 0, 0, e
	}
	sid := fmt.Sprintf("%d", sourceID)
	now := nowSeconds()
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if src != nil {
			r, e := tx.Query(`SELECT 1 FROM subsonic_sources WHERE id=? AND server_url=? AND username=? AND password=? AND LOWER(TRIM(COALESCE(protocol_mode,'subsonic')))=?`, sourceID, src.ServerURL, src.Username, src.Password, src.ProtocolMode)
			if e != nil {
				return e
			}
			if len(r.Values) == 0 {
				return errors.New("媒体服务器已移除或配置已更改")
			}
		}
		seen := make(map[string]struct{}, len(tracks))
		for _, t := range tracks {
			if t.ID == "" {
				t.ID = PathID(k + ":" + sid + ":" + t.Path)
			}
			seen[t.ID] = struct{}{}
			_, ex := tx.Execute(
				`INSERT INTO tracks(id,path,folder_id,title,artist,album,album_artist,track_number,disc_number,year,duration_ms,file_size,has_cover,lyrics,alias_title,genre,source,server_id,subsonic_id,cover_id,suffix,webdav_path,added_at)
					 VALUES(?,?,NULL,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
					 ON CONFLICT(id) DO UPDATE SET path=excluded.path,title=excluded.title,artist=excluded.artist,album=excluded.album,album_artist=excluded.album_artist,track_number=excluded.track_number,disc_number=excluded.disc_number,year=excluded.year,duration_ms=excluded.duration_ms,file_size=excluded.file_size,has_cover=excluded.has_cover,genre=excluded.genre,source=excluded.source,server_id=excluded.server_id,subsonic_id=excluded.subsonic_id,cover_id=excluded.cover_id,suffix=excluded.suffix,webdav_path=excluded.webdav_path`,
				t.ID, t.Path, t.Title, t.Artist, t.Album, t.AlbumArtist,
				nullableIntPtr(t.TrackNumber), nullableIntPtr(t.DiscNumber), nullableIntPtr(t.Year),
				nullableInt64Ptr(t.DurationMS), nullableInt64Ptr(t.FileSize),
				boolInt(t.HasCover), t.Lyrics, t.AliasTitle, t.Genre,
				k, sid, t.SubsonicID, t.CoverID, t.Suffix, t.WebDAVPath, now,
			)
			if ex != nil {
				return ex
			}
			added++
		}
		if len(tracks) > 0 {
			query := `SELECT id FROM tracks WHERE source=? AND server_id=?`
			if src != nil && playlists == nil {
				// A failed playlist request cannot prove playlist-only songs have vanished.
				query += ` AND id NOT IN (SELECT pt.track_id FROM playlist_tracks pt JOIN playlists p ON p.id=pt.playlist_id WHERE p.source='subsonic' AND p.server_id=?2)`
			}
			old, e := tx.Query(query, k, sid)
			if e != nil {
				return e
			}
			for _, row := range old.Values {
				id := asString(row[0])
				if _, ok := seen[id]; !ok {
					if _, e := tx.Execute(`DELETE FROM tracks WHERE id=?`, id); e != nil {
						return e
					}
					removed++
				}
			}
		}
		if playlists != nil {
			live := make(map[string]bool, len(playlists))
			for _, p := range playlists {
				live[p.ID] = true
				if e := upsertRemotePlaylist(tx, k, sourceID, p.ID, p.Name, p.TrackIDs); e != nil {
					return e
				}
			}
			old, e := tx.Query(`SELECT id,remote_id FROM playlists WHERE source=? AND server_id=?`, k, sourceID)
			if e != nil {
				return e
			}
			for _, row := range old.Values {
				if !live[asString(row[1])] {
					if _, e := tx.Execute(`DELETE FROM playlists WHERE id=?`, asID(row[0])); e != nil {
						return e
					}
				}
			}
		}
		_, e := tx.Execute(`UPDATE `+k+`_sources SET last_sync=? WHERE id=?`, now, sourceID)
		return e
	})
	if err != nil {
		return 0, 0, err
	}
	return added, removed, nil
}

func (db *DB) UpdateTrackLyrics(ctx context.Context, trackID, lrc string) error {
	if strings.TrimSpace(trackID) == "" {
		return errors.New("library: empty track id")
	}
	_, err := db.Exec(ctx, `UPDATE tracks SET lyrics=? WHERE id=?`, lrc, trackID)
	return err
}

// UpsertRemotePlaylist persists a synced remote playlist (e.g. Subsonic) and its ordered track IDs.
func (db *DB) UpsertRemotePlaylist(ctx context.Context, source string, serverID int64, remoteID, name string, trackIDs []string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(remoteID) == "" {
		return nil
	}
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		return upsertRemotePlaylist(tx, source, serverID, remoteID, name, trackIDs)
	})
}

func upsertRemotePlaylist(tx *sqlite.Tx, source string, serverID int64, remoteID, name string, trackIDs []string) error {
	now := nowSeconds()
	rows, err := tx.Query(`SELECT id FROM playlists WHERE source=? AND server_id=? AND remote_id=?`, source, serverID, remoteID)
	if err != nil {
		return err
	}
	var plID int64
	if len(rows.Values) > 0 {
		plID = asID(rows.Values[0][0])
		if _, err := tx.Execute(`UPDATE playlists SET name=?, updated_at=? WHERE id=?`, name, now, plID); err != nil {
			return err
		}
		if _, err := tx.Execute(`DELETE FROM playlist_tracks WHERE playlist_id=?`, plID); err != nil {
			return err
		}
	} else {
		res, err := tx.Execute(`INSERT INTO playlists(name,created_at,updated_at,source,server_id,remote_id) VALUES(?,?,?,?,?,?)`, name, now, now, source, serverID, remoteID)
		if err != nil {
			return err
		}
		plID = res.LastInsertID
	}
	pos := 0
	for _, tid := range trackIDs {
		res, err := tx.Execute(`INSERT OR IGNORE INTO playlist_tracks(playlist_id,track_id,position,added_at) SELECT ?,?,?,? WHERE EXISTS(SELECT 1 FROM tracks WHERE id=? AND source=? AND server_id=?)`, plID, tid, pos, now, tid, source, fmt.Sprint(serverID))
		if err != nil {
			return err
		}
		if res.Changes > 0 {
			pos++
		}
	}
	return nil
}

// ArtistOverride holds user-edited artist metadata.
type ArtistOverride struct {
	Name      string
	Aliases   string
	Bio       string
	ImagePath string
}

func (db *DB) GetArtistOverride(ctx context.Context, name string) (ArtistOverride, bool) {
	rows, err := db.Query(ctx, `SELECT name,COALESCE(aliases,''),COALESCE(bio,''),COALESCE(image_path,'') FROM artist_overrides WHERE name=?`, name)
	if err != nil || len(rows.Values) == 0 {
		return ArtistOverride{}, false
	}
	r := rows.Values[0]
	rawAliases := asString(r[1])
	// Support both Project-Carminium JSON array aliases and legacy comma-separated text.
	if strings.HasPrefix(strings.TrimSpace(rawAliases), "[") {
		var arr []string
		if json.Unmarshal([]byte(rawAliases), &arr) == nil {
			rawAliases = strings.Join(arr, ", ")
		}
	}
	return ArtistOverride{Name: asString(r[0]), Aliases: rawAliases, Bio: asString(r[2]), ImagePath: asString(r[3])}, true
}

func (db *DB) SaveArtistOverride(ctx context.Context, ov ArtistOverride) error {
	if strings.TrimSpace(ov.Name) == "" {
		return errors.New("library: artist name is empty")
	}
	var encodedAliases string
	if raw := strings.TrimSpace(ov.Aliases); raw != "" {
		if strings.HasPrefix(raw, "[") {
			encodedAliases = raw
		} else {
			parts := strings.Split(raw, ",")
			list := make([]string, 0, len(parts))
			for _, p := range parts {
				if s := strings.TrimSpace(p); s != "" {
					list = append(list, s)
				}
			}
			if b, err := json.Marshal(list); err == nil {
				encodedAliases = string(b)
			}
		}
	}
	_, err := db.Exec(ctx,
		`INSERT INTO artist_overrides(name,aliases,bio,image_path,updated_at) VALUES(?,?,?,?,?)
		 ON CONFLICT(name) DO UPDATE SET aliases=excluded.aliases,bio=excluded.bio,image_path=excluded.image_path,updated_at=excluded.updated_at`,
		ov.Name, encodedAliases, ov.Bio, ov.ImagePath, nowSeconds(),
	)
	return err
}

// ArtistLink groups multiple artist spellings/identities under one unified name.
type ArtistLink struct {
	ID      int64
	Name    string
	Members []string
}

func (db *DB) ListArtistLinks(ctx context.Context) ([]ArtistLink, error) {
	rows, err := db.Query(ctx, `SELECT id,name,members FROM artist_links ORDER BY updated_at DESC,id`)
	if err != nil {
		return nil, err
	}
	out := make([]ArtistLink, 0, len(rows.Values))
	for _, r := range rows.Values {
		raw := strings.TrimSpace(asString(r[2]))
		var mem []string
		// Support both Project-Carminium JSON array and legacy newline-separated format.
		if strings.HasPrefix(raw, "[") {
			_ = json.Unmarshal([]byte(raw), &mem)
		} else {
			for _, p := range strings.Split(raw, "\n") {
				if s := strings.TrimSpace(p); s != "" {
					mem = append(mem, s)
				}
			}
		}
		out = append(out, ArtistLink{ID: asID(r[0]), Name: asString(r[1]), Members: mem})
	}
	return out, nil
}

func (db *DB) SaveArtistLink(ctx context.Context, name string, members []string) error {
	name = strings.TrimSpace(name)
	clean := make([]string, 0, len(members))
	for _, m := range members {
		if s := strings.TrimSpace(m); s != "" {
			clean = append(clean, s)
		}
	}
	if name == "" || len(clean) == 0 {
		return errors.New("library: invalid artist link")
	}
	now := nowSeconds()
	encoded, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO artist_links(name,members,created_at,updated_at) VALUES(?,?,?,?)`, name, string(encoded), now, now)
	return err
}

func (db *DB) DeleteArtistLink(ctx context.Context, id int64) error {
	_, err := db.Exec(ctx, `DELETE FROM artist_links WHERE id=?`, id)
	return err
}

// RoamDislike records a track or artist excluded from Roam mode.
type RoamDislike struct {
	Kind    string
	Name    string
	Display string
}

func (db *DB) AddRoamDislike(ctx context.Context, kind, name, display string) error {
	if strings.TrimSpace(kind) == "" || strings.TrimSpace(name) == "" {
		return nil
	}
	_, err := db.Exec(ctx, `INSERT INTO roam_dislikes(kind,name,display,added_at) VALUES(?,?,?,?) ON CONFLICT(kind,name) DO UPDATE SET display=excluded.display,added_at=excluded.added_at`, kind, name, display, nowSeconds())
	return err
}

func (db *DB) RemoveRoamDislike(ctx context.Context, kind, name string) error {
	_, err := db.Exec(ctx, `DELETE FROM roam_dislikes WHERE kind=? AND name=?`, kind, name)
	return err
}

func (db *DB) ListRoamDislikes(ctx context.Context) ([]RoamDislike, error) {
	rows, err := db.Query(ctx, `SELECT kind,name,COALESCE(display,name) FROM roam_dislikes ORDER BY added_at DESC`)
	if err != nil {
		return nil, err
	}
	out := make([]RoamDislike, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, RoamDislike{Kind: asString(r[0]), Name: asString(r[1]), Display: asString(r[2])})
	}
	return out, nil
}

func (db *DB) SaveTrackAlias(ctx context.Context, trackID, zhTitle, source string) error {
	if strings.TrimSpace(trackID) == "" || strings.TrimSpace(zhTitle) == "" {
		return nil
	}
	// Preserve embedded tracks.alias_title if already populated; always store translated title in track_aliases.
	_, _ = db.Exec(ctx, `UPDATE tracks SET alias_title=? WHERE id=? AND COALESCE(alias_title,'')=''`, zhTitle, trackID)
	_, err := db.Exec(ctx,
		`INSERT INTO track_aliases(track_id,zh_title,source,updated_at) VALUES(?,?,?,?)
		 ON CONFLICT(track_id) DO UPDATE SET zh_title=excluded.zh_title,source=excluded.source,updated_at=excluded.updated_at`,
		trackID, zhTitle, source, nowSeconds(),
	)
	return err
}

// CleanupOrphans removes tracks whose owning local folder or remote source no longer exists.
func (db *DB) CleanupOrphans(ctx context.Context) error {
	_, _ = db.Exec(ctx, `DELETE FROM tracks WHERE COALESCE(source,'local')='local' AND folder_id IS NOT NULL AND folder_id NOT IN (SELECT id FROM folders)`)
	_, _ = db.Exec(ctx, `DELETE FROM tracks WHERE source='subsonic' AND CAST(server_id AS INTEGER) NOT IN (SELECT id FROM subsonic_sources)`)
	_, _ = db.Exec(ctx, `DELETE FROM tracks WHERE source='webdav' AND CAST(server_id AS INTEGER) NOT IN (SELECT id FROM webdav_sources)`)
	_, _ = db.Exec(ctx, `DELETE FROM tracks WHERE source='smb' AND CAST(server_id AS INTEGER) NOT IN (SELECT id FROM smb_sources)`)
	_, _ = db.Exec(ctx, `DELETE FROM playlists WHERE source='subsonic' AND server_id IS NOT NULL AND server_id NOT IN (SELECT id FROM subsonic_sources)`)
	return nil
}

// YearlyStatItem represents a ranked entry in the yearly report.
type YearlyStatItem struct {
	Name  string
	Sub   string
	ID    string
	Count int
	DurMS int64
}

// YearlyReport holds full SQL-aggregated yearly statistics without history row caps.
type YearlyReport struct {
	Summary YearlySummary
	Artists []YearlyStatItem
	Albums  []YearlyStatItem
	Tracks  []YearlyStatItem
	Genres  []YearlyStatItem
	Monthly [12]int
}

func (db *DB) GetYearlyReport(ctx context.Context, year int) (YearlyReport, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	rep := YearlyReport{}
	sum, err := db.YearlySummary(ctx, year)
	if err != nil {
		return rep, err
	}
	rep.Summary = sum
	start := float64(time.Date(year, 1, 1, 0, 0, 0, 0, time.Local).Unix())
	end := float64(time.Date(year+1, 1, 1, 0, 0, 0, 0, time.Local).Unix())

	if rows, e := db.Query(ctx, `SELECT COALESCE(NULLIF(t.artist,''),'未知艺术家'), COUNT(*), COALESCE(SUM(t.duration_ms),0) FROM play_history h JOIN tracks t ON t.id=h.track_id WHERE h.played_at>=? AND h.played_at<? GROUP BY COALESCE(NULLIF(t.artist,''),'未知艺术家') ORDER BY COUNT(*) DESC LIMIT 10`, start, end); e == nil {
		for _, r := range rows.Values {
			rep.Artists = append(rep.Artists, YearlyStatItem{Name: asString(r[0]), Count: int(asID(r[1])), DurMS: asID(r[2])})
		}
	}
	if rows, e := db.Query(ctx, `SELECT COALESCE(NULLIF(t.album,''),'未知专辑'), COALESCE(NULLIF(t.album_artist,''),NULLIF(t.artist,''),''), MIN(t.id), COUNT(*), COALESCE(SUM(t.duration_ms),0) FROM play_history h JOIN tracks t ON t.id=h.track_id WHERE h.played_at>=? AND h.played_at<? AND COALESCE(t.album,'')!='' GROUP BY t.album, COALESCE(NULLIF(t.album_artist,''),NULLIF(t.artist,''),'') ORDER BY COUNT(*) DESC LIMIT 10`, start, end); e == nil {
		for _, r := range rows.Values {
			rep.Albums = append(rep.Albums, YearlyStatItem{Name: asString(r[0]), Sub: asString(r[1]), ID: asString(r[2]), Count: int(asID(r[3])), DurMS: asID(r[4])})
		}
	}
	if rows, e := db.Query(ctx, `SELECT t.id, COALESCE(NULLIF(t.title,''),t.path), COALESCE(t.artist,''), COUNT(*), COALESCE(SUM(t.duration_ms),0) FROM play_history h JOIN tracks t ON t.id=h.track_id WHERE h.played_at>=? AND h.played_at<? GROUP BY t.id ORDER BY COUNT(*) DESC LIMIT 15`, start, end); e == nil {
		for _, r := range rows.Values {
			rep.Tracks = append(rep.Tracks, YearlyStatItem{ID: asString(r[0]), Name: asString(r[1]), Sub: asString(r[2]), Count: int(asID(r[3])), DurMS: asID(r[4])})
		}
	}
	if rows, e := db.Query(ctx, `SELECT t.genre, COUNT(*) FROM play_history h JOIN tracks t ON t.id=h.track_id WHERE h.played_at>=? AND h.played_at<? AND COALESCE(t.genre,'')!='' GROUP BY t.genre ORDER BY COUNT(*) DESC LIMIT 10`, start, end); e == nil {
		for _, r := range rows.Values {
			rep.Genres = append(rep.Genres, YearlyStatItem{Name: asString(r[0]), Count: int(asID(r[1]))})
		}
	}
	if rows, e := db.Query(ctx, `SELECT CAST(strftime('%m', h.played_at, 'unixepoch', 'localtime') AS INTEGER), COUNT(*) FROM play_history h WHERE h.played_at>=? AND h.played_at<? GROUP BY 1`, start, end); e == nil {
		for _, r := range rows.Values {
			m := int(asID(r[0]))
			if m >= 1 && m <= 12 {
				rep.Monthly[m-1] = int(asID(r[1]))
			}
		}
	}
	return rep, nil
}

func (db *DB) ListRemoteSources(ctx context.Context) ([]RemoteSource, error) {
	rows, e := db.Query(ctx, `SELECT 'subsonic',id,name,server_url,username,'','','',COALESCE(protocol_mode,'subsonic'),added_at,last_sync FROM subsonic_sources UNION ALL SELECT 'webdav',id,name,server_url,username,'','','','webdav',added_at,last_sync FROM webdav_sources UNION ALL SELECT 'smb',id,name,'',username,host,share_name,domain,'smb',added_at,last_sync FROM smb_sources ORDER BY name COLLATE NOCASE,id`)
	if e != nil {
		return nil, e
	}
	out := make([]RemoteSource, 0, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) >= 11 {
			out = append(out, RemoteSource{Kind: asString(r[0]), ID: asID(r[1]), Name: asString(r[2]), ServerURL: asString(r[3]), Username: asString(r[4]), Host: asString(r[5]), ShareName: asString(r[6]), Domain: asString(r[7]), ProtocolMode: asString(r[8]), AddedAt: asFloat(r[9]), LastSync: numberPtr(r[10])})
		}
	}
	return out, nil
}
func (db *DB) RemoteSourceSummaries(ctx context.Context) ([]RemoteSourceSummary, error) {
	all, e := db.ListRemoteSources(ctx)
	if e != nil {
		return nil, e
	}
	out := make([]RemoteSourceSummary, 0, len(all))
	for _, s := range all {
		endpoint := s.ServerURL
		if s.Kind == "smb" {
			endpoint = s.Host + "/" + s.ShareName
		}
		out = append(out, RemoteSourceSummary{Kind: s.Kind, ID: s.ID, Name: s.Name, Endpoint: endpoint, Username: s.Username, Configured: s.Name != "", LastSync: s.LastSync, ProtocolMode: s.ProtocolMode})
	}
	return out, nil
}

func sourceKind(k string) (string, error) {
	k = strings.ToLower(strings.TrimSpace(k))
	if k != "subsonic" && k != "webdav" && k != "smb" {
		return "", errors.New("library: unsupported remote source kind")
	}
	return k, nil
}
func folderFromRow(r []any) Folder {
	f := Folder{}
	if len(r) > 0 {
		f.ID = asID(r[0])
	}
	if len(r) > 1 {
		f.Path = asString(r[1])
	}
	if len(r) > 2 {
		f.AddedAt = asFloat(r[2])
	}
	if len(r) > 3 {
		if x, ok := asNumber(r[3]); ok {
			f.LastScan = &x
		}
	}
	if len(r) > 4 {
		f.Kind = asString(r[4])
	}
	return f
}
func trackFromRow(r []any) Track {
	t := Track{}
	if len(r) > 0 {
		t.ID = asString(r[0])
	}
	if len(r) > 1 {
		t.Path = asString(r[1])
	}
	if len(r) > 2 {
		if x, ok := asInt(r[2]); ok {
			t.FolderID = &x
		}
	}
	if len(r) > 3 {
		t.Title = asString(r[3])
	}
	if len(r) > 4 {
		t.Artist = asString(r[4])
	}
	if len(r) > 5 {
		t.Album = asString(r[5])
	}
	if len(r) > 6 {
		t.AlbumArtist = asString(r[6])
	}
	if len(r) > 7 {
		if x, ok := asInt(r[7]); ok {
			z := int(x)
			t.TrackNumber = &z
		}
	}
	if len(r) > 8 {
		if x, ok := asInt(r[8]); ok {
			z := int(x)
			t.DiscNumber = &z
		}
	}
	if len(r) > 9 {
		if x, ok := asInt(r[9]); ok {
			z := int(x)
			t.Year = &z
		}
	}
	if len(r) > 10 {
		if x, ok := asInt(r[10]); ok {
			t.DurationMS = &x
		}
	}
	if len(r) > 11 {
		if x, ok := asInt(r[11]); ok {
			t.FileSize = &x
		}
	}
	if len(r) > 12 {
		t.HasCover = asID(r[12]) != 0
	}
	if len(r) > 13 {
		t.Lyrics = asString(r[13])
	}
	if len(r) > 14 {
		t.AliasTitle = asString(r[14])
	}
	if len(r) > 15 {
		t.AddedAt = asFloat(r[15])
	}
	if len(r) > 16 {
		t.Genre = asString(r[16])
	}
	if len(r) > 17 {
		t.Source = asString(r[17])
	}
	if len(r) > 18 {
		t.ServerID = asString(r[18])
	}
	if len(r) > 19 {
		t.SubsonicID = asString(r[19])
	}
	if len(r) > 20 {
		t.CoverID = asString(r[20])
	}
	if len(r) > 21 {
		t.Suffix = asString(r[21])
	}
	if len(r) > 22 {
		t.WebDAVPath = asString(r[22])
	}
	return t
}
func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func asID(v any) int64 {
	if x, ok := asInt(v); ok {
		return x
	}
	return 0
}
func asInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	}
	return 0, false
}
func asFloat(v any) float64 {
	if x, ok := asNumber(v); ok {
		return x
	}
	return 0
}
func asNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	}
	return 0, false
}
func numberPtr(v any) *float64 {
	if x, ok := asNumber(v); ok {
		return &x
	}
	return nil
}

func nullableIntPtr(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullableInt64Ptr(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}
