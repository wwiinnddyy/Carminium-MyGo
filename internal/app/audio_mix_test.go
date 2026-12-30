package app

import (
	"context"
	"math"
	"testing"
	"time"

	"carminium-mygo/internal/player"
)

func TestMixPartialBlockPromotesAtExactSourceFrame(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &playSession{ctx: ctx, rate: 1000, ch: 1}
	deck := &pcmDeck{ready: make(chan []float32, 4), free: make(chan []float32, 4)}
	for block := range 4 {
		data := make([]float32, 128)
		for j := range data {
			data[j] = float32(block*128 + j + 1)
		}
		deck.ready <- data
	}
	plan := player.TransitionPlan{Kind: "crossfade", Duration: 300 * time.Millisecond, ExitAt: 50 * time.Millisecond, Tempo: 1}
	m := transition{ctx: ctx, cancel: cancel, plan: plan, incoming: deck}
	outgoing := make([]float32, 400)
	for i := range outgoing {
		outgoing[i] = -1
	}
	n, done := m.mix(s, outgoing, 0, 400*time.Millisecond)
	if !done || n != 350 || m.mixed != 300 || outgoing[49] != -1 || outgoing[50] != -1 || outgoing[n-1] != 300 || deck.available(ctx, false)[0] != 301 {
		t.Fatalf("n=%d done=%v mixed=%d seam=%v next=%v", n, done, m.mixed, outgoing[n-1], deck.available(ctx, false)[0])
	}
}

func TestMixStarvedDeckLeavesCurrentAudioIntact(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &playSession{ctx: ctx, rate: 48000, ch: 2}
	m := transition{ctx: ctx, cancel: cancel, incoming: &pcmDeck{ready: make(chan []float32, 2)}, plan: player.TransitionPlan{Kind: "crossfade", Duration: 20 * time.Second}}
	samples := []float32{.2, -.2, .5, -.5}
	if n, done := m.mix(s, samples, time.Second, 2*time.Second); done || n != 2 || samples[0] != .2 || samples[3] != -.5 || m.mixed != 0 {
		t.Fatalf("starvation shortened or silenced output: %v %v %v", samples, n, done)
	}
}

func TestMixVocalHoldStillReachesUnity(t *testing.T) {
	p := player.TransitionPlan{Strategy: "vocal-hold", HoldFraction: .92}
	var r blendRenderer
	r.init(p, 48000, 2, 1025)
	if r.curve[235].a < .95 || math.Abs(float64(r.curve[256].a)) > 1e-5 || r.curve[256].b != 1 || r.lowA != nil || r.delay != nil {
		t.Fatalf("hold=%+v endpoint=%+v", r.curve[235], r.curve[256])
	}
}

func TestSpectrumGateAndBinAccuracy(t *testing.T) {
	b := newNativeBackend(nil)
	var pcm [audioBlock]float32
	for i := range pcm {
		pcm[i] = float32(math.Sin(2 * math.Pi * 41 * float64(i) / 512))
	}
	b.feedSpectrum(pcm[:], 1)
	if _, _, active := b.SpectrumSnapshot(); active {
		t.Fatal("inactive FFT still produced live data")
	}
	b.spectrumEnabled.Store(true)
	b.feedSpectrum(pcm[:], 1)
	bins, _, active := b.SpectrumSnapshot()
	peak := 0
	for i, v := range bins {
		if v > bins[peak] {
			peak = i
		}
	}
	if !active || peak != 41 || math.Abs(float64(bins[41])+12.07) > .1 {
		t.Fatalf("spectrum lost amplitude or frequency: bin=%d dB=%v", peak, bins[peak])
	}
}

func BenchmarkPlaybackSpectrum(b *testing.B) {
	var pcm [audioBlock * 2]float32
	for i := range pcm {
		pcm[i] = float32(math.Sin(float64(i/2) * .37))
	}
	backend := newNativeBackend(nil)
	for _, name := range []string{"hidden", "active"} {
		b.Run(name, func(b *testing.B) {
			backend.spectrumEnabled.Store(name == "active")
			b.ReportAllocs()
			for b.Loop() {
				backend.feedSpectrum(pcm[:], 2)
			}
		})
	}
}
