package desktop

import "github.com/egoist/mygo"

// ThumbBarButton describes one fixed taskbar button.
type ThumbBarButton struct {
	Icon     []byte
	ToolTip  string
	Disabled bool
	Hidden   bool
	Click    func()
}

// SetThumbBar installs the native thumbnail toolbar. MyGo returns its typed
// unsupported error on non-Windows backends; callers should hide the feature
// when errors.Is(err, ErrUnsupported) is true (or present a fallback).
func SetThumbBar(window *mygo.Window, buttons []ThumbBarButton) error {
	if window == nil {
		return ErrUnsupported
	}
	converted := make([]mygo.ThumbButton, len(buttons))
	for i, b := range buttons {
		converted[i] = mygo.ThumbButton{Icon: b.Icon, ToolTip: b.ToolTip, Disabled: b.Disabled, Hidden: b.Hidden}
		fn := b.Click
		converted[i].Click = func(*mygo.ThumbButton, *mygo.Window) {
			if fn != nil {
				fn()
			}
		}
	}
	return window.SetThumbBar(converted)
}

// ClearThumbBar is intentionally represented by a hidden fixed toolbar: the
// MyGo API requires the button count to remain fixed after first installation.
func ClearThumbBar(window *mygo.Window, buttons int) error {
	if window == nil || buttons < 1 || buttons > 7 {
		return ErrUnsupported
	}
	items := make([]ThumbBarButton, buttons)
	for i := range items {
		items[i].Hidden = true
	}
	return SetThumbBar(window, items)
}
