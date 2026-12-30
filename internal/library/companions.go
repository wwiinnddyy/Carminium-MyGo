package library

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

var lyricExtensions = []string{".ttml", ".yrc", ".qrc", ".krc", ".lrc", ".srt", ".ass", ".txt"}
var coverPrefixes = []string{"cover.", "folder.", "front.", "jacket.", "album.", "background.", "bg."}

// The directory walk already visits these files. Index just their paths and
// flags instead of reading the whole directory (and its image) for every song.
type scanCompanions struct {
	covers map[string]bool
	files  map[string][]string
}

func newScanCompanions() *scanCompanions {
	return &scanCompanions{make(map[string]bool), make(map[string][]string)}
}

func lyricBase(path string) string { return strings.TrimSuffix(path, filepath.Ext(path)) }

func (c *scanCompanions) add(path string, entry fs.DirEntry) {
	if !entry.Type().IsRegular() {
		return
	}
	name := strings.ToLower(entry.Name())
	ext := filepath.Ext(name)
	if slices.Contains(lyricExtensions, ext) {
		base := lyricBase(path)
		c.files[base] = append(c.files[base], path)
		return
	}
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
		dir := filepath.Dir(path)
		if c.covers[dir] {
			return
		}
		for _, prefix := range coverPrefixes {
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			if info, err := entry.Info(); err == nil && info.Size() >= minCoverBytes && info.Size() <= maxCoverBytes {
				c.covers[dir] = true
			}
			return
		}
	}
}

func (c *scanCompanions) lyrics(path string) string {
	base := lyricBase(path)
	if c == nil {
		// Single file open: no scan index. Avoid an O(directory size) walk.
		for _, ext := range lyricExtensions {
			if text := readLyricText(base + ext); text != "" {
				return text
			}
		}
		return ""
	}
	paths := c.files[base]
	if len(paths) == 1 {
		return readLyricText(paths[0])
	}
	if len(paths) > 1 {
		for _, ext := range lyricExtensions {
			for _, p := range paths {
				if strings.EqualFold(filepath.Ext(p), ext) {
					if text := readLyricText(p); text != "" {
						return text
					}
				}
			}
		}
	}
	return ""
}

func readLyricText(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 4<<20 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}), bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		data, err = unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder().Bytes(data)
	case bytes.IndexByte(data, 0) >= 0:
		return ""
	case !utf8.Valid(data):
		data, err = simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	}
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
}
