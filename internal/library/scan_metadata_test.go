package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanFolderExtensionsIDsAndEmptyGuard(t *testing.T) {
	db := openTestDB(t)
	root := t.TempDir()
	for _, name := range []string{"a.mp3", "b.WAV", "skip.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("not audio"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := db.ScanFolder(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 2 {
		t.Fatalf("total=%d", got.Total)
	}
	rows, err := db.Query(context.Background(), `SELECT id,path FROM tracks ORDER BY path`)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.Values) != 2 {
		t.Fatalf("tracks=%d", len(rows.Values))
	}
	for _, row := range rows.Values {
		p, _ := row[1].(string)
		id, _ := row[0].(string)
		if id != PathID(p) {
			t.Errorf("id %q != path hash %q", id, PathID(p))
		}
	}
	if _, err := db.Exec(context.Background(), `DELETE FROM tracks`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(context.Background(), `INSERT INTO tracks(id,path,folder_id,added_at) SELECT ?,path,id,? FROM folders LIMIT 1`, "old", 1); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "a.mp3")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "b.WAV")); err != nil {
		t.Fatal(err)
	}
	got, err = db.ScanFolder(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Removed != 0 {
		t.Fatalf("empty scan removed=%d", got.Removed)
	}
	rows, err = db.Query(context.Background(), `SELECT count(*) FROM tracks`)
	if err != nil || len(rows.Values) != 1 || rows.Values[0][0].(int64) != 1 {
		t.Fatalf("empty guard rows=%v err=%v", rows.Values, err)
	}
}

func TestMetadataSidecarPrecedence(t *testing.T) {
	p := filepath.Join(t.TempDir(), "song.wav")
	if err := os.WriteFile(p, []byte("not wav"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(p), "song.lrc"), []byte("[00:01.00]sidecar"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := ReadMetadata(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if m.Lyrics != "[00:01.00]sidecar" {
		t.Fatalf("lyrics=%q", m.Lyrics)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(p), "song.ttml"), []byte{0xff, 0xfe, '<', 0, 't', 0, 't', 0, '/', 0, '>', 0}, 0600); err != nil {
		t.Fatal(err)
	}
	c := newScanCompanions()
	entries, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		c.add(filepath.Join(filepath.Dir(p), e.Name()), e)
	}
	if got := c.lyrics(p); got != "<tt/>" {
		t.Fatalf("expected preferred UTF-16 sidecar, got %q", got)
	}
}
