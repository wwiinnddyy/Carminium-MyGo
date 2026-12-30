package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"carminium-mygo/internal/i18n"
	"carminium-mygo/internal/library"
)

func splitArtists(raw, separators string) []string { return library.SplitArtists(raw, separators) }

func (a *App) artistLinks() []library.ArtistLink {
	_ = a.artistRev.Get()
	if a.lib == nil {
		return nil
	}
	links, _ := a.lib.ListArtistLinks(context.Background())
	return links
}

func (a *App) albumCards() []albumVisualCard {
	return groupAlbumsSmart(a.tracks.Get(), a.albumSmartGroup.Get(), a.artistSep.Get(), a.artistLinks()...)
}

func trackAlbumKey(t Track) string {
	return firstNonEmpty(t.Album, "未知专辑") + "\x00" + firstNonEmpty(t.AlbumArtist, t.Artist, "未知艺术家")
}

func (a *App) albumCredit(alb albumVisualCard) string {
	if alb.extra == 0 {
		return alb.artist
	}
	return i18n.Tf(a.lang.Get(), "albums.multiArtist", map[string]string{"artist": alb.artist, "more": strconv.Itoa(alb.extra), "count": strconv.Itoa(alb.extra + 1)})
}

func groupAlbumsSmart(tracks []Track, smart bool, separators string, links ...library.ArtistLink) []albumVisualCard {
	albums := library.GroupAlbums(len(tracks), func(i int) library.AlbumTag {
		t := tracks[i]
		tag := library.AlbumTag{Album: t.Album, Artist: firstNonEmpty(t.AlbumArtist, t.Artist), Year: t.Year}
		if t.HasCover {
			tag.CoverTrackID = t.ID
		}
		return tag
	}, smart, separators, library.IndexArtists(links))
	out := make([]albumVisualCard, 0, len(albums))
	for _, alb := range albums {
		card := albumVisualCard{key: alb.Album + "\x00" + alb.AlbumArtist, name: alb.Album, artist: alb.AlbumArtist, artists: alb.AlbumArtists, extra: alb.ExtraArtistCount, year: alb.Year, tracks: make([]Track, 0, len(alb.TrackIndexes)), cover: tracks[alb.TrackIndexes[0]]}
		card.keys = []string{card.key}
		for _, i := range alb.TrackIndexes {
			t := tracks[i]
			if t.HasCover && t.ID == alb.CoverTrackID {
				card.cover = t
			}
			card.tracks = append(card.tracks, t)
			key := trackAlbumKey(t)
			if !slices.Contains(card.keys, key) {
				card.keys = append(card.keys, key)
			}
		}
		sort.SliceStable(card.tracks, func(i, j int) bool {
			x, y := card.tracks[i], card.tracks[j]
			if x.DiscNum != y.DiscNum {
				return x.DiscNum < y.DiscNum
			}
			if x.TrackNum != y.TrackNum {
				return x.TrackNum < y.TrackNum
			}
			return x.TitleOrPath() < y.TitleOrPath()
		})
		out = append(out, card)
	}
	return out
}

func groupArtistsSmart(tracks []Track, separators string, links []library.ArtistLink) []artistVisualCard {
	byName := make(map[string]*artistVisualCard)
	idx := library.IndexArtists(links)
	for _, t := range tracks {
		for _, name := range idx.Names(t.Artist, separators) {
			key := strings.ToLower(name)
			card := byName[key]
			if card == nil {
				card = &artistVisualCard{name: name, cover: t, members: idx[key].Members}
				byName[key] = card
			}
			if !card.cover.HasCover && t.HasCover {
				card.cover = t
			}
			card.tracks = append(card.tracks, t)
		}
	}
	out := make([]artistVisualCard, 0, len(byName))
	for _, c := range byName {
		albums := make(map[string]bool)
		for _, t := range c.tracks {
			albums[t.Album] = true
		}
		c.albumCount = len(albums)
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].name) < strings.ToLower(out[j].name) })
	return out
}

// hasHan reports whether s contains Han characters.
func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// needsChineseAlias matches Project-Carminium title_alias.js: Japanese titles
// containing kana alongside kanji are still eligible for Chinese translation.
func needsChineseAlias(s string) bool {
	hasKana := false
	for _, r := range s {
		if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			hasKana = true
			break
		}
	}
	if hasKana {
		return true
	}
	return !hasHan(s)
}

// Only titles translated since the last library reload need a live overlay.
func (a *App) trackTitleAlias(t Track) string {
	if t.AliasTitle != "" {
		return t.AliasTitle
	}
	return a.mediaSessions.titles[t.ID]
}

// startTitleTranslationWorker queries NetEase Cloud Music in the background for Chinese
// alias titles of non-Chinese tracks when TitleTranslation is enabled.
func (a *App) startTitleTranslationWorker() {
	if !a.settings.TitleTranslation || a.lib == nil {
		return
	}
	s := &a.mediaSessions
	s.mu.Lock()
	if s.titleCancel != nil {
		s.titleCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	s.titleCancel = cancel
	s.mu.Unlock()
	db := a.lib
	go func() {
		defer cancel()
		client := &http.Client{Timeout: 6 * time.Second}
		updated := make(map[string]string)
		defer func() {
			if len(updated) == 0 {
				return
			}
			a.post(func() {
				if s.titles == nil {
					s.titles = updated
				} else {
					for id, title := range updated {
						s.titles[id] = title
					}
				}
				a.titleTrans.Notify()
			})
		}()
		var cursor int64
		for ctx.Err() == nil && a.titleTrans.Peek() {
			rows, err := db.Query(ctx, `SELECT rowid,id,title,artist FROM tracks WHERE rowid>? AND COALESCE(alias_title,'')='' AND COALESCE(title,'')<>'' ORDER BY rowid LIMIT 128`, cursor)
			if err != nil || len(rows.Values) == 0 {
				return
			}
			for _, row := range rows.Values {
				if !a.titleTrans.Peek() || ctx.Err() != nil {
					return
				}
				cursor = intValue(row[0])
				id, title := stringValue(row[1]), stringValue(row[2])
				if id == "" || !needsChineseAlias(title) {
					continue
				}
				q := strings.TrimSpace(title + " " + stringValue(row[3]))
				u := "https://music.163.com/api/search/get/web?type=1&limit=3&s=" + url.QueryEscape(q)
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
				if err != nil {
					continue
				}
				req.Header.Set("Referer", "https://music.163.com/")
				req.Header.Set("User-Agent", "Mozilla/5.0")
				resp, err := client.Do(req)
				if err != nil {
					return
				}
				var payload struct {
					Result struct {
						Songs []struct {
							Name  string   `json:"name"`
							Alias []string `json:"alias"`
							Trans []string `json:"transNames"`
						} `json:"songs"`
					} `json:"result"`
				}
				_ = json.NewDecoder(resp.Body).Decode(&payload)
				resp.Body.Close()
				zh := ""
				for _, song := range payload.Result.Songs {
					for _, tn := range song.Trans {
						if hasHan(tn) {
							zh = strings.TrimSpace(tn)
							break
						}
					}
					if zh == "" {
						for _, al := range song.Alias {
							if hasHan(al) {
								zh = strings.TrimSpace(al)
								break
							}
						}
					}
					if zh != "" {
						break
					}
				}
				if zh != "" && db.SaveTrackAlias(ctx, id, zh, "ncm") == nil {
					updated[id] = zh
					if len(updated) >= 30 {
						return
					}
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(350 * time.Millisecond):
				}
			}
		}
	}()
}
