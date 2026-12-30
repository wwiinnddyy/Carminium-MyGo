package cache

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

var ErrPermission = errors.New("cache: permission denied")

// Legacy directory names are kept for compatibility with existing Carminium data.
const (
	CoverCache     = "cover_cache"
	SubsonicCovers = "subsonic_covers"
	ArtistImages   = "carminium-artist-images"
	StreamCache    = "stream_cache"
)

var knownSubdirs = []string{CoverCache, SubsonicCovers, ArtistImages, StreamCache}

type Store struct {
	Root     string
	MaxBytes int64
	mu       sync.Mutex
	active   map[string]struct{}
}

func New(root string, maxBytes int64) (*Store, error) {
	if root == "" {
		return nil, errors.New("cache: root is empty")
	}
	s := &Store{Root: root, MaxBytes: maxBytes, active: map[string]struct{}{}}
	if e := os.MkdirAll(root, 0o755); e != nil {
		return nil, fmt.Errorf("%w: %v", ErrPermission, e)
	}
	return s, nil
}

func (s *Store) Path(name string) string { return filepath.Join(s.Root, name) }

func (s *Store) MarkActive(key string, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	norm := filepath.ToSlash(filepath.Clean(key))
	if active {
		s.active[norm] = struct{}{}
	} else {
		delete(s.active, norm)
	}
}

func (s *Store) WriteAtomic(ctx context.Context, name string, r io.Reader) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if name == "" || !filepath.IsLocal(filepath.FromSlash(name)) {
		return 0, errors.New("cache: invalid name")
	}
	p := s.Path(filepath.FromSlash(name))
	if e := os.MkdirAll(filepath.Dir(p), 0o755); e != nil {
		return 0, fmt.Errorf("%w: %v", ErrPermission, e)
	}
	tmp, e := os.CreateTemp(filepath.Dir(p), ".part-")
	if e != nil {
		return 0, fmt.Errorf("%w: %v", ErrPermission, e)
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		tmp.Close()
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	n, e := io.Copy(tmp, r)
	if e == nil {
		e = tmp.Sync()
	}
	if ce := tmp.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return n, e
	}
	if e = os.Rename(tmpName, p); e != nil {
		return n, fmt.Errorf("cache: atomic rename: %w", e)
	}
	ok = true
	return n, s.Evict(ctx)
}

func (s *Store) Read(name string) ([]byte, error) {
	if name == "" || !filepath.IsLocal(filepath.FromSlash(name)) {
		return nil, errors.New("cache: invalid name")
	}
	return os.ReadFile(s.Path(filepath.FromSlash(name)))
}

func (s *Store) Size() int64 {
	var total int64
	_ = filepath.Walk(s.Root, func(_ string, i os.FileInfo, e error) error {
		if e == nil && i.Mode().IsRegular() {
			total += i.Size()
		}
		return nil
	})
	return total
}

func (s *Store) Evict(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.MaxBytes <= 0 {
		return nil
	}
	type ent struct {
		p    string
		size int64
		mod  int64
	}
	var es []ent
	_ = filepath.Walk(s.Root, func(p string, i os.FileInfo, e error) error {
		if e == nil && i.Mode().IsRegular() && !strings.HasPrefix(i.Name(), ".part-") {
			es = append(es, ent{p, i.Size(), i.ModTime().UnixNano()})
		}
		return nil
	})
	var total int64
	for _, e := range es {
		total += e.size
	}
	if total <= s.MaxBytes {
		return nil
	}
	sort.Slice(es, func(i, j int) bool { return es[i].mod < es[j].mod })
	target := int64(float64(s.MaxBytes) * 0.9)
	for _, e := range es {
		if total <= target {
			break
		}
		rel, _ := filepath.Rel(s.Root, e.p)
		if _, ok := s.active[filepath.ToSlash(rel)]; ok {
			continue
		}
		if er := os.Remove(e.p); er != nil && !os.IsNotExist(er) {
			return fmt.Errorf("cache: evict %s: %w", rel, er)
		}
		total -= e.size
		if er := ctx.Err(); er != nil {
			return er
		}
	}
	return nil
}

func (s *Store) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, e := os.ReadDir(s.Root)
	if e != nil {
		return fmt.Errorf("%w: %v", ErrPermission, e)
	}
	for _, x := range entries {
		if e = os.RemoveAll(filepath.Join(s.Root, x.Name())); e != nil {
			return fmt.Errorf("%w: %v", ErrPermission, e)
		}
	}
	return nil
}

// ClearSubdir deletes only a single cache subdirectory (e.g. stream_cache) so
// clearing stream cache never wipes covers or artist images.
func (s *Store) ClearSubdir(ctx context.Context, subdir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if subdir == "" || !filepath.IsLocal(filepath.FromSlash(subdir)) {
		return errors.New("cache: invalid subdir")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target := s.Path(filepath.FromSlash(subdir))
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("%w: %v", ErrPermission, err)
	}
	return os.MkdirAll(target, 0o755)
}

// Migrate moves only the four known Carminium cache subdirectories atomically
// where possible, falling back to recursive copy+remove across volumes.
func (s *Store) Migrate(ctx context.Context, legacy string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if legacy == "" || filepath.Clean(legacy) == filepath.Clean(s.Root) {
		return nil
	}
	if _, err := os.Stat(legacy); os.IsNotExist(err) {
		return nil
	}
	if e := os.MkdirAll(s.Root, 0o755); e != nil {
		return fmt.Errorf("%w: %v", ErrPermission, e)
	}
	for _, name := range knownSubdirs {
		if err := ctx.Err(); err != nil {
			return err
		}
		src := filepath.Join(legacy, name)
		dst := filepath.Join(s.Root, name)
		if _, err := os.Stat(src); os.IsNotExist(err) {
			continue
		}
		if _, e := os.Stat(dst); e == nil {
			continue
		}
		if e := os.Rename(src, dst); e != nil {
			// Cross-volume fallback: copy recursively then remove source.
			if ce := copyDirRecursive(ctx, src, dst); ce != nil {
				return fmt.Errorf("cache: migrate %s: %w", name, ce)
			}
			_ = os.RemoveAll(src)
		}
	}
	return nil
}

func copyDirRecursive(ctx context.Context, src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}
