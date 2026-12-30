package library

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

var ErrSQLiteUnavailable = errors.New("library: SQLite native module unavailable")

// Track is the stable local-track record shared with playback and UI services.
type Track struct {
	ID          string  `json:"id"`
	Path        string  `json:"path"`
	FolderID    *int64  `json:"folder_id,omitempty"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	Album       string  `json:"album"`
	AlbumArtist string  `json:"album_artist"`
	TrackNumber *int    `json:"track_number,omitempty"`
	DiscNumber  *int    `json:"disc_number,omitempty"`
	Year        *int    `json:"year,omitempty"`
	DurationMS  *int64  `json:"duration_ms,omitempty"`
	FileSize    *int64  `json:"file_size,omitempty"`
	HasCover    bool    `json:"has_cover"`
	Lyrics      string  `json:"lyrics"`
	AliasTitle  string  `json:"alias_title"`
	Genre       string  `json:"genre,omitempty"`
	Source      string  `json:"source,omitempty"`
	ServerID    string  `json:"server_id,omitempty"`
	SubsonicID  string  `json:"subsonic_id,omitempty"`
	CoverID     string  `json:"cover_id,omitempty"`
	Suffix      string  `json:"suffix,omitempty"`
	WebDAVPath  string  `json:"webdav_path,omitempty"`
	AddedAt     float64 `json:"added_at"`
}

type Folder struct {
	ID       int64    `json:"id"`
	Path     string   `json:"path"`
	AddedAt  float64  `json:"added_at"`
	LastScan *float64 `json:"last_scan,omitempty"`
	Kind     string   `json:"kind"`
}

type CoverFetcher func(ctx context.Context, trackID, source, serverID, coverID string) ([]byte, error)

type DB struct {
	conn         *sqlite.DB
	coverFetcher CoverFetcher
}

// SetCoverFetcher registers an optional callback used to fetch remote artwork (e.g. Subsonic getCoverArt).
func (db *DB) SetCoverFetcher(fn CoverFetcher) {
	if db != nil {
		db.coverFetcher = fn
	}
}

// Open creates a library connection and applies only additive schema changes.
func Open(ctx context.Context, path string) (*DB, error) {
	if path == "" {
		return nil, errors.New("library: database path is empty")
	}
	conn, err := sqlite.Open(ctx, path, sqlite.OpenOptions{BusyTimeout: 10 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSQLiteUnavailable, err)
	}
	db := &DB{conn: conn}
	if err := db.initialize(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return db, nil
}

func OpenMemory(ctx context.Context) (*DB, error) { return Open(ctx, ":memory:") }

func (db *DB) initialize(ctx context.Context) error {
	for _, statement := range splitStatements(SchemaSQL) {
		if _, err := db.conn.Execute(ctx, statement); err != nil {
			return fmt.Errorf("library: create schema: %w", err)
		}
	}
	for _, statement := range splitStatements(ProfileSchemaSQL) {
		if _, err := db.conn.Execute(ctx, statement); err != nil {
			return fmt.Errorf("library: create profile schema: %w", err)
		}
	}
	// PRAGMA settings mirror the old better-sqlite3 connection. Each is a
	// separate statement because the plugin deliberately accepts one statement.
	for _, pragma := range []string{
		`PRAGMA journal_mode = WAL`, `PRAGMA synchronous = NORMAL`,
		`PRAGMA busy_timeout = 10000`, `PRAGMA foreign_keys = ON`, `PRAGMA cache_size = -2000`,
	} {
		if _, err := db.conn.Execute(ctx, pragma); err != nil {
			return fmt.Errorf("library: configure SQLite (%s): %w", pragma, err)
		}
	}
	for _, migration := range schemaMigrations {
		if _, err := db.conn.Execute(ctx, migration); err != nil && !isDuplicateColumn(err) {
			return fmt.Errorf("library: migrate schema: %w", err)
		}
	}
	return nil
}

func splitStatements(sql string) []string {
	parts := strings.Split(sql, ";")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if statement := strings.TrimSpace(part); statement != "" {
			out = append(out, statement)
		}
	}
	return out
}

func isDuplicateColumn(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "duplicate column") || strings.Contains(text, "already exists")
}

func (db *DB) Close() error {
	if db == nil || db.conn == nil {
		return nil
	}
	return db.conn.Close()
}

func (db *DB) Exec(ctx context.Context, query string, args ...any) (sqlite.Result, error) {
	if db == nil || db.conn == nil {
		return sqlite.Result{}, sqlite.ErrClosed
	}
	return db.conn.Execute(ctx, query, args...)
}

func (db *DB) Query(ctx context.Context, query string, args ...any) (sqlite.Rows, error) {
	if db == nil || db.conn == nil {
		return sqlite.Rows{}, sqlite.ErrClosed
	}
	return db.conn.Query(ctx, query, args...)
}

func (db *DB) Transaction(ctx context.Context, statements []sqlite.Statement) ([]sqlite.Result, error) {
	if db == nil || db.conn == nil {
		return nil, sqlite.ErrClosed
	}
	return db.conn.Transaction(ctx, statements)
}

func (db *DB) TransactionFunc(ctx context.Context, fn func(*sqlite.Tx) error) error {
	if db == nil || db.conn == nil {
		return sqlite.ErrClosed
	}
	return db.conn.TransactionFunc(ctx, fn)
}

func (db *DB) SQLite() *sqlite.DB {
	if db == nil {
		return nil
	}
	return db.conn
}
