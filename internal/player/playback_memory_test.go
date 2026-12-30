package player

import (
	"strconv"
	"testing"
	"time"
)

// Scrubbing and dragging volume should not depend on the length of the queue.
func BenchmarkQueueControls(b *testing.B) {
	for _, count := range []int{1, 4096} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			tracks := make([]Track, count)
			for i := range tracks {
				tracks[i] = Track{ID: strconv.Itoa(i), Path: "local.flac", DurationMS: 180000}
			}
			var state PlayerState
			p := NewPlayer(nil, Callbacks{OnState: func(st PlayerState) { state = st }})
			p.PlayTracks(tracks)
			b.ReportAllocs()
			for b.Loop() {
				p.SetVolume(0.5)
				p.Seek(2 * time.Second)
			}
			if state.Position != 2*time.Second || state.Volume != 0.5 {
				b.Fatal("lost control state")
			}
		})
	}
}

func TestLateStreamEventsLeaveReplacementPlaying(t *testing.T) {
	backend := &spyBackend{}
	p := New(backend)
	p.PlayTracks([]Track{{ID: "first", Path: "first"}, {ID: "second", Path: "second"}})
	old := p.Generation()
	p.Seek(time.Second)
	stale := func() bool { return old == p.Generation() }
	p.StopIfCurrent(stale)
	if p.AdvanceIfCurrent(stale) || !backend.started || p.Current().ID != "first" || p.Position() != time.Second {
		t.Fatal("old decoder changed replacement playback")
	}
	p.Pause()
	if p.PromoteNext(*p.PeekNext(), time.Second) {
		t.Fatal("crossfade overrode pause")
	}
}

func TestQueueEndReleasesBackendAndCanReplay(t *testing.T) {
	for _, clearQueue := range []bool{false, true} {
		b := &spyBackend{}
		p := New(b)
		p.PlayTracks([]Track{{ID: "a", Path: "local.wav", DurationMS: 1000}})
		p.SetPosition(time.Second)
		if clearQueue {
			p.PlayTracks(nil)
		} else if p.AdvanceToNext() {
			t.Fatal("advanced beyond last track")
		}
		if b.started || p.Position() != 0 {
			t.Fatalf("output still active or position stale after end (clear=%t)", clearQueue)
		}
		if !clearQueue {
			p.Play()
			if !b.started || p.Current().ID != "a" {
				t.Fatal("stopping output lost the replay queue")
			}
		}
	}
}
