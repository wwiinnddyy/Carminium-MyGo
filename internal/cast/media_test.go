package cast

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelayRevocationAndRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selected.flac")
	if err := os.WriteFile(path, []byte("0123456789"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m, err := serveMedia(ctx, netip.MustParseAddr("127.0.0.1"), Source{Input: path})
	if err != nil {
		t.Fatal(err)
	}
	check := func(remote, method, url, rng string, want int, body string) {
		t.Helper()
		req := httptest.NewRequest(method, url, nil)
		req.RemoteAddr = remote + ":1234"
		req.Header.Set("Range", rng)
		res := httptest.NewRecorder()
		m.ServeHTTP(res, req)
		if res.Code != want || (want < 400 && res.Body.String() != body) || (want >= 400 && strings.Contains(res.Body.String(), "0123456789")) {
			t.Fatalf("%s %s %s: got %d %q", method, url, rng, res.Code, res.Body.String())
		}
	}
	const peer = "127.0.0.1"
	check(peer, "HEAD", m.mediaURL, "", 200, "")
	check(peer, "GET", m.mediaURL, "bytes=2-4", 206, "234")
	check(peer, "GET", m.mediaURL, "bytes=-3", 206, "789")
	check(peer, "GET", m.mediaURL, "bytes=10-", 416, "")
	check(peer, "POST", m.mediaURL, "", 405, "")
	check("127.0.0.2", "GET", m.mediaURL, "", 404, "")
	check(peer, "GET", m.mediaURL+"/../other", "", 404, "")
	check(peer, "GET", m.mediaURL+"?path=other", "", 404, "")
	check(peer, "GET", "/c/invalid/media", "", 404, "")
	cancel()
	check(peer, "GET", m.mediaURL, "", 404, "")
}

func TestResolvedStreamDoesNotExposeUpstream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/stream?id=one" || r.Header.Get("Range") != "bytes=2-4" || r.Header.Get("Authorization") != "fixture" || r.Header.Get("X-Other") != "" {
			t.Error("unexpected upstream request")
		}
		w.Header().Set("Content-Range", "bytes 2-4/10")
		w.Header().Set("Set-Cookie", "private")
		w.Header().Set("Location", "private")
		w.WriteHeader(206)
		fmt.Fprint(w, "234")
	}))
	defer server.Close()
	m := mediaServer{ctx: t.Context(), peer: netip.MustParseAddr("127.0.0.1"), path: "/c/test/", src: Source{Input: server.URL + "/stream?id=one", Headers: "Authorization: fixture\r\n"}}
	r := httptest.NewRequest("GET", "/c/test/media", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Range", "bytes=2-4")
	r.Header.Set("Authorization", "other")
	r.Header.Set("X-Other", "untrusted")
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	if w.Code != 206 || w.Body.String() != "234" || w.Header().Get("Content-Range") != "bytes 2-4/10" || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" {
		t.Fatalf("unexpected proxy response: %d %v %q", w.Code, w.Header(), w.Body)
	}
}
