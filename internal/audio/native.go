//go:build !android && !ios

package audio

import audioffi "carminium-mygo/internal/audio/ffi"

// NativePath exposes the resolved path for diagnostics without loading symbols.
func NativePath() (string, error) { return audioffi.Library.Path() }
