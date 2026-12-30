package sources

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestJellyfinSessionAndPagedLibrary(t *testing.T) {
	var logins atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "MediaBrowser ") || r.Header.Get("X-Emby-Authorization") != auth {
			t.Error("missing MediaBrowser headers")
		}
		if r.URL.Path == "/music/Users/AuthenticateByName" {
			var body map[string]string
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body["Username"] != "user" || body["Pw"] != "pw" || body["Password"] != "pw" {
				t.Error("login payload mismatch")
			}
			fmt.Fprintf(w, `{"AccessToken":"token%d","User":{"Id":"u"}}`, logins.Add(1))
			return
		}
		if r.Header.Get("X-Emby-Token") == "token1" {
			w.WriteHeader(401)
			return
		}
		if r.Header.Get("X-Emby-Token") != "token2" || !strings.Contains(auth, `Token="token2"`) {
			t.Error("cached login not reused")
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/music/System/Info":
			fmt.Fprint(w, `{"Version":"10.9"}`)
		case "/music/Items":
			if q.Get("userId") != "u" {
				t.Error("missing user")
			}
			switch q.Get("IncludeItemTypes") {
			case "MusicAlbum":
				if q.Get("StartIndex") == "0" {
					fmt.Fprint(w, `{"TotalRecordCount":2,"Items":[{"Id":"a","Name":"First"}]}`)
				} else {
					fmt.Fprint(w, `{"TotalRecordCount":2,"Items":[{"Id":"b","Name":"Second"}]}`)
				}
			case "Audio":
				if q.Get("ParentId") != "a" {
					t.Error("wrong album")
				}
				fmt.Fprint(w, `{"Items":[{"Id":"s","Name":"One","AlbumId":"a","AlbumPrimaryImageTag":"tag","Artists":["artist"],"AlbumArtist":"band","IndexNumber":4,"ParentIndexNumber":2,"RunTimeTicks":15000000,"ProductionYear":2024,"Container":"FLAC","MediaSources":[{"Size":42,"Bitrate":128000}]}]}`)
			case "Playlist":
				fmt.Fprint(w, `{"Items":[{"Id":"p","Name":"Mix"}]}`)
			}
		case "/music/Playlists/p/Items":
			if r.Method == "POST" {
				if q.Get("ids") != "s,u" || q.Get("userId") != "u" {
					t.Error("wrong playlist mutation")
				}
				w.WriteHeader(204)
				return
			}
			fmt.Fprint(w, `{"Items":[{"Id":"s","Type":"Audio"},{"Id":"v","Type":"Movie"},{"Id":"u","MediaType":"Audio"}]}`)
		case "/music/Audio/s/Lyrics":
			fmt.Fprint(w, `{"Lyrics":[{"Start":15000000,"Text":"line"}]}`)
		case "/music/Items/a/Images/Primary":
			fmt.Fprint(w, "cover-data")
		case "/music/Audio/s/universal":
			if r.Method != "HEAD" {
				t.Error("unexpected audio download")
			}
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ctx := t.Context()
	c := NewJellyfin("jellyfin", srv.URL+"/music/web/index.html#!/home", "user", "pw")
	if ver, _, err := c.PingInfo(ctx); err != nil || ver != "10.9" {
		t.Fatalf("ping: %q %v", ver, err)
	}
	if albums, err := c.Albums(ctx); err != nil || len(albums) != 2 || albums[1].ID != "b" {
		t.Fatalf("albums: %+v %v", albums, err)
	}
	songs, err := c.Browse(ctx, "a")
	if err != nil || len(songs) != 1 {
		t.Fatalf("songs: %v %v", songs, err)
	}
	s := songs[0]
	if s.Artist != "artist" || s.AlbumArtist != "band" || s.Duration != 1500*time.Millisecond || s.CoverArtID != "a" || s.TrackNumber != 4 || s.DiscNumber != 2 || s.BitRate != 128 || s.Size != 42 || s.Suffix != "flac" {
		t.Fatalf("incorrect mapping: %+v", s)
	}
	if pls, e := c.GetPlaylists(ctx); e != nil || len(pls) != 1 || pls[0].Name != "Mix" {
		t.Fatalf("playlists: %v %v", pls, e)
	}
	if p, e := c.GetPlaylist(ctx, "p"); e != nil || len(p.Tracks) != 2 || p.Tracks[0].ID != "s" || p.Tracks[1].ID != "u" {
		t.Fatalf("playlist order: %v %v", p, e)
	}
	if e := c.AddToPlaylist(ctx, "p", []string{"s", "u"}); e != nil {
		t.Fatal(e)
	}
	if cover, e := c.Cover(ctx, "a", 600); e != nil || string(cover) != "cover-data" {
		t.Fatalf("cover: %q %v", cover, e)
	}
	if l, e := c.Lyrics(ctx, s); e != nil || l.Text != "[00:01.500]line" {
		t.Fatalf("lyrics: %v %v", l, e)
	}
	raw, e := c.ResolveStreamURL(ctx, "s")
	u, parseErr := url.Parse(raw)
	if e != nil || parseErr != nil || u.Path != "/music/Audio/s/universal" || u.Query().Get("api_key") != "token2" || u.Query().Get("Static") != "true" || logins.Load() != 2 {
		t.Fatalf("stream URL: %q %v", raw, e)
	}
}

func TestEmbyPlaybackAndAuthenticationFailure(t *testing.T) {
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Users/AuthenticateByName" {
			if fail.Load() {
				w.WriteHeader(401)
				fmt.Fprint(w, "private password")
				return
			}
			fmt.Fprint(w, `{"accessToken":"a+b","user":{"id":"u"}}`)
			return
		}
		if r.URL.Path != "/Audio/19/stream" || r.URL.Query().Get("static") != "true" || r.Method != "HEAD" {
			t.Errorf("unexpected stream %s", r.URL)
		}
		w.WriteHeader(405)
	}))
	defer srv.Close()
	c := NewJellyfin("emby", srv.URL+"/rest/", "u", "pw")
	if u, e := c.ResolveStreamURL(t.Context(), "19"); e != nil || u != srv.URL+"/Audio/19/stream?static=true&api_key=a%2Bb" {
		t.Fatalf("Emby stream: %q %v", u, e)
	}
	fail.Store(true)
	c = NewJellyfin("emby", srv.URL, "u", "private password")
	if _, _, err := c.PingInfo(t.Context()); err == nil || strings.Contains(err.Error(), "private password") {
		t.Fatalf("unsafe auth error: %v", err)
	}
}
