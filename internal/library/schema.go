package library

// SchemaSQL is the durable Carminium library schema. Keep table and column names
// stable: existing library.db files are opened by these names on upgrades.
const SchemaSQL = `
CREATE TABLE IF NOT EXISTS folders (
 id INTEGER PRIMARY KEY AUTOINCREMENT, path TEXT UNIQUE NOT NULL,
 added_at REAL NOT NULL, last_scan REAL, kind TEXT DEFAULT 'folder'
);
CREATE TABLE IF NOT EXISTS tracks (
 id TEXT PRIMARY KEY, path TEXT UNIQUE NOT NULL,
 folder_id INTEGER REFERENCES folders(id) ON DELETE CASCADE,
 title TEXT, artist TEXT, album TEXT, album_artist TEXT,
 track_number INTEGER, disc_number INTEGER, year INTEGER, duration_ms INTEGER,
 file_size INTEGER, has_cover INTEGER DEFAULT 0, lyrics TEXT, alias_title TEXT,
 added_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS liked_tracks (
 track_id TEXT PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE, liked_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS liked_artists (
 name TEXT PRIMARY KEY, liked_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS liked_albums (
 album TEXT NOT NULL, album_artist TEXT NOT NULL DEFAULT '', liked_at REAL NOT NULL,
 PRIMARY KEY (album, album_artist)
);
CREATE TABLE IF NOT EXISTS play_history (
 id INTEGER PRIMARY KEY AUTOINCREMENT, track_id TEXT NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
 played_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS playlists (
 id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, created_at REAL NOT NULL, updated_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS playlist_tracks (
 playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
 track_id TEXT NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
 position INTEGER NOT NULL, added_at REAL NOT NULL, PRIMARY KEY (playlist_id, position)
);
CREATE TABLE IF NOT EXISTS subsonic_sources (
 id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, server_url TEXT NOT NULL,
 username TEXT NOT NULL, password TEXT NOT NULL, protocol_mode TEXT NOT NULL DEFAULT 'subsonic',
 added_at REAL NOT NULL, last_sync REAL
);
CREATE TABLE IF NOT EXISTS webdav_sources (
 id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, server_url TEXT NOT NULL,
 username TEXT NOT NULL, password TEXT NOT NULL, added_at REAL NOT NULL, last_sync REAL
);
CREATE TABLE IF NOT EXISTS smb_sources (
 id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, host TEXT NOT NULL,
 share_name TEXT NOT NULL, username TEXT NOT NULL, password TEXT NOT NULL,
 domain TEXT NOT NULL DEFAULT '', added_at REAL NOT NULL, last_sync REAL
);
CREATE TABLE IF NOT EXISTS cover_colors (
 track_id TEXT PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE, colors TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS artist_overrides (
 name TEXT PRIMARY KEY, aliases TEXT, bio TEXT, image_path TEXT, updated_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS track_aliases (
 track_id TEXT PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE,
 zh_title TEXT, source TEXT, custom TEXT, updated_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS artist_links (
 id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, members TEXT NOT NULL,
 created_at REAL NOT NULL, updated_at REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artist_links_updated ON artist_links(updated_at DESC);
CREATE TABLE IF NOT EXISTS external_tracks (
 id TEXT PRIMARY KEY, path TEXT NOT NULL, title TEXT, artist TEXT, album TEXT,
 album_artist TEXT, duration_ms INTEGER, file_size INTEGER, has_cover INTEGER DEFAULT 0,
 lyrics TEXT, added_at REAL NOT NULL
);
CREATE TABLE IF NOT EXISTS external_plays (
 id INTEGER PRIMARY KEY AUTOINCREMENT, track_id TEXT NOT NULL, played_at REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_external_plays_time ON external_plays(played_at DESC);
CREATE INDEX IF NOT EXISTS idx_external_plays_track ON external_plays(track_id);
CREATE TABLE IF NOT EXISTS roam_dislikes (
 kind TEXT NOT NULL, name TEXT NOT NULL, display TEXT, added_at REAL NOT NULL,
 PRIMARY KEY (kind, name)
);
`

// ProfileSchemaSQL is intentionally in the same database as the library. The
// payload is compressed by the analysis service and is opaque to this package.
const ProfileSchemaSQL = `
CREATE TABLE IF NOT EXISTS track_profiles (
 track_id TEXT PRIMARY KEY, version INTEGER NOT NULL, source_hash TEXT NOT NULL,
 analyzed_at REAL NOT NULL, cost_ms INTEGER, bytes INTEGER, payload BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_track_profiles_version ON track_profiles(version);
`

// Legacy columns are additive only. Existing rows are never reset or deleted
// by schema setup; callers decide when orphan cleanup is safe.
var schemaMigrations = []string{
	`ALTER TABLE tracks ADD COLUMN album_artist TEXT`,
	`ALTER TABLE tracks ADD COLUMN disc_number INTEGER`,
	`ALTER TABLE tracks ADD COLUMN lyrics TEXT`,
	`ALTER TABLE tracks ADD COLUMN alias_title TEXT`,
	`ALTER TABLE tracks ADD COLUMN genre TEXT`,
	`ALTER TABLE playlists ADD COLUMN created_at REAL NOT NULL DEFAULT 0`,
	`ALTER TABLE playlists ADD COLUMN updated_at REAL NOT NULL DEFAULT 0`,
	`ALTER TABLE tracks ADD COLUMN source TEXT`,
	`ALTER TABLE tracks ADD COLUMN server_id TEXT`,
	`ALTER TABLE tracks ADD COLUMN subsonic_id TEXT`,
	`ALTER TABLE tracks ADD COLUMN cover_id TEXT`,
	`ALTER TABLE tracks ADD COLUMN suffix TEXT`,
	`ALTER TABLE playlists ADD COLUMN source TEXT DEFAULT 'local'`,
	`ALTER TABLE playlists ADD COLUMN server_id INTEGER`,
	`ALTER TABLE playlists ADD COLUMN remote_id TEXT`,
	`ALTER TABLE playlists ADD COLUMN remote_changed TEXT`,
	`ALTER TABLE playlists ADD COLUMN cover_art_id TEXT`,
	`ALTER TABLE playlists ADD COLUMN owner TEXT`,
	`ALTER TABLE playlists ADD COLUMN owner_email TEXT`,
	`ALTER TABLE tracks ADD COLUMN webdav_path TEXT`,
	`ALTER TABLE folders ADD COLUMN kind TEXT DEFAULT 'folder'`,
	`ALTER TABLE subsonic_sources ADD COLUMN protocol_mode TEXT NOT NULL DEFAULT 'subsonic'`,
}
