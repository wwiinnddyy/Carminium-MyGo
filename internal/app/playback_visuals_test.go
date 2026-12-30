package app

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPlaybackFillRespectsBothAxes(t *testing.T) {
	wide := ui.Size{Width: 1920, Height: 1080}
	compact := playbackDimensions(wide, "duo", false)
	fill := playbackDimensions(wide, "duo", true)
	if fill.cover <= compact.cover || fill.right <= compact.right || fill.top <= compact.top {
		t.Fatalf("wide window did not expand: compact=%+v fill=%+v", compact, fill)
	}
	for _, view := range []ui.Size{{Width: 900, Height: 1400}, {Width: 1600, Height: 650}} {
		d := playbackDimensions(view, "duo", true)
		if d.cover > d.left-40 || d.cover > view.Height-450 || d.left+d.gap+2*d.inset+420 > view.Width {
			t.Fatalf("cover displaced controls or lyrics at %+v: %+v", view, d)
		}
	}
}

func TestMotionCoverLocalPrecedence(t *testing.T) {
	dir := t.TempDir()
	track := Track{Path: filepath.Join(dir, "song.flac"), Title: "Ａ・Ｂ", Artist: "Ｃ", Album: "D!"}
	if motionKey(track) != motionKey(Track{Title: "a b", Artist: "c", Album: "d"}) {
		t.Fatal("equivalent CJK metadata does not share artwork")
	}
	individual := filepath.Join(dir, "song.cover.mp4")
	album := filepath.Join(dir, "cover.mp4")
	for _, p := range []string{album, individual} {
		if err := os.WriteFile(p, []byte{1}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := resolveDynamicCover(t.Context(), track, ""); got != individual {
		t.Fatalf("expected track-specific sidecar, got %q", got)
	}
	if got := localMotionCover("jellyfin://host/track.flac"); got != "" {
		t.Fatalf("remote path treated as local: %q", got)
	}
}

func TestEditorialArtworkPrefersSquareAndIgnoresPreviews(t *testing.T) {
	data := []byte(`<script>{"previews":[{"url":"https://example.mzstatic.com/preview.m4a"}],"editorialVideo":{"motionDetailTall":{"video":"https://example.mzstatic.com/tall.m3u8"},"motionDetailSquare":{"video":"https:\/\/example.mzstatic.com\/square.m3u8"}}}</script>`)
	if got := appleEditorialVideo(data); got != "https://example.mzstatic.com/square.m3u8" {
		t.Fatalf("wrong artwork: %q", got)
	}
	if got := appleEditorialVideo([]byte(`{"previews":[{"url":"https://example.mzstatic.com/preview.m4a"}]}`)); got != "" {
		t.Fatalf("preview returned as artwork: %q", got)
	}
}

func TestMotionPlaylistSelectsBoundedVariantAndSharedFile(t *testing.T) {
	base, _ := url.Parse("https://example.mzstatic.com/art/master.m3u8")
	variant, err := motionVariant(base, `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=1000,CODECS="hvc1",RESOLUTION=768x768
hevc.m3u8
#EXT-X-STREAM-INF:CODECS="avc1.42E01E,mp4a.40.2",RESOLUTION=1024x1024,BANDWIDTH=9000
large.m3u8
#EXT-X-STREAM-INF:CODECS="avc1",RESOLUTION=512x512,BANDWIDTH=3000
high.m3u8
#EXT-X-STREAM-INF:CODECS="avc1",RESOLUTION=512x512,BANDWIDTH=2000
low.m3u8`)
	if err != nil || variant != "https://example.mzstatic.com/art/low.m3u8" {
		t.Fatalf("variant=%q error=%v", variant, err)
	}
	parts, err := motionParts(base, `#EXTM3U
#EXT-X-MAP:URI="clip.mp4",BYTERANGE="32@0"
#EXT-X-BYTERANGE:128@32
clip.mp4
#EXT-X-BYTERANGE:128@160
clip.mp4`)
	if err != nil || !slices.Equal(parts, []string{"https://example.mzstatic.com/art/clip.mp4"}) {
		t.Fatalf("parts=%v error=%v", parts, err)
	}
	for _, link := range []string{"file:///private.mp4", "http://example.mzstatic.com/video.mp4", "https://example.mzstatic.com.evil.invalid/a.mp4", "//localhost:8080/a.mp4", "https://example.mzstatic.com@localhost/a.mp4"} {
		if _, err := motionParts(base, "#EXTM3U\n"+link); err == nil {
			t.Errorf("accepted external segment %q", link)
		}
	}
}
