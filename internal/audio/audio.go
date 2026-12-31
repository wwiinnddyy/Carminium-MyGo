// Package audio binds Carminium's Zig audio output and DSP library through MyGo FFI.
//go:build !android && !ios

package audio

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ffi"

	audioffi "carminium-mygo/internal/audio/ffi"
)

// Device is a playback device reported by the native backend.
type Device struct {
	Name  string `json:"name"`
	Index int    `json:"index"`
}

type nativeFns struct {
	Init             func(int32, int32, uint32, uint16) int32 `ffi:"ca_init"`
	Start            func() int32                             `ffi:"ca_start"`
	Stop             func() int32                             `ffi:"ca_stop"`
	Close            func()                                   `ffi:"ca_close"`
	PushPCM          func([]byte, uint32) int32               `ffi:"ca_push_pcm"`
	SetVolume        func(float32)                            `ffi:"ca_set_volume"`
	GetConsumed      func() uint64                            `ffi:"ca_get_consumed_frames"`
	GetBuffered      func() uint32                            `ffi:"ca_get_buffered_bytes"`
	ClearBuffer      func()                                   `ffi:"ca_clear_buffer"`
	GetSampleRate    func() uint32                            `ffi:"ca_get_sample_rate"`
	GetChannels      func() uint16                            `ffi:"ca_get_channels"`
	GetBits          func() uint16                            `ffi:"ca_get_bits_per_sample"`
	GetShareMode     func() int32                             `ffi:"ca_get_share_mode"`
	IsPlaying        func() int32                             `ffi:"ca_is_playing"`
	EnumerateDevices func() unsafe.Pointer                    `ffi:"ca_enumerate_devices"`
	FreeString       func(unsafe.Pointer)                     `ffi:"ca_free_string"`
	VBEEnabled       func(int32)                              `ffi:"ca_vbe_set_enabled"`
	VBEParam         func(int32, float32)                     `ffi:"ca_vbe_set_param"`
	VBEReset         func()                                   `ffi:"ca_vbe_reset"`
	VBEIsEnabled     func() int32                             `ffi:"ca_vbe_is_enabled"`
	VBELatency       func() float32                           `ffi:"ca_vbe_latency_samples"`
	DSPCreate        func(uint32, uint16, string) uintptr     `ffi:"ca_dsp_create,optional"`
	DSPConfig        func(uintptr, string) int32              `ffi:"ca_dsp_set_config,optional"`
	DSPProcess       func(uintptr, []byte, uint32) int32      `ffi:"ca_dsp_process,optional"`
	DSPReset         func(uintptr)                            `ffi:"ca_dsp_reset,optional"`
	DSPClose         func(uintptr)                            `ffi:"ca_dsp_close,optional"`
}

var (
	libFns    nativeFns
	devicesMu sync.Mutex
	pcmTimers sync.Pool
)

func bind() error { return bindLibrary(audioffi.Library, &libFns) }

func bindLibrary(lib *ffi.Library, fns *nativeFns) error {
	if err := lib.Bind(fns); err != nil {
		return fmt.Errorf("carminium_audio: %w", err)
	}
	return nil
}

// Output is the native ring-buffer playback output.
type Output struct {
	mu          sync.Mutex
	initialized bool
	closed      bool
	playing     bool
	generation  atomic.Uint64
	sampleRate  uint32
	channels    uint16
	bits        uint16
	shareMode   int
	deviceIndex int
	volume      float32
}

// Init opens the selected native playback device. A device index below zero
// lets the native backend choose its default device.
func (o *Output) Init(ctx context.Context, shareMode, deviceIndex, sampleRate, channels int) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if err := bind(); err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.initialized && !o.closed {
		return ErrAlreadyInitialized
	}
	code := libFns.Init(int32(shareMode), int32(deviceIndex), uint32(sampleRate), uint16(channels))
	if code != 0 {
		return nativeCode("ca_init", code)
	}
	o.initialized, o.closed, o.playing = true, false, false
	o.sampleRate, o.channels, o.bits = libFns.GetSampleRate(), libFns.GetChannels(), libFns.GetBits()
	o.shareMode = int(libFns.GetShareMode())
	o.deviceIndex = deviceIndex
	o.generation.Add(1)
	if o.volume > 0 || o.volume == 0 {
		libFns.SetVolume(o.volume)
	}
	return nil
}

// IsReady reports whether the output device is initialized and not closed.
func (o *Output) IsReady() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.initialized && !o.closed
}

// MatchesConfig reports whether an already-initialized output matches the desired parameters.
func (o *Output) MatchesConfig(shareMode, deviceIndex, sampleRate, channels int) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return false
	}
	return o.shareMode == shareMode &&
		o.deviceIndex == deviceIndex &&
		(sampleRate <= 0 || int(o.sampleRate) == sampleRate) &&
		(channels <= 0 || int(o.channels) == channels)
}

func contextErr(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

func (o *Output) Start() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.readyLocked(); err != nil {
		return err
	}
	if o.playing {
		return nil
	}
	if c := libFns.Start(); c != 0 {
		return nativeCode("ca_start", c)
	}
	o.playing = true
	return nil
}

func (o *Output) Stop() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return nil
	}
	o.generation.Add(1)
	if !o.playing {
		return nil
	}
	if c := libFns.Stop(); c != 0 {
		return nativeCode("ca_stop", c)
	}
	o.playing = false
	return nil
}

// PushPCM writes an interleaved float32 buffer without copying its backing
// storage on little-endian hosts. A full native ring is retried until context
// cancellation or a new generation (Stop/Close) invalidates this producer.
func (o *Output) PushPCM(ctx context.Context, generation uint64, pcm []float32) error {
	if len(pcm) == 0 {
		return nil
	}
	if len(pcm) > int(^uint32(0)/4) {
		return ErrPCMTooLarge
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	var raw []byte
	if isLittleEndian() {
		raw = unsafe.Slice((*byte)(unsafe.Pointer(&pcm[0])), len(pcm)*4)
	} else {
		raw = make([]byte, len(pcm)*4)
		for i, s := range pcm {
			binary.LittleEndian.PutUint32(raw[i*4:i*4+4], math.Float32bits(s))
		}
	}
	for {
		if err := contextErr(ctx); err != nil {
			return err
		}
		o.mu.Lock()
		// Close and Stop take the same lock, so a native call cannot race
		// teardown while the producer is handing its backing array to ffi.
		if !o.initialized || o.closed {
			o.mu.Unlock()
			return ErrNotInitialized
		}
		if generation != 0 && o.generation.Load() != generation {
			o.mu.Unlock()
			return ErrGenerationInvalidated
		}
		code := libFns.PushPCM(raw, uint32(len(raw)))
		o.mu.Unlock()
		if code == 0 {
			return nil
		}
		if code != -2 {
			return nativeCode("ca_push_pcm", code)
		}
		// Each producer borrows its own timer only while the native ring is
		// full. Never share a live timer between a canceled stream and a seek.
		timer, _ := pcmTimers.Get().(*time.Timer)
		if timer == nil {
			timer = time.NewTimer(5 * time.Millisecond)
		} else {
			timer.Reset(5 * time.Millisecond)
		}
		select {
		case <-ctx.Done():
			timer.Stop()
			pcmTimers.Put(timer)
			return ctx.Err()
		case <-timer.C:
			pcmTimers.Put(timer)
		}
	}
}

func isLittleEndian() bool { var x uint16 = 1; return *(*byte)(unsafe.Pointer(&x)) == 1 }

func (o *Output) SetVolume(v float32) {
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	o.mu.Lock()
	o.volume = v
	if o.initialized && !o.closed {
		libFns.SetVolume(v)
	}
	o.mu.Unlock()
}

func (o *Output) BufferedBytes() uint32 {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return 0
	}
	return libFns.GetBuffered()
}

func (o *Output) ConsumedFrames() uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return 0
	}
	return libFns.GetConsumed()
}

func (o *Output) SampleRate() uint32    { o.mu.Lock(); defer o.mu.Unlock(); return o.sampleRate }
func (o *Output) Channels() uint16      { o.mu.Lock(); defer o.mu.Unlock(); return o.channels }
func (o *Output) BitsPerSample() uint16 { o.mu.Lock(); defer o.mu.Unlock(); return o.bits }
func (o *Output) ShareMode() int        { o.mu.Lock(); defer o.mu.Unlock(); return o.shareMode }
func (o *Output) Generation() uint64    { return o.generation.Load() }

// ClearBuffer resets the native ring buffer and consumed frame counter.
// Callers must stop the output device first so the audio callback cannot race
// the non-atomic reset inside older builds of carminium_audio.dll.
func (o *Output) ClearBuffer() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return
	}
	libFns.ClearBuffer()
}

func (o *Output) SetVBEEnabled(on bool) {
	if bind() != nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return
	}
	if on {
		libFns.VBEEnabled(1)
	} else {
		libFns.VBEEnabled(0)
	}
}

func (o *Output) SetVBEParam(id int, value float32) {
	if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
		return
	}
	if bind() != nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return
	}
	libFns.VBEParam(int32(id), value)
}

func (o *Output) ResetVBE() {
	if bind() != nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return
	}
	libFns.VBEReset()
}

func (o *Output) VBEEnabled() bool {
	if bind() != nil {
		return false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.initialized && !o.closed && libFns.VBEIsEnabled() != 0
}

func (o *Output) VBELatencySamples() float32 {
	if bind() != nil {
		return 0
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return 0
	}
	return libFns.VBELatency()
}

// Devices returns playback devices reported by the native backend.
func (o *Output) Devices() ([]Device, error) {
	devs, _, err := o.DefaultDevices()
	return devs, err
}

// DefaultDevices returns playback devices and the backend's default device index.
func (o *Output) DefaultDevices() ([]Device, int, error) {
	if err := bind(); err != nil {
		return nil, 0, err
	}
	devicesMu.Lock()
	defer devicesMu.Unlock()
	p := libFns.EnumerateDevices()
	if p == nil {
		return nil, 0, nativeCode("ca_enumerate_devices", -1)
	}
	// Do NOT call ca_free_string here: the shipped carminium_audio.dll retains
	// the returned pointer in g_devices_json and frees it on the next call to
	// ca_enumerate_devices (matching Electron wasapi.js). Calling ca_free_string
	// causes a double-free heap corruption on the second enumeration.
	raw := ffiGoString(p)
	var result struct {
		Devices      []Device `json:"devices"`
		DefaultIndex int      `json:"default_index"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, 0, fmt.Errorf("carminium_audio devices: %w", err)
	}
	return result.Devices, result.DefaultIndex, nil
}

func (o *Output) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.initialized || o.closed {
		return nil
	}
	o.generation.Add(1)
	libFns.Close()
	o.playing = false
	o.closed = true
	o.initialized = false
	return nil
}

func (o *Output) readyLocked() error {
	if !o.initialized || o.closed {
		return ErrNotInitialized
	}
	return nil
}

// DSP is an independent per-stream native processing state. It deliberately
// does not share state between current and next tracks.
type DSP struct {
	mu       sync.Mutex
	handle   uintptr
	channels uint16
	closed   bool
}

func NewDSP(sampleRate uint32, channels uint16, layout string) (*DSP, error) {
	if err := bind(); err != nil {
		return nil, err
	}
	if libFns.DSPCreate == nil || libFns.DSPConfig == nil || libFns.DSPProcess == nil || libFns.DSPReset == nil || libFns.DSPClose == nil {
		return nil, ErrDSPUnavailable
	}
	if channels == 0 {
		channels = 2
	}
	h := libFns.DSPCreate(sampleRate, channels, layout)
	if h == 0 {
		return nil, ErrDSPUnavailable
	}
	return &DSP{handle: h, channels: channels}, nil
}

func (d *DSP) SetConfig(configJSON string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d == nil || d.closed {
		return ErrDSPClosed
	}
	if c := libFns.DSPConfig(d.handle, configJSON); c != 0 {
		return nativeCode("ca_dsp_set_config", c)
	}
	return nil
}

func (d *DSP) Process(pcm []byte, frames uint32) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d == nil || d.closed {
		return ErrDSPClosed
	}
	if frames == 0 {
		return nil
	}
	need := int(frames) * int(d.channels) * 4
	if need <= 0 || len(pcm) < need {
		return fmt.Errorf("audio dsp: short buffer (%d < %d)", len(pcm), need)
	}
	// Guarantee 4-byte alignment across FFI boundary.
	target := pcm[:need]
	aligned := uintptr(unsafe.Pointer(&target[0]))%4 == 0
	var staging []byte
	if !aligned {
		staging = make([]byte, need)
		copy(staging, target)
		target = staging
	}
	if c := libFns.DSPProcess(d.handle, target, frames); c != 0 {
		return nativeCode("ca_dsp_process", c)
	}
	if !aligned {
		copy(pcm[:need], staging)
	}
	return nil
}

func (d *DSP) Reset() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d == nil || d.closed {
		return ErrDSPClosed
	}
	libFns.DSPReset(d.handle)
	return nil
}

func (d *DSP) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d == nil || d.closed {
		return nil
	}
	libFns.DSPClose(d.handle)
	d.closed = true
	d.handle = 0
	return nil
}

// ffiGoString is kept here to make ownership of the native pointer explicit.
func ffiGoString(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}
