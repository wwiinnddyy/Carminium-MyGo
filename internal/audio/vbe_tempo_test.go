package audio

import (
	"math"
	"testing"
)

func TestVBEBypassAndZeroAmountBitExact(t *testing.T) {
	v := NewVBE(48000)
	v.SetConfig(false, 1.0)
	orig := make([]float32, 2048)
	buf := make([]float32, 2048)
	for i := 0; i < 1024; i++ {
		orig[i*2] = float32(math.Sin(float64(i)*0.02) * 0.4)
		orig[i*2+1] = float32(math.Cos(float64(i)*0.017) * 0.3)
	}
	copy(buf, orig)
	v.ProcessInterleaved(buf, 2, 1024)
	for i := range buf {
		if buf[i] != orig[i] {
			t.Fatalf("bypass altered sample %d: %v -> %v", i, orig[i], buf[i])
		}
	}

	v.SetConfig(true, 0.0)
	v.ProcessInterleaved(buf, 2, 1024)
	for i := range buf {
		if buf[i] != orig[i] {
			t.Fatalf("zero amount altered sample %d: %v -> %v", i, orig[i], buf[i])
		}
	}
}

func TestVBEWorkletStereoRamp(t *testing.T) {
	// Last stereo sample in selected 128-frame quanta of the upstream worklet
	// for this synthetic multitone. Includes attack, steady state and bypass.
	want := map[int][2]float64{
		0:   {0.44735721, 0.74901336},
		15:  {-0.18815359, 0.53591585},
		60:  {-0.21877593, 0.68536097},
		120: {-0.54288709, 0.35412791},
		199: {-0.05980977, 0.29394940},
		200: {-0.41472328, -0.15658627},
		220: {0.55641383, 0.14844301},
		299: {-0.00765269, -0.27349404},
	}
	v := NewVBE(48000)
	v.SetConfig(true, 1)
	buf := make([]float32, 2*128*350)
	for i := range len(buf) / 2 {
		p := 2 * math.Pi * float64(i) / 48000
		buf[2*i] = float32(0.6*math.Sin(55*p) + 0.17*math.Cos(100*p) + 0.22*math.Sin(7000*p))
		buf[2*i+1] = float32(0.6*math.Sin(55*p) - 0.17*math.Cos(100*p) + 0.3*math.Sin(2700*p))
	}
	last := buf[len(buf)-1]
	v.ProcessInterleaved(buf, 2, 200*128)
	v.SetConfig(false, 1)
	v.ProcessInterleaved(buf[2*200*128:], 2, 150*128)
	for block, pair := range want {
		for ch, ref := range pair {
			got := buf[2*(block*128+127)+ch]
			if !isFinite(float64(got)) || math.Abs(float64(got)-ref) > 2e-6 {
				t.Fatalf("block %d channel %d = %v, want %v", block, ch, got, ref)
			}
		}
	}
	if buf[len(buf)-1] != last {
		t.Fatal("VBE fade-out did not reach bit-exact bypass")
	}
}

func TestVBE55HzHarmonicsAndStereoEQ(t *testing.T) {
	const sr = 44100
	v := NewVBE(sr)
	v.SetConfig(true, 0.9)
	const n = sr * 2
	buf := make([]float32, n*2)
	for i := range n {
		bass := 0.25 * math.Sin(2*math.Pi*55*float64(i)/sr)
		side := 0.04 * math.Sin(2*math.Pi*300*float64(i)/sr)
		buf[i*2] = float32(bass + side)
		buf[i*2+1] = float32(bass - side)
	}
	v.ProcessInterleaved(buf, 2, n)

	var maxP float64
	for _, x := range buf {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			t.Fatal("VBE produced non-finite sample")
		}
		if a := math.Abs(float64(x)); a > maxP {
			maxP = a
		}
	}
	if maxP > 0.950001 {
		t.Fatalf("VBE exceeded ceiling: peak=%v", maxP)
	}
	// The EQ now colors both channels, including the stereo side. Measure
	// the fitted harmonic levels and side tone after the envelopes settle.
	goertzel := func(freq float64) float64 {
		w := 2 * math.Pi * freq / sr
		cw := math.Cos(w)
		var s0, s1, s2 float64
		for i := sr; i < n; i++ {
			s0 = float64(buf[i*2]) + 2*cw*s1 - s2
			s2 = s1
			s1 = s0
		}
		re := s1 - s2*cw
		im := s2 * math.Sin(w)
		return math.Hypot(re, im) * 2 / float64(n-sr)
	}
	for hz, want := range map[float64]float64{110: 0.0142443, 165: 0.0044455, 300: 0.0451360} {
		if amp := goertzel(hz); math.Abs(amp-want) > 1e-4 {
			t.Fatalf("%v Hz amplitude = %v, want %v", hz, amp, want)
		}
	}
}

func TestPitchFollowingSpeedResamplesWithoutPaddedGrains(t *testing.T) {
	const source = 1562
	tp := NewTempoPitchDSP(48000)
	tp.SetParams(0.75, 0.75)
	pos := 0
	pull := func(l, r []float32, frames int) int {
		n := min(frames, source-pos)
		for i := range n {
			l[i] = float32(pos+i+1) / 2048
			r[i] = -l[i]
		}
		pos += n
		return n
	}
	var l, r [257]float32
	total := 0
	for range 16 {
		n := tp.Render(l[:], r[:], len(l), pull, pos == source)
		for i := range n {
			if total%4 == 0 && (l[i] != float32(total/4*3+1)/2048 || r[i] != -l[i]) {
				t.Fatalf("linked playback altered frame %d: %v, %v", total, l[i], r[i])
			}
			total++
		}
		if tp.IsDrained() {
			break
		}
	}
	if !tp.IsDrained() || total != int(math.Ceil(source/0.75)) || tp.PlayedSourceFrames() != source {
		t.Fatalf("follow-speed EOF: emitted %d frames, source position %g", total, tp.PlayedSourceFrames())
	}
}

func TestTempoPitchSlopeDrainAndFinite(t *testing.T) {
	const sr = 44100
	tp := NewTempoPitchDSP(sr)
	if tp.Active() {
		t.Fatal("default 1.0/1.0 should be inactive")
	}

	// Test independent 0.75x tempo + +4 semitone pitch (~1.26x)
	pitch := math.Pow(2, 4.0/12.0)
	tp.SetParams(0.75, pitch)
	if !tp.Active() {
		t.Fatal("expected Active() == true")
	}
	const inFrames = sr
	inL := make([]float32, inFrames)
	inR := make([]float32, inFrames)
	for i := 0; i < inFrames; i++ {
		s := float32(0.3 * math.Sin(2*math.Pi*440*float64(i)/sr))
		inL[i], inR[i] = s, s
	}
	pos := 0
	pull := func(dstL, dstR []float32, maxF int) int {
		rem := inFrames - pos
		if rem <= 0 {
			return 0
		}
		if maxF > rem {
			maxF = rem
		}
		copy(dstL[:maxF], inL[pos:pos+maxF])
		copy(dstR[:maxF], inR[pos:pos+maxF])
		pos += maxF
		return maxF
	}
	outL := make([]float32, 1024)
	outR := make([]float32, 1024)
	totalOut := 0
	for i := 0; i < 400; i++ {
		ended := pos >= inFrames
		n := tp.Render(outL, outR, 1024, pull, ended)
		for k := 0; k < n; k++ {
			if math.IsNaN(float64(outL[k])) || math.IsInf(float64(outL[k]), 0) {
				t.Fatal("non-finite output from TempoPitchDSP")
			}
		}
		totalOut += n
		if tp.IsDrained() {
			break
		}
	}
	if !tp.IsDrained() {
		t.Fatal("TempoPitchDSP did not drain at EOF")
	}
	// Expected length ≈ inFrames / 0.75 ≈ 58,800 frames (NOT divided by pitch!)
	ratio := float64(totalOut) / float64(inFrames)
	if ratio < 1.15 || ratio > 1.55 {
		t.Fatalf("unexpected stretched length ratio %.3f (want ~1.333)", ratio)
	}
	played := tp.PlayedSourceFrames()
	if played < float64(inFrames)*0.85 || played > float64(inFrames)*1.15 {
		t.Fatalf("PlayedSourceFrames drifted: got %.0f want ~%d", played, inFrames)
	}
}
