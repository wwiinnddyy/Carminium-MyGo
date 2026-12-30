package desktop

import (
	"errors"
	"runtime"

	"github.com/egoist/mygo"
)

// ThumbBarSupported is a cheap platform capability check. A concrete window
// remains authoritative because remote desktop/backends can still reject it.
func ThumbBarSupported() bool { return runtime.GOOS == "windows" }

// ConfigureThumbBar is the platform-neutral entry point used by the app.
func ConfigureThumbBar(window *mygo.Window, buttons []ThumbBarButton) error {
	if !ThumbBarSupported() {
		return errors.Join(ErrUnsupported, errors.New("desktop: thumbnail toolbar is Windows-only"))
	}
	return SetThumbBar(window, buttons)
}

// TaskbarLyrics reports the explicit fallback: MyGo has no taskbar-lyrics API
// in beta12, so callers may create a normal always-on-top lyrics window.
type TaskbarLyrics struct{}

func NewTaskbarLyrics() (*TaskbarLyrics, error) {
	return nil, errors.Join(ErrUnsupported, errors.New("desktop: taskbar lyrics unavailable; use normal lyrics window"))
}
func (t *TaskbarLyrics) Close() error { return nil }
