package cast

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"carminium-mygo/internal/player"
)

func escape(value string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(value))
	return b.String()
}

func upnpTime(pos time.Duration) string {
	s := max(0, int64(pos/time.Second))
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}

func parseTime(value string) time.Duration {
	h, rest, ok := strings.Cut(strings.TrimSpace(value), ":")
	if !ok {
		return -1
	}
	m, s, ok := strings.Cut(rest, ":")
	if !ok {
		return -1
	}
	hour, e1 := strconv.ParseUint(h, 10, 16)
	minute, e2 := strconv.ParseUint(m, 10, 8)
	second, e3 := time.ParseDuration(s + "s")
	if e1 != nil || e2 != nil || e3 != nil || minute >= 60 || second < 0 || second >= time.Minute {
		return -1
	}
	return time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute + second
}

func didl(t player.Track, media, cover, mime string) string {
	var b strings.Builder
	b.WriteString(`<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/"><item id="1" parentID="0" restricted="1"><dc:title>`)
	// IDs, filesystem paths and resolved URLs may contain private information.
	title := t.Title
	if title == "" {
		title = "Unknown"
	}
	b.WriteString(escape(title) + `</dc:title>`)
	if t.Artist != "" {
		artist := escape(t.Artist)
		b.WriteString(`<dc:creator>` + artist + `</dc:creator><upnp:artist>` + artist + `</upnp:artist>`)
	}
	if t.Album != "" {
		b.WriteString(`<upnp:album>` + escape(t.Album) + `</upnp:album>`)
	}
	if cover != "" {
		b.WriteString(`<upnp:albumArtURI>` + escape(cover) + `</upnp:albumArtURI>`)
	}
	b.WriteString(`<upnp:class>object.item.audioItem.musicTrack</upnp:class><res protocolInfo="http-get:*:` + mime + `:DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000"`)
	if duration := t.EffectiveDuration(); duration > 0 {
		fmt.Fprintf(&b, ` duration="%s.%03d"`, strings.TrimPrefix(upnpTime(duration), "0"), duration.Milliseconds()%1000)
	}
	b.WriteString(`>` + escape(media) + `</res></item></DIDL-Lite>`)
	return b.String()
}

type reply struct {
	XMLName  xml.Name
	State    string `xml:"CurrentTransportState"`
	Position string `xml:"RelTime"`
	Duration string `xml:"TrackDuration"`
	Volume   string `xml:"CurrentVolume"`
}

func (svc service) call(ctx context.Context, action, args string) (reply, error) {
	payload := `<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + action + ` xmlns:u="` + escape(svc.Kind) + `"><InstanceID>0</InstanceID>` + args + `</u:` + action + `></s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, svc.URL, strings.NewReader(payload))
	if err != nil {
		return reply{}, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPACTION", `"`+svc.Kind+`#`+action+`"`)
	data, err := request(req)
	if err != nil {
		return reply{}, err
	}
	var envelope struct {
		Body struct {
			Result reply `xml:",any"`
		} `xml:"Body"`
	}
	if err = xml.Unmarshal(data, &envelope); err != nil {
		return reply{}, err
	}
	if envelope.Body.Result.XMLName.Local != action+"Response" {
		return reply{}, errors.New("cast: unexpected SOAP response")
	}
	return envelope.Body.Result, nil
}

func (d Device) transportState(ctx context.Context) (string, error) {
	info, err := d.transport.call(ctx, "GetTransportInfo", "")
	if err != nil {
		return "", err
	}
	state := strings.ToUpper(strings.TrimSpace(info.State))
	if state == "" {
		return "", errors.New("cast: missing transport state")
	}
	return state, nil
}

// Probe verifies the transport before interrupting the local player.
func (d Device) Probe(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := d.transportState(ctx)
	return err
}

func (d Device) command(ctx context.Context, action, args string) error {
	_, err := d.transport.call(ctx, action, args)
	return err
}

func (d Device) setURI(ctx context.Context, t player.Track, m *mediaServer) error {
	meta := didl(t, m.mediaURL, m.coverURL, m.mime)
	return d.command(ctx, "SetAVTransportURI", `<CurrentURI>`+escape(m.mediaURL)+`</CurrentURI><CurrentURIMetaData>`+escape(meta)+`</CurrentURIMetaData>`)
}

func (d Device) seek(ctx context.Context, pos time.Duration) error {
	return d.command(ctx, "Seek", `<Unit>REL_TIME</Unit><Target>`+upnpTime(pos)+`</Target>`)
}

func (d Device) volume(ctx context.Context, set int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	const master = `<Channel>Master</Channel>`
	if set >= 0 {
		_, err := d.rendering.call(ctx, "SetVolume", master+`<DesiredVolume>`+strconv.Itoa(set)+`</DesiredVolume>`)
		return set, err
	}
	r, err := d.rendering.call(ctx, "GetVolume", master)
	if err != nil {
		return 0, err
	}
	v, err := strconv.Atoi(strings.TrimSpace(r.Volume))
	return min(100, max(0, v)), err
}
