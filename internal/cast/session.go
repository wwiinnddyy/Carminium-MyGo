package cast

import (
	"context"
	"errors"
	"sync"
	"time"

	"carminium-mygo/internal/player"
)

var (
	ErrLoad    = errors.New("cast: loading failed")
	ErrControl = errors.New("cast: command failed")
	ErrLost    = errors.New("cast: device lost")
)

type Status struct {
	Playing, Ended      bool
	Position, Duration  time.Duration
	Volume              int // -1 if not reported
	revision, volumeRev uint64
}

type Resolver func(context.Context, player.Track) (Source, error)

type target struct {
	track                     player.Track
	load                      context.Context
	playing                   bool
	position                  time.Duration
	volume                    int
	revision, seek, volumeRev uint64
}

// The player submits intent without waiting for network I/O. One worker owns
// the transport, coalescing slider updates while a SOAP request is pending.
// Only track replacement/stop revokes the load; seeking must not kill the URL.
type Session struct {
	Device  Device
	ctx     context.Context
	cancel  context.CancelFunc
	resolve Resolver
	wake    chan struct{}
	mu      sync.Mutex
	want    target
	revoke  context.CancelFunc
}

func NewSession(ctx context.Context, d Device, resolve Resolver) *Session {
	ctx, cancel := context.WithCancel(ctx)
	return &Session{Device: d, ctx: ctx, cancel: cancel, resolve: resolve, wake: make(chan struct{}, 1), want: target{volume: -1}}
}

func (s *Session) Close() { s.cancel() }

func (s *Session) snapshot() target {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.want
}

// Current rejects stale poll/tick results already posted to the UI thread.
func (s *Session) Current(st Status) bool {
	return s.ctx.Err() == nil && s.snapshot().revision == st.revision
}

func (s *Session) CurrentVolume(st Status) bool {
	return st.Volume >= 0 && s.snapshot().volumeRev == st.volumeRev
}

func (s *Session) changed() {
	s.want.revision++
	s.notify()
}

func (s *Session) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Session) Load(t player.Track, pos time.Duration, play bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := &s.want
	resume := w.load != nil && w.load.Err() == nil && !w.playing && play && w.track.ID == t.ID && w.track.Path == t.Path && w.track.Source == t.Source
	if !resume {
		if s.revoke != nil {
			s.revoke()
		}
		w.load, s.revoke = context.WithCancel(s.ctx)
		w.track, w.position = t, pos
	}
	w.playing = play
	s.changed()
}

func (s *Session) Pause() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.want.playing = false
	s.changed()
}

func (s *Session) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.want.load == nil {
		return
	}
	s.revoke()
	s.want = target{revision: s.want.revision, volume: s.want.volume, volumeRev: s.want.volumeRev}
	s.changed()
}

func (s *Session) Seek(pos time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.want.position = pos
	s.want.seek++
	s.changed()
}

func (s *Session) SetVolume(v float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.want.volume = min(100, max(0, int(v*100+0.5)))
	s.want.volumeRev++
	s.notify()
}

type renderer struct {
	*Session
	applied                   target
	media                     *mediaServer
	owns, played, pendingSeek bool
	failures, waiting, polls  int
	status                    Status
	at                        time.Time
}

func (r *renderer) stop() {
	if !r.owns {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	_ = r.Device.command(ctx, "Stop", "")
	r.owns = false
}

func (r *renderer) apply(w target) error {
	prev := r.applied
	if w.load != prev.load {
		r.stop()
		r.media = nil
		r.played, r.pendingSeek = false, false
		r.waiting, r.failures = 0, 0
		r.status = Status{Position: w.position, Duration: w.track.EffectiveDuration(), Volume: -1}
	}
	if w.volumeRev != prev.volumeRev && w.volume >= 0 && r.Device.rendering.URL != "" {
		// RenderingControl is optional. A transport-only device still plays.
		_, _ = r.Device.volume(r.ctx, w.volume)
	}
	r.status.volumeRev = w.volumeRev
	if w.revision == prev.revision {
		r.applied = w
		return nil
	}
	if w.load != nil {
		r.status.Ended = false
		if w.load != prev.load {
			src, err := r.resolve(w.load, w.track)
			if err != nil || w.load.Err() != nil {
				return ErrLoad
			}
			r.media, err = serveMedia(w.load, r.Device.peer, src)
			if err != nil {
				return ErrLoad
			}
			r.owns = true
			if err = r.Device.setURI(w.load, w.track, r.media); err != nil {
				return ErrLoad
			}
			r.pendingSeek = w.position >= time.Second
		}
		if w.playing != r.status.Playing {
			if w.playing {
				if r.Device.command(w.load, "Play", `<Speed>1</Speed>`) != nil {
					return ErrLoad
				}
			} else if r.Device.command(w.load, "Pause", "") != nil {
				return ErrControl
			}
			r.status.Playing = w.playing
			r.waiting = 0
		}
		if w.seek != prev.seek || r.pendingSeek {
			r.pendingSeek = r.Device.seek(w.load, w.position) != nil
			// Some devices cannot seek while loaded but not playing. Retry on Play.
			if r.pendingSeek && w.playing {
				return ErrControl
			}
			r.status.Position = w.position
		}
	}
	r.applied = w
	r.status.revision = w.revision
	r.at = time.Now()
	return nil
}

func (r *renderer) poll() error {
	w := r.applied
	ctx := w.load
	if ctx == nil {
		ctx = r.ctx
	}
	state, err := r.Device.transportState(ctx)
	if err != nil {
		return err
	}
	if w.load == nil {
		r.failures = 0
		return nil
	}
	st := &r.status
	st.Volume = -1
	switch state {
	case "PLAYING", "PAUSED_PLAYBACK", "PAUSED":
		info, err := r.Device.transport.call(ctx, "GetPositionInfo", "")
		if err != nil {
			return err
		}
		st.Playing = state == "PLAYING"
		r.played = r.played || st.Playing
		r.waiting = 0
		if dur := parseTime(info.Duration); dur > 0 {
			st.Duration = dur
		}
		if pos := parseTime(info.Position); pos >= 0 && !r.pendingSeek {
			st.Position = pos
		}
		r.at = time.Now()
	case "STOPPED", "NO_MEDIA_PRESENT":
		if r.played && w.playing {
			st.Playing, st.Ended, st.Position = false, true, st.Duration
			r.owns = false
		} else if w.playing {
			r.waiting++
		}
	default:
		// TRANSITIONING is not an end-of-track notification.
		if w.playing {
			r.waiting++
		}
	}
	r.polls++
	if r.polls%4 == 0 && !st.Ended && r.Device.rendering.URL != "" {
		if v, err := r.Device.volume(ctx, -1); err == nil {
			st.Volume = v
		}
	}
	r.failures = 0
	return nil
}

func (r *renderer) tick(now time.Time) Status {
	st := r.status
	st.Volume = -1
	if st.Playing && r.played {
		st.Position += max(0, now.Sub(r.at))
		if st.Duration > 0 {
			st.Position = min(st.Duration, st.Position)
		}
	}
	return st
}

// Run blocks on its caller's worker goroutine. Returning always revokes the
// current media capability, even on connection loss or an upstream failure.
func (s *Session) Run(emit func(Status)) error {
	r := renderer{Session: s, applied: target{volume: -1}}
	defer r.stop()
	defer s.Close()
	poll := time.NewTimer(time.Second)
	defer poll.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for s.ctx.Err() == nil {
		var failed <-chan struct{}
		if r.media != nil {
			failed = r.media.failed
		}
		select {
		case <-s.ctx.Done():
			return nil
		case <-failed:
			if r.media.ctx.Err() == nil {
				return ErrLoad
			}
		case <-s.wake:
			w := s.snapshot()
			if err := r.apply(w); err != nil {
				if w.load != nil && w.load.Err() != nil {
					// Stop may race the first URI/Play response. Record the
					// interrupted load so even a transition to idle tears it down.
					r.applied = w
					continue
				}
				return err
			}
			poll.Reset(250 * time.Millisecond)
		case now := <-tick.C:
			if r.played && r.status.Playing && s.Current(r.status) {
				emit(r.tick(now))
			}
		case <-poll.C:
			poll.Reset(time.Second)
			if r.status.Ended {
				continue
			}
			if err := r.poll(); err != nil {
				r.failures++
				if r.failures >= 4 && s.Current(r.status) {
					return ErrLost
				}
				continue
			}
			if r.media == nil || !s.Current(r.status) {
				continue
			}
			if r.waiting >= 8 {
				return ErrLoad
			}
			emit(r.status)
		}
	}
	return nil
}
