package cache

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestTraversalClearSubdirAndMigrate(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := New(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteAtomic(ctx, "../escape.txt", bytes.NewReader([]byte("x"))); err == nil {
		t.Fatal("WriteAtomic accepted path traversal")
	}
	if _, err := s.WriteAtomic(ctx, CoverCache+"/a.jpg", bytes.NewReader([]byte("cover"))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteAtomic(ctx, StreamCache+"/s.mp3", bytes.NewReader([]byte("audio"))); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearSubdir(ctx, StreamCache); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Path(StreamCache + "/s.mp3")); !os.IsNotExist(err) {
		t.Fatal("ClearSubdir did not delete stream cache file")
	}
	if _, err := os.Stat(s.Path(CoverCache + "/a.jpg")); err != nil {
		t.Fatalf("ClearSubdir touched unrelated CoverCache: %v", err)
	}

	destRoot := filepath.Join(t.TempDir(), "migrated")
	dest, err := New(destRoot, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if err := dest.Migrate(ctx, root); err != nil {
		t.Fatal(err)
	}
	if b, err := dest.Read(CoverCache + "/a.jpg"); err != nil || string(b) != "cover" {
		t.Fatalf("Migrate lost cover file: %q err=%v", string(b), err)
	}
}
