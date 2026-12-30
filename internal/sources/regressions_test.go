package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebDAVDualPropstatAndFullURLHref(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PROPFIND" {
			t.Fatalf("unexpected method %s", r.Method)
		}
		w.WriteHeader(207)
		switch r.URL.Path {
		case "/dav/":
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<D:multistatus xmlns:D="DAV:">
  <D:response>
    <D:href>` + srv.URL + `/dav/</D:href>
    <D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat>
  </D:response>
  <D:response>
    <D:href>` + srv.URL + `/dav/sub/</D:href>
    <D:propstat><D:prop><D:displayname>sub</D:displayname></D:prop><D:status>HTTP/1.1 404 Not Found</D:status></D:propstat>
    <D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat>
  </D:response>
</D:multistatus>`))
		case "/dav/sub/":
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<D:multistatus xmlns:D="DAV:">
  <D:response>
    <D:href>/dav/sub/</D:href>
    <D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat>
  </D:response>
  <D:response>
    <D:href>` + srv.URL + `/dav/sub/track%201.flac</D:href>
    <D:propstat><D:prop><D:getcontentlength>4096</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat>
    <D:propstat><D:prop><D:resourcetype/></D:prop><D:status>HTTP/1.1 404 Not Found</D:status></D:propstat>
  </D:response>
</D:multistatus>`))
		}
	}))
	defer srv.Close()

	c := NewWebDAV(srv.URL+"/dav", "user", "pass")
	tracks, err := c.WalkAudio(context.Background(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 1 {
		t.Fatalf("WalkAudio got %d tracks, want 1: %+v", len(tracks), tracks)
	}
	if tracks[0].Size != 4096 || tracks[0].Suffix != "flac" {
		t.Fatalf("unexpected track metadata: %+v", tracks[0])
	}
	if rel := c.RelativePath(tracks[0].Path); rel != "sub/track 1.flac" {
		t.Fatalf("RelativePath = %q, want sub/track 1.flac", rel)
	}
}

func TestSubsonicMetadataAndXMLPlaylistFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/getAlbum.view":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","album":{"id":"alb1","name":"Album 1","coverArt":"albCov","song":[{"id":"s1","title":"Song 1","artist":"Art","size":123456,"genre":"Rock","duration":180,"suffix":"flac"}]}}}`))
		case "/rest/getPlaylist.view":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><subsonic-response status="ok"><playlist id="p1" name="XML List"><entry id="s1" title="Song 1" artist="Art" duration="180" suffix="flac" size="123456"/></playlist></subsonic-response>`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	c := NewSubsonic(srv.URL, "u", "p")
	songs, err := c.Browse(context.Background(), "alb1")
	if err != nil || len(songs) != 1 {
		t.Fatalf("Browse err=%v len=%d", err, len(songs))
	}
	if songs[0].Size != 123456 || songs[0].Genre != "Rock" || songs[0].CoverArtID != "albCov" {
		t.Fatalf("Subsonic song lost size/genre/cover inheritance: %+v", songs[0])
	}
	pl, err := c.GetPlaylist(context.Background(), "p1")
	if err != nil || len(pl.Tracks) != 1 || pl.Name != "XML List" {
		t.Fatalf("XML playlist fallback failed: %+v err=%v", pl, err)
	}
}
