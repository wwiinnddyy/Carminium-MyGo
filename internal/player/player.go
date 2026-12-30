package player

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"
)

// Track is the stable identity used by the player. ID, Source, and Path are
// intentionally retained when queue entries are copied or persisted.
type Track struct {
	ID          string        `json:"id"`
	Source      string        `json:"source,omitempty"`
	Path        string        `json:"path,omitempty"`
	Title       string        `json:"title,omitempty"`
	Artist      string        `json:"artist,omitempty"`
	Album       string        `json:"album,omitempty"`
	AlbumArtist string        `json:"album_artist,omitempty"`
	TrackNumber int           `json:"track_number,omitempty"`
	DiscNumber  int           `json:"disc_number,omitempty"`
	Duration    time.Duration `json:"-"`
	DurationMS  int64         `json:"duration_ms,omitempty"`
}

// EffectiveDuration returns the track duration regardless of which field was set.
func (t Track) EffectiveDuration() time.Duration {
	if t.DurationMS > 0 {
		return time.Duration(t.DurationMS) * time.Millisecond
	}
	return t.Duration
}

func (t Track) Key() string { return t.Source + "\x00" + t.ID + "\x00" + t.Path }

// UnmarshalJSON accepts both duration_ms and legacy duration (milliseconds).
func (t *Track) UnmarshalJSON(data []byte) error {
	type fields Track
	var a struct {
		fields
		LegacyDuration int64 `json:"duration"`
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*t = Track(a.fields)
	if t.DurationMS <= 0 && a.LegacyDuration > 0 {
		t.DurationMS = a.LegacyDuration
	}
	t.Duration = time.Duration(t.DurationMS) * time.Millisecond
	return nil
}

// RepeatMode controls what happens at the end of a queue.
type RepeatMode string

const (
	RepeatOff RepeatMode = "off"
	RepeatAll RepeatMode = "all"
	RepeatOne RepeatMode = "one"
)

// PlayerState is a constant-size snapshot. Queue consumers call Queue only
// when QueueRevision changes, not for every seek, pause or volume change.
type PlayerState struct {
	State         string        `json:"state"`
	Current       *Track        `json:"current,omitempty"`
	QueueRevision uint64        `json:"queue_revision"`
	CurrentIndex  int           `json:"current_index"`
	Position      time.Duration `json:"position_ms"`
	Duration      time.Duration `json:"duration_ms"`
	Volume        float32       `json:"volume"`
	Shuffle       bool          `json:"shuffle"`
	Repeat        RepeatMode    `json:"repeat"`
	Generation    uint64        `json:"generation"`
}

// Session is the on-disk playback session. Queue identity is not replaced by
// a display title, so sessions from older Carminium versions remain usable.
type Session struct {
	Queue        []Track    `json:"queue"`
	CurrentIndex int        `json:"current_index"`
	PositionMS   int64      `json:"position_ms"`
	Volume       float32    `json:"volume"`
	Shuffle      bool       `json:"shuffle"`
	Repeat       RepeatMode `json:"repeat"`
	State        string     `json:"state"`
}

// Backend is deliberately small: tests and the native audio implementation
// can provide it without requiring an audio device.
type Backend interface {
	Play(context.Context, Track, time.Duration) error
	Pause() error
	Stop() error
	Seek(time.Duration) error
	SetVolume(float32) error
}

type Callbacks struct {
	OnState    func(PlayerState)
	OnTrack    func(*Track)
	OnPosition func(time.Duration)
	OnError    func(error)
}

type Player struct {
	mu                 sync.RWMutex
	opMu               sync.Mutex // serializes backend operations against generation updates
	backend            Backend
	cb                 Callbacks
	queue              []Track
	origQueue          []Track // retained only while shuffled
	queueRevision      uint64
	current            int
	state              string
	position, duration time.Duration
	volume             float32
	shuffle            bool
	repeat             RepeatMode
	generation         uint64
}

func NewPlayer(backend Backend, cb Callbacks) *Player {
	return &Player{backend: backend, cb: cb, current: -1, state: "stopped", volume: 1, repeat: RepeatOff}
}

func New(backend ...Backend) *Player {
	var b Backend
	if len(backend) > 0 {
		b = backend[0]
	}
	return NewPlayer(b, Callbacks{})
}

func cloneTrack(t *Track) *Track {
	if t == nil {
		return nil
	}
	c := *t
	return &c
}

func cloneTracks(ts []Track) []Track { return append([]Track(nil), ts...) }

func (p *Player) snapshotLocked() PlayerState {
	if p.cb.OnState == nil {
		return PlayerState{}
	}
	var c *Track
	if p.current >= 0 && p.current < len(p.queue) {
		c = cloneTrack(&p.queue[p.current])
	}
	return PlayerState{
		State:         p.state,
		Current:       c,
		QueueRevision: p.queueRevision,
		CurrentIndex:  p.current,
		Position:      p.position,
		Duration:      p.duration,
		Volume:        p.volume,
		Shuffle:       p.shuffle,
		Repeat:        p.repeat,
		Generation:    p.generation,
	}
}

func (p *Player) notify(st PlayerState, track *Track, pos *time.Duration) {
	if p.cb.OnState != nil {
		p.cb.OnState(st)
	}
	if track != nil && p.cb.OnTrack != nil {
		p.cb.OnTrack(track)
	}
	if pos != nil && p.cb.OnPosition != nil {
		p.cb.OnPosition(*pos)
	}
}

func (p *Player) fail(err error) {
	if err != nil && p.cb.OnError != nil {
		p.cb.OnError(err)
	}
}

func (p *Player) cutoverLocked() uint64 {
	p.generation++
	p.position = 0
	return p.generation
}

func (p *Player) PlayTracks(ts []Track) { p.PlayTracksAt(ts, 0) }

func (p *Player) PlayTracksAt(ts []Track, index int) {
	p.opMu.Lock()
	defer p.opMu.Unlock()

	p.mu.Lock()
	p.queueRevision++
	if len(ts) == 0 {
		p.queue = nil
		p.origQueue = nil
		p.current = -1
		p.state = "stopped"
		p.duration = 0
		p.cutoverLocked()
		st := p.snapshotLocked()
		p.mu.Unlock()
		if p.backend != nil {
			p.fail(p.backend.Stop())
		}
		p.notify(st, nil, nil)
		return
	}
	if index < 0 {
		index = 0
	}
	if index >= len(ts) {
		index = len(ts) - 1
	}
	if p.shuffle {
		p.origQueue = cloneTracks(ts)
		p.queue = ShuffleOrder(ts, index)
		p.current = 0
	} else {
		p.origQueue = nil
		p.queue = cloneTracks(ts)
		p.current = index
	}
	gen := p.cutoverLocked()
	t := p.queue[p.current]
	p.duration = t.EffectiveDuration()
	p.mu.Unlock()

	if t.Path == "" {
		p.mu.Lock()
		if p.generation == gen {
			p.state = "stopped"
		}
		st := p.snapshotLocked()
		p.mu.Unlock()
		if p.backend != nil {
			p.fail(p.backend.Stop())
		}
		p.fail(fmt.Errorf("track %q has empty path", t.Title))
		p.notify(st, nil, nil)
		return
	}
	if p.backend != nil {
		if err := p.backend.Play(context.Background(), t, 0); err != nil {
			p.mu.Lock()
			if p.generation == gen {
				p.state = "stopped"
			}
			st := p.snapshotLocked()
			p.mu.Unlock()
			p.fail(err)
			p.notify(st, nil, nil)
			return
		}
	}
	p.mu.Lock()
	var st PlayerState
	if p.generation == gen {
		p.state = "playing"
	}
	st = p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, &t, nil)
}

func (p *Player) Play() {
	p.opMu.Lock()
	defer p.opMu.Unlock()

	p.mu.Lock()
	if p.current < 0 || p.current >= len(p.queue) {
		p.mu.Unlock()
		return
	}
	t := p.queue[p.current]
	pos := p.position
	gen := p.generation
	p.duration = t.EffectiveDuration()
	p.mu.Unlock()

	if t.Path == "" {
		p.fail(fmt.Errorf("track %q has empty path", t.Title))
		return
	}
	if p.backend != nil {
		if err := p.backend.Play(context.Background(), t, pos); err != nil {
			p.fail(err)
			p.mu.Lock()
			if p.generation == gen {
				p.state = "stopped"
			}
			st := p.snapshotLocked()
			p.mu.Unlock()
			p.notify(st, nil, nil)
			return
		}
	}
	p.mu.Lock()
	if p.generation == gen {
		p.state = "playing"
	}
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, nil, nil)
}

func (p *Player) Pause() {
	p.opMu.Lock()
	defer p.opMu.Unlock()

	p.mu.Lock()
	if p.state != "playing" {
		p.mu.Unlock()
		return
	}
	p.state = "paused"
	st := p.snapshotLocked()
	p.mu.Unlock()
	if p.backend != nil {
		p.fail(p.backend.Pause())
	}
	p.notify(st, nil, nil)
}

func (p *Player) Stop() { p.StopIfCurrent(nil) }

// StopIfCurrent also handles asynchronous decode errors after a cutover.
func (p *Player) StopIfCurrent(isCurrent func() bool) {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if isCurrent != nil && !isCurrent() {
		return
	}

	p.mu.Lock()
	p.generation++
	p.state = "stopped"
	p.position = 0
	st := p.snapshotLocked()
	p.mu.Unlock()
	if p.backend != nil {
		p.fail(p.backend.Stop())
	}
	p.notify(st, nil, nil)
}

func (p *Player) Seek(pos time.Duration) {
	p.opMu.Lock()
	defer p.opMu.Unlock()

	if pos < 0 {
		pos = 0
	}
	p.mu.Lock()
	if p.duration > 0 && pos > p.duration {
		pos = p.duration
	}
	p.generation++
	p.position = pos
	st := p.snapshotLocked()
	p.mu.Unlock()
	if p.backend != nil {
		p.fail(p.backend.Seek(pos))
	}
	p.notify(st, nil, &pos)
}

func (p *Player) SetVolume(v float32) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	p.mu.Lock()
	p.volume = v
	st := p.snapshotLocked()
	p.mu.Unlock()
	if p.backend != nil {
		p.fail(p.backend.SetVolume(v))
	}
	p.notify(st, nil, nil)
}

func (p *Player) Volume() float32 { p.mu.RLock(); defer p.mu.RUnlock(); return p.volume }

func (p *Player) SetShuffle(v bool) {
	p.mu.Lock()
	if p.shuffle == v {
		p.mu.Unlock()
		return
	}
	p.shuffle = v
	if len(p.queue) > 1 && p.current >= 0 && p.current < len(p.queue) {
		p.queueRevision++
		cur := p.queue[p.current]
		if v {
			p.origQueue = p.queue
			p.queue = ShuffleOrder(p.queue, p.current)
			p.current = 0
		} else if len(p.origQueue) > 0 {
			restored := p.origQueue
			idx := 0
			for i, t := range restored {
				if t.ID == cur.ID && t.Path == cur.Path && t.Source == cur.Source {
					idx = i
					break
				}
			}
			p.queue = restored
			p.current = idx
		}
	} else if v {
		p.origQueue = cloneTracks(p.queue)
	}
	if !v {
		p.origQueue = nil
	}
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, nil, nil)
}

func (p *Player) Shuffle() bool { p.mu.RLock(); defer p.mu.RUnlock(); return p.shuffle }

func (p *Player) SetRepeat(v RepeatMode) {
	if v != RepeatOff && v != RepeatAll && v != RepeatOne {
		return
	}
	p.mu.Lock()
	p.repeat = v
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, nil, nil)
}

func (p *Player) Repeat() RepeatMode { p.mu.RLock(); defer p.mu.RUnlock(); return p.repeat }

func (p *Player) AddNext(t Track) {
	p.mu.Lock()
	p.queueRevision++
	if p.current < 0 {
		p.queue = []Track{t}
		p.current = 0
	} else {
		i := p.current + 1
		p.queue = append(p.queue, Track{})
		copy(p.queue[i+1:], p.queue[i:])
		p.queue[i] = t
	}
	if p.shuffle {
		p.origQueue = append(p.origQueue, t)
	}
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, nil, nil)
}

func (p *Player) AppendQueue(ts []Track) {
	if len(ts) == 0 {
		return
	}
	p.mu.Lock()
	p.queueRevision++
	p.queue = append(p.queue, ts...)
	if p.shuffle {
		p.origQueue = append(p.origQueue, ts...)
	}
	if p.current < 0 {
		p.current = 0
	}
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, nil, nil)
}

// AppendTrack is the single-track convenience form.
func (p *Player) AppendTrack(t Track) { p.AppendQueue([]Track{t}) }

func (p *Player) RemoveFromQueue(i int) error {
	p.mu.Lock()
	if i < 0 || i >= len(p.queue) {
		p.mu.Unlock()
		return fmt.Errorf("queue index %d out of range", i)
	}
	if i == p.current {
		p.mu.Unlock()
		return errors.New("cannot remove current track")
	}
	p.queueRevision++
	removed := p.queue[i]
	p.queue = slices.Delete(p.queue, i, i+1)
	if i < p.current {
		p.current--
	}
	for j, t := range p.origQueue {
		if t.ID == removed.ID && t.Source == removed.Source && t.Path == removed.Path {
			p.origQueue = slices.Delete(p.origQueue, j, j+1)
			break
		}
	}
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, nil, nil)
	return nil
}

func (p *Player) ReorderQueue(from, to int) error {
	p.mu.Lock()
	if from < 0 || from >= len(p.queue) || to < 0 || to >= len(p.queue) {
		p.mu.Unlock()
		return errors.New("queue index out of range")
	}
	if from == p.current {
		p.mu.Unlock()
		return errors.New("cannot move current track")
	}
	t := p.queue[from]
	if from < to {
		copy(p.queue[from:to], p.queue[from+1:to+1])
	} else {
		copy(p.queue[to+1:from+1], p.queue[to:from])
	}
	p.queueRevision++
	p.queue[to] = t
	if from < p.current && to >= p.current {
		p.current--
	} else if from > p.current && to <= p.current {
		p.current++
	}
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, nil, nil)
	return nil
}

func (p *Player) Queue() []Track { p.mu.RLock(); defer p.mu.RUnlock(); return cloneTracks(p.queue) }

func (p *Player) CurrentIndex() int { p.mu.RLock(); defer p.mu.RUnlock(); return p.current }

func (p *Player) Current() *Track {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.current < 0 || p.current >= len(p.queue) {
		return nil
	}
	return cloneTrack(&p.queue[p.current])
}

func (p *Player) PeekNext() *Track {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.queue) == 0 || p.current < 0 {
		return nil
	}
	if p.repeat == RepeatOne {
		return cloneTrack(&p.queue[p.current])
	}
	i := p.current + 1
	if i >= len(p.queue) {
		if p.repeat == RepeatAll {
			i = 0
		} else {
			return nil
		}
	}
	return cloneTrack(&p.queue[i])
}

// PromoteNext advances the player queue index to match an already-playing
// gapless/crossfade backend stream without calling backend.Play again.
func (p *Player) PromoteNext(expected Track, elapsed time.Duration) bool {
	// The controller may already be stopping this producer. Never make the
	// producer wait for a transport operation that is waiting for it to exit.
	if !p.opMu.TryLock() {
		return false
	}
	defer p.opMu.Unlock()
	p.mu.Lock()
	if p.state != "playing" || len(p.queue) == 0 || p.current < 0 {
		p.mu.Unlock()
		return false
	}
	nextIdx := p.current
	if p.repeat != RepeatOne {
		nextIdx = p.current + 1
		if nextIdx >= len(p.queue) {
			if p.repeat == RepeatAll {
				nextIdx = 0
			} else {
				p.mu.Unlock()
				return false
			}
		}
	}
	if p.queue[nextIdx].Key() != expected.Key() {
		p.mu.Unlock()
		return false
	}
	p.current = nextIdx
	p.generation++
	p.position = elapsed
	p.duration = p.queue[nextIdx].EffectiveDuration()
	p.state = "playing"
	t := p.queue[nextIdx]
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, &t, &elapsed)
	return true
}

func (p *Player) AdvanceToNext() bool { return p.AdvanceIfCurrent(nil) }

// AdvanceIfCurrent validates a decoder EOF after serializing it with user
// commands. A late EOF must not advance the replacement stream's queue.
func (p *Player) AdvanceIfCurrent(isCurrent func() bool) bool {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if isCurrent != nil && !isCurrent() {
		return false
	}

	p.mu.Lock()
	if len(p.queue) == 0 {
		p.mu.Unlock()
		return false
	}
	prevIdx := p.current
	if p.repeat == RepeatOne {
		p.position = 0
	} else {
		p.current++
		if p.current >= len(p.queue) {
			if p.repeat == RepeatAll {
				p.current = 0
			} else {
				p.current = len(p.queue) - 1
				p.state = "stopped"
				p.position = 0
				p.generation++
				st := p.snapshotLocked()
				p.mu.Unlock()
				if p.backend != nil {
					p.fail(p.backend.Stop())
				}
				p.notify(st, nil, nil)
				return false
			}
		}
	}
	t := p.queue[p.current]
	p.generation++
	gen := p.generation
	p.position = 0
	p.duration = t.EffectiveDuration()
	p.mu.Unlock()

	if p.backend != nil {
		if err := p.backend.Play(context.Background(), t, 0); err != nil {
			p.mu.Lock()
			if p.generation == gen {
				p.state = "stopped"
				_ = prevIdx
			}
			st := p.snapshotLocked()
			p.mu.Unlock()
			p.fail(err)
			p.notify(st, &t, nil)
			return false
		}
	}
	p.mu.Lock()
	if p.generation == gen {
		p.state = "playing"
	}
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, &t, nil)
	return true
}

func (p *Player) Next() { p.AdvanceToNext() }

func (p *Player) Prev() {
	p.opMu.Lock()
	defer p.opMu.Unlock()

	p.mu.Lock()
	if len(p.queue) == 0 {
		p.mu.Unlock()
		return
	}
	if p.position > 3*time.Second {
		p.generation++
		p.position = 0
		zero := time.Duration(0)
		st := p.snapshotLocked()
		p.mu.Unlock()
		if p.backend != nil {
			p.fail(p.backend.Seek(0))
		}
		p.notify(st, nil, &zero)
		return
	}
	if p.current <= 0 {
		if p.repeat == RepeatAll {
			p.current = len(p.queue) - 1
		} else {
			p.generation++
			p.position = 0
			zero := time.Duration(0)
			st := p.snapshotLocked()
			p.mu.Unlock()
			if p.backend != nil {
				p.fail(p.backend.Seek(0))
			}
			p.notify(st, nil, &zero)
			return
		}
	} else {
		p.current--
	}
	t := p.queue[p.current]
	p.generation++
	p.position = 0
	p.duration = t.EffectiveDuration()
	gen := p.generation
	p.mu.Unlock()

	if p.backend != nil {
		if err := p.backend.Play(context.Background(), t, 0); err != nil {
			p.mu.Lock()
			if p.generation == gen {
				p.state = "stopped"
			}
			st := p.snapshotLocked()
			p.mu.Unlock()
			p.fail(err)
			p.notify(st, &t, nil)
			return
		}
	}
	p.mu.Lock()
	if p.generation == gen {
		p.state = "playing"
	}
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, &t, nil)
}

func (p *Player) Position() time.Duration { p.mu.RLock(); defer p.mu.RUnlock(); return p.position }

func (p *Player) SetPosition(pos time.Duration) {
	if pos < 0 {
		pos = 0
	}
	p.mu.Lock()
	p.position = pos
	cb := p.cb.OnPosition
	p.mu.Unlock()
	if cb != nil {
		cb(pos)
	}
}

func (p *Player) Generation() uint64 { p.mu.RLock(); defer p.mu.RUnlock(); return p.generation }

func (p *Player) PersistentState() Session {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return Session{
		Queue:        cloneTracks(p.queue),
		CurrentIndex: p.current,
		PositionMS:   p.position.Milliseconds(),
		Volume:       p.volume,
		Shuffle:      p.shuffle,
		Repeat:       p.repeat,
		State:        p.state,
	}
}

func (p *Player) Restore(s Session) {
	p.mu.Lock()
	p.queueRevision++
	p.queue = cloneTracks(s.Queue)
	p.origQueue = nil
	if s.Shuffle {
		p.origQueue = cloneTracks(s.Queue)
	}
	p.current = s.CurrentIndex
	if p.current < 0 || p.current >= len(p.queue) {
		if len(p.queue) > 0 {
			p.current = 0
		} else {
			p.current = -1
		}
	}
	p.position = time.Duration(max(s.PositionMS, 0)) * time.Millisecond
	if p.current >= 0 {
		p.duration = p.queue[p.current].EffectiveDuration()
	} else {
		p.duration = 0
	}
	p.volume = s.Volume
	if p.volume <= 0 {
		p.volume = 1
	} else if p.volume > 1 {
		p.volume = 1
	}
	p.shuffle = s.Shuffle
	if s.Repeat == RepeatAll || s.Repeat == RepeatOne || s.Repeat == RepeatOff {
		p.repeat = s.Repeat
	} else {
		p.repeat = RepeatOff
	}
	p.state = "paused"
	p.generation++
	st := p.snapshotLocked()
	p.mu.Unlock()
	p.notify(st, nil, nil)
}

// ShuffleOrder returns a copy in a random order while preserving the current
// item first. It is provided for callers that want to build a shuffled queue.
func ShuffleOrder(ts []Track, current int) []Track {
	out := cloneTracks(ts)
	if len(out) < 2 {
		return out
	}
	if current < 0 || current >= len(out) {
		current = 0
	}
	out[0], out[current] = out[current], out[0]
	rand.Shuffle(len(out)-1, func(i, j int) { out[i+1], out[j+1] = out[j+1], out[i+1] })
	return out
}
