package player

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type CacheEntry struct {
	Key        string    `json:"key"`
	Source     string    `json:"source,omitempty"`
	ID         string    `json:"id,omitempty"`
	Quality    string    `json:"quality,omitempty"`
	Size       int64     `json:"size"`
	LastAccess time.Time `json:"last_access"`
	Path       string    `json:"path"`
}

type StreamCache struct {
	mu         sync.Mutex
	dir        string
	limit      int64
	protected  map[string]bool
	entries    map[string]CacheEntry
	dirty      bool
	lastSaveAt time.Time
}

func NewStreamCache(dir string, limit int64) (*StreamCache, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	c := &StreamCache{dir: dir, limit: limit, protected: map[string]bool{}, entries: map[string]CacheEntry{}}
	c.load()
	c.dropParts()
	return c, nil
}

// safeFileBase hashes arbitrary cache keys into a path-traversal-safe hex stem.
func safeFileBase(key string) string {
	sum := sha1.Sum([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (c *StreamCache) load() {
	b, _ := os.ReadFile(filepath.Join(c.dir, "cache.json"))
	var es []CacheEntry
	if json.Unmarshal(b, &es) == nil {
		for _, e := range es {
			if e.Key != "" && e.Path != "" && filepath.IsLocal(e.Path) {
				c.entries[e.Key] = e
			}
		}
	}
}

func (c *StreamCache) saveLocked() {
	es := make([]CacheEntry, 0, len(c.entries))
	for _, e := range c.entries {
		es = append(es, e)
	}
	b, _ := json.Marshal(es)
	tmp := filepath.Join(c.dir, "cache.json.part")
	if os.WriteFile(tmp, b, 0644) == nil {
		_ = os.Rename(tmp, filepath.Join(c.dir, "cache.json"))
		c.dirty = false
		c.lastSaveAt = time.Now()
	}
}

// Flush persists any debounced index updates immediately.
func (c *StreamCache) Flush() {
	c.mu.Lock()
	if c.dirty {
		c.saveLocked()
	}
	c.mu.Unlock()
}

func (c *StreamCache) SetLimit(n int64) {
	c.mu.Lock()
	c.limit = n
	c.evictLocked("")
	c.saveLocked()
	c.mu.Unlock()
}

func (c *StreamCache) Protect(keys ...string) {
	c.mu.Lock()
	for _, k := range keys {
		if k != "" {
			c.protected[k] = true
		}
	}
	c.mu.Unlock()
}

func (c *StreamCache) Unprotect(keys ...string) {
	c.mu.Lock()
	for _, k := range keys {
		delete(c.protected, k)
	}
	c.mu.Unlock()
}

func (c *StreamCache) Path(key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		return filepath.Join(c.dir, e.Path)
	}
	return ""
}

func (c *StreamCache) OpenPart(key string) (*os.File, error) {
	if key == "" {
		return nil, errors.New("empty cache key")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(c.dir, 0755); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(c.dir, safeFileBase(key)+".part"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
}

func (c *StreamCache) Commit(key, source, id, quality, ext string, size int64) (string, error) {
	return c.CommitExact(key, source, id, quality, ext, size, -1)
}

// CommitExact verifies expectedBytes (when >= 0) so truncated HTTP responses are never cached.
func (c *StreamCache) CommitExact(key, source, id, quality, ext string, size, expectedBytes int64) (string, error) {
	if key == "" {
		return "", errors.New("empty cache key")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	if ext == "" || strings.ContainsAny(ext, `/\:*?"<>|`) {
		ext = "bin"
	}
	base := safeFileBase(key)
	part := filepath.Join(c.dir, base+".part")
	if expectedBytes >= 0 && size != expectedBytes {
		_ = os.Remove(part)
		return "", fmt.Errorf("commit cache: truncated write (%d != %d)", size, expectedBytes)
	}
	final := base + "." + ext
	// Remove previous file if key was overwritten with a different extension.
	if old, ok := c.entries[key]; ok && old.Path != final {
		_ = os.Remove(filepath.Join(c.dir, old.Path))
	}
	if err := os.Rename(part, filepath.Join(c.dir, final)); err != nil {
		return "", fmt.Errorf("commit cache: %w", err)
	}
	c.entries[key] = CacheEntry{Key: key, Source: source, ID: id, Quality: quality, Size: size, LastAccess: time.Now(), Path: final}
	c.evictLocked(key)
	c.saveLocked()
	return filepath.Join(c.dir, final), nil
}

func (c *StreamCache) Get(key string) (CacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return CacheEntry{}, false
	}
	if _, err := os.Stat(filepath.Join(c.dir, e.Path)); err != nil {
		delete(c.entries, key)
		c.dirty = true
		c.saveLocked()
		return CacheEntry{}, false
	}
	e.LastAccess = time.Now()
	c.entries[key] = e
	c.dirty = true
	// Debounce cache.json rewrites on cache hits (avoid full disk sync on every play).
	if time.Since(c.lastSaveAt) >= 10*time.Second {
		c.saveLocked()
	}
	return e, true
}

func (c *StreamCache) evictLocked(keep string) {
	if c.limit <= 0 {
		return
	}
	total := int64(0)
	for _, e := range c.entries {
		total += e.Size
	}
	if total <= c.limit {
		return
	}
	es := make([]CacheEntry, 0, len(c.entries))
	for _, e := range c.entries {
		if e.Key != keep && !c.protected[e.Key] {
			es = append(es, e)
		}
	}
	sort.Slice(es, func(i, j int) bool { return es[i].LastAccess.Before(es[j].LastAccess) })
	// 0.9 hysteresis target (matching stream_cache.js:19).
	target := int64(float64(c.limit) * 0.9)
	for _, e := range es {
		if total <= target {
			break
		}
		_ = os.Remove(filepath.Join(c.dir, e.Path))
		delete(c.entries, e.Key)
		total -= e.Size
	}
}

func (c *StreamCache) Evict() { c.mu.Lock(); c.evictLocked(""); c.saveLocked(); c.mu.Unlock() }

func (c *StreamCache) Remove(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok {
		_ = os.Remove(filepath.Join(c.dir, e.Path))
		delete(c.entries, key)
	}
	_ = os.Remove(filepath.Join(c.dir, safeFileBase(key)+".part"))
	c.saveLocked()
}

func (c *StreamCache) dropParts() {
	es, _ := os.ReadDir(c.dir)
	cutoff := time.Now().Add(-10 * time.Minute)
	for _, e := range es {
		if filepath.Ext(e.Name()) == ".part" {
			if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(c.dir, e.Name()))
			}
		}
	}
}

func (c *StreamCache) Size() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var n int64
	for _, e := range c.entries {
		n += e.Size
	}
	return n
}
