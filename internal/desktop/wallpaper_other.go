//go:build !windows

package desktop

// ReadSystemWallpaper is unsupported on this platform.
func ReadSystemWallpaper() ([]byte, error) {
	return nil, ErrUnsupported
}
