package player

import (
	"math"
	"strings"
	"time"
)

const ProfileVersion = 5

// AudioProfile is the playback subset of a measured profile. Beat timestamps
// are in source time; frames contain one second of aggregate features each.
type AudioProfile struct {
	Version       int           `json:"version"`
	SourceHash    string        `json:"source_hash"`
	DurationMS    int64         `json:"duration_ms"`
	BPM           float64       `json:"bpm"`
	BPMConfidence float64       `json:"bpm_confidence"`
	Energy        float64       `json:"energy"`
	StartSilence  time.Duration `json:"start_silence"`
	EndSilence    time.Duration `json:"end_silence"`
	BeatTimesMS   []float64     `json:"beat_times_ms"`
	Frames        []MixFrame    `json:"frames"`
}

type MixFrame struct {
	RMSDB, Low, Vocal, Transient, Brightness float32
}

type TransitionSettings struct {
	AutoMix   bool
	Radical   bool
	Crossfade time.Duration
}

type TransitionPlan struct {
	Kind, Strategy, Reason      string
	Duration, NextEntry, ExitAt time.Duration
	Generation                  uint64
	// Tempo affects only A. B runs at unity throughout, including promotion.
	Tempo        float64
	PreRoll      time.Duration
	HoldFraction float64
	Score        float64
}

func AlbumSequence(a, b *Track) bool {
	if a == nil || b == nil || a.TrackNumber <= 0 || b.TrackNumber <= 0 || strings.TrimSpace(a.Album) == "" || strings.TrimSpace(a.Album) != strings.TrimSpace(b.Album) {
		return false
	}
	x, y := strings.TrimSpace(a.AlbumArtist), strings.TrimSpace(b.AlbumArtist)
	if x != "" && y != "" && !strings.EqualFold(x, y) {
		return false
	}
	return (a.DiscNumber == b.DiscNumber && b.TrackNumber == a.TrackNumber+1) || (b.DiscNumber == a.DiscNumber+1 && b.TrackNumber == 1)
}

func sourceDuration(t *Track, p *AudioProfile) time.Duration {
	d := t.EffectiveDuration()
	if p != nil && p.DurationMS > 0 {
		d = time.Duration(p.DurationMS) * time.Millisecond
	}
	return d
}

// Avoid doubling playback rate for half-time/double-time tracks. Restrict
// pitch-preserving tempo correction to confident, stable local beat grids.
func tempoPair(a, b *AudioProfile, radical bool) (tempo float64, compatible bool) {
	if !(a.BPM >= 40 && a.BPM <= 240 && b.BPM >= 40 && b.BPM <= 240) {
		return 1, false
	}
	r := b.BPM / a.BPM
	for _, v := range [2]float64{r / 2, r * 2} {
		if math.Abs(v-1)+.0035 < math.Abs(r-1) {
			r = v
		}
	}
	conf := min(a.BPMConfidence, b.BPMConfidence)
	cap := .06
	if radical {
		cap = .075
	}
	if math.Abs(r-1) > .075 {
		return 1, false
	}
	if conf < .26 || math.Abs(r-1) > .94*cap*(.62+.38*conf) || math.Abs(r-1) < .0008 {
		return 1, true
	}
	return r, true
}

// Ignore isolated midband peaks. Only protect a sustained (3/5s) vocal proxy,
// extending through quieter syllables but not through a silent instrumental tail.
func vocalEnd(p *AudioProfile) time.Duration {
	last, count := -1, 0
	for i, f := range p.Frames {
		if f.Vocal >= .48 {
			count++
		}
		if i >= 5 && p.Frames[i-5].Vocal >= .48 {
			count--
		}
		if count >= 3 && f.Vocal >= .48 {
			last = i
		}
	}
	if last < 0 {
		return 0
	}
	for i, end := last+1, min(len(p.Frames), last+13); i < end && i <= last+2; i++ {
		if p.Frames[i].Vocal >= .26 {
			last = i
		}
	}
	return time.Duration(last+1) * time.Second
}

func PlanTransition(current, next *Track, a, b *AudioProfile, s TransitionSettings, generation uint64) TransitionPlan {
	return PlanTransitionAt(current, next, a, b, s, generation, 0)
}

// PlanTransitionAt chooses one immutable plan for a pair, not a moving fade
// point recomputed on each audio chunk. Replan after a seek or queue change.
func PlanTransitionAt(current, next *Track, a, b *AudioProfile, s TransitionSettings, generation uint64, at time.Duration) TransitionPlan {
	p := TransitionPlan{Kind: "none", Generation: generation, Reason: "disabled", Tempo: 1}
	if !s.AutoMix || current == nil || next == nil {
		return p
	}
	da, db := sourceDuration(current, a), sourceDuration(next, b)
	if AlbumSequence(current, next) || current.Key() == next.Key() && current.ID != "" {
		p.Kind, p.Strategy, p.Reason, p.ExitAt = "gapless", "album-sequence", "preserve original order", da
		return p
	}
	// Never guess an end for unknown-duration streams. Short tracks and late
	// seeks can still be concatenated, without fading over most of the track.
	p.Kind, p.Strategy, p.Reason, p.ExitAt = "gapless", "gapless", "insufficient overlap", da
	if da-at < 3*time.Second || db > 0 && db < 3*time.Second {
		return p
	}
	limit := min(44*time.Second, da-at-1500*time.Millisecond, da/2)
	if db > 0 {
		limit = min(limit, db/2)
	}
	if limit < 1200*time.Millisecond {
		return p
	}
	p.Kind, p.Strategy, p.Reason = "crossfade", "fixed-crossfade", "missing profile"
	p.Duration = min(limit, max(8*time.Second, min(s.Crossfade, 18*time.Second)))
	p.ExitAt = da - p.Duration
	if a == nil || b == nil {
		return p
	}
	// A head entry can trim measured silence, never musical material. Leave
	// 40 ms before the onset and preserve the incoming first sung phrase.
	p.NextEntry = min(max(0, b.StartSilence-40*time.Millisecond), 1200*time.Millisecond)
	if db > 0 {
		limit = min(limit, db-p.NextEntry-1500*time.Millisecond)
	}
	if limit < 1200*time.Millisecond {
		p.NextEntry = 0
		return p
	}
	tempo, compat := tempoPair(a, b, s.Radical)
	if strings.Contains(current.Path, "://") || strings.Contains(next.Path, "://") {
		tempo = 1
	}
	goal := 16 * time.Second
	if compat {
		goal = 24 * time.Second
	}
	if s.Radical {
		goal += 4 * time.Second
	}
	goal = min(max(goal, s.Crossfade), limit)
	lastVocal := min(da, vocalEnd(a))
	end := max(da-min(max(0, a.EndSilence-80*time.Millisecond), da/4), lastVocal)
	if end-at < 3*time.Second {
		return p
	}
	best := math.Inf(-1)
	candidate := func(exit time.Duration, phrase float64) {
		if exit < at+500*time.Millisecond || exit >= end {
			return
		}
		ratio := tempo
		var ramp time.Duration
		if ratio != 1 {
			ramp = time.Duration(16 * float64(time.Minute) / a.BPM)
			if exit-ramp < at+time.Second {
				ramp, ratio = 0, 1
			}
		}
		d := time.Duration(float64(end-exit) / ratio)
		if d > limit || d < min(limit, max(1200*time.Millisecond, goal*2/3)) {
			return
		}
		if d < min(limit, 12*time.Second) {
			return
		}
		// Evaluate aligned feature windows, not just whole-track average BPM.
		var low, vox, drums, level, bright float64
		n := 0
		for t := time.Duration(0); t < d; t += time.Second {
			i, j := (exit+time.Duration(float64(t)*ratio))/time.Second, (p.NextEntry+t)/time.Second
			if int(i) >= len(a.Frames) || int(j) >= len(b.Frames) {
				break
			}
			x, y := a.Frames[i], b.Frames[j]
			low += float64(x.Low * y.Low)
			vox += float64(x.Vocal * y.Vocal)
			drums += float64(x.Transient * y.Transient)
			level += min(1, math.Abs(float64(x.RMSDB-y.RMSDB))/18)
			bright += math.Abs(float64(x.Brightness - y.Brightness))
			n++
		}
		div := float64(max(1, n))
		low /= div
		vox /= div
		drums /= div
		score := 1 - .55*math.Abs(float64(d-goal)/float64(goal)) + .08*phrase - .25*vox - .13*low - .18*level/div - .08*bright/div
		if !compat {
			score -= .23 * drums
		}
		if score <= best {
			return
		}
		best = score
		p.Score, p.Duration, p.ExitAt, p.Tempo, p.PreRoll, p.HoldFraction = score, d, exit, ratio, ramp, 0
		p.Strategy, p.Reason = "harmonic-blend", "compatible energy and timbre"
		switch {
		case lastVocal > exit+800*time.Millisecond:
			p.Strategy, p.Reason = "vocal-hold", "preserve outgoing vocal"
			p.HoldFraction = min(.96, float64(lastVocal-exit)/float64(end-exit))
		case ratio != 1:
			p.Strategy, p.Reason = "tempo-ramp", "pitch-preserving beat lock"
		case !compat && (drums > .08 || s.Radical):
			p.Strategy, p.Reason = "wash-bridge", "conflicting rhythm"
		case low > .1:
			p.Strategy, p.Reason = "eq-swap", "bass handover"
		case compat:
			p.Strategy, p.Reason = "beatmatch", "aligned meter"
		case n == 0:
			p.Strategy, p.Reason = "safe-fade", "sparse timing evidence"
		}
	}
	for _, seconds := range [...]int{12, 16, 20, 24, 28, 32, 36, 40, 44} {
		candidate(end-time.Duration(seconds)*time.Second, 0)
	}
	candidate(end-time.Duration(float64(goal)*tempo), 0)
	candidate(end-goal, 0)
	for i, beat := range a.BeatTimesMS {
		if i%4 != 0 {
			continue
		}
		phrase := .5
		if i%16 == 0 {
			phrase = 1
		}
		candidate(time.Duration(beat*float64(time.Millisecond)), phrase)
	}
	if math.IsInf(best, -1) {
		p.Duration = min(limit, p.Duration)
		p.ExitAt = da - p.Duration
	}
	return p
}

func (p TransitionPlan) ValidFor(generation uint64) bool { return p.Generation == generation }
func (p TransitionPlan) ApplyIfCurrent(generation uint64, apply func(TransitionPlan)) bool {
	if !p.ValidFor(generation) {
		return false
	}
	if apply != nil {
		apply(p)
	}
	return true
}
