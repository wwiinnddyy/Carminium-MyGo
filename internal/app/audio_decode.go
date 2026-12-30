package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"time"

	"carminium-mygo/internal/player"
)

// Source time and output time differ under WSOLA. Track the offset at first
// activation, then use the processor's source map rather than input read-ahead.
type decodeClock struct {
	b          *nativeBackend
	s          *playSession
	pos        time.Duration
	lastReport time.Time
	timer      *time.Timer
}

func (c *decodeClock) buffered() time.Duration {
	return time.Duration(c.b.output.BufferedBytes()) * time.Second / time.Duration(c.s.ch*4*c.s.rate)
}

func (c *decodeClock) audible(pos time.Duration) time.Duration {
	b := c.b
	b.dspMu.Lock()
	speed := b.tp.Tempo()
	delay := time.Duration(b.chain.LatencySamples()) * time.Second / time.Duration(c.s.rate)
	b.dspMu.Unlock()
	return max(0, pos-time.Duration(float64(c.buffered()+delay)*speed))
}

func (c *decodeClock) report() {
	if time.Since(c.lastReport) < 150*time.Millisecond {
		return
	}
	c.lastReport = time.Now()
	c.b.mu.Lock()
	cb := c.b.onPosition
	c.b.mu.Unlock()
	if cb != nil && c.s.ctx.Err() == nil {
		cb(c.audible(c.pos))
	}
}

// Bound decode lead independently of the device ring capacity. A single
// reusable timer wakes at the low-water mark, not every few milliseconds.
func (c *decodeClock) waitLead(high, low time.Duration) error {
	prev := c.buffered()
	lastProgress := time.Now()
	for prev > high {
		if time.Since(lastProgress) > 3*time.Second {
			return errors.New("audio output stalled")
		}
		c.timer.Reset(max(time.Millisecond, min(50*time.Millisecond, prev-low)))
		select {
		case <-c.s.ctx.Done():
			return c.s.ctx.Err()
		case <-c.timer.C:
		}
		now := c.buffered()
		if now < prev {
			lastProgress = time.Now()
		}
		prev = now
		c.report()
	}
	return c.s.ctx.Err()
}

func (c *decodeClock) output(pcm []float32, drained bool) error {
	if len(pcm) == 0 {
		return nil
	}
	b, s := c.b, c.s
	b.dspMu.Lock()
	if !drained {
		b.chain.Process(pcm)
	}
	b.vbe.ProcessInterleaved(pcm, s.ch, len(pcm)/s.ch)
	b.dspMu.Unlock()
	b.feedSpectrum(pcm, s.ch)
	if err := b.output.PushPCM(s.ctx, s.generation, pcm); err != nil {
		return err
	}
	c.report()
	return c.waitLead(280*time.Millisecond, 205*time.Millisecond)
}

func (c *decodeClock) drain(buf []float32) error {
	for c.s.ctx.Err() == nil {
		c.b.dspMu.Lock()
		n := c.b.chain.Drain(buf)
		c.b.dspMu.Unlock()
		if n <= 0 {
			break
		}
		if err := c.output(buf[:n*c.s.ch], true); err != nil {
			return err
		}
	}
	return c.waitLead(0, 0)
}

func (c *decodeClock) promote(m *transition) bool {
	if m == nil || !m.ready() || !m.plan.ValidFor(c.s.serial) {
		return false
	}
	b, s := c.b, c.s
	settings, next := b.nextMix()
	if !m.matches(settings, next) {
		return false
	}
	b.mu.Lock()
	valid := s.serial == b.serial && b.playing && b.session == s
	promote := b.onPromote
	b.mu.Unlock()
	if !valid || promote == nil || s.ctx.Err() != nil {
		return false
	}
	elapsed := m.incoming.entry + time.Duration(m.mixed)*time.Second/time.Duration(s.rate)
	if !promote(m.next, c.audible(elapsed)) {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if s.ctx.Err() != nil || s.serial != b.serial {
		return false
	}
	b.dspMu.Lock()
	b.tp.Reset()
	b.tp.SetParams(b.tempo, b.pitch)
	b.dspMu.Unlock()
	b.trackLocked(s, m.next, m.incoming)
	c.pos = elapsed
	return true
}

func (b *nativeBackend) decode(s *playSession, track player.Track, deck *pcmDeck) error {
	clock := decodeClock{b: b, s: s, timer: time.NewTimer(time.Hour), pos: deck.entry}
	clock.timer.Stop()
	defer clock.timer.Stop()
	var mix *transition
	var releasePair context.CancelFunc
	defer func() {
		if releasePair != nil {
			releasePair()
		}
		if mix != nil {
			mix.cancel()
		}
	}()
	// WSOLA pulls directly from the current block. Rendering to exhaustion
	// avoids an ever-growing staging slice at slow speeds and live rate changes.
	var left, right [audioBlock]float32
	scratch := make([]float32, audioBlock*s.ch)
	var input []float32
	pull := func(l, r []float32, maxFrames int) int {
		n := min(maxFrames, len(input)/s.ch)
		for i := range n {
			l[i] = input[i*s.ch]
			r[i] = input[i*s.ch+min(1, s.ch-1)]
		}
		input = input[n*s.ch:]
		return n
	}
	var decoded int64
	var processing bool
	var tpBase, nextCheck time.Duration
	base := clock.pos
	for s.ctx.Err() == nil {
		block := deck.available(s.ctx, true)
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		eof := len(block) == 0
		if eof {
			if deck.err != nil {
				return fmt.Errorf("%s — %w", filepath.Base(track.Path), deck.err)
			}
			if decoded == 0 && deck.entry == 0 && base == 0 {
				return fmt.Errorf("%s — 无有效音频数据", filepath.Base(track.Path))
			}
		}
		if clock.pos >= nextCheck && !eof {
			nextCheck = clock.pos + 250*time.Millisecond
			cfg, next := b.nextMix()
			if mix != nil && !mix.matches(cfg, next) {
				mix.cancel()
				if mix.ramping {
					b.restoreTempo()
				}
				mix = nil
			}
			if next != nil && mix == nil {
				if track.EffectiveDuration() <= 0 {
					info := b.sourceInfo(track.ID)
					if info.Duration > 0 {
						track.Duration = time.Duration(info.Duration * float64(time.Second))
					}
				}
				if track.EffectiveDuration() > 0 {
					mix = b.preparePair(s, track, deck.input, *next, cfg, clock.pos)
				}
			}
		}
		if mix != nil {
			mix.schedule(s, clock.pos)
		}
		input = block
		decoded += int64(len(block) / s.ch)
		promote := false
		for s.ctx.Err() == nil {
			start := clock.pos
			var pcm []float32
			b.dspMu.Lock()
			if mix != nil && mix.ctx.Err() == nil && mix.plan.PreRoll > 0 && !eof && (mix.ramping || !b.tp.Active()) {
				if tempo := mix.tempoAt(start); mix.ramping {
					b.tp.SetParams(tempo, 1)
				}
			}
			if b.tp.Active() || processing {
				if !processing {
					tpBase = clock.pos
					processing = true
				}
				n := b.tp.Render(left[:], right[:], audioBlock, pull, eof)
				if n == 0 {
					b.dspMu.Unlock()
					break
				}
				pcm = scratch[:n*s.ch]
				for i := range n {
					pcm[i*s.ch] = left[i]
					if s.ch > 1 {
						pcm[i*s.ch+1] = right[i]
					}
					if s.ch > 2 {
						clear(pcm[i*s.ch+2 : (i+1)*s.ch])
					}
				}
				src := min(float64(decoded), b.tp.PlayedSourceFrames()+(tpBase-base).Seconds()*float64(s.rate))
				clock.pos = max(start, base+time.Duration(src*float64(time.Second)/float64(s.rate)))
			} else {
				pcm = block
				input = nil
				clock.pos = base + time.Duration(decoded)*time.Second/time.Duration(s.rate)
			}
			b.dspMu.Unlock()
			if mix != nil && len(pcm) > 0 {
				var frames int
				frames, promote = mix.mix(s, pcm, start, clock.pos)
				pcm = pcm[:frames*s.ch]
				if mix.ctx.Err() != nil && mix.ramping {
					b.restoreTempo()
					mix.ramping = false
				}
			}
			if err := clock.output(pcm, false); err != nil {
				return err
			}
			if !processing || promote {
				break
			}
		}
		if !eof {
			deck.consume(len(block) - len(input))
		}
		if !eof && !promote {
			continue
		}
		if mix != nil && mix.ready() && (promote || eof) {
			// Keep enough queued audio for uninterrupted output but avoid announcing
			// a new track while a large backlog of the previous one is still audible.
			if err := clock.waitLead(75*time.Millisecond, 55*time.Millisecond); err != nil {
				return err
			}
			if clock.promote(mix) {
				deck.cancel()
				if releasePair != nil {
					releasePair()
				}
				track, deck, releasePair = mix.next, mix.incoming, mix.cancel
				mix = nil
				decoded, processing, nextCheck, base = 0, false, 0, clock.pos
				continue
			}
		}
		if !eof {
			// Promotion lost a race against a queue edit. Keep the outgoing stream;
			// never advance the stale decoder or restart a different song mid-fade.
			mix.cancel()
			mix = nil
			b.restoreTempo()
			continue
		}
		return clock.drain(scratch)
	}
	return s.ctx.Err()
}

func (b *nativeBackend) restoreTempo() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dspMu.Lock()
	defer b.dspMu.Unlock()
	if b.tp != nil && (math.Abs(b.tp.Tempo()-b.tempo) > 1e-6 || b.tp.Pitch() != b.pitch) {
		b.tp.SetParams(b.tempo, b.pitch)
	}
}
