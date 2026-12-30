package app

import (
	"context"
	"math"
	"strings"
	"time"

	"carminium-mygo/internal/player"
)

// The decode goroutine owns all mutable transition state. Workers only send
// immutable plans or a ready decoder. Replacing a pair cancels both jobs.
type transition struct {
	ctx              context.Context
	cancel           context.CancelFunc
	cfg              player.TransitionSettings
	next             player.Track
	plan             player.TransitionPlan
	planned          chan player.TransitionPlan
	prepared         chan *pcmDeck
	incoming         *pcmDeck
	started, ramping bool
	mixed, total     int64
	renderer         blendRenderer
}

func (b *nativeBackend) nextMix() (player.TransitionSettings, *player.Track) {
	b.mu.Lock()
	cfg, peek, promote := b.autoMixCfg, b.peekNext, b.onPromote
	manual := math.Abs(b.tempo-1) > 1e-4 || math.Abs(b.pitch-1) > 1e-4
	b.mu.Unlock()
	if manual || cfg == nil || peek == nil || promote == nil {
		return player.TransitionSettings{}, nil
	}
	settings := cfg()
	if !settings.AutoMix {
		return settings, nil
	}
	return settings, peek()
}

func (m *transition) matches(cfg player.TransitionSettings, next *player.Track) bool {
	return next != nil && m.cfg == cfg && m.next == *next
}

func (b *nativeBackend) preparePair(s *playSession, current player.Track, input string, next player.Track, settings player.TransitionSettings, at time.Duration) *transition {
	ctx, cancel := context.WithCancel(s.ctx)
	p := player.PlanTransitionAt(&current, &next, nil, nil, settings, s.serial, at)
	m := &transition{ctx: ctx, cancel: cancel, cfg: settings, next: next, plan: p}
	if p.Kind != "crossfade" || strings.Contains(input, "://") || strings.Contains(next.Path, "://") || p.ExitAt-at < 2*time.Second {
		return m
	}
	plans := make(chan player.TransitionPlan, 1)
	m.planned = plans
	s.jobs.Go(func() {
		work, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		a := b.mixProfile(work, s, input, current)
		if a == nil || work.Err() != nil {
			return
		}
		n := b.mixProfile(work, s, next.Path, next)
		if n == nil || work.Err() != nil {
			return
		}
		plans <- player.PlanTransitionAt(&current, &next, a, n, settings, s.serial, at)
	})
	return m
}

// Non-blocking even when resolution requires a network round trip or the
// next decoder never produces a frame. Start it close to the planned exit so
// signed URLs and remote connections are not held idle for whole tracks.
func (m *transition) schedule(s *playSession, at time.Duration) {
	if m.ctx.Err() != nil {
		return
	}
	if !m.started {
		select {
		case p := <-m.planned:
			m.planned = nil
			if p.ValidFor(s.serial) && p.ExitAt+750*time.Millisecond >= at {
				m.plan = p
			}
		default:
		}
		if m.plan.ExitAt <= 0 || at+10*time.Second < m.plan.ExitAt-m.plan.PreRoll {
			return
		}
		m.started = true
		prepared := make(chan *pcmDeck, 1)
		m.prepared = prepared
		inputTrack, entry := m.next, m.plan.NextEntry
		s.jobs.Go(func() {
			path, headers, err := resolveInput(m.ctx, inputTrack, s.resolver)
			if err != nil || m.ctx.Err() != nil {
				return
			}
			deck, err := s.startDecoder(m.ctx, path, headers, entry, true)
			if err == nil {
				prepared <- deck
			}
		})
	}
	if m.incoming == nil {
		select {
		case d := <-m.prepared:
			m.incoming = d
			m.prepared = nil
		default:
		}
	}
}

func (m *transition) ready() bool {
	return m.incoming != nil && m.ctx.Err() == nil && (m.incoming.block != nil || len(m.incoming.ready) > 0)
}

func (m *transition) tempoAt(at time.Duration) float64 {
	p := m.plan
	if p.PreRoll <= 0 || p.Tempo == 1 || !m.ready() || at < p.ExitAt-p.PreRoll {
		return 1
	}
	if !m.ramping {
		// Late analysis can still use the measured live overlap, but never jump
		// suddenly to a stretched rate if the pre-roll was missed.
		if at > p.ExitAt-p.PreRoll+250*time.Millisecond {
			m.plan.PreRoll = 0
			m.plan.Tempo = 1
			return 1
		}
		m.ramping = true
	}
	u := min(1, max(0, float64(at-(p.ExitAt-p.PreRoll))/float64(p.PreRoll)))
	return 1 + (p.Tempo-1)*u*u*u*(u*(u*6-15)+10)
}

// mix renders exactly the scheduled source window. The incoming cursor is
// retained across the last partial block and promotion. It must never read
// from the pipe directly or pad missing data with silence.
func (m *transition) mix(s *playSession, pcm []float32, start, end time.Duration) (int, bool) {
	frames := len(pcm) / s.ch
	if m.plan.Kind != "crossfade" || end <= m.plan.ExitAt {
		return frames, false
	}
	if !m.ready() {
		if m.mixed > 0 {
			m.cancel()
		}
		return frames, false
	}
	offset := 0
	if m.total == 0 {
		d := m.plan.Duration
		if start > m.plan.ExitAt {
			d -= start - m.plan.ExitAt
		}
		if d < 250*time.Millisecond {
			return frames, false
		}
		if start < m.plan.ExitAt {
			offset = int(math.Round(float64(m.plan.ExitAt-start) * float64(frames) / float64(end-start)))
		}
		// Buffer a short guard before engaging either gain curve. On a late or
		// unavailable source keep A untouched; normal end-of-track still works.
		if len(m.incoming.ready) < min(cap(m.incoming.ready)/2, 12) {
			return frames, false
		}
		m.total = int64(math.Round(d.Seconds() * float64(s.rate)))
		m.renderer.init(m.plan, s.rate, s.ch, m.total)
	}
	for offset < frames && m.mixed < m.total {
		block := m.incoming.available(m.ctx, false)
		if len(block) == 0 {
			m.cancel()
			return frames, false
		}
		n := min(frames-offset, len(block)/s.ch, int(m.total-m.mixed))
		m.renderer.render(pcm[offset*s.ch:(offset+n)*s.ch], block[:n*s.ch], s.ch, m.mixed)
		m.incoming.consume(n * s.ch)
		m.mixed += int64(n)
		offset += n
	}
	return offset, m.mixed == m.total
}

// Curves and frequency handover are computed once per plan, then linearly
// interpolated in the hot loop. Protect vocals by bypassing all filtering
// while holding A. A short diffuse delay softens incompatible rhythms.
type mixGain struct{ a, b, bassA, bassB, wet float32 }
type blendRenderer struct {
	curve      [257]mixGain
	scale      float64
	alpha      float32
	lowA, lowB []float32
	delay      []float32
	cursor     int
}

func (r *blendRenderer) init(p player.TransitionPlan, sr, ch int, frames int64) {
	r.scale = float64(len(r.curve)-1) / float64(max(1, frames-1))
	if p.Strategy == "eq-swap" {
		r.alpha = float32(1 - math.Exp(-2*math.Pi*165/float64(sr)))
		r.lowA = make([]float32, ch)
		r.lowB = make([]float32, ch)
	}
	if p.Strategy == "wash-bridge" {
		r.delay = make([]float32, max(1, sr*117/1000)*ch)
	}
	smooth := func(t float64) float64 { t = min(1, max(0, t)); return t * t * (3 - 2*t) }
	for i := range r.curve {
		u := float64(i) / float64(len(r.curve)-1)
		x := smooth(u)
		if p.HoldFraction > 0 {
			if u <= p.HoldFraction {
				x = .17 * smooth(u/p.HoldFraction)
			} else {
				x = .17 + .83*smooth((u-p.HoldFraction)/(1-p.HoldFraction))
			}
		}
		b, a := math.Sincos(x * math.Pi * .5)
		g := mixGain{a: float32(a), b: float32(b)}
		if r.lowA != nil {
			g.bassA = float32(.86 * smooth((u-.28)/.34))
			g.bassB = float32(.86 * (1 - smooth((u-.40)/.30)))
		}
		if r.delay != nil {
			g.wet = float32(.14 * 4 * x * (1 - x))
		}
		r.curve[i] = g
	}
}

func (r *blendRenderer) render(dst, next []float32, ch int, base int64) {
	for i := range len(dst) / ch {
		cursor := float64(base+int64(i)) * r.scale
		k := min(len(r.curve)-2, int(cursor))
		t := float32(cursor - float64(k))
		x, y := r.curve[k], r.curve[k+1]
		ga, gb := x.a+t*(y.a-x.a), x.b+t*(y.b-x.b)
		for c := range ch {
			j := i*ch + c
			a, b := dst[j], next[j]
			if r.lowA != nil {
				r.lowA[c] += r.alpha * (a - r.lowA[c])
				r.lowB[c] += r.alpha * (b - r.lowB[c])
				a -= r.lowA[c] * (x.bassA + t*(y.bassA-x.bassA))
				b -= r.lowB[c] * (x.bassB + t*(y.bassB-x.bassB))
			}
			v := a*ga + b*gb
			if r.delay != nil {
				delayed := r.delay[r.cursor]
				r.delay[r.cursor] = a + .43*delayed
				v += delayed * (x.wet + t*(y.wet-x.wet))
				r.cursor++
				if r.cursor == len(r.delay) {
					r.cursor = 0
				}
			}
			dst[j] = v
		}
	}
}
