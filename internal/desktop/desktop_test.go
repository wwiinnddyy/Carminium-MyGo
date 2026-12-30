package desktop

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

type fakeControls struct {
	plays, next, prev, likes int
	seek                     time.Duration
}

func (f *fakeControls) PlayPause()           { f.plays++ }
func (f *fakeControls) Next()                { f.next++ }
func (f *fakeControls) Previous()            { f.prev++ }
func (f *fakeControls) SetVolume(float64)    {}
func (f *fakeControls) ToggleLiked()         { f.likes++ }
func (f *fakeControls) Seek(d time.Duration) { f.seek = d }

func TestDispatchMediaCommand(t *testing.T) {
	f := new(fakeControls)
	if !DispatchMediaCommand(f, mygo.MediaPlay, 0) || !DispatchMediaCommand(f, mygo.MediaPause, 0) {
		t.Fatal("play commands not dispatched")
	}
	if !DispatchMediaCommand(f, mygo.MediaNext, 0) || !DispatchMediaCommand(f, mygo.MediaPrevious, 0) {
		t.Fatal("track commands not dispatched")
	}
	pos := 17 * time.Second
	if !DispatchMediaCommand(f, mygo.MediaSeek, pos) || f.seek != pos {
		t.Fatalf("seek = %v", f.seek)
	}
	if DispatchMediaCommand(f, mygo.MediaStop, 0) {
		t.Fatal("unsupported stop should not be mapped")
	}
	if f.plays != 2 || f.next != 1 || f.prev != 1 {
		t.Fatalf("calls = %+v", f)
	}
}

func TestTaskbarLyricsUnsupported(t *testing.T) {
	_, err := NewTaskbarLyrics()
	if err == nil || !errors.Is(err, ErrUnsupported) {
		t.Fatalf("error = %v", err)
	}
}

func TestActionsRequireControls(t *testing.T) {
	if err := (Actions{}).ValidateControls(); err == nil {
		t.Fatal("nil controls accepted")
	}
}
