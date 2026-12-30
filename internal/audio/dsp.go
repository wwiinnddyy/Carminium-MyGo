package audio

import (
	"encoding/json"
	"math"
	"sync"

	"carminium-mygo/internal/audio/vocal"
)

// EQBandFreqs matches Project-Carminium web/audio_engine.js:334 exactly.
var EQBandFreqs = [16]float64{
	25, 40, 63, 100, 160, 250, 400, 630,
	1000, 1600, 2500, 4000, 6300, 10000, 16000, 20000,
}

// DSPConfig mirrors Project-Carminium's Web Audio effects chain parameters.
type DSPConfig struct {
	EQEnabled                 bool      `json:"eq_enabled"`
	EQBands                   []float64 `json:"eq_bands"`
	DynamicBass               bool      `json:"dynamic_bass"`
	VocalEnhance              bool      `json:"vocal_enhance"`
	GuitarFriendly            bool      `json:"guitar_friendly"`
	VolumeNormalization       bool      `json:"volume_normalization"`
	VolumeNormalizationTarget float64   `json:"volume_normalization_target"`
	LoudnessGainLinear        float64   `json:"loudness_gain_linear"`
	VocalControl              bool      `json:"vocal_control"`
	VocalVolume               float64   `json:"vocal_volume"`
	VocalInstrumentalVolume   float64   `json:"vocal_instrumental_volume"`
	VocalQualityMode          string    `json:"vocal_quality_mode"`
	CompressorEnabled         bool      `json:"compressor_enabled"`
	HearingProtection         bool      `json:"hearing_protection"`
	VBEEnabled                bool      `json:"vbe_enabled"`
	VBEAmount                 float64   `json:"vbe_amount"`
	SpatialAudio              bool      `json:"spatial_audio"`
	SpatialWidth              float64   `json:"spatial_width"`
	SpatialDepth              float64   `json:"spatial_depth"`
	SpatialIntensity          float64   `json:"spatial_intensity"`
	SpatialExternalization    float64   `json:"spatial_externalization"`
	SpatialRoom               float64   `json:"spatial_room"`
	SpatialReflections        float64   `json:"spatial_reflections"`
	SpatialTail               float64   `json:"spatial_tail"`
}

// DefaultDSPConfig returns the default pass-through config.
func DefaultDSPConfig() DSPConfig {
	return DSPConfig{
		EQBands:                   make([]float64, 16),
		VolumeNormalizationTarget: -14,
		LoudnessGainLinear:        1.0,
		VocalVolume:               100,
		VocalInstrumentalVolume:   100,
		VocalQualityMode:          "balanced",
		SpatialWidth:              120,
		SpatialDepth:              45,
		SpatialIntensity:          50,
		SpatialExternalization:    45,
		SpatialRoom:               40,
		SpatialReflections:        62,
		SpatialTail:               60,
	}
}

type biquadFilter struct {
	b0, b1, b2 float64
	a1, a2     float64
	z1, z2     []float64 // per-channel Transposed Direct Form II state
}

func newBiquad(channels int) biquadFilter {
	return biquadFilter{
		b0: 1,
		z1: make([]float64, channels),
		z2: make([]float64, channels),
	}
}

func (f *biquadFilter) reset() {
	for i := range f.z1 {
		f.z1[i] = 0
		f.z2[i] = 0
	}
}

func (f *biquadFilter) setIdentity() {
	f.b0, f.b1, f.b2 = 1, 0, 0
	f.a1, f.a2 = 0, 0
}

// RBJ Audio EQ Cookbook formulas matching Web Audio BiquadFilterNode.
func (f *biquadFilter) setPeaking(sampleRate, freq, q, gainDB float64) {
	if math.Abs(gainDB) < 1e-4 {
		f.setIdentity()
		return
	}
	freq = clamp64(freq, 10, sampleRate*0.49)
	q = math.Max(q, 0.05)
	a := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * freq / sampleRate
	cosW := math.Cos(w0)
	alpha := math.Sin(w0) / (2 * q)

	b0 := 1 + alpha*a
	b1 := -2 * cosW
	b2 := 1 - alpha*a
	a0 := 1 + alpha/a
	a1 := -2 * cosW
	a2 := 1 - alpha/a

	inv := 1 / a0
	f.b0, f.b1, f.b2 = b0*inv, b1*inv, b2*inv
	f.a1, f.a2 = a1*inv, a2*inv
}

func (f *biquadFilter) setLowShelf(sampleRate, freq, gainDB float64) {
	if math.Abs(gainDB) < 1e-4 {
		f.setIdentity()
		return
	}
	freq = clamp64(freq, 10, sampleRate*0.49)
	a := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * freq / sampleRate
	cosW := math.Cos(w0)
	sinW := math.Sin(w0)
	// Web Audio lowshelf uses S=1.0
	sqrtA := math.Sqrt(a)
	alpha := sinW / 2 * math.Sqrt(2)

	b0 := a * ((a + 1) - (a-1)*cosW + 2*sqrtA*alpha)
	b1 := 2 * a * ((a - 1) - (a+1)*cosW)
	b2 := a * ((a + 1) - (a-1)*cosW - 2*sqrtA*alpha)
	a0 := (a + 1) + (a-1)*cosW + 2*sqrtA*alpha
	a1 := -2 * ((a - 1) + (a+1)*cosW)
	a2 := (a + 1) + (a-1)*cosW - 2*sqrtA*alpha

	inv := 1 / a0
	f.b0, f.b1, f.b2 = b0*inv, b1*inv, b2*inv
	f.a1, f.a2 = a1*inv, a2*inv
}

func (f *biquadFilter) setHighShelf(sampleRate, freq, q, gainDB float64) {
	if math.Abs(gainDB) < 1e-4 {
		f.setIdentity()
		return
	}
	freq = clamp64(freq, 10, sampleRate*0.49)
	a := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * freq / sampleRate
	cosW := math.Cos(w0)
	sinW := math.Sin(w0)
	sqrtA := math.Sqrt(a)
	// Map shelf slope from Web Audio Q (S=1 when q<=0)
	slope := 1.0
	if q > 0 {
		slope = clamp64(q, 0.1, 2.0)
	}
	alpha := sinW / 2 * math.Sqrt((a+1/a)*(1/slope-1)+2)

	b0 := a * ((a + 1) + (a-1)*cosW + 2*sqrtA*alpha)
	b1 := -2 * a * ((a - 1) + (a+1)*cosW)
	b2 := a * ((a + 1) + (a-1)*cosW - 2*sqrtA*alpha)
	a0 := (a + 1) - (a-1)*cosW + 2*sqrtA*alpha
	a1 := 2 * ((a - 1) - (a+1)*cosW)
	a2 := (a + 1) - (a-1)*cosW - 2*sqrtA*alpha

	inv := 1 / a0
	f.b0, f.b1, f.b2 = b0*inv, b1*inv, b2*inv
	f.a1, f.a2 = a1*inv, a2*inv
}

func (f *biquadFilter) processSample(ch int, x float64) float64 {
	y := f.b0*x + f.z1[ch]
	z1 := f.b1*x - f.a1*y + f.z2[ch]
	z2 := f.b2*x - f.a2*y
	if math.Abs(z1) < 1e-20 {
		z1 = 0
	}
	if math.Abs(z2) < 1e-20 {
		z2 = 0
	}
	f.z1[ch] = z1
	f.z2[ch] = z2
	return y
}

type dynamicsStage struct {
	thresholdDB float64
	ratio       float64
	kneeDB      float64
	attackCoef  float64
	releaseCoef float64
	env         float64
}

func newDynamics(sampleRate, thresholdDB, ratio, kneeDB, attackSec, releaseSec float64) dynamicsStage {
	if sampleRate <= 0 {
		sampleRate = 48000
	}
	return dynamicsStage{
		thresholdDB: thresholdDB,
		ratio:       ratio,
		kneeDB:      kneeDB,
		attackCoef:  math.Exp(-1.0 / math.Max(1.0, attackSec*sampleRate)),
		releaseCoef: math.Exp(-1.0 / math.Max(1.0, releaseSec*sampleRate)),
	}
}

func (d *dynamicsStage) reset() { d.env = 0 }

func (d *dynamicsStage) gainForPeak(peak float64) float64 {
	if peak < 1e-9 {
		d.env *= d.releaseCoef
		if d.env < 1e-20 {
			d.env = 0
		}
		return 1.0
	}
	if peak > d.env {
		d.env = d.attackCoef*d.env + (1-d.attackCoef)*peak
	} else {
		d.env = d.releaseCoef*d.env + (1-d.releaseCoef)*peak
	}
	if d.ratio <= 1.001 || d.env < 1e-9 {
		return 1.0
	}
	db := 20 * math.Log10(d.env)
	over := db - d.thresholdDB
	var grDB float64
	if d.kneeDB > 0 && over > -d.kneeDB/2 && over < d.kneeDB/2 {
		x := over + d.kneeDB/2
		grDB = -(1 - 1/d.ratio) * (x * x) / (2 * d.kneeDB)
	} else if over > 0 {
		grDB = -over * (1 - 1/d.ratio)
	} else {
		return 1.0
	}
	return math.Pow(10, grDB/20)
}

// HearingProtectionCeiling is -8 dBFS (matching audio_engine.js _SAFETY_MAX_GAIN = 0.398).
const HearingProtectionCeiling = 0.39810717055349725

// Chain implements Project-Carminium's complete Web Audio effects chain in pure Go
// on interleaved float32 PCM buffers with zero per-block heap allocation.
type Chain struct {
	mu         sync.Mutex
	sampleRate float64
	channels   int
	cfg        DSPConfig

	effectsGain                 float64
	normGain                    float64
	vocalGain, instrumentalGain float64
	separator                   *vocal.Backend
	vocalDelay                  int

	eqFilters     [16]biquadFilter
	bassBoost     biquadFilter
	vocalFilters  [3]biquadFilter
	guitarFilters [3]biquadFilter
	hearingFilter biquadFilter

	compressor dynamicsStage
	limiter    dynamicsStage
}

// NewChain creates a per-stream DSP chain matching Project-Carminium audio_engine.js.
func NewChain(sampleRate, channels int) *Chain {
	if sampleRate <= 0 {
		sampleRate = 48000
	}
	if channels <= 0 {
		channels = 2
	}
	c := &Chain{
		sampleRate:  float64(sampleRate),
		channels:    channels,
		cfg:         DefaultDSPConfig(),
		effectsGain: 1.0,
		normGain:    1.0,
	}
	for i := range c.eqFilters {
		c.eqFilters[i] = newBiquad(channels)
	}
	c.bassBoost = newBiquad(channels)
	for i := range c.vocalFilters {
		c.vocalFilters[i] = newBiquad(channels)
	}
	for i := range c.guitarFilters {
		c.guitarFilters[i] = newBiquad(channels)
	}
	c.hearingFilter = newBiquad(channels)
	// Match audio_engine.js:381-392
	c.compressor = newDynamics(float64(sampleRate), -10, 4, 6, 0.003, 0.25)
	c.limiter = newDynamics(float64(sampleRate), -1, 20, 0, 0.001, 0.05)
	c.recomputeLocked()
	return c
}

// SetConfigJSON updates DSP configuration from JSON.
func (c *Chain) SetConfigJSON(raw string) error {
	if raw == "" {
		return nil
	}
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return err
	}
	c.SetConfig(cfg)
	return nil
}

// SetConfig updates the active DSP parameters cleanly.
func (c *Chain) SetConfig(cfg DSPConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(cfg.EQBands) != 16 {
		bands := make([]float64, 16)
		copy(bands, cfg.EQBands)
		cfg.EQBands = bands
	}
	c.cfg = cfg
	c.recomputeLocked()
}

// SetLoudnessGain sets the per-track linear loudness normalization gain.
func (c *Chain) SetLoudnessGain(linear float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if math.IsNaN(linear) || math.IsInf(linear, 0) || linear <= 0 {
		linear = 1.0
	}
	c.cfg.LoudnessGainLinear = linear
	c.recomputeLocked()
}

// HearingProtectionActive reports whether the output volume should be capped at -8 dBFS.
func (c *Chain) HearingProtectionActive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.HearingProtection
}

func (c *Chain) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.eqFilters {
		c.eqFilters[i].reset()
	}
	c.bassBoost.reset()
	for i := range c.vocalFilters {
		c.vocalFilters[i].reset()
	}
	for i := range c.guitarFilters {
		c.guitarFilters[i].reset()
	}
	c.hearingFilter.reset()
	c.compressor.reset()
	c.limiter.reset()
	c.vocalDelay = 0
	if c.separator != nil {
		c.separator.Reset()
	}
}

func (c *Chain) recomputeLocked() {
	cfg := c.cfg
	sr := c.sampleRate

	// 16-band biquad EQ matching audio_engine.js:332-344
	var maxBoost float64
	for i := 0; i < 16; i++ {
		g := 0.0
		if cfg.EQEnabled && i < len(cfg.EQBands) {
			g = clamp64(cfg.EQBands[i], -24, 24)
			if g > maxBoost {
				maxBoost = g
			}
		}
		switch i {
		case 0:
			c.eqFilters[i].setLowShelf(sr, EQBandFreqs[i], g)
		case 15:
			c.eqFilters[i].setHighShelf(sr, EQBandFreqs[i], 0, g)
		default:
			c.eqFilters[i].setPeaking(sr, EQBandFreqs[i], 1.0, g)
		}
	}

	// Dynamic bass: lowshelf 80Hz +6dB (audio_engine.js:346-349, 3394)
	if cfg.DynamicBass {
		c.bassBoost.setLowShelf(sr, 80, 6)
		maxBoost += 6
	} else {
		c.bassBoost.setIdentity()
	}

	// Vocal enhance: 300Hz/-3dB, 3000Hz/+3dB, 8000Hz/+2dB (audio_engine.js:351-364)
	if cfg.VocalEnhance {
		c.vocalFilters[0].setPeaking(sr, 300, 1.0, -3)
		c.vocalFilters[1].setPeaking(sr, 3000, 1.2, 3)
		c.vocalFilters[2].setHighShelf(sr, 8000, 0.7, 2)
		maxBoost += 3
	} else {
		for i := range c.vocalFilters {
			c.vocalFilters[i].setIdentity()
		}
	}

	// Guitar friendly: 1500Hz/+3dB, 4000Hz/+4dB, 6000Hz/+3dB (audio_engine.js:366-378)
	if cfg.GuitarFriendly {
		c.guitarFilters[0].setPeaking(sr, 1500, 1.2, 3)
		c.guitarFilters[1].setPeaking(sr, 4000, 1.0, 4)
		c.guitarFilters[2].setHighShelf(sr, 6000, 0.7, 3)
		maxBoost += 4
	} else {
		for i := range c.guitarFilters {
			c.guitarFilters[i].setIdentity()
		}
	}

	// Hearing protection: highshelf 3500Hz Q=0.7 -6dB (audio_engine.js:394-398, 4000)
	if cfg.HearingProtection {
		c.hearingFilter.setHighShelf(sr, 3500, 0.7, -6)
	} else {
		c.hearingFilter.setIdentity()
	}

	// VBE has its own preamp, linked compressor and soft limiter.
	c.effectsGain = math.Max(math.Pow(10, -maxBoost/20), 0.1)

	// Loudness normalization gain
	if cfg.VolumeNormalization && cfg.LoudnessGainLinear > 0 && math.Abs(cfg.LoudnessGainLinear-1.0) > 1e-4 {
		c.normGain = clamp64(cfg.LoudnessGainLinear, math.Pow(10, -24.0/20.0), math.Pow(10, 12.0/20.0))
	} else {
		c.normGain = 1.0
	}

	c.vocalGain, c.instrumentalGain = 1, 1
	if cfg.VocalControl && c.channels <= 2 {
		c.vocalGain = stemGain(cfg.VocalVolume)
		c.instrumentalGain = stemGain(cfg.VocalInstrumentalVolume)
		if c.vocalGain != c.instrumentalGain {
			if c.separator == nil {
				c.separator, _, _ = vocal.New()
			}
			c.separator.Configure(sr, cfg.VocalQualityMode)
		}
	}

	// Compressor active vs bypass
	if cfg.CompressorEnabled {
		c.compressor.thresholdDB = -10
		c.compressor.ratio = 4
	} else {
		c.compressor.thresholdDB = 0
		c.compressor.ratio = 1
	}
}

func stemGain(percent float64) float64 {
	if !isFinite(percent) {
		return 1
	}
	return clamp64(percent/100, 0, 2)
}

// LatencySamples reports queued output frames for playback position correction.
func (c *Chain) LatencySamples() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.vocalDelay
}

// Drain emits the final delayed samples through the remaining effects at EOF.
// It returns frames, not interleaved samples. A seek uses Reset instead.
func (c *Chain) Drain(pcm []float32) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	frames := min(c.vocalDelay, len(pcm)/c.channels)
	if frames == 0 {
		return 0
	}
	pcm = pcm[:frames*c.channels]
	clear(pcm)
	c.processLocked(pcm, frames)
	c.vocalDelay -= frames
	if c.vocalDelay == 0 {
		c.separator.Reset()
	}
	return frames
}

// Process processes interleaved float32 samples in place.
func (c *Chain) Process(pcm []float32) {
	frames := len(pcm) / c.channels
	if frames == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.vocalGain != c.instrumentalGain {
		c.vocalDelay = vocal.LatencySamples
	}
	c.processLocked(pcm, frames)
}

func (c *Chain) processLocked(pcm []float32, frames int) {
	ch := c.channels
	inGain := c.effectsGain * c.normGain
	if c.vocalDelay == 0 {
		// Equal stem gains need no separation, latency or spectral processing.
		inGain *= c.instrumentalGain
	}
	eqOn := c.cfg.EQEnabled
	bassOn := c.cfg.DynamicBass
	vocalEnhOn := c.cfg.VocalEnhance
	guitarOn := c.cfg.GuitarFriendly
	compOn := c.cfg.CompressorEnabled
	hpOn := c.cfg.HearingProtection

	var frameVals [16]float64
	for f := range frames {
		base := f * ch
		for i := 0; i < ch && i < len(frameVals); i++ {
			v := float64(pcm[base+i])
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = 0
			}
			frameVals[i] = v
		}

		// 1. Extract the center spectrum and remix it with the stereo residual.
		if c.vocalDelay != 0 {
			frameVals[0], frameVals[1] = c.separator.Process(frameVals[0], frameVals[min(ch-1, 1)], c.vocalGain, c.instrumentalGain)
		}

		// 2. Effects headroom + normalization + cascaded biquad filters
		peak := 0.0
		for i := 0; i < ch && i < len(frameVals); i++ {
			s := frameVals[i] * inGain
			if eqOn {
				for b := 0; b < 16; b++ {
					s = c.eqFilters[b].processSample(i, s)
				}
			}
			if bassOn {
				s = c.bassBoost.processSample(i, s)
			}
			if vocalEnhOn {
				for b := 0; b < 3; b++ {
					s = c.vocalFilters[b].processSample(i, s)
				}
			}
			if guitarOn {
				for b := 0; b < 3; b++ {
					s = c.guitarFilters[b].processSample(i, s)
				}
			}
			if hpOn {
				s = c.hearingFilter.processSample(i, s)
			}
			frameVals[i] = s
			if abs := math.Abs(s); abs > peak {
				peak = abs
			}
		}

		// 3. Stereo-linked compressor + brickwall limiter
		g := 1.0
		if compOn {
			g *= c.compressor.gainForPeak(peak)
			peak *= g
		}
		g *= c.limiter.gainForPeak(peak)

		// 4. Write bounded samples back
		for i := 0; i < ch && i < len(frameVals); i++ {
			out := frameVals[i] * g
			if math.IsNaN(out) || math.IsInf(out, 0) {
				out = 0
			} else if out > 1.0 {
				out = 1.0
			} else if out < -1.0 {
				out = -1.0
			}
			pcm[base+i] = float32(out)
		}
	}
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func clamp64(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
