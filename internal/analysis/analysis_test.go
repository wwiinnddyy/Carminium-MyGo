package analysis

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRawDeflateAndValidity(t *testing.T) {
	p := Profile{"rms": 0.25, "bands": []any{1, 2, 3}}
	b, e := Encode(p)
	if e != nil {
		t.Fatal(e)
	}
	q, e := Decode(b)
	if e != nil || q["rms"] != p["rms"] {
		t.Fatalf("%v %#v", e, q)
	}
	r := ProfileRecord{Version: PROFILE_VERSION, SourceHash: "abc", Profile: p}
	if !Valid(r, PROFILE_VERSION, "abc") || Valid(r, PROFILE_VERSION, "different") {
		t.Fatal("validity")
	}
}
func TestUnsupportedAnalyzer(t *testing.T) {
	s := NewService(NewStore(NewMemoryBackend()), UnsupportedAnalyzer{"no ffmpeg"})
	defer s.Close()
	out := s.Analyze(context.Background(), "t", "song.wav", TrackMeta{})
	if out.State != StateUnsupported {
		t.Fatalf("%+v", out)
	}
	var u *UnsupportedError
	if !errors.As(out.Err, &u) {
		t.Fatalf("%v", out.Err)
	}
}
func TestCoalescedAnalysis(t *testing.T) {
	a := &countAnalyzer{}
	s := NewService(NewStore(NewMemoryBackend()), a)
	defer s.Close()
	c := make(chan Outcome, 2)
	for i := 0; i < 2; i++ {
		go func() { c <- s.Analyze(context.Background(), "t", "x", TrackMeta{SourceHash: "h"}) }()
	}
	for i := 0; i < 2; i++ {
		if o := <-c; o.State != StateReady {
			t.Fatalf("%+v", o)
		}
	}
	if a.n != 1 {
		t.Fatalf("runs=%d", a.n)
	}
}

type countAnalyzer struct{ n int }

func (a *countAnalyzer) Analyze(context.Context, string, TrackMeta) (Profile, error) {
	a.n++
	time.Sleep(time.Millisecond)
	return Profile{"ok": true}, nil
}
