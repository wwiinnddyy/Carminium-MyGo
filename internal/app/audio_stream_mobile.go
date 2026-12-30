//go:build android || ios

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/aiff"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/mp4"
	_ "github.com/egoist/mygo/audio/vorbis"

	"carminium-mygo/internal/player"
)

// startMobileDecoder reuses MyGo's format decoders and feeds the same bounded
// pcmDeck used by desktop playback. Mobile libraries are copied into the app's
// sandbox by MyGo's document picker, so paths are local and seekable.
func (s *playSession) startMobileDecoder(parent context.Context, input string, entry time.Duration, next bool) (*pcmDeck, error) {
	if strings.Contains(input, "://") {
		return nil, fmt.Errorf("%w: mobile playback currently requires an imported local file", player.ErrDecoderUnavailable)
	}
	f, err := os.Open(input)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", player.ErrDecoderUnavailable, err)
	}
	d, format, err := mygoaudio.NewDecoder(f)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%w: %v", player.ErrDecoderFormat, err)
	}
	if entry > 0 {
		frame := int64(entry.Seconds() * float64(d.SampleRate()))
		if err := d.SetPosition(frame); err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("%w: seek %s: %v", player.ErrDecoderFormat, format, err)
		}
	}
	ctx, cancel := context.WithCancel(parent)
	count := 4
	if next {
		count = min(96, max(8, s.rate/audioBlock))
	}
	dk := &pcmDeck{
		cancel: cancel,
		input:  input,
		entry:  entry,
		ready:  make(chan []float32, count),
		free:   make(chan []float32, count),
	}
	size := s.ch * audioBlock
	pool := make([]float32, size*count)
	for i := range count {
		dk.free <- pool[i*size : (i+1)*size : (i+1)*size]
	}
	s.jobs.Go(func() { dk.pumpMobile(ctx, d, f, s.ch) })
	return dk, nil
}

// mobilePCMResampler converts a track's native sample rate/channel count to
// the 48 kHz stereo stream consumed by the playback backend.
type mobilePCMResampler struct {
	srcRate, dstRate         int
	srcChannels, dstChannels int
	phase                    float64
	pending                  []float32
}

func (r *mobilePCMResampler) push(src []float32) []float32 {
	if len(src) == 0 {
		return nil
	}
	r.pending = append(r.pending, src...)
	frames := len(r.pending) / r.srcChannels
	step := float64(r.srcRate) / float64(r.dstRate)
	var out []float32
	for r.phase+1 < float64(frames) {
		i := int(r.phase)
		frac := float32(r.phase - float64(i))
		for c := 0; c < r.dstChannels; c++ {
			var a, b float32
			if r.srcChannels == 1 {
				a = r.pending[i]
				b = r.pending[i+1]
			} else {
				left := min(c, r.srcChannels-1)
				a = r.pending[i*r.srcChannels+left]
				b = r.pending[(i+1)*r.srcChannels+left]
			}
			out = append(out, a+(b-a)*frac)
		}
		r.phase += step
	}
	drop := int(r.phase)
	if drop > 0 {
		if drop >= frames {
			drop = frames - 1
		}
		copy(r.pending, r.pending[drop*r.srcChannels:])
		r.pending = r.pending[:(frames-drop)*r.srcChannels]
		r.phase -= float64(drop)
	}
	return out
}

func (r *mobilePCMResampler) finish() []float32 {
	if len(r.pending) == 0 {
		return nil
	}
	last := r.pending[len(r.pending)-r.srcChannels:]
	return r.push(append(append([]float32(nil), last...), last...))
}

func enqueueMobilePCM(ctx context.Context, d *pcmDeck, samples []float32, channels int) error {
	for len(samples) > 0 {
		var dst []float32
		select {
		case <-ctx.Done():
			return ctx.Err()
		case dst = <-d.free:
		}
		n := min(len(dst), len(samples))
		n -= n % max(1, channels)
		if n <= 0 {
			return errors.New("mobile decoder produced an invalid PCM block")
		}
		copy(dst[:n], samples[:n])
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d.ready <- dst[:n]:
		}
		samples = samples[n:]
	}
	return nil
}

func (d *pcmDeck) pumpMobile(ctx context.Context, decoder mygoaudio.Decoder, file io.Closer, channels int) {
	defer close(d.ready)
	defer d.cancel()
	defer file.Close()
	defer func() {
		if c, ok := decoder.(io.Closer); ok {
			_ = c.Close()
		}
	}()

	srcChannels := max(1, decoder.Channels())
	resampler := &mobilePCMResampler{
		srcRate: decoder.SampleRate(), dstRate: max(1, 48000),
		srcChannels: srcChannels, dstChannels: max(1, channels),
	}
	raw := make([]float32, audioBlock*srcChannels)
	for {
		n, err := decoder.Read(raw)
		if n > 0 {
			n -= n % srcChannels
			if n > 0 {
				if e := enqueueMobilePCM(ctx, d, resampler.push(raw[:n]), channels); e != nil {
					return
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				_ = enqueueMobilePCM(ctx, d, resampler.finish(), channels)
				return
			}
			d.err = err
			d.cancel()
			return
		}
		if n == 0 {
			d.err = errors.New("mobile decoder returned no samples")
			d.cancel()
			return
		}
	}
}
