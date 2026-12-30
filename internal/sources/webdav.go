package sources

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// WebDAVEntry is a file or collection returned from PROPFIND.
type WebDAVEntry struct {
	Href, Name, ContentType string
	Size                    int64
	Collection              bool
}

// WebDAVClient implements authenticated PROPFIND and streaming.
type WebDAVClient struct {
	BaseURL, Username, Password string
	Timeout                     time.Duration
	InsecureTLS                 bool
	Client                      *http.Client
}

func NewWebDAV(server, user, password string) *WebDAVClient {
	b := strings.TrimRight(strings.TrimSpace(server), "/")
	if !strings.HasPrefix(b, "http://") && !strings.HasPrefix(b, "https://") {
		b = "http://" + b
	}
	return &WebDAVClient{BaseURL: b, Username: user, Password: password, Timeout: 30 * time.Second}
}

func (w *WebDAVClient) Name() string               { return "webdav" }
func (w *WebDAVClient) Capabilities() Capabilities { return Capabilities{Browse: true, Stream: true} }

func (w *WebDAVClient) httpClient() *http.Client {
	if w.Client != nil {
		return w.Client
	}
	to := w.Timeout
	if to <= 0 {
		to = 30 * time.Second
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if w.InsecureTLS {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	w.Client = &http.Client{Transport: tr, Timeout: to}
	return w.Client
}

func (w *WebDAVClient) auth(req *http.Request) {
	if h := w.AuthHeader(); h != "" {
		req.Header.Set("Authorization", h)
	}
}

// AuthHeader returns the HTTP Authorization header value, or empty if unauthenticated.
func (w *WebDAVClient) AuthHeader() string {
	if w.Username != "" {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(w.Username+":"+w.Password))
	}
	return ""
}

// StreamURL resolves a relative or server-absolute WebDAV href to a full HTTP(S) URL.
func (w *WebDAVClient) StreamURL(href string) string {
	return w.resolveHrefAgainst(w.BaseURL+"/", href)
}

// RelativePath converts an entry href (full URL or server-absolute path) into a clean
// path relative to BaseURL so stored `webdav://<id>/<rel>` URIs never embed `https://`.
func (w *WebDAVClient) RelativePath(href string) string {
	resolved := w.resolveHrefAgainst(w.BaseURL+"/", href)
	base, err := url.Parse(strings.TrimRight(w.BaseURL, "/") + "/")
	if err != nil {
		return strings.TrimLeft(href, "/")
	}
	u, err := url.Parse(resolved)
	if err != nil {
		return strings.TrimLeft(href, "/")
	}
	bp := base.Path
	up := u.Path
	if strings.HasPrefix(up, bp) {
		return strings.TrimLeft(up[len(bp):], "/")
	}
	return strings.TrimLeft(up, "/")
}

// Test verifies server reachability and credentials with a Depth: 0 PROPFIND.
func (w *WebDAVClient) Test(ctx context.Context) error {
	req, e := http.NewRequestWithContext(ctx, "PROPFIND", w.url(""), strings.NewReader(propfindBody))
	if e != nil {
		return e
	}
	req.Header.Set("Depth", "0")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	w.auth(req)
	resp, e := w.httpClient().Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode == 207 || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	return &HTTPError{resp.StatusCode, "PROPFIND"}
}

// WalkAudio recursively discovers audio files under root via Depth: 1 PROPFIND.
func (w *WebDAVClient) WalkAudio(ctx context.Context, root string, onDir func(string)) ([]Track, error) {
	type queueItem struct {
		href  string
		depth int
	}
	startURL := w.url(root)
	visited := map[string]bool{}
	queue := []queueItem{{href: startURL, depth: 0}}
	var out []Track

	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		cur := queue[0]
		queue = queue[1:]
		normCur := normalizeDAVKey(cur.href)
		if visited[normCur] {
			continue
		}
		visited[normCur] = true
		if onDir != nil {
			onDir(decodeDAVDisplay(cur.href))
		}
		entries, err := w.List(ctx, cur.href)
		if err != nil {
			if cur.depth == 0 {
				return nil, err
			}
			continue
		}
		for _, x := range entries {
			resolved := w.resolveHrefAgainst(cur.href, x.Href)
			normEntry := normalizeDAVKey(resolved)
			if normEntry == normCur {
				continue // skip self response
			}
			if x.Collection {
				if cur.depth < 16 && !visited[normEntry] {
					queue = append(queue, queueItem{href: ensureTrailingSlash(resolved), depth: cur.depth + 1})
				}
				continue
			}
			name := x.Name
			if unesc, err := url.PathUnescape(name); err == nil && unesc != "" {
				name = unesc
			}
			ext := strings.ToLower(path.Ext(name))
			switch ext {
			case ".mp3", ".flac", ".ogg", ".wav", ".m4a", ".aac", ".opus", ".wma", ".alac", ".aiff", ".aif", ".ape", ".wv":
				title := strings.TrimSuffix(name, path.Ext(name))
				artist, album := guessWebDAVMeta(resolved)
				rel := w.RelativePath(resolved)
				out = append(out, Track{
					ID:     rel,
					Path:   rel,
					Title:  title,
					Artist: artist,
					Album:  album,
					Suffix: strings.TrimPrefix(ext, "."),
					Size:   x.Size,
					Source: "webdav",
				})
			}
		}
	}
	return out, nil
}

func ensureTrailingSlash(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		if strings.HasSuffix(raw, "/") {
			return raw
		}
		return raw + "/"
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u.String()
}

func normalizeDAVKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return strings.TrimRight(raw, "/")
	}
	p, err := url.PathUnescape(u.Path)
	if err != nil {
		p = u.Path
	}
	return strings.ToLower(u.Scheme+"://"+u.Host) + "/" + strings.Trim(p, "/")
}

func decodeDAVDisplay(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	p, err := url.PathUnescape(u.Path)
	if err != nil {
		return u.Path
	}
	return p
}

func guessWebDAVMeta(rawURL string) (artist, album string) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", ""
	}
	p, err := url.PathUnescape(u.Path)
	if err != nil {
		p = u.Path
	}
	segs := strings.Split(strings.Trim(p, "/"), "/")
	if len(segs) >= 3 {
		album = segs[len(segs)-2]
		artist = segs[len(segs)-3]
	} else if len(segs) == 2 {
		album = segs[0]
	}
	return artist, album
}

func (w *WebDAVClient) resolveHrefAgainst(parentURL, href string) string {
	href = strings.TrimSpace(href)
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return href
	}
	ref, err := url.Parse(href)
	if err != nil {
		return w.url(href)
	}
	base, err := url.Parse(parentURL)
	if err != nil {
		base, err = url.Parse(strings.TrimRight(w.BaseURL, "/") + "/")
		if err != nil {
			return w.url(href)
		}
	}
	return base.ResolveReference(ref).String()
}

const propfindBody = `<?xml version="1.0" encoding="utf-8"?><D:propfind xmlns:D="DAV:"><D:allprop/></D:propfind>`

// List performs a Depth: 1 PROPFIND and parses multistatus XML properly
// (supporting multiple <propstat> blocks and empty <D:collection/> tags).
func (w *WebDAVClient) List(ctx context.Context, relative string) ([]WebDAVEntry, error) {
	u := w.url(relative)
	req, e := http.NewRequestWithContext(ctx, "PROPFIND", u, strings.NewReader(propfindBody))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	w.auth(req)
	resp, e := w.httpClient().Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 207 {
		return nil, &HTTPError{resp.StatusCode, "PROPFIND"}
	}
	var ms multistatus
	if e = xml.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&ms); e != nil {
		return nil, e
	}
	out := make([]WebDAVEntry, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		e := WebDAVEntry{Href: r.Href}
		// Pick the 200 OK propstat block (servers like Nextcloud/Alist/Nginx also emit 404 propstat blocks).
		for _, ps := range r.PropStats {
			if ps.Status != "" && !strings.Contains(ps.Status, " 200 ") && !strings.HasSuffix(ps.Status, " 200") {
				continue
			}
			if e.Name == "" && ps.Prop.DisplayName != "" {
				e.Name = ps.Prop.DisplayName
			}
			if e.ContentType == "" && ps.Prop.ContentType != "" {
				e.ContentType = ps.Prop.ContentType
			}
			if e.Size == 0 && ps.Prop.Length > 0 {
				e.Size = ps.Prop.Length
			}
			if ps.Prop.ResourceType.Collection != nil {
				e.Collection = true
			}
		}
		if !e.Collection && strings.HasSuffix(r.Href, "/") {
			// Conservative fallback for minimal WebDAV servers omitting resourcetype on folders.
			if e.ContentType == "" || strings.Contains(strings.ToLower(e.ContentType), "directory") {
				e.Collection = true
			}
		}
		if e.Name == "" {
			base := path.Base(strings.TrimRight(r.Href, "/"))
			if unesc, err := url.PathUnescape(base); err == nil {
				base = unesc
			}
			e.Name = base
		}
		out = append(out, e)
	}
	return out, nil
}

// Stream opens a remote WebDAV file without buffering it.
func (w *WebDAVClient) Stream(ctx context.Context, t Track) (io.ReadCloser, error) {
	u := t.Path
	if u == "" {
		u = t.ID
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, w.StreamURL(u), nil)
	if e != nil {
		return nil, e
	}
	w.auth(req)
	resp, e := w.httpClient().Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, &HTTPError{resp.StatusCode, "GET"}
	}
	return resp.Body, nil
}

func (w *WebDAVClient) Search(context.Context, string) (SearchResult, error) {
	return SearchResult{}, ErrUnsupported
}

func (w *WebDAVClient) Browse(ctx context.Context, id string) ([]Track, error) {
	es, e := w.List(ctx, id)
	if e != nil {
		return nil, e
	}
	var out []Track
	for _, x := range es {
		if x.Collection {
			continue
		}
		name := x.Name
		if unesc, err := url.PathUnescape(name); err == nil && unesc != "" {
			name = unesc
		}
		ext := strings.ToLower(path.Ext(name))
		switch ext {
		case ".mp3", ".flac", ".ogg", ".wav", ".m4a", ".aac", ".opus", ".wma":
			rel := w.RelativePath(x.Href)
			out = append(out, Track{ID: rel, Path: rel, Title: name, Size: x.Size, Source: "webdav"})
		}
	}
	return out, nil
}

func (w *WebDAVClient) Lyrics(context.Context, Track) (Lyrics, error) {
	return Lyrics{}, ErrUnsupported
}

func (w *WebDAVClient) url(p string) string {
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		return p
	}
	base := strings.TrimRight(w.BaseURL, "/")
	p = strings.TrimLeft(p, "/")
	if p == "" {
		return base + "/"
	}
	parts := strings.Split(p, "/")
	for i := range parts {
		// Unescape first so already percent-encoded segments are never double-escaped (%2520).
		if unesc, err := url.PathUnescape(parts[i]); err == nil {
			parts[i] = url.PathEscape(unesc)
		} else {
			parts[i] = url.PathEscape(parts[i])
		}
	}
	return base + "/" + strings.Join(parts, "/")
}

type multistatus struct {
	Responses []davResponse `xml:"response"`
}

type davPropStat struct {
	Status string `xml:"status"`
	Prop   struct {
		DisplayName  string `xml:"displayname"`
		Length       int64  `xml:"getcontentlength"`
		ContentType  string `xml:"getcontenttype"`
		ResourceType struct {
			Collection *struct{} `xml:"collection"`
		} `xml:"resourcetype"`
	} `xml:"prop"`
}

type davResponse struct {
	Href      string        `xml:"href"`
	PropStats []davPropStat `xml:"propstat"`
}

var _ = fmt.Sprintf
