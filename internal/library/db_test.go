package library

import (
	"context"
	"errors"
	"testing"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := OpenMemory(context.Background())
	if err != nil {
		if errors.Is(err, ErrSQLiteUnavailable) {
			t.Skipf("SQLite native module unavailable: %v", err)
		}
		t.Fatalf("open SQLite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestSchemaCreatesLibraryAndProfiles(t *testing.T) {
	db := openTestDB(t)
	rows, err := db.Query(context.Background(), `SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, row := range rows.Values {
		if len(row) == 1 {
			if name, ok := row[0].(string); ok {
				seen[name] = true
			}
		}
	}
	for _, name := range []string{"folders", "tracks", "liked_tracks", "playlists", "track_profiles"} {
		if !seen[name] {
			t.Errorf("schema missing table %q", name)
		}
	}
	indexes, err := db.Query(context.Background(), `SELECT name FROM sqlite_master WHERE type='index' AND name=?`, "idx_track_profiles_version")
	if err != nil {
		t.Fatal(err)
	}
	if len(indexes.Values) != 1 {
		t.Fatalf("track profile version index missing")
	}
}

func TestSchemaIsAdditiveForExistingTrack(t *testing.T) {
	db := openTestDB(t)
	_, err := db.Exec(context.Background(), `INSERT INTO folders(path, added_at) VALUES (?, ?)`, "music", 1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(context.Background(), `INSERT INTO tracks(id, path, folder_id, added_at) VALUES (?, ?, ?, ?)`, "track-1", "music/a.wav", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(context.Background(), `SELECT id, path FROM tracks WHERE id=?`, "track-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.Values) != 1 || rows.Values[0][0] != "track-1" || rows.Values[0][1] != "music/a.wav" {
		t.Fatalf("existing track was not preserved: %#v", rows.Values)
	}
}
