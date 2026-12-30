package library

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

var collaboration = regexp.MustCompile(`(?i)\s+(?:feat\.?|ft\.?|vs\.?|with)\s+`)

// SplitArtists retains the library's configured separators in addition to the
// collaboration delimiters commonly used by media server tags.
func SplitArtists(raw, separators string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{"未知艺术家"}
	}
	if separators == "" {
		separators = ";"
	}
	separators += "•·・/、&"
	var names []string
	for _, part := range collaboration.Split(raw, -1) {
		for _, name := range strings.FieldsFunc(part, func(r rune) bool { return strings.ContainsRune(separators, r) }) {
			name = strings.TrimSpace(name)
			if name != "" && !slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, name) }) {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return []string{raw}
	}
	return names
}

type ArtistIndex map[string]ArtistLink

func IndexArtists(links []ArtistLink) ArtistIndex {
	idx := make(ArtistIndex, len(links))
	for i := len(links) - 1; i >= 0; i-- {
		link := links[i]
		idx[strings.ToLower(strings.TrimSpace(link.Name))] = link
		for _, name := range link.Members {
			idx[strings.ToLower(strings.TrimSpace(name))] = link
		}
	}
	return idx
}

func (idx ArtistIndex) Names(raw, separators string) []string {
	names := SplitArtists(raw, separators)
	if len(idx) == 0 {
		return names
	}
	out := names[:0]
	for _, name := range names {
		if link, ok := idx[strings.ToLower(name)]; ok {
			name = link.Name
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

type AlbumTag struct {
	Album, Artist, CoverTrackID string
	Year                        int
}

type albumGroup struct {
	name, artist, rawArtist, cover string
	artists                        []string
	years                          []int
	indexes                        []int
}

func relatedAlbums(a, b *albumGroup) bool {
	if len(a.indexes) >= 2 && len(b.indexes) >= 2 && len(a.years) > 0 && len(b.years) > 0 && !slices.ContainsFunc(a.years, func(y int) bool { return slices.Contains(b.years, y) }) {
		return false
	}
	for _, name := range a.artists {
		switch strings.ToLower(name) {
		case "未知艺术家", "unknown artist", "unknown", "various artists":
			continue
		}
		if slices.ContainsFunc(b.artists, func(n string) bool { return strings.EqualFold(name, n) }) {
			return true
		}
	}
	return false
}

// GroupAlbums first canonicalizes exact album credits, then clusters overlapping
// artist sets within a title. Track indexes allow UI and SQL callers to share
// grouping without copying lyrics, paths or other per-track metadata.
func GroupAlbums(count int, tag func(int) AlbumTag, smart bool, separators string, links ArtistIndex) []Album {
	byCredit := make(map[string]*albumGroup)
	byTitle := make(map[string][]*albumGroup)
	for i := range count {
		t := tag(i)
		name := strings.TrimSpace(t.Album)
		if name == "" {
			name = "未知专辑"
		}
		raw := strings.TrimSpace(t.Artist)
		if raw == "" {
			raw = "未知艺术家"
		}
		key := name + "\x00" + strings.ToLower(raw)
		g := byCredit[key]
		if g == nil {
			names := links.Names(raw, separators)
			credit := raw
			if len(links) > 0 && !slices.Equal(names, SplitArtists(raw, separators)) {
				credit = strings.Join(names, " / ")
			}
			canonical := name + "\x00" + strings.ToLower(credit)
			g = byCredit[canonical]
			if g == nil {
				g = &albumGroup{name: name, artist: credit, rawArtist: raw, artists: names}
				byCredit[canonical] = g
				title := strings.Join(strings.Fields(strings.ToLower(name)), " ")
				byTitle[title] = append(byTitle[title], g)
			}
			byCredit[key] = g
		}
		g.indexes = append(g.indexes, i)
		if t.Year > 0 && !slices.Contains(g.years, t.Year) {
			g.years = append(g.years, t.Year)
		}
		if g.cover == "" {
			g.cover = t.CoverTrackID
		}
	}
	out := make([]Album, 0, len(byTitle))
	for _, groups := range byTitle {
		// Walk connected components so a collaboration can bridge two earlier credits.
		for i, first := range groups {
			if first == nil {
				continue
			}
			component := []*albumGroup{first}
			for j := 0; smart && j < len(component); j++ {
				for k := i + 1; k < len(groups); k++ {
					if groups[k] != nil && relatedAlbums(component[j], groups[k]) {
						component = append(component, groups[k])
						groups[k] = nil
					}
				}
			}
			sort.SliceStable(component, func(i, j int) bool {
				a, b := component[i], component[j]
				if len(a.indexes) != len(b.indexes) {
					return len(a.indexes) > len(b.indexes)
				}
				if len(a.artists) != len(b.artists) {
					return len(a.artists) < len(b.artists)
				}
				return a.artist < b.artist
			})
			main := component[0]
			a := Album{Album: main.name, AlbumArtist: main.artist, MetadataAlbumArtist: main.rawArtist}
			var years []string
			for _, g := range component {
				if a.CoverTrackID == "" {
					a.CoverTrackID = g.cover
				}
				if a.TrackIndexes == nil {
					a.TrackIndexes = g.indexes
				} else {
					a.TrackIndexes = append(a.TrackIndexes, g.indexes...)
				}
				for _, y := range g.years {
					if a.Year == 0 {
						a.Year = y
					}
					if s := strconv.Itoa(y); !slices.Contains(years, s) {
						years = append(years, s)
					}
				}
				for _, ar := range g.artists {
					if !slices.ContainsFunc(a.AlbumArtists, func(other string) bool { return strings.EqualFold(ar, other) }) {
						a.AlbumArtists = append(a.AlbumArtists, ar)
					}
				}
			}
			a.ArtistCount = len(a.AlbumArtists)
			a.ExtraArtistCount = a.ArtistCount - len(main.artists)
			a.TrackCount = len(a.TrackIndexes)
			a.Years = strings.Join(years, ",")
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Album), strings.ToLower(out[j].Album)
		if a != b {
			return a < b
		}
		return out[i].AlbumArtist < out[j].AlbumArtist
	})
	return out
}

func (db *DB) albumSummaries(ctx context.Context) ([]Album, error) {
	links, e := db.ListArtistLinks(ctx)
	if e != nil {
		return nil, e
	}
	rows, e := db.Query(ctx, `SELECT album,COALESCE(NULLIF(TRIM(album_artist),''),artist),year,CASE WHEN has_cover=1 THEN id END FROM tracks WHERE album IS NOT NULL AND album!=''`)
	if e != nil {
		return nil, e
	}
	albums := GroupAlbums(len(rows.Values), func(i int) AlbumTag {
		r := rows.Values[i]
		return AlbumTag{Album: asString(r[0]), Artist: asString(r[1]), Year: int(asID(r[2])), CoverTrackID: asString(r[3])}
	}, true, ";", IndexArtists(links))
	for i := range albums {
		albums[i].TrackIndexes = nil
	}
	return albums, nil
}

func (db *DB) artistSummaries(ctx context.Context) ([]Artist, error) {
	links, e := db.ListArtistLinks(ctx)
	if e != nil {
		return nil, e
	}
	idx := IndexArtists(links)
	rows, e := db.Query(ctx, `SELECT name,updated_at FROM artist_overrides WHERE COALESCE(image_path,'')<>''`)
	if e != nil {
		return nil, e
	}
	images := make(map[string]float64)
	for _, r := range rows.Values {
		key := strings.ToLower(asString(r[0]))
		images[key] = asFloat(r[1])
	}
	rows, e = db.Query(ctx, `SELECT artist,album,CASE WHEN has_cover=1 THEN id END FROM tracks`)
	if e != nil {
		return nil, e
	}
	type group struct {
		artist Artist
		albums map[string]bool
	}
	byArtist := make(map[string]*group)
	for _, r := range rows.Values {
		for _, name := range idx.Names(asString(r[0]), ";") {
			key := strings.ToLower(name)
			g := byArtist[key]
			if g == nil {
				link := idx[key]
				g = &group{artist: Artist{Artist: name, ArtistLinkID: link.ID, MemberNames: link.Members, OverrideAt: images[key]}, albums: make(map[string]bool)}
				for _, member := range link.Members {
					g.artist.OverrideAt = max(g.artist.OverrideAt, images[strings.ToLower(member)])
				}
				byArtist[key] = g
			}
			g.artist.TrackCount++
			g.albums[asString(r[1])] = true
			if g.artist.CoverTrackID == "" {
				g.artist.CoverTrackID = asString(r[2])
			}
		}
	}
	out := make([]Artist, 0, len(byArtist))
	for _, g := range byArtist {
		g.artist.AlbumCount = len(g.albums)
		out = append(out, g.artist)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Artist) < strings.ToLower(out[j].Artist) })
	return out, nil
}
