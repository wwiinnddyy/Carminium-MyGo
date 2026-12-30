package desktop

import (
	"errors"
	"time"
)

// ErrUnsupported reports a desktop integration unavailable on this platform.
var ErrUnsupported = errors.New("desktop: unsupported")

// PlayerControls is the small set of player actions used by desktop controls.
type PlayerControls interface {
	PlayPause()
	Next()
	Previous()
	SetVolume(float64)
	ToggleLiked()
	Seek(time.Duration)
}

// Actions contains application callbacks used by desktop integrations.
type Actions struct {
	Controls        PlayerControls
	ShowMain        func()
	HideMain        func()
	ToggleMain      func()
	OpenSettings    func()
	Quit            func()
	CheckForUpdates func()
}

func (a Actions) ValidateControls() error {
	if a.Controls == nil {
		return errors.New("desktop: player controls are required")
	}
	return nil
}
