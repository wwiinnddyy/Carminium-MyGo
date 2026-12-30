package app

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Use the desktop app's dynamic_covers keys, including normalization of
// full-width Japanese titles. These hashes identify files, not credentials.
func motionName(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKC.String(s))
}

func motionKey(t Track) string {
	key := sha1.Sum([]byte(motionName(t.Title) + "|" + motionName(t.Artist) + "|" + motionName(t.Album)))
	return hex.EncodeToString(key[:10])
}

func localMotionCover(path string) string {
	if path == "" || strings.Contains(path, "://") {
		return ""
	}
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for _, stem := range []string{base + ".cover", filepath.Join(filepath.Dir(path), "cover"), filepath.Join(filepath.Dir(path), "folder")} {
		for _, ext := range []string{".mp4", ".webm", ".mov", ".mkv"} {
			candidate := stem + ext
			if fi, err := os.Stat(candidate); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
				return candidate
			}
		}
	}
	return ""
}

func resolveDynamicCover(ctx context.Context, t Track, dir string) string {
	if local := localMotionCover(t.Path); local != "" {
		return local
	}
	if dir == "" || motionName(t.Title)+motionName(t.Album) == "" {
		return ""
	}
	base := filepath.Join(dir, motionKey(t))
	out := base + ".mp4"
	if fi, err := os.Stat(out); err == nil && fi.Mode().IsRegular() && fi.Size() > 1024 {
		return out
	}
	for _, miss := range []struct {
		ext string
		ttl time.Duration
	}{{".none", 24 * time.Hour}, {".retry", 10 * time.Minute}} {
		if fi, err := os.Stat(base + miss.ext); err == nil && time.Since(fi.ModTime()) < miss.ttl {
			return ""
		}
	}
	if ctx.Err() != nil || os.MkdirAll(dir, 0755) != nil {
		return ""
	}
	// Keep a catalog outage distinct from a confirmed miss. In particular,
	// public NetEase responses may ask for authentication on some networks.
	lookup, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	failed := false
	for _, provider := range []func(context.Context, Track) (string, error){neteaseMotionCover, appleMotionCover} {
		if lookup.Err() != nil {
			break
		}
		remote, err := provider(lookup, t)
		if remote != "" {
			if downloadMotionCover(lookup, remote, out) == nil {
				return out
			}
			failed = true
		}
		failed = failed || err != nil
	}
	if ctx.Err() == nil {
		ext := ".none"
		if failed || lookup.Err() != nil {
			ext = ".retry"
		}
		_ = os.WriteFile(base+ext, []byte(strconv.FormatInt(time.Now().UnixMilli(), 10)), 0644)
	}
	return ""
}

// Do not let a search result, redirect or nested playlist reach an arbitrary
// host. Credentials for the optional official catalog API never follow a redirect.
func motionURLAllowed(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "music.163.com" || host == "itunes.apple.com" || host == "music.apple.com" || host == "api.music.apple.com" ||
		strings.HasSuffix(host, ".mzstatic.com") || strings.HasSuffix(host, ".itunes.apple.com") || strings.HasSuffix(host, ".music.126.net") || strings.HasSuffix(host, ".music.163.com")
}

var errMotionSource = errors.New("unavailable dynamic artwork source")

var motionClient = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || !motionURLAllowed(req.URL) || via[0].Header.Get("Authorization") != "" {
		return errMotionSource
	}
	return nil
}}

func motionRequest(ctx context.Context, raw string, form url.Values) (*http.Response, error) {
	method := http.MethodGet
	var body io.Reader
	if form != nil {
		method = http.MethodPost
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, raw, body)
	if err != nil || !motionURLAllowed(req.URL) {
		return nil, errMotionSource
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	switch req.URL.Hostname() {
	case "music.163.com":
		req.Header.Set("Referer", "https://music.163.com/")
	case "api.music.apple.com":
		if token := os.Getenv("APPLE_MUSIC_DEVELOPER_TOKEN"); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	res, err := motionClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, errMotionSource
	}
	return res, nil
}

func motionMetadata(ctx context.Context, raw string, form url.Values) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	resp, err := motionRequest(ctx, raw, form)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const limit = 6 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if len(data) > limit {
		return nil, errMotionSource
	}
	return data, err
}

type motionCandidate struct {
	ref   string
	score int
}

func motionScore(want, got, artist, artistName string) int {
	if want == "" || got == "" {
		return 0
	}
	score := 0
	switch {
	case want == got:
		score = 10
	case strings.Contains(want, got) || strings.Contains(got, want):
		score = 5
	default:
		return 0
	}
	if artist != "" && artistName != "" && (strings.Contains(artist, artistName) || strings.Contains(artistName, artist)) {
		score += 6
	}
	return score
}

func rankMotionCandidates(candidates []motionCandidate, limit int) []motionCandidate {
	slices.SortStableFunc(candidates, func(a, b motionCandidate) int { return b.score - a.score })
	return candidates[:min(limit, len(candidates))]
}

// Query only catalog artwork metadata, never song or preview media URLs.
func neteaseMotionCover(ctx context.Context, t Track) (string, error) {
	title, artist, album := motionName(t.Title), motionName(t.Artist), motionName(t.Album)
	if title == "" {
		return "", nil
	}
	var candidates []motionCandidate
	seen := make(map[int64]bool)
	for i, suffix := range []string{t.Artist, t.Album} {
		if i == 1 && (album == "" || album == artist || len(candidates) >= 3) {
			break
		}
		query := url.Values{"s": {strings.TrimSpace(t.Title + " " + suffix)}, "type": {"1"}, "offset": {"0"}, "limit": {"10"}}
		raw, err := motionMetadata(ctx, "https://music.163.com/api/search/get", query)
		var result struct {
			Code   int
			Result struct {
				Songs []struct {
					ID      int64
					Name    string
					Artists []struct{ Name string }
					Album   struct{ Name string }
				}
			}
		}
		if err != nil || json.Unmarshal(raw, &result) != nil || result.Code != 200 {
			return "", errMotionSource
		}
		for _, song := range result.Result.Songs {
			if song.ID <= 0 || seen[song.ID] {
				continue
			}
			var names strings.Builder
			for _, a := range song.Artists {
				names.WriteString(a.Name)
			}
			score := motionScore(title, motionName(song.Name), artist, motionName(names.String()))
			if score == 0 {
				continue
			}
			if album != "" && motionName(song.Album.Name) == album {
				score += 3
			}
			seen[song.ID] = true
			candidates = append(candidates, motionCandidate{strconv.FormatInt(song.ID, 10), score})
		}
	}
	for _, song := range rankMotionCandidates(candidates, 4) {
		raw, err := motionMetadata(ctx, "https://music.163.com/api/songplay/dynamic-cover", url.Values{"songId": {song.ref}})
		var envelope struct {
			Code int
			Data struct{ VideoPlayURL, CoverURL, URL string }
		}
		if err != nil || json.Unmarshal(raw, &envelope) != nil || envelope.Code != 200 {
			return "", errMotionSource
		}
		for _, link := range []string{envelope.Data.VideoPlayURL, envelope.Data.CoverURL, envelope.Data.URL} {
			if u, err := url.Parse(link); err == nil {
				if u.Scheme == "http" {
					u.Scheme = "https"
				}
				if motionURLAllowed(u) {
					return u.String(), nil
				}
			}
		}
	}
	return "", nil
}

// The public album page embeds catalog records as serialized JSON. Inspect
// only editorial artwork fields; a track's preview URL is never a cover.
func appleEditorialVideo(data []byte) string {
	for _, field := range []string{`"motionDetailSquare"`, `"motionDetailTall"`} {
		rest := data
		for {
			i := bytes.Index(rest, []byte(field))
			if i < 0 {
				break
			}
			rest = bytes.TrimSpace(rest[i+len(field):])
			if len(rest) == 0 || rest[0] != ':' {
				continue
			}
			var item struct{ Video string }
			if json.NewDecoder(bytes.NewReader(rest[1:])).Decode(&item) == nil && item.Video != "" {
				if u, err := url.Parse(item.Video); err == nil && motionURLAllowed(u) {
					return item.Video
				}
			}
		}
	}
	return ""
}

func appleMotionCover(ctx context.Context, t Track) (string, error) {
	countries := []string{"us"}
	if strings.IndexFunc(t.Artist+t.Album+t.Title, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
	}) >= 0 {
		countries = append(countries, "cn", "jp")
	}
	artist := motionName(t.Artist)
	seen := make(map[string]bool)
	var failure error
	for _, country := range countries {
		for _, term := range []struct{ entity, name string }{{"album", t.Album}, {"song", t.Title}} {
			want := motionName(term.name)
			if want == "" {
				continue
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			query := url.Values{"term": {strings.TrimSpace(t.Artist + " " + term.name)}, "entity": {term.entity}, "limit": {"6"}, "country": {country}, "explicit": {"Yes"}}
			raw, err := motionMetadata(ctx, "https://itunes.apple.com/search?"+query.Encode(), nil)
			var search struct {
				Results []struct {
					CollectionID                                             int64
					ArtistName, CollectionName, TrackName, CollectionViewURL string
				}
			}
			if err != nil || json.Unmarshal(raw, &search) != nil {
				failure = errMotionSource
				continue
			}
			var candidates []motionCandidate
			for _, hit := range search.Results {
				name := hit.CollectionName
				if term.entity == "song" {
					name = hit.TrackName
				}
				score := motionScore(want, motionName(name), artist, motionName(hit.ArtistName))
				if score == 0 || hit.CollectionID <= 0 {
					continue
				}
				id := strconv.FormatInt(hit.CollectionID, 10)
				page := "https://music.apple.com/" + country + "/album/" + id
				if u, e := url.Parse(hit.CollectionViewURL); e == nil && u.Hostname() == "music.apple.com" && strings.HasSuffix(u.Path, "/"+id) {
					page = "https://music.apple.com" + u.EscapedPath()
				}
				if os.Getenv("APPLE_MUSIC_DEVELOPER_TOKEN") != "" {
					page = "https://api.music.apple.com/v1/catalog/" + country + "/albums/" + id + "?extend=editorialVideo"
				}
				if !seen[page] {
					candidates = append(candidates, motionCandidate{page, score})
				}
			}
			for _, candidate := range rankMotionCandidates(candidates, 2) {
				if seen[candidate.ref] {
					continue
				}
				seen[candidate.ref] = true
				data, err := motionMetadata(ctx, candidate.ref, nil)
				if err != nil {
					failure = err
					continue
				}
				if video := appleEditorialVideo(data); video != "" {
					return video, nil
				}
				if len(seen) >= 4 {
					return "", failure
				}
			}
		}
	}
	return "", failure
}
