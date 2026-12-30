package cache

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicWriteAndProtectedEviction(t *testing.T) {
	s, err := New(t.TempDir(), 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteAtomic(context.Background(), "one.bin", bytes.NewReader([]byte("1234"))); err != nil {
		t.Fatal(err)
	}
	s.MarkActive("one.bin", true)
	if _, err := s.WriteAtomic(context.Background(), "two.bin", bytes.NewReader([]byte("5678"))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, "one.bin")); err != nil {
		t.Fatalf("active file evicted: %v", err)
	}
	if _, err := s.Read("two.bin"); err == nil {
		t.Fatal("expected oldest inactive file to be evicted")
	}
	if _, err := s.WriteAtomic(context.Background(), "nested/three.bin", bytes.NewReader([]byte("x"))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, ".part-leftover")); !os.IsNotExist(err) {
		t.Fatalf("temporary file remains: %v", err)
	}
}
