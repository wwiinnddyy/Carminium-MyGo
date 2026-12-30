package lyrics

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Provider returns a concrete online lyrics Source by id ("lrclib", "ncm", "qqmusic", "kugou", "amll").
func Provider(name string) Source {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "lrclib":
		return sharedLRCLIB
	case "ncm", "netease":
		return &ncmSource{}
	case "qqmusic", "qq":
		return &qqSource{}
	case "kugou":
		return &kugouSource{}
	case "amll":
		return sharedAMLL
	default:
		return sharedLRCLIB
	}
}

// DefaultProviders returns the ordered fallback chain used for automatic online lyrics lookup.
func DefaultProviders() []Source {
	return []Source{sharedLRCLIB, &ncmSource{}, &kugouSource{}, &qqSource{}}
}

var (
	sharedLRCLIB = &lrclibSource{}
	sharedAMLL   = &amllSource{}
)

// ── LRCLIB (lrclib.net) ──────────────────────────────────────────────────────

type lrclibSource struct {
	client *http.Client
	mu     sync.Mutex
	cache  map[string]lrclibItem
	order  []string
}

type lrclibItem struct {
	ID           int     `json:"id"`
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	SyncedLyrics string  `json:"syncedLyrics"`
	PlainLyrics  string  `json:"plainLyrics"`
}

func (s *lrclibSource) Name() string { return "lrclib" }

func (s *lrclibSource) putCache(id string, it lrclibItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		s.cache = make(map[string]lrclibItem, 80)
	}
	if _, exists := s.cache[id]; !exists {
		s.order = append(s.order, id)
	}
	s.cache[id] = it
	for len(s.order) > 80 {
		oldest := s.order[0]
		s.order = s.order[1:]
		delete(s.cache, oldest)
	}
}

func (s *lrclibSource) getCache(id string) (lrclibItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil {
		return lrclibItem{}, false
	}
	it, ok := s.cache[id]
	return it, ok
}

func (s *lrclibSource) Search(ctx context.Context, query string) ([]SearchHit, error) {
	u := QueryURL("https://lrclib.net/api/search", url.Values{"q": {query}})
	hdr := http.Header{"User-Agent": {"ProjectCarminium/1.3 (https://github.com/Seirai-Haraguchi/Project-Carminium)"}}
	raw, err := HTTPGet(ctx, s.client, u, hdr)
	if err != nil {
		return nil, err
	}
	var items []lrclibItem
	if err := DecodeJSON(raw, &items); err != nil {
		return nil, err
	}
	hits := make([]SearchHit, 0, len(items))
	for _, it := range items {
		id := strconv.Itoa(it.ID)
		s.putCache(id, it)
		hits = append(hits, SearchHit{
			ID:       id,
			Title:    it.TrackName,
			Artist:   it.ArtistName,
			Album:    it.AlbumName,
			Duration: time.Duration(it.Duration * float64(time.Second)),
		})
	}
	return hits, nil
}

func (s *lrclibSource) Fetch(ctx context.Context, hit SearchHit) (Result, error) {
	it, ok := s.getCache(hit.ID)
	if !ok {
		u := "https://lrclib.net/api/get/" + url.PathEscape(hit.ID)
		hdr := http.Header{"User-Agent": {"ProjectCarminium/1.3"}}
		raw, err := HTTPGet(ctx, s.client, u, hdr)
		if err != nil {
			return Result{Source: "lrclib", Status: StatusError, Err: err}, err
		}
		if err := DecodeJSON(raw, &it); err != nil {
			return Result{Source: "lrclib", Status: StatusError, Err: err}, err
		}
	}
	text := strings.TrimSpace(it.SyncedLyrics)
	if text == "" {
		text = strings.TrimSpace(it.PlainLyrics)
	}
	if text == "" {
		return Result{Source: "lrclib", Status: StatusMissing}, nil
	}
	lines := ParseLRC(text)
	if len(lines) == 0 {
		lines = parsePlainLines(text)
	}
	return Result{Lines: lines, Raw: text, Source: "lrclib", Status: StatusOK}, nil
}

// ── NetEase Cloud Music (NCM) ────────────────────────────────────────────────

type ncmSource struct{ client *http.Client }

func (s *ncmSource) Name() string { return "ncm" }

func (s *ncmSource) Search(ctx context.Context, query string) ([]SearchHit, error) {
	u := QueryURL("https://music.163.com/api/search/get/web", url.Values{
		"s": {query}, "type": {"1"}, "limit": {"20"}, "offset": {"0"},
	})
	hdr := http.Header{
		"Referer":    {"https://music.163.com/"},
		"User-Agent": {"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36"},
	}
	raw, err := HTTPGet(ctx, s.client, u, hdr)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result struct {
			Songs []struct {
				ID       int64  `json:"id"`
				Name     string `json:"name"`
				Duration int64  `json:"duration"`
				Artists  []struct {
					Name string `json:"name"`
				} `json:"artists"`
				Album struct {
					Name string `json:"name"`
				} `json:"album"`
			} `json:"songs"`
		} `json:"result"`
	}
	if err := DecodeJSON(raw, &resp); err != nil {
		return nil, err
	}
	hits := make([]SearchHit, 0, len(resp.Result.Songs))
	for _, song := range resp.Result.Songs {
		var arts []string
		for _, ar := range song.Artists {
			if ar.Name != "" {
				arts = append(arts, ar.Name)
			}
		}
		hits = append(hits, SearchHit{
			ID:       strconv.FormatInt(song.ID, 10),
			Title:    song.Name,
			Artist:   strings.Join(arts, " / "),
			Album:    song.Album.Name,
			Duration: time.Duration(song.Duration) * time.Millisecond,
		})
	}
	return hits, nil
}

func (s *ncmSource) Fetch(ctx context.Context, hit SearchHit) (Result, error) {
	u := QueryURL("https://music.163.com/api/song/lyric", url.Values{
		"id": {hit.ID}, "lv": {"1"}, "kv": {"1"}, "tv": {"-1"}, "rv": {"1"}, "yv": {"-1"},
	})
	hdr := http.Header{
		"Referer":    {"https://music.163.com/"},
		"User-Agent": {"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36"},
	}
	raw, err := HTTPGet(ctx, s.client, u, hdr)
	if err != nil {
		return Result{Source: "ncm", Status: StatusError, Err: err}, err
	}
	var resp struct {
		Lrc struct {
			Lyric string `json:"lyric"`
		} `json:"lrc"`
		Tlyric struct {
			Lyric string `json:"lyric"`
		} `json:"tlyric"`
		Romalrc struct {
			Lyric string `json:"lyric"`
		} `json:"romalrc"`
		Yrc struct {
			Lyric string `json:"lyric"`
		} `json:"yrc"`
	}
	if err := DecodeJSON(raw, &resp); err != nil {
		return Result{Source: "ncm", Status: StatusError, Err: err}, err
	}
	orig := strings.TrimSpace(resp.Yrc.Lyric)
	if orig == "" {
		orig = strings.TrimSpace(resp.Lrc.Lyric)
	}
	trans := strings.TrimSpace(resp.Tlyric.Lyric)
	roma := strings.TrimSpace(resp.Romalrc.Lyric)
	if orig == "" {
		return Result{Source: "ncm", Status: StatusMissing}, nil
	}
	lines, combined := combineLyrics(orig, roma, trans)
	return Result{Lines: lines, Raw: combined, Translation: trans, Romaji: roma, Source: "ncm", Status: StatusOK}, nil
}

// ── Kugou Music (KRC XOR+zlib + LRC fallback) ────────────────────────────────

type kugouSource struct{ client *http.Client }

func (s *kugouSource) Name() string { return "kugou" }

func (s *kugouSource) Search(ctx context.Context, query string) ([]SearchHit, error) {
	// Prefer mobiles.kugou.com v3 search (returns song hash needed for KRC lookup).
	searchURLs := []string{
		"https://mobiles.kugou.com/api/v3/search/song",
		"http://mobilecdn.kugou.com/api/v3/search/song",
	}
	hdr := http.Header{
		"Referer":    {"https://www.kugou.com/"},
		"User-Agent": {"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36"},
	}
	for _, base := range searchURLs {
		u := QueryURL(base, url.Values{
			"format": {"json"}, "keyword": {query}, "page": {"1"}, "pagesize": {"20"}, "showtype": {"1"},
		})
		raw, err := HTTPGet(ctx, s.client, u, hdr)
		if err != nil {
			continue
		}
		var resp struct {
			Data struct {
				Info []struct {
					Hash       string `json:"hash"`
					SongName   string `json:"songname"`
					SingerName string `json:"singername"`
					AlbumName  string `json:"album_name"`
					Duration   int64  `json:"duration"`
				} `json:"info"`
			} `json:"data"`
		}
		if DecodeJSON(raw, &resp) == nil && len(resp.Data.Info) > 0 {
			hits := make([]SearchHit, 0, len(resp.Data.Info))
			for _, it := range resp.Data.Info {
				if it.Hash == "" {
					continue
				}
				hits = append(hits, SearchHit{
					ID:       "hash:" + it.Hash,
					Title:    it.SongName,
					Artist:   it.SingerName,
					Album:    it.AlbumName,
					Duration: time.Duration(it.Duration) * time.Second,
				})
			}
			if len(hits) > 0 {
				return hits, nil
			}
		}
	}
	// Fallback direct krcs search
	u := QueryURL("https://krcs.kugou.com/search", url.Values{
		"ver": {"1"}, "man": {"yes"}, "client": {"mobi"}, "keyword": {query},
	})
	raw, err := HTTPGet(ctx, s.client, u, hdr)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Candidates []struct {
			ID        string `json:"id"`
			AccessKey string `json:"accesskey"`
			Song      string `json:"song"`
			Singer    string `json:"singer"`
			Duration  int64  `json:"duration"`
		} `json:"candidates"`
	}
	if err := DecodeJSON(raw, &resp); err != nil {
		return nil, err
	}
	hits := make([]SearchHit, 0, len(resp.Candidates))
	for _, c := range resp.Candidates {
		if c.ID == "" || c.AccessKey == "" {
			continue
		}
		hits = append(hits, SearchHit{
			ID:       c.ID + "|" + c.AccessKey,
			Title:    c.Song,
			Artist:   c.Singer,
			Duration: time.Duration(c.Duration) * time.Millisecond,
		})
	}
	return hits, nil
}

func (s *kugouSource) Fetch(ctx context.Context, hit SearchHit) (Result, error) {
	hdr := http.Header{
		"Referer":    {"https://www.kugou.com/"},
		"User-Agent": {"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36"},
	}
	var id, key string
	if strings.HasPrefix(hit.ID, "hash:") {
		hash := strings.TrimPrefix(hit.ID, "hash:")
		su := QueryURL("https://krcs.kugou.com/search", url.Values{
			"ver": {"1"}, "man": {"yes"}, "client": {"pc"}, "keyword": {""}, "duration": {""}, "hash": {hash},
		})
		sraw, err := HTTPGet(ctx, s.client, su, hdr)
		if err != nil {
			return Result{Source: "kugou", Status: StatusError, Err: err}, err
		}
		var sresp struct {
			Candidates []struct {
				ID        string `json:"id"`
				AccessKey string `json:"accesskey"`
			} `json:"candidates"`
		}
		if err := DecodeJSON(sraw, &sresp); err != nil || len(sresp.Candidates) == 0 {
			return Result{Source: "kugou", Status: StatusMissing}, nil
		}
		id = sresp.Candidates[0].ID
		key = sresp.Candidates[0].AccessKey
	} else {
		var ok bool
		id, key, ok = strings.Cut(hit.ID, "|")
		if !ok {
			return Result{Source: "kugou", Status: StatusMissing}, nil
		}
	}

	// Try KRC (word-by-word XOR+zlib) first, then plain LRC fallback.
	for _, fmtName := range []string{"krc", "lrc"} {
		u := QueryURL("https://lyrics.kugou.com/download", url.Values{
			"ver": {"1"}, "client": {"pc"}, "id": {id}, "accesskey": {key}, "fmt": {fmtName}, "charset": {"utf8"},
		})
		raw, err := HTTPGet(ctx, s.client, u, hdr)
		if err != nil {
			continue
		}
		var resp struct {
			Status  int    `json:"status"`
			Content string `json:"content"`
		}
		if DecodeJSON(raw, &resp) != nil || resp.Content == "" {
			continue
		}
		dec, err := base64.StdEncoding.DecodeString(resp.Content)
		if err != nil {
			continue
		}
		var text string
		if fmtName == "krc" {
			text = strings.TrimSpace(DecryptKRC(dec))
		} else {
			text = strings.TrimSpace(string(dec))
		}
		if text == "" {
			continue
		}
		lines := ParseWordLyrics(text)
		if len(lines) == 0 {
			lines = parsePlainLines(text)
		}
		return Result{Lines: lines, Raw: text, Source: "kugou", Status: StatusOK}, nil
	}
	return Result{Source: "kugou", Status: StatusMissing}, nil
}

// ── QQ Music (QRC 3DES+zlib via musicu.fcg + legacy fallback) ────────────────

type qqSource struct{ client *http.Client }

func (s *qqSource) Name() string { return "qqmusic" }

var qqHexRE = regexp.MustCompile(`^[0-9a-fA-F]+$`)

func decodeQQLyricField(raw string) string {
	text := strings.TrimSpace(raw)
	if text == "" {
		return ""
	}
	if len(text)%2 == 0 && qqHexRE.MatchString(text) {
		if b, err := hex.DecodeString(text); err == nil {
			return ExtractQRCContent(DecryptQRC(b))
		}
	}
	if b, err := base64.StdEncoding.DecodeString(text); err == nil {
		asText := string(b)
		if strings.HasPrefix(asText, "[ti:") || strings.Contains(asText, "[0") || regexp.MustCompile(`(?m)^\[\d+,\d+\]`).MatchString(asText) {
			return asText
		}
		return ExtractQRCContent(DecryptQRC(b))
	}
	return html.UnescapeString(text)
}

func (s *qqSource) Search(ctx context.Context, query string) ([]SearchHit, error) {
	u := QueryURL("https://c.y.qq.com/soso/fcgi-bin/client_search_cp", url.Values{
		"p": {"1"}, "n": {"20"}, "w": {query}, "format": {"json"},
	})
	hdr := http.Header{"Referer": {"https://y.qq.com/"}, "User-Agent": {"Mozilla/5.0"}}
	raw, err := HTTPGet(ctx, s.client, u, hdr)
	if err != nil {
		return nil, err
	}
	sraw := strings.TrimSpace(string(raw))
	if strings.HasPrefix(sraw, "callback(") {
		sraw = strings.TrimSuffix(strings.TrimSuffix(sraw[len("callback("):], ";"), ")")
	}
	var resp struct {
		Data struct {
			Song struct {
				List []struct {
					SongMID  string `json:"songmid"`
					SongName string `json:"songname"`
					Album    string `json:"albumname"`
					Interval int64  `json:"interval"`
					Singer   []struct {
						Name string `json:"name"`
					} `json:"singer"`
				} `json:"list"`
			} `json:"song"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(sraw), &resp); err != nil {
		return nil, err
	}
	hits := make([]SearchHit, 0, len(resp.Data.Song.List))
	for _, it := range resp.Data.Song.List {
		var arts []string
		for _, sg := range it.Singer {
			if sg.Name != "" {
				arts = append(arts, sg.Name)
			}
		}
		hits = append(hits, SearchHit{
			ID:       it.SongMID,
			Title:    it.SongName,
			Artist:   strings.Join(arts, " / "),
			Album:    it.Album,
			Duration: time.Duration(it.Interval) * time.Second,
		})
	}
	return hits, nil
}

func (s *qqSource) Fetch(ctx context.Context, hit SearchHit) (Result, error) {
	if res, ok := s.fetchQRC(ctx, hit.ID); ok {
		return res, nil
	}
	return s.fetchLegacy(ctx, hit.ID)
}

func (s *qqSource) fetchQRC(ctx context.Context, songMID string) (Result, bool) {
	bodyBytes, _ := json.Marshal(map[string]any{
		"comm": map[string]any{"ct": 19, "cv": 1859, "uin": "0"},
		"req": map[string]any{
			"module": "music.musichallSong.PlayLyricInfo",
			"method": "GetPlayLyricInfo",
			"param":  map[string]any{"songMID": songMID, "trans": 1, "roma": 1, "qrc": 1},
		},
	})
	client := s.client
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://u.y.qq.com/cgi-bin/musicu.fcg", bytes.NewReader(bodyBytes))
	if err != nil {
		return Result{}, false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", "https://y.qq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Result{}, false
	}
	var root struct {
		Req struct {
			Data struct {
				Lyric string `json:"lyric"`
				Trans string `json:"trans"`
				Roma  string `json:"roma"`
			} `json:"data"`
		} `json:"req"`
		Req1 struct {
			Data struct {
				Lyric string `json:"lyric"`
				Trans string `json:"trans"`
				Roma  string `json:"roma"`
			} `json:"data"`
		} `json:"req_1"`
	}
	if json.NewDecoder(resp.Body).Decode(&root) != nil {
		return Result{}, false
	}
	data := root.Req.Data
	if data.Lyric == "" {
		data = root.Req1.Data
	}
	if data.Lyric == "" {
		return Result{}, false
	}
	orig := strings.TrimSpace(decodeQQLyricField(data.Lyric))
	trans := strings.TrimSpace(decodeQQLyricField(data.Trans))
	roma := strings.TrimSpace(decodeQQLyricField(data.Roma))
	if orig == "" {
		return Result{}, false
	}
	lines, combined := combineLyrics(orig, roma, trans)
	return Result{Lines: lines, Raw: combined, Translation: trans, Romaji: roma, Source: "qqmusic", Status: StatusOK}, true
}

func (s *qqSource) fetchLegacy(ctx context.Context, songMID string) (Result, error) {
	u := QueryURL("https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg", url.Values{
		"songmid": {songMID}, "format": {"json"}, "nobase64": {"1"},
	})
	hdr := http.Header{"Referer": {"https://y.qq.com/"}, "User-Agent": {"Mozilla/5.0"}}
	raw, err := HTTPGet(ctx, s.client, u, hdr)
	if err != nil {
		return Result{Source: "qqmusic", Status: StatusError, Err: err}, err
	}
	var resp struct {
		Lyric string `json:"lyric"`
		Trans string `json:"trans"`
	}
	if err := DecodeJSON(raw, &resp); err != nil {
		return Result{Source: "qqmusic", Status: StatusError, Err: err}, err
	}
	lrc := html.UnescapeString(strings.TrimSpace(resp.Lyric))
	trans := html.UnescapeString(strings.TrimSpace(resp.Trans))
	if lrc == "" {
		return Result{Source: "qqmusic", Status: StatusMissing}, nil
	}
	lines, combined := combineLyrics(lrc, "", trans)
	return Result{Lines: lines, Raw: combined, Translation: trans, Source: "qqmusic", Status: StatusOK}, nil
}

// ── AMLL TTML DB (amll-dev/amll-ttml-db, 4-platform index.jsonl) ─────────────

var (
	amllPlatforms = []string{"ncm", "qq", "apple", "spotify"}
	amllJSDelivr  = "https://cdn.jsdelivr.net/gh/amll-dev/amll-ttml-db@main/"
	amllRawBase   = "https://raw.githubusercontent.com/amll-dev/amll-ttml-db/main/"
	amllNCMMirror = "https://amll-ttml-db.stevexmh.net/ncm/"
	amllBonus     = map[string]float64{"ncm": 6, "qq": 3, "apple": 1, "spotify": 0}
	amllNormRE    = regexp.MustCompile(`[·・、，。！？：“”‘’"（）()\[\]{}\-_/\\|《》<>` + "`" + `~!@#$%^&*+=?;:,'.\x{3000}]`)
	amllSpaceRE   = regexp.MustCompile(`\s+`)
)

func (s *amllSource) Fetch(ctx context.Context, hit SearchHit) (Result, error) {
	plat, pid, ok := strings.Cut(hit.ID, ":")
	if _, known := amllBonus[plat]; !ok || !known || pid == "" {
		return Result{Source: "amll", Status: StatusMissing}, nil
	}
	var tries []string
	if plat == "ncm" {
		tries = append(tries, amllNCMMirror+url.PathEscape(pid))
	}
	tries = append(tries,
		amllJSDelivr+plat+"-lyrics/"+url.PathEscape(pid)+".ttml",
		amllRawBase+plat+"-lyrics/"+url.PathEscape(pid)+".ttml",
	)
	hdr := http.Header{"User-Agent": {"Carminium/1.0 (https://github.com/ProjectCarminium)"}, "Accept": {"application/xml, text/xml, text/plain, */*"}}
	for _, u := range tries {
		raw, err := HTTPGet(ctx, s.client, u, hdr)
		if err != nil {
			continue
		}
		ttml := string(raw)
		if lines := parseTTML(ttml); len(lines) > 0 {
			return Result{Lines: lines, Raw: ttml, Source: "amll", Status: StatusOK}, nil
		}
	}
	return Result{Source: "amll", Status: StatusMissing}, nil
}

func parsePlainLines(text string) []Line {
	var out []Line
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if s := strings.TrimSpace(raw); s != "" {
			out = append(out, Line{Text: s})
		}
	}
	return out
}
