package audio

import (
	"math"
	"testing"
)

func TestChainEQVocalAndDynamics(t *testing.T) {
	c := NewChain(48000, 2)
	cfg := DefaultDSPConfig()
	cfg.EQEnabled = true
	cfg.EQBands[8] = 6 // 1000 Hz +6 dB
	cfg.DynamicBass = true
	cfg.VocalEnhance = true
	cfg.GuitarFriendly = true
	cfg.CompressorEnabled = true
	cfg.HearingProtection = true
	c.SetConfig(cfg)

	// Generate 480 frames of stereo 1kHz sine
	pcm := make([]float32, 480*2)
	for i := 0; i < 480; i++ {
		s := float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/48000))
		pcm[i*2] = s
		pcm[i*2+1] = s
	}
	c.Process(pcm)
	for i, s := range pcm {
		if math.IsNaN(float64(s)) || math.IsInf(float64(s), 0) || math.Abs(float64(s)) > 1.0001 {
			t.Fatalf("invalid sample at %d: %v", i, s)
		}
	}

	// A centered voice should be removed without breaking L/R symmetry.
	c2 := NewChain(48000, 2)
	cfg2 := DefaultDSPConfig()
	cfg2.VocalControl = true
	cfg2.VocalVolume = 0
	c2.SetConfig(cfg2)
	stereo := make([]float32, 4096*2)
	for i := range 4096 {
		// Pure center-panned 1 kHz tone (identical L and R)
		s := float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/48000))
		stereo[i*2] = s
		stereo[i*2+1] = s
	}
	c2.Process(stereo)
	// Measure after the overlap-add window has filled.
	var tailEnergy float64
	for i := 3584; i < 4096; i++ {
		l, r := float64(stereo[i*2]), float64(stereo[i*2+1])
		if math.Abs(l-r) > 1e-5 {
			t.Fatalf("vocal control broke L/R symmetry at frame %d: L=%v R=%v", i, l, r)
		}
		tailEnergy += l * l
	}
	rms := math.Sqrt(tailEnergy / 512)
	if rms > 0.1 {
		t.Fatalf("expected center 1kHz vocal to be attenuated, got rms=%v", rms)
	}
}

func TestVocalStemMixAndDrain(t *testing.T) {
	for _, mode := range []string{"performance", "balanced", "quality"} {
		t.Run(mode, func(t *testing.T) {
			const frames = 4817
			source := make([]float32, frames*2)
			for i := range frames {
				p := 2 * math.Pi * float64(i) / 48000
				voice := 0.12 * math.Sin(937.5*p)
				side := 0.11 * math.Sin(2100*p)
				source[2*i] = float32(voice + side + 0.09*math.Sin(3000*p))
				source[2*i+1] = float32(voice - side)
			}
			render := func(levels string) []float32 {
				c := NewChain(48000, 2)
				if err := c.SetConfigJSON(`{"vocal_control":true,"vocal_quality_mode":"` + mode + `",` + levels + `}`); err != nil {
					t.Fatal(err)
				}
				pcm := append([]float32(nil), source...)
				for i := 0; i < len(pcm); i += 634 {
					c.Process(pcm[i:min(i+634, len(pcm))])
				}
				latency := c.LatencySamples()
				var buf [162]float32
				for c.LatencySamples() > 0 {
					n := c.Drain(buf[:])
					if n == 0 || len(pcm)+2*n > len(source)+latency*2 {
						t.Fatal("invalid stem drain length")
					}
					pcm = append(pcm, buf[:2*n]...)
				}
				if len(pcm) != len(source)+latency*2 || c.Drain(buf[:]) != 0 {
					t.Fatal("lost or repeated stem tail")
				}
				return pcm[2*latency:]
			}
			voice := render(`"vocal_volume":200,"vocal_instrumental_volume":0`)
			inst := render(`"vocal_volume":0,"vocal_instrumental_volume":200`)
			for i, sample := range source {
				if diff := float64(voice[i] + inst[i] - 2*sample); !isFinite(diff) || math.Abs(diff) > 1e-6 {
					t.Fatalf("complementary stems failed to reconstruct sample %d: %v", i, diff)
				}
				if frame := i / 2; frame >= 1536 && frame < frames-1024 {
					want := 0.24 * math.Sin(2*math.Pi*937.5*float64(frame)/48000)
					if math.Abs(float64(voice[i])-want) > 0.005 {
						t.Fatalf("voice sample %d = %g, want %g", i, voice[i], want)
					}
				}
			}
		})
	}
}

func TestVocalNeutralAndSeek(t *testing.T) {
	c := NewChain(44100, 2)
	cfg := DefaultDSPConfig()
	cfg.VocalControl = true
	c.SetConfig(cfg)
	pcm := []float32{0.25, -0.125}
	c.Process(pcm)
	if pcm[0] != 0.25 || pcm[1] != -0.125 || c.LatencySamples() != 0 {
		t.Fatal("neutral gains must not color or delay audio")
	}
	cfg.VocalVolume = 0
	c.SetConfig(cfg)
	c.Process(pcm)
	c.Reset()
	if c.Drain(pcm) != 0 {
		t.Fatal("seek leaked queued samples")
	}
	cfg.VocalInstrumentalVolume = 0
	c.SetConfig(cfg)
	pcm[0], pcm[1] = 0.25, -0.125
	c.Process(pcm)
	if pcm[0] != 0 || pcm[1] != 0 {
		t.Fatal("muting both stems must silence all audio")
	}
}
