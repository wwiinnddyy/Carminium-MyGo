package library

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	"carminium-mygo/internal/lyrics"
)

type LyricMatch struct {
	Line        string `json:"line"`
	Translation string `json:"translation,omitempty"`
	Source      string `json:"source"`
}

var linePrefix = regexp.MustCompile(`^(?:\[(?:[\d:.]+|s:[^\]]*|bg)\]\s*)+`)

// MatchLyric returns the first matching line, retaining original and translated
// text together. Metadata and timestamps are not searchable lyric content.
func MatchLyric(raw, query string) (LyricMatch, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || raw == "" {
		return LyricMatch{}, false
	}
	if strings.Contains(raw, "[") || strings.Contains(raw, "<tt") {
		for _, line := range lyrics.ParseWordLyrics(raw) {
			if strings.Contains(strings.ToLower(line.Text), q) {
				return LyricMatch{line.Text, line.Translation, "original"}, true
			}
			if strings.Contains(strings.ToLower(line.Translation), q) {
				return LyricMatch{line.Text, line.Translation, "translation"}, true
			}
		}
	}
	for text := range strings.SplitSeq(raw, "\n") {
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, "[") {
			text = strings.TrimSpace(linePrefix.ReplaceAllString(text, ""))
			if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") && strings.Contains(text, ":") {
				continue
			}
		}
		if strings.Contains(strings.ToLower(text), q) {
			return LyricMatch{Line: text, Source: "original"}, true
		}
	}
	return LyricMatch{}, false
}

// SearchTracksByLyric returns only IDs and snippets. The app already owns the
// track list and merges matches into it without reloading entire lyric payloads.
func (db *DB) SearchTracksByLyric(ctx context.Context, query string) (map[string]LyricMatch, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil
	}
	sql := `SELECT id,lyrics FROM tracks WHERE lyrics IS NOT NULL AND lyrics<>''`
	var args []any
	// SQLite's built-in LOWER only folds ASCII. Non-ASCII cased scripts
	// must be compared in Go. INSTR treats %, _ and backslashes literally.
	if strings.IndexFunc(q, func(r rune) bool { return r > unicode.MaxASCII && unicode.ToUpper(r) != r }) < 0 {
		sql += ` AND instr(lower(lyrics),?)>0`
		args = []any{q}
	}
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out := make(map[string]LyricMatch, len(rows.Values))
	for _, r := range rows.Values {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw := asString(r[1])
		if len(args) == 0 && !strings.Contains(strings.ToLower(raw), q) {
			continue
		}
		if match, ok := MatchLyric(raw, q); ok {
			out[asString(r[0])] = match
		}
	}
	return out, nil
}
