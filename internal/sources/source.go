// Package sources defines typed interfaces and network clients for music sources.
package sources

import (
	"context"
	"errors"
	"io"
	"time"
)

// Track is the stable track contract shared by source and player callers.
type Track struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Artist      string        `json:"artist"`
	Album       string        `json:"album"`
	AlbumArtist string        `json:"album_artist,omitempty"`
	Path        string        `json:"path,omitempty"`
	Duration    time.Duration `json:"duration,omitempty"`
	TrackNumber int           `json:"track_number,omitempty"`
	DiscNumber  int           `json:"disc_number,omitempty"`
	Year        int           `json:"year,omitempty"`
	Genre       string        `json:"genre,omitempty"`
	CoverArtID  string        `json:"cover_art_id,omitempty"`
	Suffix      string        `json:"suffix,omitempty"`
	BitRate     int           `json:"bit_rate,omitempty"`
	Size        int64         `json:"size,omitempty"`
	Source      string        `json:"source,omitempty"`
}

// Album is a source album summary.
type Album struct {
	ID, Name, Artist, CoverArtID string
	Year                         int
	Tracks                       []Track
}

// Artist is a source artist summary.
type Artist struct {
	ID, Name, CoverArtID string
	AlbumCount           int
}

// Playlist is a source playlist summary.
type Playlist struct {
	ID, Name  string
	Tracks    []Track
	SongCount int
	Duration  time.Duration
}

// SearchResult groups typed source search results.
type SearchResult struct {
	Artists []Artist
	Albums  []Album
	Tracks  []Track
}

// Lyrics is a source lyric response. Text may be LRC or plain text.
type Lyrics struct {
	Text   string
	Synced bool
	Source string
}

// Capabilities declares operations supported by a source.
type Capabilities struct{ Search, Browse, Stream, Lyrics, Like, Playlists, History, Settings, Account bool }

// Source is the typed contract used by app/player; it intentionally has no dynamic dispatch.
type Source interface {
	Name() string
	Capabilities() Capabilities
	Search(context.Context, string) (SearchResult, error)
	Browse(context.Context, string) ([]Track, error)
	Stream(context.Context, Track) (io.ReadCloser, error)
	Lyrics(context.Context, Track) (Lyrics, error)
}

var ErrUnsupported = errors.New("source operation unsupported")

// HTTPError records an HTTP status without including request credentials.
type HTTPError struct {
	Status    int
	Operation string
}

func (e *HTTPError) Error() string {
	if e.Operation == "" {
		return "HTTP request failed"
	}
	return e.Operation + ": HTTP request failed"
}
