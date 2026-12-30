package sources

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SubsonicError is a protocol or transport error with a safe message.
type SubsonicError struct {
	Code    int
	Message string
}

func (e *SubsonicError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("subsonic [%d]: %s", e.Code, e.Message)
	}
	return "subsonic: " + e.Message
}

// SubsonicClient implements the Subsonic REST primitives.
type SubsonicClient struct {
	BaseURL, Username, Password string
	ProtocolVersion, ClientName string
	Timeout                     time.Duration
	InsecureTLS                 bool
	PlainPassword               bool
	client                      *http.Client
}

// NewSubsonic creates a client. Passwords are never included in errors.
func NewSubsonic(server, username, password string) *SubsonicClient {
	base := strings.TrimRight(strings.TrimSpace(server), "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	if !strings.HasSuffix(base, "/rest") {
		base += "/rest"
	}
	return &SubsonicClient{BaseURL: base, Username: username, Password: password, ProtocolVersion: "1.16.1", ClientName: "Carminium", Timeout: 20 * time.Second}
}

func (s *SubsonicClient) Name() string { return "subsonic" }
func (s *SubsonicClient) Capabilities() Capabilities {
	return Capabilities{Search: true, Browse: true, Stream: true, Lyrics: true, Like: true, Playlists: true, History: true, Settings: true, Account: true}
}

func (s *SubsonicClient) httpClient() *http.Client {
	if s.client != nil {
		return s.client
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if s.InsecureTLS {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	s.client = &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return nil }}
	return s.client
}

// AuthParams returns a cryptographically random salt + MD5(password+salt) token.
func (s *SubsonicClient) AuthParams() url.Values {
	p := url.Values{"u": {s.Username}, "v": {s.ProtocolVersion}, "c": {s.ClientName}, "f": {"json"}}
	if s.PlainPassword {
		p.Set("p", s.Password)
		return p
	}
	var saltBytes [8]byte
	_, _ = rand.Read(saltBytes[:])
	salt := hex.EncodeToString(saltBytes[:])
	sum := md5.Sum([]byte(s.Password + salt))
	p.Set("t", hex.EncodeToString(sum[:]))
	p.Set("s", salt)
	return p
}

// BuildURL constructs an endpoint URL and never mutates caller values.
func (s *SubsonicClient) BuildURL(endpoint string, params url.Values) string {
	p := s.AuthParams()
	for k, vs := range params {
		for _, v := range vs {
			p.Add(k, v)
		}
	}
	return strings.TrimRight(s.BaseURL, "/") + "/" + strings.TrimLeft(endpoint, "/") + ".view?" + p.Encode()
}

func (s *SubsonicClient) request(ctx context.Context, endpoint string, params url.Values, binary bool) ([]byte, http.Header, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BuildURL(endpoint, params), nil)
	if err != nil {
		return nil, nil, 0, err
	}
	req.Header.Set("User-Agent", s.ClientName+"/1.0")
	req.Header.Set("Accept-Encoding", "gzip, deflate")
	if binary {
		req.Header.Set("Accept", "*/*")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer resp.Body.Close()
	var r io.Reader = resp.Body
	enc := strings.ToLower(resp.Header.Get("Content-Encoding"))
	switch {
	case strings.Contains(enc, "gzip"):
		gz, e := gzip.NewReader(resp.Body)
		if e != nil {
			return nil, resp.Header, resp.StatusCode, e
		}
		defer gz.Close()
		r = gz
	case strings.Contains(enc, "deflate"):
		fl := flate.NewReader(resp.Body)
		defer fl.Close()
		r = fl
	}
	maxBytes := int64(16 << 20)
	if binary {
		maxBytes = 32 << 20
	}
	b, err := io.ReadAll(io.LimitReader(r, maxBytes))
	if err != nil {
		return nil, resp.Header, resp.StatusCode, err
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if resp.StatusCode >= 400 {
		return b, resp.Header, resp.StatusCode, &HTTPError{resp.StatusCode, endpoint}
	}
	return b, resp.Header, resp.StatusCode, nil
}

func (s *SubsonicClient) call(ctx context.Context, endpoint string, params url.Values) (map[string]any, error) {
	res, err := s.callOnce(ctx, endpoint, params)
	if err != nil && !s.PlainPassword {
		var se *SubsonicError
		if ok := asSubsonicError(err, &se); ok && (se.Code == 40 || se.Code == 41) {
			// Legacy server fallback to plain password auth when token auth is rejected.
			plain := *s
			plain.PlainPassword = true
			if res2, err2 := plain.callOnce(ctx, endpoint, params); err2 == nil {
				s.PlainPassword = true
				return res2, nil
			}
		}
	}
	return res, err
}

func asSubsonicError(err error, dst **SubsonicError) bool {
	if se, ok := err.(*SubsonicError); ok {
		*dst = se
		return true
	}
	return false
}

func (s *SubsonicClient) callOnce(ctx context.Context, endpoint string, params url.Values) (map[string]any, error) {
	b, _, _, err := s.request(ctx, endpoint, params, false)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err = json.Unmarshal(b, &root); err != nil {
		return nil, &SubsonicError{Message: "invalid JSON response"}
	}
	if v, ok := root["subsonic-response"].(map[string]any); ok {
		root = v
	}
	if st, _ := root["status"].(string); st != "" && st != "ok" {
		e, _ := root["error"].(map[string]any)
		code, _ := e["code"].(float64)
		msg, _ := e["message"].(string)
		return nil, &SubsonicError{int(code), msg}
	}
	return root, nil
}

// Ping checks protocol availability.
func (s *SubsonicClient) Ping(ctx context.Context) error {
	_, err := s.call(ctx, "ping", nil)
	return err
}

// PingInfo checks protocol availability and returns server version + OpenSubsonic capability.
func (s *SubsonicClient) PingInfo(ctx context.Context) (version string, openSubsonic bool, err error) {
	root, err := s.call(ctx, "ping", nil)
	if err != nil {
		return "", false, err
	}
	version = str(root["version"])
	if v, ok := root["openSubsonic"].(bool); ok {
		openSubsonic = v
	}
	if !openSubsonic {
		if sv := str(root["serverVersion"]); sv != "" && version == "" {
			version = sv
		}
	}
	return version, openSubsonic, nil
}

// GetAlbumList2 fetches a page of albums for full library sync.
func (s *SubsonicClient) GetAlbumList2(ctx context.Context, listType string, offset, size int) ([]Album, error) {
	if listType == "" {
		listType = "alphabeticalByName"
	}
	if size <= 0 {
		size = 500
	}
	if offset < 0 {
		offset = 0
	}
	p := url.Values{
		"type":   {listType},
		"size":   {strconv.Itoa(size)},
		"offset": {strconv.Itoa(offset)},
	}
	root, err := s.call(ctx, "getAlbumList2", p)
	if err != nil {
		return nil, err
	}
	container, _ := root["albumList2"].(map[string]any)
	var out []Album
	for _, x := range list(container["album"]) {
		m, _ := x.(map[string]any)
		out = append(out, Album{
			ID:         str(m["id"]),
			Name:       str(m["name"]),
			Artist:     str(m["artist"]),
			CoverArtID: str(m["coverArt"]),
			Year:       num(m["year"]),
		})
	}
	return out, nil
}

// CoverArtURL builds a signed getCoverArt endpoint URL.
func (s *SubsonicClient) CoverArtURL(coverID string, size int) string {
	if strings.TrimSpace(coverID) == "" {
		return ""
	}
	p := url.Values{"id": {coverID}}
	if size > 0 {
		p.Set("size", strconv.Itoa(size))
	}
	return s.BuildURL("getCoverArt", p)
}

// GetPlaylists returns all server playlists.
func (s *SubsonicClient) GetPlaylists(ctx context.Context) ([]Playlist, error) {
	root, err := s.call(ctx, "getPlaylists", nil)
	if err != nil {
		return nil, err
	}
	box, _ := root["playlists"].(map[string]any)
	var out []Playlist
	for _, x := range list(box["playlist"]) {
		m, _ := x.(map[string]any)
		out = append(out, Playlist{
			ID:        str(m["id"]),
			Name:      str(m["name"]),
			SongCount: num(m["songCount"]),
			Duration:  time.Duration(num(m["duration"])) * time.Second,
		})
	}
	return out, nil
}

func (s *SubsonicClient) AddToPlaylist(ctx context.Context, id string, ids []string) error {
	_, err := s.call(ctx, "updatePlaylist", url.Values{"playlistId": {id}, "songIdToAdd": ids})
	return err
}

func (s *SubsonicClient) Albums(ctx context.Context) ([]Album, error) {
	var albums []Album
	for offset := 0; ; offset += 500 {
		page, err := s.GetAlbumList2(ctx, "alphabeticalByName", offset, 500)
		if err != nil {
			return nil, err
		}
		albums = append(albums, page...)
		if len(page) < 500 {
			return albums, nil
		}
	}
}

// GetPlaylist returns a single playlist with its ordered tracks (with XML fallback).
func (s *SubsonicClient) GetPlaylist(ctx context.Context, playlistID string) (Playlist, error) {
	root, err := s.call(ctx, "getPlaylist", url.Values{"id": {playlistID}})
	if err == nil {
		m, _ := root["playlist"].(map[string]any)
		pl := Playlist{
			ID:        str(m["id"]),
			Name:      str(m["name"]),
			SongCount: num(m["songCount"]),
			Duration:  time.Duration(num(m["duration"])) * time.Second,
		}
		for _, x := range list(m["entry"]) {
			pl.Tracks = append(pl.Tracks, parseTrack(x))
		}
		return pl, nil
	}
	// XML fallback for strict legacy Subsonic servers.
	p := s.AuthParams()
	p.Set("f", "xml")
	p.Set("id", playlistID)
	req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.BaseURL, "/")+"/getPlaylist.view?"+p.Encode(), nil)
	if rerr != nil {
		return Playlist{}, err
	}
	resp, rerr := s.httpClient().Do(req)
	if rerr != nil {
		return Playlist{}, err
	}
	defer resp.Body.Close()
	var xdoc struct {
		Playlist struct {
			ID        string `xml:"id,attr"`
			Name      string `xml:"name,attr"`
			SongCount int    `xml:"songCount,attr"`
			Duration  int    `xml:"duration,attr"`
			Entries   []struct {
				ID          string `xml:"id,attr"`
				Title       string `xml:"title,attr"`
				Artist      string `xml:"artist,attr"`
				Album       string `xml:"album,attr"`
				AlbumArtist string `xml:"albumArtist,attr"`
				CoverArt    string `xml:"coverArt,attr"`
				Suffix      string `xml:"suffix,attr"`
				Genre       string `xml:"genre,attr"`
				Track       int    `xml:"track,attr"`
				DiscNumber  int    `xml:"discNumber,attr"`
				Year        int    `xml:"year,attr"`
				Duration    int    `xml:"duration,attr"`
				Size        int64  `xml:"size,attr"`
			} `xml:"entry"`
		} `xml:"playlist"`
	}
	if xml.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&xdoc) != nil || xdoc.Playlist.ID == "" {
		return Playlist{}, err
	}
	pl := Playlist{
		ID:        xdoc.Playlist.ID,
		Name:      xdoc.Playlist.Name,
		SongCount: xdoc.Playlist.SongCount,
		Duration:  time.Duration(xdoc.Playlist.Duration) * time.Second,
	}
	for _, en := range xdoc.Playlist.Entries {
		pl.Tracks = append(pl.Tracks, Track{
			ID: en.ID, Title: en.Title, Artist: en.Artist, Album: en.Album,
			AlbumArtist: en.AlbumArtist, CoverArtID: en.CoverArt, Suffix: en.Suffix,
			Genre: en.Genre, TrackNumber: en.Track, DiscNumber: en.DiscNumber,
			Year: en.Year, Duration: time.Duration(en.Duration) * time.Second, Size: en.Size,
		})
	}
	return pl, nil
}

// Search executes search3 with bounded result counts.
func (s *SubsonicClient) Search(ctx context.Context, query string) (SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return SearchResult{}, nil
	}
	p := url.Values{"query": {query}, "artistCount": {"20"}, "albumCount": {"30"}, "songCount": {"50"}}
	root, err := s.call(ctx, "search3", p)
	if err != nil {
		return SearchResult{}, err
	}
	out := SearchResult{}
	r, _ := root["searchResult3"].(map[string]any)
	for _, x := range list(r["song"]) {
		out.Tracks = append(out.Tracks, parseTrack(x))
	}
	for _, x := range list(r["artist"]) {
		m, _ := x.(map[string]any)
		out.Artists = append(out.Artists, Artist{ID: str(m["id"]), Name: str(m["name"]), CoverArtID: str(m["coverArt"])})
	}
	for _, x := range list(r["album"]) {
		m, _ := x.(map[string]any)
		out.Albums = append(out.Albums, Album{ID: str(m["id"]), Name: str(m["name"]), Artist: str(m["artist"])})
	}
	return out, nil
}

func (s *SubsonicClient) Browse(ctx context.Context, id string) ([]Track, error) {
	p := url.Values{}
	if id != "" {
		p.Set("id", id)
	}
	root, e := s.call(ctx, "getAlbum", p)
	if e != nil {
		return nil, e
	}
	m, _ := root["album"].(map[string]any)
	albumCover := str(m["coverArt"])
	var out []Track
	for _, v := range list(m["song"]) {
		tr := parseTrack(v)
		if tr.CoverArtID == "" && albumCover != "" {
			tr.CoverArtID = albumCover
		}
		out = append(out, tr)
	}
	return out, nil
}

func (s *SubsonicClient) Stream(ctx context.Context, t Track) (io.ReadCloser, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, s.BuildURL("stream", url.Values{"id": {t.ID}}), nil)
	if e != nil {
		return nil, e
	}
	resp, e := s.httpClient().Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, &HTTPError{resp.StatusCode, "stream"}
	}
	return resp.Body, nil
}

func (s *SubsonicClient) Lyrics(ctx context.Context, t Track) (Lyrics, error) {
	root, e := s.call(ctx, "getLyricsBySongId", url.Values{"id": {t.ID}})
	if e == nil {
		m, _ := root["lyricsList"].(map[string]any)
		for _, v := range list(m["structuredLyrics"]) {
			x, _ := v.(map[string]any)
			if lines := list(x["line"]); len(lines) > 0 {
				synced, _ := x["synced"].(bool)
				if synced {
					return Lyrics{Text: structuredLRC(lines), Synced: true, Source: "subsonic"}, nil
				}
				var plain []string
				for _, lv := range lines {
					if lm, ok := lv.(map[string]any); ok {
						plain = append(plain, str(lm["value"]))
					}
				}
				return Lyrics{Text: strings.Join(plain, "\n"), Synced: false, Source: "subsonic"}, nil
			}
		}
		for _, v := range list(m["plainLyrics"]) {
			x, _ := v.(map[string]any)
			if q := str(x["value"]); q != "" {
				return Lyrics{Text: q, Source: "subsonic"}, nil
			}
		}
	}
	// Legacy Subsonic getLyrics fallback.
	if t.Artist != "" || t.Title != "" {
		if root2, e2 := s.call(ctx, "getLyrics", url.Values{"artist": {t.Artist}, "title": {t.Title}}); e2 == nil {
			if lm, ok := root2["lyrics"].(map[string]any); ok {
				if val := strings.TrimSpace(str(lm["value"])); val != "" {
					return Lyrics{Text: val, Source: "subsonic"}, nil
				}
			}
		}
	}
	return Lyrics{}, e
}

func structuredLRC(lines []any) string {
	var b strings.Builder
	for _, v := range lines {
		m, _ := v.(map[string]any)
		ms := num(m["start"])
		b.WriteString(fmt.Sprintf("[%02d:%05.2f]%s\n", ms/60000, float64(ms%60000)/1000, str(m["value"])))
	}
	return strings.TrimSpace(b.String())
}

func list(v any) []any {
	if a, ok := v.([]any); ok {
		return a
	}
	if v != nil {
		return []any{v}
	}
	return nil
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func num(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

func num64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	case string:
		i, _ := strconv.ParseInt(n, 10, 64)
		return i
	}
	return 0
}

func parseTrack(v any) Track {
	m, _ := v.(map[string]any)
	return Track{
		ID:          str(m["id"]),
		Title:       str(m["title"]),
		Artist:      str(m["artist"]),
		Album:       str(m["album"]),
		AlbumArtist: str(m["albumArtist"]),
		CoverArtID:  str(m["coverArt"]),
		Suffix:      str(m["suffix"]),
		Genre:       str(m["genre"]),
		TrackNumber: num(m["track"]),
		DiscNumber:  num(m["discNumber"]),
		Year:        num(m["year"]),
		BitRate:     num(m["bitRate"]),
		Size:        num64(m["size"]),
		Duration:    time.Duration(num(m["duration"])) * time.Second,
	}
}
