package player

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type spyBackend struct {
	seeks   []time.Duration
	played  []Track
	started bool
}

func (b *spyBackend) Play(_ context.Context, t Track, _ time.Duration) error {
	b.played = append(b.played, t)
	b.started = true
	return nil
}
func (b *spyBackend) Pause() error                    { b.started = false; return nil }
func (b *spyBackend) Resume() error                   { b.started = true; return nil }
func (b *spyBackend) Stop() error                     { b.started = false; return nil }
func (b *spyBackend) Seek(pos time.Duration) error    { b.seeks = append(b.seeks, pos); return nil }
func (b *spyBackend) SetVolume(float32) error         { return nil }
func (b *spyBackend) Close() error                    { return nil }

func TestShuffleRepeatOnePrevAndPromoteNext(t *testing.T) {
	b := &spyBackend{}
	p := New(b)
	queue := []Track{
		{ID: "t1", Path: "1.flac", Title: "One", DurationMS: 180000},
		{ID: "t2", Path: "2.flac", Title: "Two", DurationMS: 180000},
		{ID: "t3", Path: "3.flac", Title: "Three", DurationMS: 180000},
		{ID: "t4", Path: "4.flac", Title: "Four", DurationMS: 180000},
	}
	p.PlayTracksAt(queue, 0)

	// RepeatOne PeekNext must return current track
	p.SetRepeat(RepeatOne)
	if nxt := p.PeekNext(); nxt == nil || nxt.ID != "t1" {
		t.Fatalf("RepeatOne PeekNext = %+v, want t1", nxt)
	}
	p.SetRepeat(RepeatOff)

	// Shuffle keeps current track and restores exact original order on disable
	p.SetShuffle(true)
	if cur := p.Current(); cur == nil || cur.ID != "t1" {
		t.Fatalf("Shuffle dropped current track: %+v", cur)
	}
	p.SetShuffle(false)
	restored := p.Queue()
	if len(restored) != 4 || restored[0].ID != "t1" || restored[3].ID != "t4" {
		t.Fatalf("Shuffle off did not restore origQueue: %+v", restored)
	}

	// Prev seeks to 0 when position > 3s
	p.SetPosition(10 * time.Second)
	p.Prev()
	if len(b.seeks) == 0 || b.seeks[len(b.seeks)-1] != 0 {
		t.Fatalf("Prev at 10s did not call Seek(0): %v", b.seeks)
	}

	// PromoteNext advances seamlessly without calling backend.Play again
	playedBefore := len(b.played)
	if !p.PromoteNext(queue[1], 4*time.Second) {
		t.Fatal("PromoteNext returned false")
	}
	if len(b.played) != playedBefore {
		t.Fatalf("PromoteNext restarted playback via backend.Play (%d -> %d)", playedBefore, len(b.played))
	}
	if cur := p.Current(); cur == nil || cur.ID != "t2" {
		t.Fatalf("after PromoteNext current = %+v, want t2", cur)
	}
	if p.CurrentIndex() != 1 {
		t.Fatalf("CurrentIndex() = %d, want 1", p.CurrentIndex())
	}
}

func TestTrackUnmarshalLegacyDuration(t *testing.T) {
	var modern, legacy Track
	if err := json.Unmarshal([]byte(`{"id":"a","path":"a.flac","duration_ms":12345}`), &modern); err != nil {
		t.Fatal(err)
	}
	if modern.DurationMS != 12345 {
		t.Fatalf("modern duration_ms = %d, want 12345", modern.DurationMS)
	}
	if err := json.Unmarshal([]byte(`{"id":"b","path":"b.flac","duration":12500}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.DurationMS != 12500 {
		t.Fatalf("legacy duration = %d, want 12500", legacy.DurationMS)
	}
}

func TestStreamCacheSafeKeysAndCommitExact(t *testing.T) {
	dir := t.TempDir()
	sc, err := NewStreamCache(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	// Traversal-like key must hash safely inside dir
	key := `..\..\evil/path:key`
	f, err := sc.OpenPart(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if rel := filepath.Dir(f.Name()); filepath.Clean(rel) != filepath.Clean(dir) {
		t.Fatalf("OpenPart escaped cache dir: %s", f.Name())
	}
	// Truncated commit must fail
	if _, err := sc.CommitExact(key, "webdav", "id1", "original", "mp3", 5, 100); err == nil {
		t.Fatal("CommitExact accepted truncated stream")
	}
	// Exact commit succeeds
	f2, err := sc.OpenPart(key)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f2.Write([]byte("hello"))
	_ = f2.Close()
	p, err := sc.CommitExact(key, "webdav", "id1", "original", "mp3", 5, 5)
	if err != nil {
		t.Fatalf("CommitExact valid failed: %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("committed file missing: %v", err)
	}
	sc.Flush()
	if _, ok := sc.Get(key); !ok {
		t.Fatal("Get failed after CommitExact")
	}
}
