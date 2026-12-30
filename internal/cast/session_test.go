package cast

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"carminium-mygo/internal/player"
)

func TestRendererEndpointsStayOnRespondingDevice(t *testing.T) {
	peer := netip.MustParseAddr("192.168.1.10")
	packet := "HTTP/1.1 200 OK\r\nLoCaTiOn: "
	for _, u := range []string{"http://192.168.1.11/desc", "http://127.0.0.1/desc", "http://192.168.1.10@localhost/desc", "file:///desc"} {
		if location(packet+u, peer) != nil {
			t.Errorf("accepted %q", u)
		}
	}
	loc := location(packet+"http://192.168.1.10:8080/dev/desc.xml\r\n\r\n", peer)
	if loc == nil {
		t.Fatal("missing location")
	}
	const desc = `<root xmlns="urn:schemas-upnp-org:device-1-0"><URLBase>/api/</URLBase><device><deviceList><device><friendlyName>A &amp; B</friendlyName><serviceList><service><serviceType>urn:schemas-upnp-org:service:AVTransport:2</serviceType><controlURL>transport</controlURL></service><service><serviceType>urn:schemas-upnp-org:service:RenderingControl:1</serviceType><controlURL>http://127.0.0.1/render</controlURL></service></serviceList></device></deviceList></device></root>`
	d, ok := parseDescription([]byte(desc), loc)
	if !ok || d.Name != "A & B" || d.transport.URL != "http://192.168.1.10:8080/api/transport" || d.rendering.URL != "" {
		t.Fatalf("bad renderer %+v", d)
	}
	if _, ok := parseDescription([]byte(strings.Replace(desc, "/api/", "http://192.168.1.11/", 1)), loc); ok {
		t.Fatal("accepted external base")
	}
}

func TestSessionTransferActionsAndNaturalEnd(t *testing.T) {
	// Loopback SOAP only. Discovery is intentionally not used by tests.
	transport := "urn:schemas-upnp-org:service:AVTransport:1"
	rendering := "urn:schemas-upnp-org:service:RenderingControl:1"
	actions := make(chan string, 32)
	states := make(chan string, 5)
	for _, state := range []string{"STOPPED", "TRANSITIONING", "PLAYING", "PAUSED_PLAYBACK", "STOPPED"} {
		states <- state
	}
	close(states)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, action, _ := strings.Cut(strings.Trim(r.Header.Get("SOAPACTION"), `"`), "#")
		body, _ := io.ReadAll(r.Body)
		actions <- action
		var result string
		switch action {
		case "GetTransportInfo":
			result = `<CurrentTransportState>` + <-states + `</CurrentTransportState>`
		case "GetPositionInfo":
			result = `<RelTime>0:01:02.50</RelTime><TrackDuration>00:01:03</TrackDuration>`
		case "SetAVTransportURI":
			var req struct {
				URI  string `xml:"Body>SetAVTransportURI>CurrentURI"`
				Meta string `xml:"Body>SetAVTransportURI>CurrentURIMetaData"`
			}
			if xml.Unmarshal(body, &req) != nil || !strings.Contains(req.Meta, "A &amp; B") || !strings.Contains(req.Meta, req.URI) || strings.Contains(req.Meta, "private") || !strings.HasPrefix(req.URI, "http://127.0.0.1:") {
				t.Errorf("bad DIDL %+v", req)
			}
		case "Seek":
			if !strings.Contains(string(body), "<Target>00:00:03</Target>") {
				t.Error("missing start seek")
			}
		case "SetVolume":
			if kind != rendering || !strings.Contains(string(body), "<DesiredVolume>42</DesiredVolume>") {
				t.Error("unexpected volume request")
			}
		case "GetVolume":
			result = `<CurrentVolume>31</CurrentVolume>`
		}
		fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:%sResponse xmlns:u="%s">%s</u:%sResponse></s:Body></s:Envelope>`, action, kind, result, action)
	}))
	defer server.Close()
	d := Device{peer: netip.MustParseAddr("127.0.0.1"), transport: service{transport, server.URL}, rendering: service{rendering, server.URL}}
	path := filepath.Join(t.TempDir(), "private.flac")
	if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	s := NewSession(t.Context(), d, func(_ context.Context, t player.Track) (Source, error) { return Source{Input: t.Path}, nil })
	defer s.Close()
	track := player.Track{ID: "private", Title: "A & B", Path: path}
	s.Load(track, 3*time.Second, false)
	s.SetVolume(.42)
	r := renderer{Session: s}
	apply := func() {
		t.Helper()
		if err := r.apply(s.snapshot()); err != nil {
			t.Fatal(err)
		}
	}
	apply()
	first := r.media
	s.Load(track, 3*time.Second, true)
	apply()
	if r.media != first {
		t.Fatal("resuming reloaded the track")
	}
	for _, expected := range []string{"SetVolume", "SetAVTransportURI", "Seek", "Play"} {
		select {
		case action := <-actions:
			if action != expected {
				t.Fatalf("got %s, want %s", action, expected)
			}
		default:
			t.Fatalf("missing %s", expected)
		}
	}
	for i := range 5 {
		if err := r.poll(); err != nil {
			t.Fatal(err)
		}
		if r.status.Ended != (i == 4) {
			t.Fatalf("incorrect end on poll %d", i)
		}
		if i == 2 && r.tick(r.at.Add(time.Second)).Position != 63*time.Second {
			t.Fatal("interpolation exceeded duration")
		}
		if i == 3 && (r.status.Playing || r.status.Position != 62500*time.Millisecond || r.status.Volume != 31) {
			t.Fatalf("bad pause %+v", r.status)
		}
	}
	s.Stop()
	if first.ctx.Err() == nil || s.Current(r.status) {
		t.Fatal("old URL or queued end event survived Stop")
	}
}

func TestSupersededLoadAndVolumeEpoch(t *testing.T) {
	s := NewSession(t.Context(), Device{}, nil)
	defer s.Close()
	s.Load(player.Track{ID: "a"}, 0, true)
	first := s.snapshot()
	st := Status{revision: first.revision, Volume: 7}
	s.SetVolume(.8)
	if s.CurrentVolume(st) || !s.Current(st) {
		t.Fatal("stale volume overwrote slider or invalidated transport")
	}
	s.Seek(time.Minute)
	if s.Current(st) || first.load.Err() != nil {
		t.Fatal("seek must invalidate ticks, not the stream")
	}
	s.Load(player.Track{ID: "b"}, 0, true)
	if first.load.Err() == nil {
		t.Fatal("previous stream still authorized")
	}
}

func TestStopDuringFirstLoadRevokesAndStopsRenderer(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	entered, stopped := make(chan struct{}), make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_, action, _ := strings.Cut(strings.Trim(req.Header.Get("SOAPACTION"), `"`), "#")
		_, _ = io.Copy(io.Discard, req.Body)
		if action == "SetAVTransportURI" {
			close(entered)
			select {
			case <-req.Context().Done():
			case <-ctx.Done():
			}
			return
		}
		if action == "Stop" {
			stopped <- struct{}{}
		}
		fmt.Fprintf(w, `<Envelope><Body><%sResponse/></Body></Envelope>`, action)
	}))
	defer server.Close()
	d := Device{peer: netip.MustParseAddr("127.0.0.1"), transport: service{Kind: "urn:schemas-upnp-org:service:AVTransport:1", URL: server.URL}}
	s := NewSession(ctx, d, func(context.Context, player.Track) (Source, error) { return Source{Input: server.URL + "/media"}, nil })
	defer s.Close()
	s.Load(player.Track{ID: "first"}, 0, true)
	load := s.snapshot().load
	done := make(chan error, 1)
	go func() { done <- s.Run(func(st Status) { t.Errorf("stale status %+v", st) }) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("missing load")
	}
	s.Stop()
	if load.Err() == nil {
		t.Fatal("in-flight URL was not revoked")
	}
	select {
	case <-stopped:
	case <-ctx.Done():
		t.Fatal("missing Stop")
	}
	s.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestResolveFailureClosesSession(t *testing.T) {
	s := NewSession(t.Context(), Device{}, func(context.Context, player.Track) (Source, error) { return Source{}, os.ErrNotExist })
	s.Load(player.Track{ID: "missing"}, 0, true)
	load := s.snapshot().load
	if err := s.Run(func(st Status) { t.Fatalf("unexpected status %+v", st) }); err != ErrLoad || load.Err() == nil {
		t.Fatalf("unexpected session outcome: %v, %v", err, load.Err())
	}
}
func TestSOAPFaultIsNotAConnection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<Envelope><Body><Fault><CurrentTransportState>PLAYING</CurrentTransportState></Fault></Body></Envelope>`)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	d := Device{transport: service{Kind: "urn:schemas-upnp-org:service:AVTransport:1", URL: u.String()}}
	if d.Probe(t.Context()) == nil {
		t.Fatal("accepted SOAP Fault")
	}
}
