package desktop

import (
	"time"

	"github.com/egoist/mygo"
)

// ExplicitPlaybackControls lets the app distinguish explicit Play/Pause/Stop
// media commands from a blind PlayPause toggle.
type ExplicitPlaybackControls interface {
	Play()
	Pause()
	Stop()
}

// NowPlaying binds system media controls to player actions.
type NowPlaying struct {
	controls PlayerControls
	off      func()
	closed   bool
}

// Bind installs the media command callback. OnCommand is safe to call before
// App.Run and invokes callbacks on MyGo's main thread.
func BindNowPlaying(controls PlayerControls) (*NowPlaying, error) {
	if controls == nil {
		return nil, ErrUnsupported
	}
	n := &NowPlaying{controls: controls}
	n.off = mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, position time.Duration) {
		DispatchMediaCommand(controls, cmd, position)
	})
	return n, nil
}

// DispatchMediaCommand translates a MyGo media command without involving any
// browser media session.
func DispatchMediaCommand(controls PlayerControls, cmd mygo.MediaCommand, position time.Duration) bool {
	if controls == nil {
		return false
	}
	exp, hasExp := controls.(ExplicitPlaybackControls)
	switch cmd {
	case mygo.MediaPlay:
		if hasExp {
			exp.Play()
		} else {
			controls.PlayPause()
		}
	case mygo.MediaPause:
		if hasExp {
			exp.Pause()
		} else {
			controls.PlayPause()
		}
	case mygo.MediaStop:
		if hasExp {
			exp.Stop()
		} else {
			return false
		}
	case mygo.MediaNext:
		controls.Next()
	case mygo.MediaPrevious:
		controls.Previous()
	case mygo.MediaSeek:
		controls.Seek(position)
	default:
		return false
	}
	return true
}

// Update replaces the system's now-playing metadata and playback state.
func (n *NowPlaying) Update(title, artist, album string, artwork []byte, duration, position time.Duration, playing bool) {
	n.UpdateState(title, artist, album, artwork, duration, position, playing, title == "" && artist == "")
}

// UpdateState lets callers report PlaybackStopped explicitly when idle.
func (n *NowPlaying) UpdateState(title, artist, album string, artwork []byte, duration, position time.Duration, playing, stopped bool) {
	if n == nil || n.closed {
		return
	}
	if stopped {
		mygo.NowPlaying.Clear()
		return
	}
	state := mygo.PlaybackPaused
	rate := 0.0
	if playing {
		state = mygo.PlaybackPlaying
		rate = 1.0
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title: title, Artist: artist, Album: album, Artwork: artwork,
		Duration: duration, Position: position, State: state, Rate: rate,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaStop | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
}

// SetPlayback updates only state and position.
func (n *NowPlaying) SetPlayback(playing bool, position time.Duration) {
	if n == nil || n.closed {
		return
	}
	state := mygo.PlaybackPaused
	if playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.SetPlayback(state, position)
}

// Clear removes system media metadata immediately.
func (n *NowPlaying) Clear() {
	if n == nil || n.closed {
		return
	}
	mygo.NowPlaying.Clear()
}

// Close stops receiving commands and removes media metadata.
func (n *NowPlaying) Close() {
	if n == nil || n.closed {
		return
	}
	n.closed = true
	if n.off != nil {
		n.off()
	}
	mygo.NowPlaying.Clear()
}
