package library

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/sqlite"
)

var supportedExtensions = map[string]struct{}{".mp3": {}, ".flac": {}, ".ogg": {}, ".wav": {}, ".m4a": {}, ".aac": {}, ".opus": {}, ".wma": {}, ".alac": {}, ".aiff": {}, ".aif": {}, ".ape": {}, ".wv": {}, ".dsf": {}, ".dff": {}}

// ScanStatus describes one scan without exposing implementation details.
type ScanStatus struct {
	Folder   string `json:"folder"`
	Phase    string `json:"phase"`
	Scanned  int    `json:"scanned,omitempty"`
	Total    int    `json:"total,omitempty"`
	Inserted int    `json:"inserted,omitempty"`
	Updated  int    `json:"updated,omitempty"`
	Removed  int    `json:"removed,omitempty"`
	Err      error  `json:"-"`
}

type ScanStatusFunc func(ScanStatus)

// ScanSummary is the durable result of a folder synchronization.
type ScanSummary struct {
	FolderID                       int64
	Added, Updated, Removed, Total int
	Skipped                        bool
}

// ScanFolder recursively indexes supported audio files. It always preserves a
// folder's existing id and uses four metadata workers. A successful empty walk
// or an all-error metadata batch never deletes existing rows.
func (db *DB) ScanFolder(ctx context.Context, folderPath string, cb ScanStatusFunc) (ScanSummary, error) {
	return db.syncFolder(ctx, folderPath, cb)
}

func (db *DB) SyncFolder(ctx context.Context, folderPath string, cb ScanStatusFunc) (ScanSummary, error) {
	return db.syncFolder(ctx, folderPath, cb)
}

func (db *DB) syncFolder(ctx context.Context, folderPath string, cb ScanStatusFunc) (ScanSummary, error) {
	var out ScanSummary
	if db == nil {
		return out, errors.New("library: nil database")
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	root, err := filepath.Abs(filepath.Clean(folderPath))
	if err != nil {
		return out, fmt.Errorf("library: folder path: %w", err)
	}
	if osuRoot := resolveOsuSongsDir(root); osuRoot != "" {
		root = osuRoot
	}
	st, err := os.Stat(root)
	if err != nil {
		return out, fmt.Errorf("library: stat folder %q: %w", root, err)
	}
	if !st.IsDir() {
		return out, fmt.Errorf("library: not a directory: %s", root)
	}
	now := nowSeconds()
	folderKind := "folder"
	if isOsuSongsDir(root) {
		folderKind = "osu"
	}
	if err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		_, e := tx.Execute(`INSERT INTO folders(path,added_at,kind) VALUES(?,?,?) ON CONFLICT(path) DO UPDATE SET kind=CASE WHEN excluded.kind='osu' THEN 'osu' ELSE folders.kind END`, root, now, folderKind)
		return e
	}); err != nil {
		return out, fmt.Errorf("library: create folder: %w", err)
	}
	rows, err := db.Query(ctx, `SELECT id, COALESCE(kind,'folder') FROM folders WHERE path=?`, root)
	if err != nil {
		return out, err
	}
	if len(rows.Values) != 1 {
		return out, errors.New("library: folder row disappeared")
	}
	out.FolderID, _ = asInt64(rows.Values[0][0])
	if k := asString(rows.Values[0][1]); k == "osu" {
		folderKind = "osu"
	}

	// Load existing rows so unchanged files can skip expensive ffprobe re-reads
	// and preserve user-fetched lyrics / custom aliases.
	existing := make(map[string]int64)
	missingLyrics := make(map[string]bool)
	if exRows, e := db.Query(ctx, `SELECT id, COALESCE(file_size,-1), COALESCE(lyrics,'')='' FROM tracks WHERE folder_id=?`, out.FolderID); e == nil {
		for _, r := range exRows.Values {
			if len(r) >= 3 {
				id := asString(r[0])
				sz, _ := asInt64(r[1])
				existing[id] = sz
				if v, _ := asInt64(r[2]); v != 0 {
					missingLyrics[id] = true
				}
			}
		}
	}

	var paths []string
	var walkErr error
	var companions *scanCompanions
	if folderKind == "osu" {
		paths, walkErr = collectOsuAudioFiles(ctx, root)
	} else {
		paths = make([]string, 0, 128)
		companions = newScanCompanions()
		walkErr = filepath.WalkDir(root, func(path string, entry fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if _, ok := supportedExtensions[strings.ToLower(filepath.Ext(path))]; ok {
				paths = append(paths, path)
			} else {
				companions.add(path, entry)
			}
			return nil
		})
	}
	if walkErr != nil {
		return out, fmt.Errorf("library: walk %s: %w", root, walkErr)
	}
	out.Total = len(paths)
	if cb != nil {
		cb(ScanStatus{Folder: root, Phase: "scanning", Total: len(paths)})
	}

	// Partition into unchanged (already indexed with matching file size) and to-parse.
	toParse := make([]string, 0, len(paths))
	seenPaths := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		id := PathID(p)
		seenPaths[id] = struct{}{}
		if fi, e := os.Stat(p); e == nil {
			if prevSz, ok := existing[id]; ok && prevSz == fi.Size() && fi.Size() > 0 && !(missingLyrics[id] && companions != nil && len(companions.files[lyricBase(p)]) > 0) {
				out.Skipped = true
				continue
			}
		}
		toParse = append(toParse, p)
	}
	if len(toParse) > 0 {
		out.Skipped = false
	}

	type result struct {
		path  string
		meta  FileMetadata
		size  int64
		isNew bool
		err   error
	}
	jobs := make(chan string)
	results := make(chan result, 4)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case p, ok := <-jobs:
					if !ok {
						return
					}
					fi, e := os.Stat(p)
					if e != nil {
						results <- result{path: p, err: e}
						continue
					}
					m, e := readMetadata(ctx, p, companions)
					if folderKind == "osu" {
						enrichOsuMetadata(p, &m)
					}
					// Only the cover-present bit goes into SQLite. Never retain a
					// directory of image payloads until the batched writes finish.
					m.Cover = nil
					_, existed := existing[PathID(p)]
					results <- result{path: p, meta: m, size: fi.Size(), isNew: !existed, err: e}
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, p := range toParse {
			select {
			case jobs <- p:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() { wg.Wait(); close(results) }()
	parsed := make([]result, 0, len(toParse))
	for r := range results {
		if r.err != nil {
			if cb != nil {
				cb(ScanStatus{Folder: root, Phase: "file_error", Err: r.err})
			}
			continue
		}
		parsed = append(parsed, r)
		if cb != nil {
			cb(ScanStatus{Folder: root, Phase: "scanning", Scanned: len(parsed), Total: len(toParse)})
		}
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}

	// Batch writes are atomic and preserve existing user-fetched lyrics & alias_title.
	const batch = 100
	for start := 0; start < len(parsed); start += batch {
		end := start + batch
		if end > len(parsed) {
			end = len(parsed)
		}
		if err := db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
			for _, r := range parsed[start:end] {
				id := PathID(r.path)
				var tn, dn, yr any
				if r.meta.TrackNumber > 0 {
					tn = r.meta.TrackNumber
				}
				if r.meta.DiscNumber > 0 {
					dn = r.meta.DiscNumber
				}
				if r.meta.Year > 0 {
					yr = r.meta.Year
				}
				var dur any
				if r.meta.DurationMS > 0 {
					dur = r.meta.DurationMS
				}
				_, e := tx.Execute(
					`INSERT INTO tracks(id,path,folder_id,title,artist,album,album_artist,track_number,disc_number,year,duration_ms,file_size,has_cover,lyrics,alias_title,genre,added_at)
					 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
					 ON CONFLICT(id) DO UPDATE SET
					  path=excluded.path,
					  folder_id=excluded.folder_id,
					  title=excluded.title,
					  artist=excluded.artist,
					  album=excluded.album,
					  album_artist=excluded.album_artist,
					  track_number=excluded.track_number,
					  disc_number=excluded.disc_number,
					  year=excluded.year,
					  duration_ms=excluded.duration_ms,
					  file_size=excluded.file_size,
					  has_cover=excluded.has_cover,
					  lyrics=CASE WHEN COALESCE(tracks.lyrics,'')!='' THEN tracks.lyrics ELSE excluded.lyrics END,
					  alias_title=CASE WHEN COALESCE(tracks.alias_title,'')!='' THEN tracks.alias_title ELSE excluded.alias_title END,
					  genre=CASE WHEN COALESCE(excluded.genre,'')!='' THEN excluded.genre ELSE tracks.genre END`,
					id, r.path, out.FolderID, r.meta.Title, r.meta.Artist, r.meta.Album, r.meta.AlbumArtist,
					tn, dn, yr, dur, r.size, boolInt(r.meta.HasCover), r.meta.Lyrics, r.meta.AliasTitle, r.meta.Genre, now,
				)
				if e != nil {
					return e
				}
				if r.isNew {
					out.Added++
				} else {
					out.Updated++
				}
			}
			return nil
		}); err != nil {
			return out, fmt.Errorf("library: write batch: %w", err)
		}
	}

	// Never remove rows for an empty scan or when every file failed metadata extraction.
	if len(paths) > 0 && (len(parsed) > 0 || len(toParse) == 0) {
		if err := db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
			for id := range existing {
				if _, ok := seenPaths[id]; !ok {
					if _, e := tx.Execute(`DELETE FROM tracks WHERE id=?`, id); e != nil {
						return e
					}
					out.Removed++
				}
			}
			_, e := tx.Execute(`UPDATE folders SET last_scan=? WHERE id=?`, now, out.FolderID)
			return e
		}); err != nil {
			return out, err
		}
	} else {
		if _, err := db.Exec(ctx, `UPDATE folders SET last_scan=? WHERE id=?`, now, out.FolderID); err != nil {
			return out, err
		}
	}

	if cb != nil {
		cb(ScanStatus{Folder: root, Phase: "done", Total: out.Total, Inserted: out.Added, Updated: out.Updated, Removed: out.Removed})
	}
	return out, nil
}

func PathID(path string) string {
	// Project-Carminium's legacy trackId hashes the path exactly as supplied
	// and keeps the first 16 hexadecimal characters. Do not normalize slashes
	// or expand to a full SHA-1: old library.db IDs depend on this shape.
	h := sha1.Sum([]byte(path))
	return hex.EncodeToString(h[:])[:16]
}

// SubsonicTrackID matches Project-Carminium electron/library.js:244.
func SubsonicTrackID(serverID int64, subID string) string {
	return fmt.Sprintf("s%d_%s", serverID, subID)
}

// WebDAVTrackID matches Project-Carminium electron/library.js:3931,4279.
func WebDAVTrackID(serverID int64, relPath string) string {
	h := sha1.Sum([]byte(relPath))
	return fmt.Sprintf("w%d_%s", serverID, hex.EncodeToString(h[:])[:16])
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func asInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	}
	return 0, false
}

// resolveOsuSongsDir accepts either an osu! install folder or its Songs directory.
func resolveOsuSongsDir(root string) string {
	if _, err := os.Stat(filepath.Join(root, "osu!.exe")); err == nil {
		songs := filepath.Join(root, "Songs")
		if st, serr := os.Stat(songs); serr == nil && st.IsDir() {
			return songs
		}
	}
	return ""
}

// isOsuSongsDir checks if a directory looks like an osu! Songs folder.
func isOsuSongsDir(root string) bool {
	if strings.EqualFold(filepath.Base(root), "songs") {
		if _, err := os.Stat(filepath.Join(filepath.Dir(root), "osu!.exe")); err == nil {
			return true
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	checked := 0
	for _, e := range entries {
		if !e.IsDir() {
			if strings.EqualFold(filepath.Ext(e.Name()), ".osu") {
				return true
			}
			continue
		}
		if checked >= 20 {
			break
		}
		checked++
		sub, err := os.ReadDir(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		for _, se := range sub {
			if !se.IsDir() && strings.EqualFold(filepath.Ext(se.Name()), ".osu") {
				return true
			}
		}
	}
	return false
}

// collectOsuAudioFiles parses .osu manifests and returns only deduplicated
// AudioFilename targets so hitsounds/SFX are never indexed as songs.
func collectOsuAudioFiles(ctx context.Context, root string) ([]string, error) {
	seen := make(map[string]struct{})
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() || !strings.EqualFold(filepath.Ext(d.Name()), ".osu") {
			return nil
		}
		meta := parseOsuFile(path)
		if meta.audioFile == "" {
			return nil
		}
		target := filepath.Clean(filepath.Join(filepath.Dir(path), meta.audioFile))
		// Prevent path traversal outside beatmap directory.
		rel, rerr := filepath.Rel(filepath.Dir(path), target)
		if rerr != nil || strings.HasPrefix(rel, "..") {
			return nil
		}
		key := strings.ToLower(target)
		if _, ok := seen[key]; ok {
			return nil
		}
		if st, serr := os.Stat(target); serr == nil && !st.IsDir() {
			if _, ok := supportedExtensions[strings.ToLower(filepath.Ext(target))]; ok {
				seen[key] = struct{}{}
				out = append(out, target)
			}
		}
		return nil
	})
	return out, err
}

type osuFileInfo struct {
	audioFile string
	title     string
	titleU    string
	artist    string
	artistU   string
	creator   string
	source    string
	bgFile    string
}

func parseOsuFile(osuPath string) osuFileInfo {
	raw, err := os.ReadFile(osuPath)
	if err != nil {
		return osuFileInfo{}
	}
	text := strings.TrimPrefix(string(raw), "\xef\xbb\xbf")
	var info osuFileInfo
	section := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		switch section {
		case "general":
			k, v, ok := strings.Cut(line, ":")
			if ok && strings.EqualFold(strings.TrimSpace(k), "AudioFilename") {
				info.audioFile = strings.TrimSpace(v)
			}
		case "metadata":
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "Title":
				info.title = v
			case "TitleUnicode":
				info.titleU = v
			case "Artist":
				info.artist = v
			case "ArtistUnicode":
				info.artistU = v
			case "Creator":
				info.creator = v
			case "Source":
				info.source = v
			}
		case "events":
			// Background image event format: 0,0,"bg.jpg",0,0
			if strings.HasPrefix(line, "0,0,") && info.bgFile == "" {
				parts := strings.SplitN(line, ",", 4)
				if len(parts) >= 3 {
					fn := strings.Trim(strings.TrimSpace(parts[2]), "\"")
					if fn != "" {
						info.bgFile = fn
					}
				}
			}
		}
	}
	return info
}

// enrichOsuMetadata reads sibling .osu beatmap metadata strictly by section.
func enrichOsuMetadata(audioPath string, m *FileMetadata) {
	dir := filepath.Dir(audioPath)
	audioName := filepath.Base(audioPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".osu") {
			continue
		}
		info := parseOsuFile(filepath.Join(dir, e.Name()))
		if info.audioFile != "" && !strings.EqualFold(filepath.Base(info.audioFile), audioName) {
			continue
		}
		if info.titleU != "" {
			m.Title = info.titleU
			if info.title != "" && info.title != info.titleU {
				m.AliasTitle = info.title
			}
		} else if info.title != "" {
			m.Title = info.title
		}
		if info.artistU != "" {
			m.Artist = info.artistU
		} else if info.artist != "" {
			m.Artist = info.artist
		}
		if m.Album == "" {
			if info.source != "" {
				m.Album = info.source
			} else if info.creator != "" {
				m.Album = "osu! (" + info.creator + ")"
			} else {
				m.Album = "osu! Beatmaps"
			}
		}
		if m.Genre == "" {
			m.Genre = "osu!"
		}
		if !m.HasCover && info.bgFile != "" {
			bgPath := filepath.Clean(filepath.Join(dir, info.bgFile))
			if rel, rerr := filepath.Rel(dir, bgPath); rerr == nil && !strings.HasPrefix(rel, "..") {
				if st, serr := os.Stat(bgPath); serr == nil && st.Size() >= minCoverBytes && st.Size() <= maxCoverBytes {
					m.HasCover = true
				}
			}
		}
		return
	}
}

func readOsuBackgroundCover(audioPath string) ([]byte, error) {
	dir := filepath.Dir(audioPath)
	audioName := filepath.Base(audioPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".osu") {
			continue
		}
		info := parseOsuFile(filepath.Join(dir, e.Name()))
		if info.audioFile != "" && !strings.EqualFold(filepath.Base(info.audioFile), audioName) {
			continue
		}
		if info.bgFile == "" {
			continue
		}
		bgPath := filepath.Clean(filepath.Join(dir, info.bgFile))
		rel, rerr := filepath.Rel(dir, bgPath)
		if rerr != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if st, serr := os.Stat(bgPath); serr == nil && st.Size() >= minCoverBytes && st.Size() <= maxCoverBytes {
			return os.ReadFile(bgPath)
		}
	}
	return nil, os.ErrNotExist
}
