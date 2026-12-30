package sources

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Jellyfin and Emby share the MediaBrowser API, but prefer different stream endpoints.
func IsJellyfin(mode string) bool {
	return strings.EqualFold(mode, "jellyfin") || strings.EqualFold(mode, "emby")
}

type JellyfinClient struct {
	mode, base, username, password string
	mu                             sync.Mutex
	token, userID                  string
}

var _ Source = (*JellyfinClient)(nil)

var mediaAuthorization = func() string {
	host, _ := os.Hostname()
	id := sha256.Sum256([]byte(host))
	return fmt.Sprintf(`MediaBrowser Client="Carminium", Device="Desktop", DeviceId="carminium-%x", Version="1.0.0"`, id[:8])
}()

// Custom MediaBrowser headers must not follow redirects to a different origin.
var mediaHTTP = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	origin := via[0].URL
	if len(via) >= 10 || req.URL.Scheme != origin.Scheme || !strings.EqualFold(req.URL.Host, origin.Host) {
		return http.ErrUseLastResponse
	}
	return nil
}}

func NewJellyfin(mode, server, username, password string) *JellyfinClient {
	base := strings.TrimSpace(server)
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		base = ""
	} else {
		u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = "", "", "", false
		base = strings.TrimRight(u.String(), "/")
		for _, suffix := range []string{"/web/index.html", "/web/index.htm", "/web", "/rest"} {
			if strings.HasSuffix(strings.ToLower(base), suffix) && len(u.Path) >= len(suffix) {
				base = strings.TrimRight(base[:len(base)-len(suffix)], "/")
				break
			}
		}
	}
	return &JellyfinClient{mode: strings.ToLower(mode), base: base, username: username, password: password}
}

func (c *JellyfinClient) Name() string { return c.mode }
func (c *JellyfinClient) Capabilities() Capabilities {
	return Capabilities{Search: true, Browse: true, Stream: true, Lyrics: true, Playlists: true}
}

func mediaJSON(body io.Reader, out any) error {
	reader := bufio.NewReader(body)
	if prefix, _ := reader.Peek(3); bytes.Equal(prefix, []byte("\xef\xbb\xbf")) {
		_, _ = reader.Discard(3)
	}
	return json.NewDecoder(reader).Decode(out)
}

func (c *JellyfinClient) authenticate(ctx context.Context, expired string) (string, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.token != expired {
		return c.token, c.userID, nil
	}
	c.token, c.userID = "", ""
	if c.base == "" {
		return "", "", errors.New("无效的媒体服务器地址")
	}
	payload, err := json.Marshal(map[string]string{"Username": c.username, "Pw": c.password, "Password": c.password})
	if err != nil {
		return "", "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, err := c.send(ctx, http.MethodPost, c.base+"/Users/AuthenticateByName", "", bytes.NewReader(payload))
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 400 || resp.StatusCode == 403 {
		return "", "", errors.New("用户名或密码错误")
	}
	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("%s: 登录失败 (HTTP %d)", c.mode, resp.StatusCode)
	}
	var login struct {
		AccessToken string
		User        struct{ ID string }
	}
	if err := mediaJSON(resp.Body, &login); err != nil || login.AccessToken == "" || login.User.ID == "" || strings.ContainsAny(login.AccessToken, "\r\n\"") {
		return "", "", errors.New("无效的媒体服务器登录响应")
	}
	c.token, c.userID = login.AccessToken, login.User.ID
	return c.token, c.userID, nil
}

func (c *JellyfinClient) send(ctx context.Context, method, rawURL, token string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, errors.New("无效的媒体服务器请求")
	}
	auth := mediaAuthorization
	if token != "" {
		auth += `, Token="` + token + `"`
		req.Header.Set("X-Emby-Token", token)
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("X-Emby-Authorization", auth)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := mediaHTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// url.Error includes the full URL, which may contain the playback token.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("%s: %w", c.mode, err)
	}
	return resp, nil
}

// request retries only an explicit authentication rejection. Concurrent 401s share a login.
func (c *JellyfinClient) request(ctx context.Context, method, endpoint string, q url.Values) (*http.Response, error) {
	var expired string
	for {
		token, uid, err := c.authenticate(ctx, expired)
		if err != nil {
			return nil, err
		}
		rawURL := c.base + endpoint
		if q != nil {
			q.Set("userId", uid)
			rawURL += "?" + q.Encode()
		}
		resp, err := c.send(ctx, method, rawURL, token, nil)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, nil
		}
		resp.Body.Close()
		if resp.StatusCode == 401 && expired == "" {
			expired = token
			continue
		}
		return nil, &HTTPError{Status: resp.StatusCode, Operation: fmt.Sprintf("%s HTTP %d", c.mode, resp.StatusCode)}
	}
}

func (c *JellyfinClient) get(ctx context.Context, endpoint string, q url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := c.request(ctx, http.MethodGet, endpoint, q)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return mediaJSON(resp.Body, out)
}

func (c *JellyfinClient) PingInfo(ctx context.Context) (string, bool, error) {
	if _, _, err := c.authenticate(ctx, ""); err != nil {
		return "", false, err
	}
	var info struct{ Version string }
	// Server information is restricted to administrators on some installations.
	var e *HTTPError
	if err := c.get(ctx, "/System/Info", nil, &info); err != nil && !(errors.As(err, &e) && (e.Status == 403 || e.Status == 404)) {
		return "", false, err
	}
	return info.Version, false, nil
}

type mediaItem struct {
	ID, Name, Type, MediaType, AlbumID, Album, AlbumName, AlbumArtist, Artist, Genre, Path, Container string
	PrimaryImageTag, AlbumPrimaryImageTag                                                             string
	ImageTags                                                                                         struct{ Primary string }
	Genres, Artists                                                                                   []string
	MediaSources                                                                                      []struct {
		Size      int64
		Bitrate   int
		Container string
	}
	Size, RunTimeTicks                                         int64
	IndexNumber, ParentIndexNumber, ProductionYear, ChildCount int
}

func (item *mediaItem) artist() string {
	if len(item.Artists) > 0 {
		return item.Artists[0]
	}
	if item.Artist != "" {
		return item.Artist
	}
	return item.AlbumArtist
}
func (item *mediaItem) album() Album {
	a := Album{ID: item.ID, Name: item.Name, Artist: item.AlbumArtist, Year: item.ProductionYear}
	if a.Artist == "" {
		a.Artist = item.artist()
	}
	if item.ImageTags.Primary != "" || item.PrimaryImageTag != "" || item.AlbumPrimaryImageTag != "" {
		a.CoverArtID = item.ID
	}
	return a
}
func (item *mediaItem) track() Track {
	t := Track{ID: item.ID, Title: item.Name, Artist: item.artist(), Album: item.Album, AlbumArtist: item.AlbumArtist, TrackNumber: item.IndexNumber, DiscNumber: item.ParentIndexNumber, Year: item.ProductionYear, Duration: time.Duration((item.RunTimeTicks+5000)/10000) * time.Millisecond, Size: item.Size, Genre: item.Genre, Source: "subsonic", Path: item.Path}
	if t.Album == "" {
		t.Album = item.AlbumName
	}
	if t.AlbumArtist == "" {
		t.AlbumArtist = t.Artist
	}
	if len(item.Genres) > 0 {
		t.Genre = item.Genres[0]
	}
	t.CoverArtID = item.AlbumID
	if item.AlbumID == "" || (item.AlbumPrimaryImageTag == "" && (item.ImageTags.Primary != "" || item.PrimaryImageTag != "")) {
		t.CoverArtID = item.ID
	}
	ext := item.Container
	if len(item.MediaSources) > 0 {
		m := item.MediaSources[0]
		if t.Size == 0 {
			t.Size = m.Size
		}
		t.BitRate = (m.Bitrate + 500) / 1000
		if ext == "" {
			ext = m.Container
		}
	}
	if ext == "" {
		ext = strings.TrimPrefix(path.Ext(item.Path), ".")
	}
	ext, _, _ = strings.Cut(ext, ",")
	if len(ext) <= 8 && !strings.ContainsAny(ext, "/\\.") {
		t.Suffix = strings.ToLower(ext)
	}
	return t
}

const mediaFields = "Genres,DateCreated,MediaSources,Path,BasicSyncInfo,ChildCount"

func (c *JellyfinClient) items(ctx context.Context, endpoint string, q url.Values, visit func(*mediaItem)) error {
	const limit = 200
	q.Set("Fields", mediaFields)
	q.Set("Limit", strconv.Itoa(limit))
	for start, pages := 0, 0; ; pages++ {
		q.Set("StartIndex", strconv.Itoa(start))
		var page struct {
			Items            []mediaItem
			TotalRecordCount int
		}
		if err := c.get(ctx, endpoint, q, &page); err != nil {
			return err
		}
		// Some proxies ignore StartIndex. Do not accumulate the same full page
		// indefinitely when the response does not provide a total count.
		if pages >= 500 && page.TotalRecordCount == 0 || page.Items == nil || len(page.Items) == 0 && page.TotalRecordCount > start {
			return errors.New("媒体服务器返回不完整的列表")
		}
		for i := range page.Items {
			if page.Items[i].ID == "" {
				return errors.New("媒体服务器列表缺少项目 ID")
			}
			visit(&page.Items[i])
		}
		start += len(page.Items)
		if len(page.Items) == 0 || (page.TotalRecordCount > 0 && start >= page.TotalRecordCount) || (page.TotalRecordCount == 0 && len(page.Items) < limit) {
			return nil
		}
	}
}

func mediaQuery(kind string) url.Values {
	return url.Values{"Recursive": {"true"}, "IncludeItemTypes": {kind}, "SortBy": {"SortName"}, "SortOrder": {"Ascending"}}
}

func (c *JellyfinClient) Albums(ctx context.Context) ([]Album, error) {
	var albums []Album
	err := c.items(ctx, "/Items", mediaQuery("MusicAlbum"), func(i *mediaItem) { albums = append(albums, i.album()) })
	return albums, err
}

func (c *JellyfinClient) Browse(ctx context.Context, id string) ([]Track, error) {
	q := mediaQuery("Audio")
	if id != "" {
		q.Set("ParentId", id)
	}
	q.Set("SortBy", "IndexNumber,SortName")
	var tracks []Track
	err := c.items(ctx, "/Items", q, func(i *mediaItem) { tracks = append(tracks, i.track()) })
	return tracks, err
}

func (c *JellyfinClient) Search(ctx context.Context, query string) (SearchResult, error) {
	q := mediaQuery("MusicArtist,MusicAlbum,Audio")
	q.Set("searchTerm", query)
	var result SearchResult
	err := c.items(ctx, "/Items", q, func(i *mediaItem) {
		switch i.Type {
		case "Audio":
			result.Tracks = append(result.Tracks, i.track())
		case "MusicAlbum":
			result.Albums = append(result.Albums, i.album())
		case "MusicArtist":
			result.Artists = append(result.Artists, Artist{ID: i.ID, Name: i.Name, CoverArtID: i.ID})
		}
	})
	return result, err
}

func (c *JellyfinClient) GetPlaylists(ctx context.Context) ([]Playlist, error) {
	var playlists []Playlist
	err := c.items(ctx, "/Items", mediaQuery("Playlist"), func(i *mediaItem) {
		if i.MediaType != "" && i.MediaType != "Audio" {
			return
		}
		playlists = append(playlists, Playlist{ID: i.ID, Name: i.Name, SongCount: i.ChildCount, Duration: time.Duration(i.RunTimeTicks) * 100})
	})
	return playlists, err
}

func (c *JellyfinClient) GetPlaylist(ctx context.Context, id string) (Playlist, error) {
	p := Playlist{ID: id}
	err := c.items(ctx, "/Playlists/"+url.PathEscape(id)+"/Items", url.Values{}, func(i *mediaItem) {
		if i.Type == "Audio" || i.MediaType == "Audio" {
			t := i.track()
			p.Tracks = append(p.Tracks, t)
			p.Duration += t.Duration
		}
	})
	p.SongCount = len(p.Tracks)
	return p, err
}

func (c *JellyfinClient) AddToPlaylist(ctx context.Context, id string, ids []string) error {
	resp, err := c.request(ctx, http.MethodPost, "/Playlists/"+url.PathEscape(id)+"/Items", url.Values{"ids": {strings.Join(ids, ",")}})
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *JellyfinClient) Cover(ctx context.Context, id string, size int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	resp, err := c.request(ctx, http.MethodGet, "/Items/"+url.PathEscape(id)+"/Images/Primary", url.Values{"maxHeight": {strconv.Itoa(size)}, "quality": {"90"}})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const maxBytes = 8 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if len(b) > maxBytes {
		return nil, errors.New("媒体服务器封面过大")
	}
	return b, err
}

func (c *JellyfinClient) streamEndpoints(id string) [2]string {
	base := "/Audio/" + url.PathEscape(id)
	endpoints := [2]string{base + "/universal?Static=true", base + "/stream?static=true"}
	if c.mode == "emby" {
		endpoints[0], endpoints[1] = endpoints[1], endpoints[0]
	}
	return endpoints
}

// ResolveStreamURL uses a header-only request to renew expired sessions before
// handing a URL to the external decoder and the stream cache.
func (c *JellyfinClient) ResolveStreamURL(ctx context.Context, id string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for n, ep := range c.streamEndpoints(id) {
		resp, err := c.request(ctx, http.MethodHead, ep, nil)
		if err != nil {
			var e *HTTPError
			if !errors.As(err, &e) {
				return "", err
			}
			if n == 0 && (e.Status == 404 || e.Status == 400) {
				continue
			}
			if e.Status != 405 && e.Status != 501 {
				return "", err
			}
		} else {
			resp.Body.Close()
		}
		token, _, err := c.authenticate(ctx, "")
		if err != nil {
			return "", err
		}
		return c.base + ep + "&api_key=" + url.QueryEscape(token), nil
	}
	return "", ErrUnsupported
}

func (c *JellyfinClient) Stream(ctx context.Context, t Track) (io.ReadCloser, error) {
	for n, ep := range c.streamEndpoints(t.ID) {
		resp, err := c.request(ctx, http.MethodGet, ep, nil)
		if err == nil {
			return resp.Body, nil
		}
		var e *HTTPError
		if n == 0 && errors.As(err, &e) && (e.Status == 404 || e.Status == 400) {
			continue
		}
		return nil, err
	}
	return nil, ErrUnsupported
}

func (c *JellyfinClient) Lyrics(ctx context.Context, t Track) (Lyrics, error) {
	var raw json.RawMessage
	if err := c.get(ctx, "/Audio/"+url.PathEscape(t.ID)+"/Lyrics", url.Values{}, &raw); err != nil {
		return Lyrics{}, err
	}
	result := Lyrics{Source: c.mode}
	if len(raw) > 0 && raw[0] == '"' {
		err := json.Unmarshal(raw, &result.Text)
		result.Synced = strings.HasPrefix(result.Text, "[")
		return result, err
	}
	var reply struct {
		Lyrics []struct {
			Text, Value string
			Start       *int64
		}
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return Lyrics{}, err
	}
	var lines []string
	for _, l := range reply.Lyrics {
		text := l.Text
		if text == "" {
			text = l.Value
		}
		if l.Start != nil {
			ms := (*l.Start + 5000) / 10000
			text = fmt.Sprintf("[%02d:%02d.%03d]%s", ms/60000, ms/1000%60, ms%1000, text)
			result.Synced = true
		}
		lines = append(lines, text)
	}
	result.Text = strings.TrimSpace(strings.Join(lines, "\n"))
	return result, nil
}
