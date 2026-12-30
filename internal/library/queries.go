package library

import (
	"context"
	"fmt"
	"strings"
)

// Album and Artist are aggregate views used by native UI clients.
type Album struct {
	Album               string   `json:"album"`
	AlbumArtist         string   `json:"album_artist"`
	TrackCount          int      `json:"track_count"`
	Years               string   `json:"years,omitempty"`
	CoverTrackID        string   `json:"cover_track_id,omitempty"`
	Year                int      `json:"year,omitempty"`
	ArtistCount         int      `json:"artist_count"`
	AlbumArtists        []string `json:"album_artists"`
	MetadataAlbumArtist string   `json:"metadata_album_artist"`
	ExtraArtistCount    int      `json:"extra_artist_count"`
	TrackIndexes        []int    `json:"-"`
}
type Artist struct {
	Artist       string   `json:"artist"`
	TrackCount   int      `json:"track_count"`
	AlbumCount   int      `json:"album_count"`
	CoverTrackID string   `json:"cover_track_id,omitempty"`
	MemberNames  []string `json:"member_names,omitempty"`
	ArtistLinkID int64    `json:"artist_link_id,omitempty"`
	OverrideAt   float64  `json:"override_at,omitempty"`
}

func (db *DB) GetTracks(ctx context.Context) ([]Track, error) { return db.GetTracksWhere(ctx, "", nil) }
func (db *DB) GetTracksWhere(ctx context.Context, where string, args []any) ([]Track, error) {
	q := `SELECT id,path,folder_id,title,artist,album,album_artist,track_number,disc_number,year,duration_ms,file_size,has_cover,lyrics,alias_title,added_at,COALESCE(genre,''),COALESCE(source,'local'),COALESCE(server_id,''),COALESCE(subsonic_id,''),COALESCE(cover_id,''),COALESCE(suffix,''),COALESCE(webdav_path,'') FROM tracks`
	if strings.TrimSpace(where) != "" {
		q += " WHERE " + where
	}
	q += " ORDER BY title COLLATE NOCASE"
	rows, e := db.Query(ctx, q, args...)
	if e != nil {
		return nil, e
	}
	out := make([]Track, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, trackFromRow(r))
	}
	return out, nil
}
func (db *DB) GetAlbums(ctx context.Context) ([]Album, error) {
	return db.albumSummaries(ctx)
}
func (db *DB) GetArtists(ctx context.Context) ([]Artist, error) {
	return db.artistSummaries(ctx)
}
func (db *DB) SearchTracks(ctx context.Context, query string) ([]Track, error) {
	needle := strings.TrimSpace(query)
	if needle == "" {
		return db.GetTracks(ctx)
	}
	return db.GetTracksWhere(ctx, `instr(lower(title),lower(?)) OR instr(lower(artist),lower(?)) OR instr(lower(album),lower(?)) OR instr(lower(album_artist),lower(?)) OR instr(lower(alias_title),lower(?)) OR EXISTS(SELECT 1 FROM track_aliases a WHERE a.track_id=tracks.id AND (instr(lower(a.zh_title),lower(?)) OR instr(lower(a.custom),lower(?))))`, []any{needle, needle, needle, needle, needle, needle, needle})
}
func (db *DB) SetTrackLiked(ctx context.Context, id string, liked bool) error {
	if id == "" {
		return fmt.Errorf("library: empty track id")
	}
	if liked {
		_, e := db.Exec(ctx, `INSERT INTO liked_tracks(track_id,liked_at) VALUES(?,?) ON CONFLICT(track_id) DO UPDATE SET liked_at=excluded.liked_at`, id, nowSeconds())
		return e
	}
	_, e := db.Exec(ctx, `DELETE FROM liked_tracks WHERE track_id=?`, id)
	return e
}
func (db *DB) SetPlaylistTrack(ctx context.Context, playlistID int64, trackID string, position int) error {
	_, e := db.Exec(ctx, `INSERT INTO playlist_tracks(playlist_id,track_id,position,added_at) VALUES(?,?,?,?)`, playlistID, trackID, position, nowSeconds())
	return e
}
func asInt64Bool(v any) bool { x, ok := asInt64(v); return ok && x != 0 }
