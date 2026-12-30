package app

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"carminium-mygo/internal/analysis"
	"carminium-mygo/internal/player"
)

const audioBlock = 1024

type playSession struct {
	ctx                context.Context
	cancel             context.CancelFunc
	jobs               sync.WaitGroup
	done               chan struct{}
	serial, generation uint64
	rate, ch           int
	ffmpeg, ffprobe    string
	resolver           func(context.Context, player.Track) (string, string, error)
	// Protected by nativeBackend.mu. No new work may be registered after
	// playing is cleared, so closing a session always joins its last child.
	probeStarted            bool
	headers                 string
	trackCtx                context.Context
	cancelTrack, cancelNorm context.CancelFunc
	input                   string
}

func resolveInput(ctx context.Context, t player.Track, resolve func(context.Context, player.Track) (string, string, error)) (string, string, error) {
	if resolve == nil {
		return t.Path, "", ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	input, headers, err := resolve(ctx, t)
	if err != nil {
		return "", "", err
	}
	if input == "" {
		input = t.Path
	}
	return input, headers, ctx.Err()
}

// One producer owns stdin/stdout and Wait. Consumers take complete PCM blocks
// from a bounded pool; the incoming deck is polled without ever waiting for
// I/O. Cancellation unblocks both a full queue and CommandContext's pipe read.
type pcmDeck struct {
	cancel         context.CancelFunc
	ready, free    chan []float32
	block          []float32
	cursor         int
	input, headers string
	entry          time.Duration
	err            error // published before ready closes
}

func (s *playSession) startDecoder(parent context.Context, input, headers string, entry time.Duration, next bool) (*pcmDeck, error) {
	if mobilePlatform() {
		return s.startMobileDecoder(parent, input, entry, next)
	}
	ctx, cancel := context.WithCancel(parent)
	cfg := player.DecoderConfig{FFmpeg: s.ffmpeg, Headers: headers, SampleRate: s.rate, Channels: s.ch, StartAt: entry}
	cmd, err := player.BuildFFmpegCommandContext(ctx, cfg, input)
	if err != nil {
		cancel()
		return nil, err
	}
	stderr := newStderrRing(2048)
	cmd.Stderr = stderr
	pipe, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		return nil, fmt.Errorf("%w: %v", player.ErrDecoderUnavailable, err)
	}
	count := 4
	if next {
		count = min(96, max(8, s.rate/audioBlock))
	}
	d := &pcmDeck{cancel: cancel, input: input, headers: headers, entry: entry, ready: make(chan []float32, count), free: make(chan []float32, count)}
	size := s.ch * audioBlock
	pool := make([]float32, size*count)
	for i := range count {
		d.free <- pool[i*size : (i+1)*size : (i+1)*size]
	}
	s.jobs.Go(func() { d.pump(ctx, cmd, pipe, stderr, s.ch) })
	return d, nil
}

func (d *pcmDeck) pump(ctx context.Context, cmd *exec.Cmd, pipe io.Reader, stderr *stderrRing, ch int) {
	defer close(d.ready)
	defer d.cancel()
	defer func() {
		if err := cmd.Wait(); err != nil && ctx.Err() == nil {
			d.err = err
			if text := stderr.String(); text != "" && !strings.Contains(d.input, "://") {
				d.err = errors.New(text)
			}
		}
	}()
	raw := make([]byte, audioBlock*ch*4)
	for {
		var dst []float32
		select {
		case <-ctx.Done():
			return
		case dst = <-d.free:
		}
		n, err := io.ReadFull(pipe, raw)
		samples := n / (4 * ch) * ch
		if samples != 0 {
			for i := range samples {
				dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
			}
			select {
			case <-ctx.Done():
				return
			case d.ready <- dst[:samples]:
			}
		}
		if err != nil {
			if err != io.EOF && err != io.ErrUnexpectedEOF {
				d.err = err
				d.cancel()
			}
			return
		}
	}
}

func (d *pcmDeck) available(ctx context.Context, wait bool) []float32 {
	if d.block == nil {
		if wait {
			select {
			case <-ctx.Done():
				return nil
			case d.block = <-d.ready:
			}
		} else {
			select {
			case d.block = <-d.ready:
			default:
				return nil
			}
		}
	}
	return d.block[d.cursor:]
}

func (d *pcmDeck) consume(samples int) {
	d.cursor += samples
	if d.cursor == len(d.block) {
		d.free <- d.block[:cap(d.block)]
		d.block = nil
		d.cursor = 0
	}
}

func (b *nativeBackend) runPlayback(s *playSession, track player.Track, deck *pcmDeck) {
	err := b.decode(s, track, deck)
	b.mu.Lock()
	natural := s.ctx.Err() == nil
	b.playing = false
	s.cancel()
	b.mu.Unlock()
	s.jobs.Wait()
	b.mu.Lock()
	notify := natural && b.serial == s.serial && !b.closed
	if b.serial == s.serial {
		b.resetSpectrum()
		if releaseErr := b.releaseLocked(); err == nil {
			err = releaseErr
		}
	}
	callback := b.onEnded
	if err != nil {
		callback = b.onFailure
	}
	b.session = nil
	close(s.done)
	b.mu.Unlock()
	if !notify {
		return
	}
	if err != nil {
		b.report("解码失败：" + err.Error())
	}
	if callback != nil {
		serial := s.serial
		go callback(func() bool { b.mu.Lock(); defer b.mu.Unlock(); return !b.closed && b.serial == serial })
	}
}

// Only lightweight measurements are retained; cache entries never reference
// decoded PCM, a resolver URL, or a session. Revision changes invalidate them.
type fileRevision struct {
	path           string
	modified, size int64
	target         float64
}

func revision(path string) (fileRevision, bool) {
	if path == "" || strings.Contains(path, "://") || strings.HasPrefix(path, `\\`) {
		return fileRevision{}, false
	}
	f, err := os.Stat(path)
	if err != nil || !f.Mode().IsRegular() {
		return fileRevision{}, false
	}
	return fileRevision{path: path, modified: f.ModTime().UnixNano(), size: f.Size()}, true
}

func cacheMeasurement[K comparable, V any](cache map[K]V, key K, val V, limit int) {
	if len(cache) >= limit {
		if _, ok := cache[key]; !ok {
			for old := range cache {
				delete(cache, old)
				break
			}
		}
	}
	cache[key] = val
}

func (b *nativeBackend) trackLocked(s *playSession, t player.Track, d *pcmDeck) {
	if s.cancelTrack != nil {
		s.cancelTrack()
	}
	s.trackCtx, s.cancelTrack = context.WithCancel(s.ctx)
	s.input, s.headers, s.probeStarted = d.input, d.headers, false
	b.current = t
	b.normalizeLocked(s)
	if t.ID != "" && (b.qualityEnabled.Load() || (t.EffectiveDuration() <= 0 && b.autoMixCfg != nil && b.autoMixCfg().AutoMix)) {
		b.probeLocked(s, t)
	}
}

func (b *nativeBackend) probeLocked(s *playSession, t player.Track) {
	s.probeStarted = true
	ctx, input, headers, id := s.trackCtx, s.input, s.headers, t.ID
	s.jobs.Go(func() {
		info, err := player.Probe(ctx, player.DecoderConfig{FFprobe: s.ffprobe, Headers: headers}, input)
		if err != nil {
			return
		}
		// Do not retain cover, lyric, or comment metadata in the quality cache.
		info.Tags = nil
		b.mu.Lock()
		if ctx.Err() != nil {
			b.mu.Unlock()
			return
		}
		cacheMeasurement(b.sourceCache, id, info, 128)
		cb := b.onSourceInfo
		b.mu.Unlock()
		if cb != nil {
			cb()
		}
	})
}

func (b *nativeBackend) normalizeLocked(s *playSession) {
	if s.cancelNorm != nil {
		s.cancelNorm()
	}
	b.dspMu.Lock()
	b.chain.SetLoudnessGain(1)
	b.dspMu.Unlock()
	if !b.normEnabled {
		return
	}
	ctx, cancel := context.WithTimeout(s.trackCtx, 20*time.Second)
	s.cancelNorm = cancel
	input, target := s.input, b.normTargetLUFS
	s.jobs.Go(func() {
		defer cancel()
		rev, ok := revision(input)
		if !ok {
			return
		}
		rev.target = target
		b.mu.Lock()
		meas, cached := b.loudnessCache[rev]
		b.mu.Unlock()
		if !cached {
			meas = analysis.MeasureLoudness(ctx, s.ffmpeg, input, target)
		}
		if meas.State != analysis.StateReady {
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if !cached {
			cacheMeasurement(b.loudnessCache, rev, meas, 128)
		}
		b.dspMu.Lock()
		b.chain.SetLoudnessGain(meas.LinearGain())
		b.dspMu.Unlock()
	})
}

func (b *nativeBackend) mixProfile(ctx context.Context, s *playSession, input string, t player.Track) *player.AudioProfile {
	rev, ok := revision(input)
	if !ok {
		return nil
	}
	b.mu.Lock()
	cached := b.profiles[rev]
	b.mu.Unlock()
	if cached != nil {
		return cached
	}
	p, err := (analysis.FFmpegAnalyzer{Binary: s.ffmpeg}).Measure(ctx, input, analysis.TrackMeta{Duration: t.EffectiveDuration()})
	if err != nil || ctx.Err() != nil {
		return nil
	}
	b.mu.Lock()
	cacheMeasurement(b.profiles, rev, p, 16)
	b.mu.Unlock()
	return p
}
