package app

import (
	"time"

	"carminium-mygo/internal/desktop"
)

func (a *App) startGamepadPoller() {
	a.mu.Lock()
	if a.gamepadStop != nil {
		a.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.gamepadStop = stop
	a.mu.Unlock()

	go func() {
		tk := time.NewTicker(40 * time.Millisecond)
		defer tk.Stop()
		var prev uint16
		polling := true
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				btns, ok := desktop.PollGamepad()
				if !ok {
					prev = 0
					if polling {
						tk.Reset(time.Second)
						polling = false
					}
					continue
				}
				if !polling {
					tk.Reset(40 * time.Millisecond)
					polling = true
				}
				edge := btns &^ prev
				prev = btns
				if edge == 0 {
					continue
				}
				a.post(func() {
					if a.win.IsFocused() {
						a.handleGamepadButtons(edge)
					}
				})
			}
		}
	}()
}

func (a *App) stopGamepadPoller() {
	a.mu.Lock()
	if a.gamepadStop != nil {
		close(a.gamepadStop)
		a.gamepadStop = nil
	}
	a.mu.Unlock()
}

func (a *App) handleGamepadButtons(edge uint16) {
	western := a.gamepadLayout.Peek() == "western"
	confirmBtn := desktop.GamepadB
	backBtn := desktop.GamepadA
	if western {
		confirmBtn = desktop.GamepadA
		backBtn = desktop.GamepadB
	}
	a.post(func() {
		switch {
		case edge&(desktop.GamepadStart|desktop.GamepadX) != 0:
			a.TogglePlaying()
		case edge&desktop.GamepadLB != 0:
			a.Previous()
		case edge&desktop.GamepadRB != 0:
			a.Next()
		case edge&desktop.GamepadY != 0:
			a.ToggleLiked()
		case edge&desktop.GamepadDPadUp != 0:
			a.VolumeUp()
		case edge&desktop.GamepadDPadDown != 0:
			a.VolumeDown()
		case edge&desktop.GamepadDPadLeft != 0:
			pos := a.position.Peek() - 5*time.Second
			if pos < 0 {
				pos = 0
			}
			a.Seek(pos)
		case edge&desktop.GamepadDPadRight != 0:
			pos := a.position.Peek() + 5*time.Second
			if dur := a.durationSeconds.Peek(); dur > 0 {
				maxPos := time.Duration(dur * float64(time.Second))
				if pos > maxPos {
					pos = maxPos
				}
			}
			a.Seek(pos)
		case edge&confirmBtn != 0:
			if !a.npFullscreen.Peek() {
				a.npFullscreen.Set(true)
			} else {
				a.TogglePlaying()
			}
		case edge&(backBtn|desktop.GamepadBack) != 0:
			a.NavigateBack()
		}
	})
}
