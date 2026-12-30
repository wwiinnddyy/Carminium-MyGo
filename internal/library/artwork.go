package library

import (
	"container/list"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const negativeCoverTTL = 24 * time.Hour

type ArtworkCache struct {
	mu       sync.Mutex
	maxBytes int64
	used     int64
	items    map[string]*list.Element
	order    *list.List
	negative map[string]time.Time
}

type artworkEntry struct {
	key  string
	data []byte
}

func NewArtworkCache(maxBytes int64) *ArtworkCache {
	if maxBytes <= 0 {
		maxBytes = 32 << 20
	}
	return &ArtworkCache{
		maxBytes: maxBytes,
		items:    map[string]*list.Element{},
		order:    list.New(),
		negative: map[string]time.Time{},
	}
}

// Get returns immutable cache data. Entries are never modified in place and
// readers may finish decoding after an entry has been evicted.
func (c *ArtworkCache) Get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.items[key]; e != nil {
		c.order.MoveToFront(e)
		return e.Value.(artworkEntry).data, true
	}
	if exp, ok := c.negative[key]; ok {
		if time.Now().Before(exp) {
			return nil, true
		}
		delete(c.negative, key)
	}
	return nil, false
}

func (c *ArtworkCache) Put(key string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.items[key]; e != nil {
		c.used -= int64(len(e.Value.(artworkEntry).data))
		c.order.Remove(e)
		delete(c.items, key)
	}
	delete(c.negative, key)
	if len(data) == 0 {
		if len(c.negative) >= 4096 {
			clear(c.negative)
		}
		c.negative[key] = time.Now().Add(negativeCoverTTL)
		return
	}
	if int64(len(data)) > c.maxBytes {
		return
	}
	b := append([]byte(nil), data...)
	e := c.order.PushFront(artworkEntry{key, b})
	c.items[key] = e
	c.used += int64(len(b))
	c.trimLocked(c.maxBytes)
}

func (c *ArtworkCache) Trim(budget int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.trimLocked(budget)
}

func (c *ArtworkCache) trimLocked(budget int64) {
	for c.used > budget && c.order.Len() > 0 {
		old := c.order.Back()
		v := old.Value.(artworkEntry)
		delete(c.items, v.key)
		c.used -= int64(len(v.data))
		c.order.Remove(old)
	}
}

func (c *ArtworkCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = map[string]*list.Element{}
	c.negative = map[string]time.Time{}
	c.order.Init()
	c.used = 0
}

func CoverCacheKey(trackID string) string {
	h := sha1.Sum([]byte(trackID))
	return hex.EncodeToString(h[:]) + ".jpg"
}

// Remote covers belong to albums, not individual songs. Keep server IDs in the
// key because the same remote item ID can belong to unrelated installations.
func RemoteCoverKey(source, serverID, coverID string) string {
	return source + ":" + serverID + ":cover:" + coverID
}

// ReadCover returns read-only encoded artwork, shared on cache hits.
func (db *DB) ReadCover(ctx context.Context, trackID string, cache *ArtworkCache, dir string) ([]byte, error) {
	if trackID == "" {
		return nil, errors.New("library: empty track id")
	}
	if cache != nil {
		if b, ok := cache.Get(trackID); ok {
			return b, nil
		}
	}
	rows, e := db.Query(ctx, `SELECT path,has_cover,COALESCE(source,'local'),COALESCE(server_id,''),COALESCE(cover_id,'') FROM tracks WHERE id=?`, trackID)
	if e != nil {
		rows, e = db.Query(ctx, `SELECT path,has_cover FROM tracks WHERE id=?`, trackID)
		if e != nil {
			return nil, e
		}
	}
	if len(rows.Values) == 0 {
		return nil, os.ErrNotExist
	}
	path, _ := rows.Values[0][0].(string)
	source, serverID, coverID := "local", "", ""
	if len(rows.Values[0]) >= 5 {
		source, _ = rows.Values[0][2].(string)
		serverID, _ = rows.Values[0][3].(string)
		coverID, _ = rows.Values[0][4].(string)
	}
	isLocal := source != "subsonic" && source != "webdav" && !strings.HasPrefix(path, "subsonic://") && !strings.HasPrefix(path, "webdav://")

	cacheKey := trackID
	if source == "subsonic" && coverID != "" {
		cacheKey = RemoteCoverKey(source, serverID, coverID)
		if cache != nil {
			if b, ok := cache.Get(cacheKey); ok {
				return b, nil
			}
		}
	}
	var cacheFile string
	if dir != "" {
		cacheFile = filepath.Join(dir, CoverCacheKey(cacheKey))
		if b, err := os.ReadFile(cacheFile); err == nil && len(b) > 0 {
			if cache != nil {
				cache.Put(cacheKey, b)
			}
			return b, nil
		}
	}

	var b []byte
	var err error
	if isLocal {
		// 1. Embedded cover tag (APIC / FLAC PICTURE / MP4 covr / Ogg METADATA_BLOCK_PICTURE)
		if eb, ee := readEmbeddedCover(path); ee == nil && len(eb) > 0 {
			b = eb
		} else if sb, se := readSiblingCover(path); se == nil && len(sb) > 0 {
			// 2. Sibling image (cover/folder/front/jacket/album/background/bg)
			b = sb
		} else if osuBG, oe := readOsuBackgroundCover(path); oe == nil && len(osuBG) > 0 {
			// 3. osu! beatmap [Events] background image
			b = osuBG
		} else {
			err = os.ErrNotExist
		}
	} else {
		err = os.ErrNotExist
	}

	if (err != nil || len(b) == 0) && db.coverFetcher != nil && (source == "subsonic" || source == "webdav" || coverID != "") {
		fetched, ferr := db.coverFetcher(ctx, trackID, source, serverID, coverID)
		if ferr != nil {
			return nil, ferr
		}
		if len(fetched) > 0 {
			b = fetched
			err = nil
		}
	}

	if err != nil || len(b) == 0 {
		if cache != nil {
			cache.Put(cacheKey, nil)
		}
		return nil, nil
	}
	if cacheFile != "" {
		_ = os.MkdirAll(filepath.Dir(cacheFile), 0o755)
		_ = os.WriteFile(cacheFile, b, 0o644)
	}
	if cache != nil {
		cache.Put(cacheKey, b)
	}
	return b, nil
}
