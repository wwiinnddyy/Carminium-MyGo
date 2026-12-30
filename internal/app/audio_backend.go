package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"carminium-mygo/internal/analysis"
	"carminium-mygo/internal/audio"
	"carminium-mygo/internal/player"
)

var errAudioUnavailable = errors.New("audio: native output unavailable")

// stderrRing keeps the last N bytes of FFmpeg stderr for actionable diagnostics
// without risking a pipe stall.
type stderrRing struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func newStderrRing(max int) *stderrRing {
	return &stderrRing{max: max}
}

func (r *stderrRing) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.max <= 0 {
		return len(p), nil
	}
	if len(p) >= r.max {
		r.buf.Reset()
		r.buf.Write(p[len(p)-r.max:])
		return len(p), nil
	}
	if drop := r.buf.Len() + len(p) - r.max; drop > 0 {
		r.buf.Next(drop)
	}
	r.buf.Write(p)
	return len(p), nil
}

func (r *stderrRing) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.TrimSpace(r.buf.String())
}

// nativeBackend connects the player state machine to the Zig miniaudio output,
// the exact Go biquad DSP chain (Project-Carminium parity), and FFmpeg decoding.
type nativeBackend struct {
	opMu         sync.Mutex
	session      *playSession
	serial       uint64
	activeDevice string
	mu           sync.Mutex
	dspMu        sync.Mutex
	specMu       sync.RWMutex
	output       *audio.Output
	chain        *audio.Chain
	vbe          *audio.VBE
	tp           *audio.TempoPitchDSP
	ffmpeg       string
	ffprobe      string
	config       string
	current      player.Track
	playing      bool
	closed       bool
	volume       float32
	status       func(string)

	// Cached VBE parameters for the pure-Go enhancement stage.
	vbeEnabled bool
	vbeAmount  int

	// Independent real-time tempo & pitch (matching tempo_pitch_dsp.js, [0.5, 2.0])
	tempo float64
	pitch float64

	exclusive      bool
	deviceName     string
	normEnabled    bool
	normTargetLUFS float64
	qualityEnabled atomic.Bool
	loudnessCache  map[fileRevision]analysis.Loudness
	sourceCache    map[string]player.MediaInfo
	profiles       map[fileRevision]*player.AudioProfile

	resolver     func(context.Context, player.Track) (string, string, error)
	onPosition   func(time.Duration)
	onEnded      func(func() bool)
	onFailure    func(func() bool)
	onSourceInfo func()
	onPromote    func(player.Track, time.Duration) bool
	autoMixCfg   func() player.TransitionSettings
	peekNext     func() *player.Track

	lastFrameSR int
	lastFrameCh int

	// Real-time 512-pt FFT spectrum state (Web Audio AnalyserNode parity:
	// fftSize=512, frequencyBinCount=256, smoothingTimeConstant=0.2).
	spectrumEnabled atomic.Bool
	specDB          [200]float32
	specSmooth      [256]float64
	specRing        [512]float64
	specWindow      [512]float64
	specBitRev      [512]int
	specStageCos    [9]float64
	specStageSin    [9]float64
	specPos         int
	specFeedN       int
	specBeat        float32
	specBassMA      float64
	specAt          time.Time
}

func newNativeBackend(status func(string)) *nativeBackend {
	b := &nativeBackend{
		output:         &audio.Output{},
		status:         status,
		volume:         1.0,
		vbeAmount:      50,
		tempo:          1.0,
		pitch:          1.0,
		normTargetLUFS: -14.0,
		loudnessCache:  map[fileRevision]analysis.Loudness{},
		profiles:       map[fileRevision]*player.AudioProfile{},
		sourceCache:    map[string]player.MediaInfo{},
	}
	for i := range b.specDB {
		b.specDB[i] = -160
	}
	for i := range b.specWindow {
		b.specWindow[i] = 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/511))
		x, j := i, 0
		for range 9 {
			j = (j << 1) | (x & 1)
			x >>= 1
		}
		b.specBitRev[i] = j
	}
	for stage := 1; stage <= 9; stage++ {
		length := 1 << stage
		angle := -2 * math.Pi / float64(length)
		b.specStageCos[stage-1], b.specStageSin[stage-1] = math.Cos(angle), math.Sin(angle)
	}
	return b
}

// GetBeatOutputLatencyMs returns unsmoothed estimated audio output latency in ms
// (ring buffer + 40ms device overhead), capped at 2000ms for beat/FFT alignment.
func (b *nativeBackend) GetBeatOutputLatencyMs() int {
	b.mu.Lock()
	sr := b.lastFrameSR
	ch := b.lastFrameCh
	playing := b.playing
	b.mu.Unlock()
	if !playing || sr <= 0 || ch <= 0 || b.output == nil || !b.output.IsReady() {
		return 0
	}
	frameBytes := ch * 4
	bufBytes := int(b.output.BufferedBytes())
	ms := 40
	if frameBytes > 0 {
		ms += bufBytes * 1000 / (frameBytes * sr)
	}
	if ms < 0 {
		return 0
	}
	if ms > 2000 {
		return 2000
	}
	return ms
}

// SetTempo updates playback speed [0.5, 2.0] independently of pitch.
func (b *nativeBackend) SetTempo(rate float64) {
	b.SetTempoPitch(rate, b.Pitch())
}

// SetPitch updates pitch ratio [0.5, 2.0] independently of tempo (e.g. 2^(st/12)).
func (b *nativeBackend) SetPitch(ratio float64) {
	b.SetTempoPitch(b.Tempo(), ratio)
}

// SetTempoPitch updates both tempo and pitch atomically.
func (b *nativeBackend) SetTempoPitch(tempo, pitch float64) {
	if math.IsNaN(tempo) || math.IsInf(tempo, 0) {
		tempo = 1.0
	}
	if math.IsNaN(pitch) || math.IsInf(pitch, 0) {
		pitch = 1.0
	}
	if tempo < 0.5 {
		tempo = 0.5
	} else if tempo > 2.0 {
		tempo = 2.0
	}
	if pitch < 0.5 {
		pitch = 0.5
	} else if pitch > 2.0 {
		pitch = 2.0
	}
	b.mu.Lock()
	b.tempo = tempo
	b.pitch = pitch
	b.mu.Unlock()
	b.dspMu.Lock()
	if b.tp != nil {
		b.tp.SetParams(tempo, pitch)
	}
	b.dspMu.Unlock()
}

func (b *nativeBackend) Tempo() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.tempo <= 0 {
		return 1.0
	}
	return b.tempo
}

func (b *nativeBackend) Pitch() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pitch <= 0 {
		return 1.0
	}
	return b.pitch
}

// SpectrumSnapshot returns the latest 200 FFT frequency bins in dB (matching
// AnalyserNode.getFloatFrequencyData), a normalized bass beat pulse in [0, 1],
// and whether live PCM has been pushed recently.
func (b *nativeBackend) SpectrumSnapshot() (bins [200]float32, beat float32, active bool) {
	b.specMu.RLock()
	defer b.specMu.RUnlock()
	if b.specAt.IsZero() || time.Since(b.specAt) > 350*time.Millisecond {
		for i := range bins {
			bins[i] = -160
		}
		return bins, 0, false
	}
	return b.specDB, b.specBeat, true
}

func (b *nativeBackend) resetSpectrum() {
	b.specMu.Lock()
	for i := range b.specDB {
		b.specDB[i] = -160
	}
	for i := range b.specSmooth {
		b.specSmooth[i] = 0
	}
	for i := range b.specRing {
		b.specRing[i] = 0
	}
	b.specPos = 0
	b.specFeedN = 0
	b.specBeat = 0
	b.specBassMA = 0
	b.specAt = time.Time{}
	b.specMu.Unlock()
}

func (b *nativeBackend) feedSpectrum(pcm []float32, channels int) {
	if !b.spectrumEnabled.Load() || channels <= 0 || len(pcm) < channels {
		return
	}
	frames := len(pcm) / channels
	b.specMu.Lock()
	defer b.specMu.Unlock()
	// Slide a 512-sample FFT window every 256 samples so large chunks never lose half the signal.
	for i := range frames {
		base := i * channels
		var mono float64
		if channels == 2 {
			mono = (float64(pcm[base]) + float64(pcm[base+1])) * .5
		} else {
			for c := range channels {
				mono += float64(pcm[base+c])
			}
			mono /= float64(channels)
		}
		b.specRing[b.specPos] = mono
		b.specPos = (b.specPos + 1) & 511
		b.specFeedN++
		if b.specFeedN >= 256 {
			b.specFeedN = 0
			b.computeFFTLocked()
		}
	}
	b.specAt = time.Now()
}

func (b *nativeBackend) computeFFTLocked() {
	const n = 512
	var re, im [n]float64
	for i, j := range b.specBitRev {
		re[j] = b.specRing[(b.specPos+i)&511] * b.specWindow[i]
	}
	for stage, length := 0, 2; length <= n; stage, length = stage+1, length<<1 {
		wLenR, wLenI := b.specStageCos[stage], b.specStageSin[stage]
		half := length >> 1
		for i := 0; i < n; i += length {
			wR, wI := 1.0, 0.0
			for j := 0; j < half; j++ {
				uR, uI := re[i+j], im[i+j]
				vR := re[i+j+half]*wR - im[i+j+half]*wI
				vI := re[i+j+half]*wI + im[i+j+half]*wR
				re[i+j], im[i+j] = uR+vR, uI+vI
				re[i+j+half], im[i+j+half] = uR-vR, uI-vI
				wR, wI = wR*wLenR-wI*wLenI, wR*wLenI+wI*wLenR
			}
		}
	}
	const smooth = 0.2
	const invN = 1.0 / float64(n)
	var bassSum float64
	for k := 0; k < 256; k++ {
		mag := math.Hypot(re[k], im[k]) * invN
		sm := b.specSmooth[k]*smooth + mag*(1-smooth)
		b.specSmooth[k] = sm
		if k < 200 {
			if sm > 1e-8 {
				b.specDB[k] = float32(20 * math.Log10(sm))
			} else {
				b.specDB[k] = -160
			}
		}
		if k >= 1 && k <= 6 {
			bassSum += sm
		}
	}
	bass := bassSum / 6.0
	if b.specBassMA == 0 {
		b.specBassMA = bass
	} else {
		b.specBassMA = b.specBassMA*0.92 + bass*0.08
	}
	// Adaptive beat pulse without absolute saturation on loud bass tracks.
	pulse := 0.0
	if b.specBassMA > 1e-5 {
		ratio := bass / (b.specBassMA * 1.12)
		if ratio > 1.0 {
			pulse = math.Min(1.0, (ratio-1.0)*2.4)
		}
	}
	b.specBeat = float32(pulse)
}

func (b *nativeBackend) Configure(resources string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ffmpeg = player.FindBinary(resources, "ffmpeg")
	b.ffprobe = player.FindBinary(resources, "ffprobe")
}

func (b *nativeBackend) ConfigureDSP(config string) {
	b.mu.Lock()
	b.config = config
	b.mu.Unlock()
	b.dspMu.Lock()
	if b.chain != nil && config != "" {
		_ = b.chain.SetConfigJSON(config)
	}
	hp := b.chain != nil && b.chain.HearingProtectionActive()
	b.dspMu.Unlock()
	b.applyEffectiveVolume(hp)
}

func (b *nativeBackend) ConfigureNormalization(enabled bool, targetLUFS float64) {
	if targetLUFS == 0 {
		targetLUFS = -14
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if enabled == b.normEnabled && targetLUFS == b.normTargetLUFS {
		return
	}
	b.normEnabled, b.normTargetLUFS = enabled, targetLUFS
	if s := b.session; s != nil && b.playing {
		b.normalizeLocked(s)
	}
}

func (b *nativeBackend) SetOutputOptions(exclusive bool, deviceName string) {
	b.mu.Lock()
	b.exclusive = exclusive
	b.deviceName = deviceName
	b.mu.Unlock()
}

func (b *nativeBackend) SetResolver(fn func(context.Context, player.Track) (string, string, error)) {
	b.mu.Lock()
	b.resolver = fn
	b.mu.Unlock()
}

func (b *nativeBackend) SetPlaybackCallbacks(onPos func(time.Duration), onEnded func(isCurrent func() bool)) {
	b.mu.Lock()
	b.onPosition = onPos
	b.onEnded = onEnded
	b.mu.Unlock()
}

func (b *nativeBackend) SetPromoteCallback(fn func(player.Track, time.Duration) bool) {
	b.mu.Lock()
	b.onPromote = fn
	b.mu.Unlock()
}

func (b *nativeBackend) SetAutoMix(cfg func() player.TransitionSettings, peekNext func() *player.Track) {
	b.mu.Lock()
	b.autoMixCfg = cfg
	b.peekNext = peekNext
	b.mu.Unlock()
}

func (b *nativeBackend) Devices() ([]audio.Device, error) {
	if b.output == nil {
		return nil, errAudioUnavailable
	}
	return b.output.Devices()
}

// Enumerate a system-assigned device only on demand, not on every song.
func (b *nativeBackend) outputInfo() (rate, channels int, exclusive bool, device string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.output == nil || !b.output.IsReady() {
		return 0, 0, false, ""
	}
	device = b.activeDevice
	if device == "" {
		devices, idx, err := b.output.DefaultDevices()
		if err == nil && idx >= 0 {
			for _, d := range devices {
				if d.Index == idx {
					device = d.Name
					break
				}
			}
		}
	}
	return int(b.output.SampleRate()), int(b.output.Channels()), b.output.ShareMode() == 1, device
}

// sourceInfo returns the most recent non-blocking source probe for a track.
// A zero MediaInfo means no probe has completed (or probing was unavailable).
func (b *nativeBackend) sourceInfo(trackID string) player.MediaInfo {
	if trackID == "" {
		return player.MediaInfo{}
	}
	b.mu.Lock()
	if s := b.session; s != nil && b.playing && b.current.ID == trackID && !s.probeStarted && b.qualityEnabled.Load() {
		b.probeLocked(s, b.current)
	}
	info := b.sourceCache[trackID]
	b.mu.Unlock()
	return info
}

// ConfigureVBE configures the pure-Go VBE engine. The legacy DLL VBE remains
// bypassed because the native parameter contract is not compatible.
func (b *nativeBackend) ConfigureVBE(enabled bool, amount int) {
	b.mu.Lock()
	b.vbeEnabled = enabled
	b.vbeAmount = amount
	b.mu.Unlock()
	b.applyVBELocked()
}

func (b *nativeBackend) applyVBEWithMuHeld() {
	enabled := b.vbeEnabled
	amt := float64(b.vbeAmount) / 100.0
	if amt < 0 {
		amt = 0
	} else if amt > 1 {
		amt = 1
	}
	b.dspMu.Lock()
	if b.vbe != nil {
		b.vbe.SetConfig(enabled, amt)
	}
	b.dspMu.Unlock()
	if b.output != nil && b.output.IsReady() {
		// Ensure legacy prebuilt DLL VBE stays bypassed.
		b.output.SetVBEEnabled(false)
	}
}

func (b *nativeBackend) applyVBELocked() {
	b.mu.Lock()
	b.applyVBEWithMuHeld()
	b.mu.Unlock()
}

func (b *nativeBackend) applyEffectiveVolumeWithMuHeld(hpActive bool) {
	v := b.volume
	if hpActive && v > float32(audio.HearingProtectionCeiling) {
		v = float32(audio.HearingProtectionCeiling)
	}
	if b.output != nil {
		b.output.SetVolume(v)
	}
}

func (b *nativeBackend) applyEffectiveVolume(hpActive bool) {
	b.mu.Lock()
	b.applyEffectiveVolumeWithMuHeld(hpActive)
	b.mu.Unlock()
}

func (b *nativeBackend) report(msg string) {
	if b.status != nil {
		b.status(msg)
	}
}

func (b *nativeBackend) resolveDeviceIndexFor(deviceName string) int {
	if deviceName == "" || b.output == nil {
		return -1
	}
	if devs, derr := b.output.Devices(); derr == nil {
		for _, d := range devs {
			if d.Name == deviceName {
				return d.Index
			}
		}
	}
	return -1
}

func (b *nativeBackend) ensureDeviceOpen(shareMode, devIdx int) error {
	if b.output.MatchesConfig(shareMode, devIdx, 48000, 2) {
		return nil
	}
	_ = b.output.Stop()
	_ = b.output.Close()
	err := b.output.Init(context.Background(), shareMode, devIdx, 48000, 2)
	if err != nil && shareMode == 1 {
		// Fall back from exclusive mode to shared mode (matching wasapi.js:341-376).
		b.report("独占模式初始化失败，已自动回退到共享模式")
		err = b.output.Init(context.Background(), 0, devIdx, 48000, 2)
	}
	if err != nil {
		return fmt.Errorf("%w: %v", errAudioUnavailable, err)
	}
	b.applyVBEWithMuHeld()
	return nil
}

func (b *nativeBackend) Play(playCtx context.Context, track player.Track, position time.Duration) error {
	b.opMu.Lock()
	defer b.opMu.Unlock()
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return errAudioUnavailable
	}
	if b.ffmpeg == "" && !mobilePlatform() {
		b.ffmpeg = player.FindBinary("", "ffmpeg")
	}
	ffmpeg, resolver, exclusive, device := b.ffmpeg, b.resolver, b.exclusive, b.deviceName
	b.mu.Unlock()
	if ffmpeg == "" && !mobilePlatform() {
		_ = b.stopSession(true)
		return fmt.Errorf("%w: ffmpeg not found", player.ErrDecoderUnavailable)
	}
	input, headers, err := resolveInput(playCtx, track, resolver)
	if err != nil {
		_ = b.stopSession(true)
		return err
	}
	devIdx := b.resolveDeviceIndexFor(device)
	if devIdx < 0 {
		device = ""
	}
	// Cancel and join outside b.mu. Neither a stale decoder nor a late worker
	// can subsequently touch the new DSP state, device or queue.
	if err = b.stopSession(false); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	mode := 0
	if exclusive {
		mode = 1
	}
	if err = b.ensureDeviceOpen(mode, devIdx); err != nil {
		b.releaseLocked()
		return err
	}
	b.output.ClearBuffer()
	sr, ch := int(b.output.SampleRate()), int(b.output.Channels())
	if sr <= 0 || ch <= 0 {
		b.releaseLocked()
		return fmt.Errorf("%w: invalid output format %dHz/%dch", errAudioUnavailable, sr, ch)
	}
	ctx, cancel := context.WithCancel(playCtx)
	s := &playSession{ctx: ctx, cancel: cancel, done: make(chan struct{}), serial: b.serial, generation: b.output.Generation(), rate: sr, ch: ch, ffmpeg: ffmpeg, ffprobe: b.ffprobe, resolver: resolver}
	deck, err := s.startDecoder(ctx, input, headers, position, false)
	if err != nil {
		cancel()
		b.releaseLocked()
		return err
	}
	b.dspMu.Lock()
	if b.chain == nil || sr != b.lastFrameSR || ch != b.lastFrameCh {
		b.chain = audio.NewChain(sr, ch)
	} else {
		b.chain.Reset()
	}
	if b.vbe == nil || sr != b.lastFrameSR {
		b.vbe = audio.NewVBE(sr)
	} else {
		b.vbe.Reset()
	}
	if b.tp == nil || sr != b.lastFrameSR {
		b.tp = audio.NewTempoPitchDSP(sr)
	} else {
		b.tp.Reset()
	}
	b.tp.SetParams(b.tempo, b.pitch)
	if b.config != "" {
		_ = b.chain.SetConfigJSON(b.config)
	}
	hp := b.chain.HearingProtectionActive()
	b.dspMu.Unlock()
	b.applyEffectiveVolumeWithMuHeld(hp)
	b.applyVBEWithMuHeld()
	if err = b.output.Start(); err != nil {
		cancel()
		s.jobs.Wait()
		b.releaseLocked()
		return fmt.Errorf("%w: %v", errAudioUnavailable, err)
	}
	b.session, b.playing, b.activeDevice = s, true, device
	b.lastFrameSR, b.lastFrameCh = sr, ch
	b.resetSpectrum()
	b.trackLocked(s, track, deck)
	go b.runPlayback(s, track, deck)
	return nil
}

// Caller holds opMu, never mu. A decoder may be finishing a callback while
// Stop takes ownership of cleanup; it must be free to acquire mu until joined.
func (b *nativeBackend) stopSession(release bool) error {
	b.mu.Lock()
	b.serial++
	s := b.session
	b.playing = false
	if s != nil {
		s.cancel()
	}
	b.mu.Unlock()
	if s != nil {
		<-s.done
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.resetSpectrum()
	if release {
		return b.releaseLocked()
	}
	return b.output.Stop()
}

func (b *nativeBackend) releaseLocked() error {
	b.dspMu.Lock()
	b.chain, b.vbe, b.tp = nil, nil, nil
	b.dspMu.Unlock()
	b.lastFrameSR, b.lastFrameCh, b.activeDevice = 0, 0, ""
	return errors.Join(b.output.Stop(), b.output.Close())
}

func (b *nativeBackend) Pause() error {
	b.opMu.Lock()
	defer b.opMu.Unlock()
	return b.stopSession(true)
}

func (b *nativeBackend) Stop() error {
	b.opMu.Lock()
	defer b.opMu.Unlock()
	return b.stopSession(true)
}

func (b *nativeBackend) Seek(pos time.Duration) error {
	b.mu.Lock()
	track, playing := b.current, b.playing
	if !playing {
		b.serial++
	}
	b.mu.Unlock()
	if !playing || track.Path == "" {
		return nil
	}
	return b.Play(context.Background(), track, pos)
}

func (b *nativeBackend) SetVolume(v float32) error {
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	b.mu.Lock()
	b.volume = v
	b.mu.Unlock()
	b.dspMu.Lock()
	hp := b.chain != nil && b.chain.HearingProtectionActive()
	b.dspMu.Unlock()
	b.applyEffectiveVolume(hp)
	return nil
}

func (b *nativeBackend) Close() error {
	b.opMu.Lock()
	defer b.opMu.Unlock()
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	err := b.stopSession(true)
	b.mu.Lock()
	b.loudnessCache, b.profiles, b.sourceCache = nil, nil, nil
	b.mu.Unlock()
	return err
}
