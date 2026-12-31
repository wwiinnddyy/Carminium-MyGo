//go:build !android && !ios

// Package audioffi loads Carminium's desktop audio library through MyGo FFI.
// It lives in its own package so that the mygo-plugin.json beside it is only
// seen by desktop builds: phones build the audio path from audio_mobile.go
// and never need Zig.
package audioffi

import (
	_ "embed"

	"github.com/egoist/mygo/ffi"
)

//go:embed mygo-plugin.json
var manifest []byte

// Library is the carminium_audio library described by mygo-plugin.json.
var Library = ffi.New("carminium_audio", manifest)
