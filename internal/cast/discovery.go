// Package cast discovers and controls UPnP media renderers. It does not scan
// or listen until the user opens the device picker and selects a renderer.
package cast

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	userAgent = "Carminium/1.0 UPnP/1.0 DLNADOC/1.50"
	search    = "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\nUSER-AGENT: " + userAgent + "\r\n\r\n"
)

// Renderer endpoints must not be resolved by a proxy or redirected off-device.
var rendererHTTP = &http.Client{
	Timeout:       4500 * time.Millisecond,
	Transport:     &http.Transport{DisableCompression: true, MaxResponseHeaderBytes: 32 << 10},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type Device struct {
	ID, Name, Manufacturer, Model string
	peer                          netip.Addr
	transport, rendering          service
}

type service struct {
	Kind string `xml:"serviceType"`
	URL  string `xml:"controlURL"`
}

type description struct {
	ID           string        `xml:"UDN"`
	Name         string        `xml:"friendlyName"`
	Manufacturer string        `xml:"manufacturer"`
	Model        string        `xml:"modelName"`
	Number       string        `xml:"modelNumber"`
	Services     []service     `xml:"serviceList>service"`
	Devices      []description `xml:"deviceList>device"`
}

func onDevice(u *url.URL, peer netip.Addr) bool {
	return u.Scheme == "http" && u.User == nil && u.Hostname() == peer.String() && u.Fragment == ""
}

func location(packet string, peer netip.Addr) *url.URL {
	if !peer.Is4() || !peer.IsPrivate() {
		return nil
	}
	line, headers, ok := strings.Cut(packet, "\n")
	status := strings.Fields(line)
	if !ok || len(status) < 2 || (status[0] != "HTTP/1.1" && status[0] != "HTTP/1.0") || status[1] != "200" {
		return nil
	}
	for h := range strings.SplitSeq(headers, "\n") {
		if strings.TrimSpace(h) == "" {
			break
		}
		k, v, ok := strings.Cut(h, ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), "location") {
			u, err := url.Parse(strings.TrimSpace(v))
			if err == nil && onDevice(u, peer) {
				return u
			}
			break
		}
	}
	return nil
}

func parseDescription(body []byte, location *url.URL) (Device, bool) {
	var doc struct {
		Base   string      `xml:"URLBase"`
		Device description `xml:"device"`
	}
	peer, err := netip.ParseAddr(location.Hostname())
	if err != nil || xml.Unmarshal(body, &doc) != nil {
		return Device{}, false
	}
	base, err := location.Parse(strings.TrimSpace(doc.Base))
	if err != nil || !onDevice(base, peer) {
		return Device{}, false
	}
	pending := []description{doc.Device}
	for len(pending) != 0 {
		item := pending[0]
		pending = append(pending[1:], item.Devices...)
		d := Device{peer: peer, ID: strings.TrimSpace(item.ID), Name: strings.TrimSpace(item.Name), Manufacturer: strings.TrimSpace(item.Manufacturer), Model: strings.TrimSpace(item.Model + " " + item.Number)}
		for _, svc := range item.Services {
			svc.Kind, svc.URL = strings.TrimSpace(svc.Kind), strings.TrimSpace(svc.URL)
			u, err := base.Parse(svc.URL)
			if svc.URL == "" || err != nil || !onDevice(u, peer) {
				continue
			}
			svc.URL = u.String()
			suffix, ok := strings.CutPrefix(svc.Kind, "urn:schemas-upnp-org:service:")
			if !ok {
				continue
			}
			kind, version, _ := strings.Cut(suffix, ":")
			if n, err := strconv.Atoi(version); err != nil || n < 1 {
				continue
			}
			switch kind {
			case "AVTransport":
				d.transport = svc
			case "RenderingControl":
				d.rendering = svc
			}
		}
		if d.transport.URL == "" {
			continue
		}
		if d.ID == "" {
			d.ID = location.String()
		}
		if d.Name == "" {
			d.Name = d.Model
		}
		if d.Name == "" {
			d.Name = peer.String()
		}
		return d, true
	}
	return Device{}, false
}

func request(req *http.Request) ([]byte, error) {
	req.Header.Set("User-Agent", userAgent)
	res, err := rendererHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	const limit = 384 << 10
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if len(b) > limit {
		return nil, errors.New("cast: oversized device response")
	}
	return b, err
}

// Discover runs one bounded SSDP search. Results are delivered incrementally,
// at most once per UDN. Only descriptions at the responding IPv4 are queried.
func Discover(ctx context.Context, found func(Device)) error {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
	msg := []byte(search)
	if _, err = conn.WriteToUDP(msg, group); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	jobs := make(chan *url.URL, 32)
	var wg sync.WaitGroup
	var mu sync.Mutex
	seen := make(map[string]bool)
	for range 6 {
		wg.Go(func() {
			for loc := range jobs {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc.String(), nil)
				if err != nil {
					continue
				}
				body, err := request(req)
				if err != nil {
					continue
				}
				if d, ok := parseDescription(body, loc); ok {
					mu.Lock()
					if !seen[d.ID] {
						seen[d.ID] = true
						found(d)
					}
					mu.Unlock()
				}
			}
		})
	}
	locations := make(map[string]bool)
	buf := make([]byte, 8192)
	start := time.Now()
	for i, ms := range []time.Duration{600, 1400, 2600} {
		if i != 0 {
			_, _ = conn.WriteToUDP(msg, group)
		}
		_ = conn.SetReadDeadline(start.Add(ms * time.Millisecond))
		for len(locations) < cap(jobs) {
			n, from, err := conn.ReadFromUDPAddrPort(buf)
			if err != nil {
				break
			}
			if loc := location(string(buf[:n]), from.Addr().Unmap()); loc != nil {
				if key := loc.String(); !locations[key] {
					locations[key] = true
					jobs <- loc
				}
			}
		}
	}
	close(jobs)
	wg.Wait()
	return ctx.Err()
}
