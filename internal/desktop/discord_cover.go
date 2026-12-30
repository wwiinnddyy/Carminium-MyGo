package desktop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	DiscordBadgeImageURL   = "https://raw.githubusercontent.com/Seirai-Haraguchi/Project-Carminium/main/build/icon-512.png"
	discordCoverTimeout    = 1500 * time.Millisecond
	discordCoverMissTTL    = 60 * time.Second
	discordCoverCacheMax   = 200
	discordCoverUserAgent  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Carminium/1.0"
)

var (
	discordParensRE   = regexp.MustCompile(`(?:\([^)]*\)|\[[^\]]*\]|（[^）]*）|【[^】]*】)`)
	discordArtistSep  = regexp.MustCompile(`(?i)\s*(?:/|,|;|、|&|\bfeat\.|\bft\.|\bwith\b)\s*`)
	itunesSizeRE      = regexp.MustCompile(`100x100bb(\.\w+)?$`)
)

type discordCoverEntry struct {
	url       string
	expiresAt time.Time
}

type discordCoverCandidate struct {
	title  string
	artist string
	album  string
	url    string
}

type discordCoverResolver struct {
	mu      sync.Mutex
	cache   map[string]discordCoverEntry
	order   []string
	pending map[string]bool
	client  *http.Client
}

var sharedDiscordCovers = &discordCoverResolver{
	cache:   map[string]discordCoverEntry{},
	pending: map[string]bool{},
	client:  &http.Client{Timeout: discordCoverTimeout},
}

func DiscordCoverKey(title, artist, album string) string {
	return strings.ToLower(strings.TrimSpace(title) + "\x00" + strings.TrimSpace(artist) + "\x00" + strings.TrimSpace(album))
}

func normalizeDiscordMatch(s string) string {
	s = norm.NFKC.String(strings.ToLower(s))
	s = discordParensRE.ReplaceAllString(s, " ")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func splitDiscordArtists(s string) []string {
	var out []string
	for _, p := range discordArtistSep.Split(s, -1) {
		if n := normalizeDiscordMatch(p); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func scoreDiscordCoverCandidate(title, artist, album string, cand discordCoverCandidate) int {
	if strings.TrimSpace(cand.url) == "" {
		return 0
	}
	qt := normalizeDiscordMatch(title)
	ct := normalizeDiscordMatch(cand.title)
	tScore := 0
	if qt != "" && ct != "" {
		if qt == ct {
			tScore = 2
		} else if len([]rune(qt)) >= 2 && len([]rune(ct)) >= 2 && (strings.Contains(ct, qt) || strings.Contains(qt, ct)) {
			tScore = 1
		}
	}
	if tScore == 0 {
		return 0
	}
	qArts := splitDiscordArtists(artist)
	aScore := 0
	if len(qArts) == 0 {
		aScore = 1
	} else {
		caFull := normalizeDiscordMatch(cand.artist)
		cArts := splitDiscordArtists(cand.artist)
		outer:
		for _, qa := range qArts {
			if qa == caFull || (len([]rune(qa)) >= 2 && len([]rune(caFull)) >= 2 && (strings.Contains(caFull, qa) || strings.Contains(qa, caFull))) {
				aScore = 1
				break
			}
			for _, ca := range cArts {
				if qa == ca || (len([]rune(qa)) >= 2 && len([]rune(ca)) >= 2 && (strings.Contains(ca, qa) || strings.Contains(qa, ca))) {
					aScore = 1
					break outer
				}
			}
		}
	}
	if aScore == 0 {
		return 0
	}
	score := tScore*2 + aScore
	qAlb := normalizeDiscordMatch(album)
	cAlb := normalizeDiscordMatch(cand.album)
	if qAlb != "" && cAlb != "" && (qAlb == cAlb || (len([]rune(qAlb)) >= 2 && len([]rune(cAlb)) >= 2 && (strings.Contains(cAlb, qAlb) || strings.Contains(qAlb, cAlb)))) {
		score++
	}
	return score
}

func (r *discordCoverResolver) getCached(key string) (url string, hit bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.cache[key]
	if !ok {
		return "", false
	}
	if !e.expiresAt.IsZero() && time.Now().After(e.expiresAt) {
		delete(r.cache, key)
		return "", false
	}
	return e.url, true
}

func (r *discordCoverResolver) store(key, coverURL string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.cache[key]; !exists {
		r.order = append(r.order, key)
	}
	var exp time.Time
	if coverURL == "" {
		exp = time.Now().Add(discordCoverMissTTL)
	}
	r.cache[key] = discordCoverEntry{url: coverURL, expiresAt: exp}
	for len(r.order) > discordCoverCacheMax {
		old := r.order[0]
		r.order = r.order[1:]
		delete(r.cache, old)
	}
}

// GetCachedDiscordCover returns the cached public cover URL (if already resolved).
func GetCachedDiscordCover(title, artist, album string) string {
	u, _ := sharedDiscordCovers.getCached(DiscordCoverKey(title, artist, album))
	return u
}

// LookupDiscordCoverAsync resolves a public cover URL from NetEase, iTunes, and
// Deezer in parallel (1.5s deadline, deduplicated, 60s negative cache). onReady is
// invoked only when a positive URL is resolved for the first time.
func LookupDiscordCoverAsync(title, artist, album string, onReady func(coverURL string)) {
	title = strings.TrimSpace(title)
	if title == "" || title == "Unknown Track" || title == "未在播放" {
		return
	}
	key := DiscordCoverKey(title, artist, album)
	if _, hit := sharedDiscordCovers.getCached(key); hit {
		return
	}
	sharedDiscordCovers.mu.Lock()
	if sharedDiscordCovers.pending[key] {
		sharedDiscordCovers.mu.Unlock()
		return
	}
	sharedDiscordCovers.pending[key] = true
	sharedDiscordCovers.mu.Unlock()

	go func() {
		defer func() {
			sharedDiscordCovers.mu.Lock()
			delete(sharedDiscordCovers.pending, key)
			sharedDiscordCovers.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), discordCoverTimeout)
		defer cancel()
		query := strings.TrimSpace(title + " " + artist)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var cands []discordCoverCandidate
		add := func(cs []discordCoverCandidate) {
			mu.Lock()
			cands = append(cands, cs...)
			mu.Unlock()
		}
		wg.Add(3)
		go func() { defer wg.Done(); add(fetchNetEaseCovers(ctx, sharedDiscordCovers.client, query)) }()
		go func() { defer wg.Done(); add(fetchITunesCovers(ctx, sharedDiscordCovers.client, query)) }()
		go func() { defer wg.Done(); add(fetchDeezerCovers(ctx, sharedDiscordCovers.client, query)) }()
		wg.Wait()

		bestURL := ""
		bestScore := 0
		for _, c := range cands {
			if sc := scoreDiscordCoverCandidate(title, artist, album, c); sc > bestScore {
				bestScore = sc
				bestURL = c.url
			}
		}
		sharedDiscordCovers.store(key, bestURL)
		if bestURL != "" && onReady != nil {
			onReady(bestURL)
		}
	}()
}

func discordHTTPGet(ctx context.Context, client *http.Client, method, rawURL, body, referer string) ([]byte, bool) {
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", discordCoverUserAgent)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, false
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return b, err == nil
}

func fetchNetEaseCovers(ctx context.Context, client *http.Client, query string) []discordCoverCandidate {
	form := url.Values{"s": {query}, "type": {"1"}, "offset": {"0"}, "total": {"true"}, "limit": {"8"}}.Encode()
	b, ok := discordHTTPGet(ctx, client, http.MethodPost, "https://music.163.com/api/cloudsearch/pc", form, "https://music.163.com/")
	if !ok {
		return nil
	}
	var res struct {
		Code   int `json:"code"`
		Result struct {
			Songs []struct {
				Name    string `json:"name"`
				Artists []struct {
					Name string `json:"name"`
				} `json:"ar"`
				Album struct {
					Name   string `json:"name"`
					PicURL string `json:"picUrl"`
				} `json:"al"`
			} `json:"songs"`
		} `json:"result"`
	}
	if json.Unmarshal(b, &res) != nil || res.Code != 200 {
		return nil
	}
	var out []discordCoverCandidate
	for _, s := range res.Result.Songs {
		u := strings.TrimSpace(s.Album.PicURL)
		if u == "" {
			continue
		}
		u = strings.Replace(u, "http://", "https://", 1)
		if !strings.Contains(u, "param=") {
			if strings.Contains(u, "?") {
				u += "&param=600y600"
			} else {
				u += "?param=600y600"
			}
		}
		var arts []string
		for _, ar := range s.Artists {
			arts = append(arts, ar.Name)
		}
		out = append(out, discordCoverCandidate{title: s.Name, artist: strings.Join(arts, "/"), album: s.Album.Name, url: u})
	}
	return out
}

func fetchITunesCovers(ctx context.Context, client *http.Client, query string) []discordCoverCandidate {
	rawURL := "https://itunes.apple.com/search?term=" + url.QueryEscape(query) + "&entity=song&limit=8"
	b, ok := discordHTTPGet(ctx, client, http.MethodGet, rawURL, "", "")
	if !ok {
		return nil
	}
	var res struct {
		Results []struct {
			TrackName      string `json:"trackName"`
			ArtistName     string `json:"artistName"`
			CollectionName string `json:"collectionName"`
			ArtworkURL100  string `json:"artworkUrl100"`
		} `json:"results"`
	}
	if json.Unmarshal(b, &res) != nil {
		return nil
	}
	var out []discordCoverCandidate
	for _, it := range res.Results {
		if it.ArtworkURL100 == "" {
			continue
		}
		u := itunesSizeRE.ReplaceAllString(it.ArtworkURL100, "600x600bb$1")
		out = append(out, discordCoverCandidate{title: it.TrackName, artist: it.ArtistName, album: it.CollectionName, url: u})
	}
	return out
}

func fetchDeezerCovers(ctx context.Context, client *http.Client, query string) []discordCoverCandidate {
	rawURL := "https://api.deezer.com/search?q=" + url.QueryEscape(query) + "&limit=8"
	b, ok := discordHTTPGet(ctx, client, http.MethodGet, rawURL, "", "")
	if !ok {
		return nil
	}
	var res struct {
		Data []struct {
			Title  string `json:"title"`
			Artist struct {
				Name string `json:"name"`
			} `json:"artist"`
			Album struct {
				Title       string `json:"title"`
				CoverXL     string `json:"cover_xl"`
				CoverBig    string `json:"cover_big"`
				CoverMedium string `json:"cover_medium"`
			} `json:"album"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &res) != nil {
		return nil
	}
	var out []discordCoverCandidate
	for _, it := range res.Data {
		u := it.Album.CoverXL
		if u == "" {
			u = it.Album.CoverBig
		}
		if u == "" {
			u = it.Album.CoverMedium
		}
		if u == "" {
			continue
		}
		out = append(out, discordCoverCandidate{title: it.Title, artist: it.Artist.Name, album: it.Album.Title, url: u})
	}
	return out
}
