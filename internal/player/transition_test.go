package player

import (
	"math"
	"testing"
	"time"
)

func TestAutoMixAlbumOrderAndLateSeek(t *testing.T) {
	a := Track{ID: "a", Album: "Live", TrackNumber: 2, Duration: time.Minute}
	b := Track{ID: "b", Album: "Live", TrackNumber: 3, Duration: time.Minute}
	cfg := TransitionSettings{AutoMix: true, Crossfade: 4 * time.Second}
	if got := PlanTransition(&a, &b, nil, nil, cfg, 2); got.Kind != "gapless" || got.Duration != 0 {
		t.Fatalf("lost album boundary: %+v", got)
	}
	b.TrackNumber = 8
	if got := PlanTransition(&a, &b, nil, nil, cfg, 3); got.Kind != "crossfade" || got.Duration < 8*time.Second || got.ExitAt+got.Duration > time.Minute {
		t.Fatalf("same album, not consecutive: %+v", got)
	}
	if got := PlanTransitionAt(&a, &b, nil, nil, cfg, 3, 59*time.Second); got.Kind != "gapless" || got.Duration != 0 {
		t.Fatalf("late seek must not jump to a stale exit: %+v", got)
	}
	if got := PlanTransition(&a, &b, nil, nil, TransitionSettings{}, 3); got.Kind != "none" {
		t.Fatalf("disabled: %+v", got)
	}
}

func TestAutoMixVocalAndTempoSafety(t *testing.T) {
	a, b := Track{ID: "a", Duration: time.Minute}, Track{ID: "b", Duration: time.Minute}
	p := AudioProfile{BPM: 100, BPMConfidence: .95, Frames: make([]MixFrame, 60)}
	q := AudioProfile{BPM: 104, BPMConfidence: .95, StartSilence: 5 * time.Second, Frames: make([]MixFrame, 60)}
	for i := 10; i < len(p.Frames); i++ {
		p.Frames[i].Vocal = .85
	}
	cfg := TransitionSettings{AutoMix: true}
	plan := PlanTransition(&a, &b, &p, &q, cfg, 4)
	if plan.Strategy != "vocal-hold" || plan.HoldFraction < .9 || plan.Duration < 16*time.Second || plan.Duration > 44*time.Second || plan.NextEntry > 1200*time.Millisecond || plan.PreRoll == 0 || math.Abs(plan.Tempo-1.04) > .0001 || plan.ExitAt+time.Duration(float64(plan.Duration)*plan.Tempo) < time.Minute-time.Millisecond {
		t.Fatalf("lost vocals, tempo or intro: %+v", plan)
	}
	q.BPM = 200
	if got := PlanTransition(&a, &b, &p, &q, cfg, 4); got.Tempo != 1 {
		t.Fatalf("double time became double playback: %+v", got)
	}
	q.BPM = 104
	b.Path = "webdav://source/song"
	if got := PlanTransition(&a, &b, &p, &q, cfg, 4); got.Tempo != 1 || got.PreRoll != 0 {
		t.Fatalf("stretched a stream: %+v", got)
	}
	b.Duration = 7 * time.Second
	if got := PlanTransition(&a, &b, &p, &q, cfg, 4); got.NextEntry+got.Duration >= b.Duration {
		t.Fatalf("short source: %+v", got)
	}
}
