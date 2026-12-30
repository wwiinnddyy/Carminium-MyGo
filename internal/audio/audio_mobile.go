//go:build android || ios

package audio

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"
)

// Output adapts MyGo's mobile AudioTrack/AVAudioEngine output to the
// Carminium streaming backend. The decoder is a bounded PCM queue, so the
// decode goroutine keeps the same back-pressure contract as the desktop ring
// buffer without requiring a desktop-only FFI library.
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
	decoder     *mobilePCMDecoder
	player      *mygoaudio.Player
}

type mobilePCMDecoder struct {
	mu       sync.Mutex
	cond     *sync.Cond
	queue    []float32
	readPos  int
	capacity int
	closed   bool
	rate     int
	channels int
	consumed uint64
}

func newMobilePCMDecoder(rate, channels, capacityFrames int) *mobilePCMDecoder {
	d := &mobilePCMDecoder{
		capacity: max(rate*channels, capacityFrames*channels),
		rate:     rate,
		channels: channels,
	}
	d.cond = sync.NewCond(&d.mu)
	return d
}

func (d *mobilePCMDecoder) SampleRate() int         { return d.rate }
func (d *mobilePCMDecoder) Channels() int           { return d.channels }
func (d *mobilePCMDecoder) Len() int64              { return -1 }
func (d *mobilePCMDecoder) SetPosition(int64) error { return nil }

func (d *mobilePCMDecoder) Read(dst []float32) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for d.readPos == len(d.queue) && !d.closed {
		d.cond.Wait()
	}
	if d.readPos == len(d.queue) {
		return 0, io.EOF
	}
	n := copy(dst, d.queue[d.readPos:])
	d.readPos += n
	if d.readPos == len(d.queue) {
		d.queue = nil
		d.readPos = 0
	} else if d.readPos >= 64*1024 {
		copy(d.queue, d.queue[d.readPos:])
		d.queue = d.queue[:len(d.queue)-d.readPos]
		d.readPos = 0
	}
	d.consumed += uint64(n / max(1, d.channels))
	d.cond.Broadcast()
	return n, nil
}

func (d *mobilePCMDecoder) push(ctx context.Context, pcm []float32) error {
	for len(pcm) != 0 {
		d.mu.Lock()
		if d.closed {
			d.mu.Unlock()
			return ErrNotInitialized
		}
		used := len(d.queue) - d.readPos
		if d.capacity-used >= len(pcm) {
			d.queue = append(d.queue, pcm...)
			d.cond.Broadcast()
			d.mu.Unlock()
			return nil
		}
		d.mu.Unlock()
		timer := time.NewTimer(5 * time.Millisecond)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

func (d *mobilePCMDecoder) close() {
	d.mu.Lock()
	d.closed = true
	d.queue = nil
	d.readPos = 0
	d.cond.Broadcast()
	d.mu.Unlock()
}

func (d *mobilePCMDecoder) clear() {
	d.mu.Lock()
	d.queue = nil
	d.readPos = 0
	d.cond.Broadcast()
	d.mu.Unlock()
}

func (d *mobilePCMDecoder) bufferedBytes() uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return uint32((len(d.queue) - d.readPos) * 4)
}

func (d *mobilePCMDecoder) consumedFrames() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.consumed
}

func (o *Output) Init(ctx context.Context, shareMode, deviceIndex, sampleRate, channels int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if sampleRate <= 0 || channels <= 0 {
		return errors.New("audio: invalid mobile output format")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.initialized && !o.closed {
		return ErrAlreadyInitialized
	}
	d := newMobilePCMDecoder(sampleRate, channels, sampleRate)
	p := mygoaudio.NewPlayer(d).SetPrimary(true).SetVolume(float64(o.volume))
	o.decoder, o.player = d, p
	o.initialized, o.closed, o.playing = true, false, false
	o.sampleRate, o.channels, o.bits = uint32(sampleRate), uint16(channels), 32
	o.shareMode, o.deviceIndex = shareMode, deviceIndex
	o.generation.Add(1)
	return nil
}

func (o *Output) IsReady() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.initialized && !o.closed
}

func (o *Output) MatchesConfig(shareMode, deviceIndex, sampleRate, channels int) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.initialized && !o.closed && (sampleRate <= 0 || int(o.sampleRate) == sampleRate) && (channels <= 0 || int(o.channels) == channels)
}

func (o *Output) Start() error {
	o.mu.Lock()
	if !o.initialized || o.closed || o.player == nil {
		o.mu.Unlock()
		return ErrNotInitialized
	}
	if !o.playing {
		o.player.Play()
		o.playing = true
	}
	o.mu.Unlock()
	return nil
}

func (o *Output) Stop() error {
	o.mu.Lock()
	if !o.initialized || o.closed || o.player == nil {
		o.mu.Unlock()
		return nil
	}
	p := o.player
	o.playing = false
	o.generation.Add(1)
	o.mu.Unlock()
	p.Pause()
	return nil
}

func (o *Output) PushPCM(ctx context.Context, generation uint64, pcm []float32) error {
	if len(pcm) == 0 {
		return nil
	}
	if len(pcm) > int(^uint32(0)/4) {
		return ErrPCMTooLarge
	}
	o.mu.Lock()
	d := o.decoder
	ready := o.initialized && !o.closed
	current := o.generation.Load()
	o.mu.Unlock()
	if !ready || d == nil {
		return ErrNotInitialized
	}
	if generation != 0 && generation != current {
		return ErrGenerationInvalidated
	}
	return d.push(ctx, pcm)
}

func (o *Output) SetVolume(v float32) {
	v = max(0, min(v, 1))
	o.mu.Lock()
	o.volume = v
	p := o.player
	o.mu.Unlock()
	if p != nil {
		p.SetVolume(float64(v))
	}
}

func (o *Output) BufferedBytes() uint32 {
	o.mu.Lock()
	d := o.decoder
	o.mu.Unlock()
	if d == nil {
		return 0
	}
	return d.bufferedBytes()
}

func (o *Output) ConsumedFrames() uint64 {
	o.mu.Lock()
	d := o.decoder
	o.mu.Unlock()
	if d == nil {
		return 0
	}
	return d.consumedFrames()
}

func (o *Output) SampleRate() uint32    { o.mu.Lock(); defer o.mu.Unlock(); return o.sampleRate }
func (o *Output) Channels() uint16      { o.mu.Lock(); defer o.mu.Unlock(); return o.channels }
func (o *Output) BitsPerSample() uint16 { o.mu.Lock(); defer o.mu.Unlock(); return o.bits }
func (o *Output) ShareMode() int        { o.mu.Lock(); defer o.mu.Unlock(); return o.shareMode }
func (o *Output) Generation() uint64    { return o.generation.Load() }

func (o *Output) ClearBuffer() {
	o.mu.Lock()
	d := o.decoder
	o.mu.Unlock()
	if d != nil {
		d.clear()
	}
}

func (o *Output) SetVBEEnabled(bool)         {}
func (o *Output) SetVBEParam(int, float32)   {}
func (o *Output) ResetVBE()                  {}
func (o *Output) VBEEnabled() bool           { return false }
func (o *Output) VBELatencySamples() float32 { return 0 }

func (o *Output) Devices() ([]Device, error) {
	return []Device{{Name: "系统默认", Index: 0}}, nil
}

func (o *Output) DefaultDevices() ([]Device, int, error) {
	devs, err := o.Devices()
	return devs, 0, err
}

func (o *Output) Close() error {
	o.mu.Lock()
	if !o.initialized || o.closed {
		o.mu.Unlock()
		return nil
	}
	o.generation.Add(1)
	o.closed = true
	o.initialized = false
	o.playing = false
	d, p := o.decoder, o.player
	o.decoder, o.player = nil, nil
	o.mu.Unlock()
	if p != nil {
		p.Close()
	}
	if d != nil {
		d.close()
	}
	return nil
}

type DSP struct{}

func NewDSP(uint32, uint16, string) (*DSP, error) { return nil, ErrDSPUnavailable }
func (*DSP) SetConfig(string) error               { return ErrDSPUnavailable }
func (*DSP) Process([]byte, uint32) error         { return ErrDSPUnavailable }
func (*DSP) Reset() error                         { return ErrDSPUnavailable }
func (*DSP) Close() error                         { return nil }

func NativePath() (string, error) { return "", errors.ErrUnsupported }
