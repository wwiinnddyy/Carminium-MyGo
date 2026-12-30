package player

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type testBackend struct {
	plays []string
	seeks []time.Duration
}

func (b *testBackend) Play(_ context.Context, t Track, pos time.Duration) error {
	b.plays = append(b.plays, t.ID)
	b.seeks = append(b.seeks, pos)
	return nil
}
func (b *testBackend) Pause() error               { return nil }
func (b *testBackend) Stop() error                { return nil }
func (b *testBackend) Seek(d time.Duration) error { b.seeks = append(b.seeks, d); return nil }
func (b *testBackend) SetVolume(float32) error    { return nil }

func TestQueueCutoverAndGeneration(t *testing.T) {
	b := &testBackend{}
	p := New(b)
	tracks := []Track{{ID: "a", Source: "local", Path: "a.wav"}, {ID: "b", Source: "remote", Path: "b"}}
	p.PlayTracksAt(tracks, 0)
	if p.Current().ID != "a" || p.Generation() != 1 {
		t.Fatalf("current=%+v generation=%d", p.Current(), p.Generation())
	}
	g := p.Generation()
	p.Seek(42 * time.Millisecond)
	if p.Generation() != g+1 || p.Position() != 42*time.Millisecond {
		t.Fatalf("seek generation=%d position=%s", p.Generation(), p.Position())
	}
	p.Next()
	if p.Current().ID != "b" {
		t.Fatalf("next=%+v", p.Current())
	}
	if b.plays[0] != "a" || b.plays[len(b.plays)-1] != "b" {
		t.Fatalf("plays=%v", b.plays)
	}
}
func TestQueueStableIDsOnReorder(t *testing.T) {
	p := New()
	ts := []Track{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	p.PlayTracks(ts)
	if err := p.ReorderQueue(2, 1); err != nil {
		t.Fatal(err)
	}
	got := p.Queue()
	if !reflect.DeepEqual([]string{got[0].ID, got[1].ID, got[2].ID}, []string{"a", "c", "b"}) {
		t.Fatalf("queue=%v", got)
	}
}
func TestDecoderCommandNegotiatedFormat(t *testing.T) {
	cmd, err := BuildFFmpegCommand(DecoderConfig{FFmpeg: "ffmpeg", SampleRate: 48000, Channels: 6, Layout: "5.1"}, "song.m4a")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-v", "error", "-nostdin", "-i", "song.m4a", "-f", "f32le", "-ar", "48000", "-ac", "6", "-acodec", "pcm_f32le", "-af", "aformat=sample_fmts=flt:channel_layouts=5.1", "pipe:1"}
	if !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Fatalf("args=%v want=%v", cmd.Args[1:], want)
	}
}
func TestDecoderRejectsMissingInput(t *testing.T) {
	_, err := BuildFFmpegCommand(DecoderConfig{SampleRate: 1, Channels: 1}, "")
	if !errors.Is(err, ErrDecoderFormat) {
		t.Fatalf("err=%v", err)
	}
}
