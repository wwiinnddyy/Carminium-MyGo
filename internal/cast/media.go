package cast

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Source is resolved by the same code as local playback. Neither Input nor
// Headers is sent to the renderer. Cover is bound to this single track.
type Source struct {
	Input, Headers, Suffix string
	Cover                  func(context.Context) ([]byte, error)
}

func audioMIME(suffix, input string) string {
	if suffix == "" {
		suffix = filepath.Ext(strings.SplitN(input, "?", 2)[0])
	}
	switch strings.ToLower(strings.TrimPrefix(suffix, ".")) {
	case "flac":
		return "audio/flac"
	case "wav":
		return "audio/wav"
	case "mp4", "m4a", "m4b", "alac":
		return "audio/mp4"
	case "aac":
		return "audio/aac"
	case "ogg", "opus", "oga":
		return "audio/ogg"
	case "wma":
		return "audio/x-ms-wma"
	case "aif", "aiff":
		return "audio/aiff"
	case "weba", "webm":
		return "audio/webm"
	case "mka":
		return "audio/x-matroska"
	case "amr":
		return "audio/amr"
	case "ac3":
		return "audio/ac3"
	case "caf":
		return "audio/x-caf"
	default:
		return "audio/mpeg"
	}
}

type mediaServer struct {
	ctx                            context.Context
	peer                           netip.Addr
	mediaURL, coverURL, mime, path string
	src                            Source
	file                           *os.File
	size                           int64
	failed                         chan struct{}
}

// Each load pins one file descriptor (or one resolved HTTP source). Canceling
// the load shuts down the listener AND in-flight responses, including ranges.
func serveMedia(ctx context.Context, peer netip.Addr, src Source) (*mediaServer, error) {
	m := &mediaServer{ctx: ctx, peer: peer, src: src, mime: audioMIME(src.Suffix, src.Input), path: "/c/" + rand.Text() + "/", failed: make(chan struct{}, 1)}
	u, err := url.Parse(src.Input)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		if !filepath.IsAbs(src.Input) {
			return nil, errors.New("cast: invalid local source")
		}
		m.file, err = os.Open(src.Input)
		if err != nil {
			return nil, err
		}
		defer func() {
			if err != nil {
				m.file.Close()
			}
		}()
		var st os.FileInfo
		st, err = m.file.Stat()
		if err != nil {
			return nil, err
		}
		if !st.Mode().IsRegular() || st.Size() == 0 {
			err = errors.New("cast: empty or non-regular source")
			return nil, err
		}
		m.size = st.Size()
	} else if u.Hostname() == "" {
		return nil, errors.New("cast: invalid stream URL")
	}
	// Ask the kernel which local address routes to this particular renderer.
	// Dialing UDP does not transmit a datagram.
	route, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.AddrPortFrom(peer, 1900)))
	if err != nil {
		return nil, err
	}
	local := route.LocalAddr().(*net.UDPAddr).IP
	route.Close()
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: local})
	if err != nil {
		return nil, err
	}
	base := "http://" + ln.Addr().String() + m.path
	m.mediaURL = base + "media"
	if src.Cover != nil {
		m.coverURL = base + "cover"
	}
	srv := &http.Server{Handler: m, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	context.AfterFunc(ctx, func() {
		srv.Close()
		if m.file != nil {
			m.file.Close()
		}
	})
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.fail()
		}
	}()
	return m, nil
}

func (m *mediaServer) fail() {
	select {
	case m.failed <- struct{}{}:
	default:
	}
}

func (m *mediaServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || addr.Addr().Unmap() != m.peer || m.ctx.Err() != nil || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch r.URL.EscapedPath() {
	case m.path + "media":
		w.Header().Set("Content-Type", m.mime)
		w.Header().Set("transferMode.dlna.org", "Streaming")
		if m.file != nil {
			http.ServeContent(w, r, "media", time.Time{}, io.NewSectionReader(m.file, 0, m.size))
		} else {
			m.proxy(w, r)
		}
	case m.path + "cover":
		if m.src.Cover != nil {
			data, err := m.src.Cover(r.Context())
			if kind := http.DetectContentType(data); err == nil && strings.HasPrefix(kind, "image/") {
				w.Header().Set("Content-Type", kind)
				http.ServeContent(w, r, "cover", time.Time{}, bytes.NewReader(data))
				return
			}
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

// The renderer never chooses the upstream URL. Don't send source credentials
// to a different origin, echo upstream error bodies or forward Set-Cookie etc.
var streamHTTP = &http.Client{
	Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 15 * time.Second, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second, DisableCompression: true},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		origin := via[0].URL
		if len(via) > 3 || r.URL.User != nil || origin.Scheme != r.URL.Scheme || !strings.EqualFold(origin.Host, r.URL.Host) {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

func (m *mediaServer) proxy(w http.ResponseWriter, r *http.Request) {
	req, err := http.NewRequestWithContext(r.Context(), r.Method, m.src.Input, nil)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		m.fail()
		return
	}
	for line := range strings.SplitSeq(m.src.Headers, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
	if value := r.Header.Get("Range"); value != "" {
		req.Header.Set("Range", value)
	}
	res, err := streamHTTP.Do(req)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		if r.Context().Err() == nil && r.Method == http.MethodGet {
			m.fail()
		}
		return
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		w.Header().Set("Content-Range", res.Header.Get("Content-Range"))
		w.WriteHeader(res.StatusCode)
		return
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		w.WriteHeader(http.StatusBadGateway)
		if r.Method == http.MethodGet {
			m.fail()
		}
		return
	}
	for _, h := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	if kind := res.Header.Get("Content-Type"); strings.HasPrefix(kind, "audio/") {
		w.Header().Set("Content-Type", kind)
	}
	w.WriteHeader(res.StatusCode)
	if r.Method == http.MethodGet {
		_, _ = io.Copy(w, res.Body)
	}
}
