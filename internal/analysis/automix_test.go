package analysis

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"testing"
	"time"
)

func TestStreamingBeatGridAndEdges(t *testing.T) {
	data := make([]byte, 12*analysisRate*4)
	for i := analysisRate; i < 11*analysisRate; i += analysisRate / 2 {
		for j := range analysisRate / 100 {
			binary.LittleEndian.PutUint32(data[(i+j)*4:], math.Float32bits(.75))
		}
	}
	p, err := measureFeatures(context.Background(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if p.DurationMS != 12000 || p.StartSilence != time.Second || p.EndSilence != 1490*time.Millisecond || math.Abs(p.BPM-120) > .1 || p.BPMConfidence < .8 {
		t.Fatalf("duration %v silence [%s %s], bpm %v confidence %v", p.DurationMS, p.StartSilence, p.EndSilence, p.BPM, p.BPMConfidence)
	}
}

type cancellationAnalyzer struct{ started, finished chan struct{} }

func (a cancellationAnalyzer) Analyze(ctx context.Context, _ string, _ TrackMeta) (Profile, error) {
	close(a.started)
	<-ctx.Done()
	close(a.finished)
	return nil, ctx.Err()
}
func TestAnalysisLastWaiterCancelsDecoder(t *testing.T) {
	a := cancellationAnalyzer{make(chan struct{}), make(chan struct{})}
	s := NewService(nil, a)
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan Outcome, 1)
	go func() { result <- s.Analyze(ctx, "id", "file", TrackMeta{}) }()
	<-a.started
	cancel()
	if got := <-result; !errors.Is(got.Err, context.Canceled) {
		t.Fatalf("outcome: %+v", got)
	}
	select {
	case <-a.finished:
	case <-time.After(time.Second):
		t.Fatal("decoder retained after cancellation")
	}
}

func TestQualityTiersAndAmbiguousContainer(t *testing.T) {
	for _, tc := range []struct {
		codec, profile, path, want string
		sr, bits, ch               int
	}{{"flac", "", "", "lossless", 48000, 24, 2}, {"wmalossless", "", "", "hires", 96000, 16, 2}, {"aac", "", "a.wav", "standard", 96000, 32, 2}, {"eac3", "Dolby JOC", "", "atmos", 48000, 0, 6}, {"truehd", "", "", "atmos", 48000, 24, 8}, {"", "", "song.m4a", "", 0, 0, 0}, {"", "", "song.FLAC?token=x", "lossless", 0, 0, 0}} {
		got := ClassifyQualityWithPath(tc.codec, tc.sr, tc.bits, tc.ch, tc.profile, tc.path)
		if got.Class != tc.want || got.Channels != tc.ch {
			t.Fatalf("%+v: %+v", tc, got)
		}
	}
}
