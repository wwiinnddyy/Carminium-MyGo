package app

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/library"
	"carminium-mygo/internal/lyrics"
)

type lyricSearchState struct {
	query   string
	first   *Track
	matches map[string]library.LyricMatch
}

// Defer expensive lyric scans until typing pauses. Disposing a search route or
// changing its query also cancels an outstanding result before it can publish.
func (a *App) lyricResults(query string, tracks []Track) (map[string]library.LyricMatch, bool) {
	if query == "" || len(tracks) == 0 {
		return nil, false
	}
	state := &a.lyricSearch
	if state.query == query && state.first == &tracks[0] {
		ui.OnCleanup(func() {
			current := a.tracks.Peek()
			if a.route.Peek() != RouteSearch || len(current) == 0 || state.first != &current[0] || !strings.EqualFold(strings.TrimSpace(a.query.Peek()), query) {
				*state = lyricSearchState{}
			}
		})
		return state.matches, false
	}
	if a.lib == nil {
		matches := make(map[string]library.LyricMatch)
		for _, t := range tracks {
			if match, ok := library.MatchLyric(t.Lyrics, query); ok {
				matches[t.ID] = match
			}
		}
		return matches, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	ready := ui.NewSignal(false)
	_ = ready.Get()
	db, first := a.lib, &tracks[0]
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(160 * time.Millisecond):
		}
		matches, err := db.SearchTracksByLyric(ctx, query)
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.showToast("歌词检索失败：" + err.Error())
			}
			*state = lyricSearchState{query: query, first: first, matches: matches}
			ready.Set(true)
		})
	}()
	return nil, true
}

type nameQuery struct{ raw, key string }

func searchKey(text string) string {
	if roman := lyrics.ToRomaji(text); roman != "" {
		text = roman
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}
func newNameQuery(query string) nameQuery {
	q := strings.ToLower(strings.TrimSpace(query))
	return nameQuery{q, searchKey(q)}
}
func (q nameQuery) matches(text string) bool {
	return q.raw == "" || strings.Contains(strings.ToLower(text), q.raw) || q.key != "" && strings.Contains(searchKey(text), q.key)
}
func (q nameQuery) track(t Track) bool {
	return q.matches(t.TitleOrPath()) || q.matches(t.Artist) || q.matches(t.Album) || q.matches(t.AlbumArtist) || q.matches(t.AliasTitle)
}
func (q nameQuery) album(a albumVisualCard) bool {
	return q.matches(a.name) || q.matches(a.artist) || slices.ContainsFunc(a.artists, q.matches)
}
func (q nameQuery) artist(a artistVisualCard) bool {
	return q.matches(a.name) || slices.ContainsFunc(a.members, q.matches)
}

func prefixFirst[T any](rows []T, q string, name func(T) string) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := strings.ToLower(name(rows[i])), strings.ToLower(name(rows[j]))
		ap, bp := strings.HasPrefix(a, q), strings.HasPrefix(b, q)
		if ap != bp {
			return ap
		}
		return a < b
	})
}

func (a *App) searchSongs(all []Track, q nameQuery, links []library.ArtistLink, lyricsByID map[string]library.LyricMatch) []Track {
	var matches, lyricOnly []Track
	var aliases map[string]bool
	if a.lib != nil {
		rows, err := a.lib.Query(context.Background(), `SELECT track_id FROM track_aliases WHERE instr(lower(zh_title),?) OR instr(lower(custom),?)`, q.raw, q.raw)
		if err == nil && len(rows.Values) > 0 {
			aliases = make(map[string]bool, len(rows.Values))
			for _, r := range rows.Values {
				aliases[stringValue(r[0])] = true
			}
		}
	}
	idx := library.IndexArtists(links)
	sep := a.artistSep.Get()
	linked := func(name string) bool {
		link, ok := idx[strings.ToLower(name)]
		return ok && (q.matches(link.Name) || slices.ContainsFunc(link.Members, q.matches))
	}
	for _, t := range all {
		if q.track(t) || aliases[t.ID] || len(idx) > 0 && slices.ContainsFunc(splitArtists(t.Artist, sep), linked) {
			matches = append(matches, t)
		} else if _, ok := lyricsByID[t.ID]; ok {
			lyricOnly = append(lyricOnly, t)
		}
	}
	title := func(t Track) string { return t.TitleOrPath() }
	prefixFirst(matches, q.raw, title)
	prefixFirst(lyricOnly, "", title)
	return append(matches, lyricOnly...)
}
