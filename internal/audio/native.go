//go:build !android && !ios

package audio

import (
	_ "embed"
	"github.com/egoist/mygo/ffi"
)

//go:embed mygo-plugin.json
var manifest []byte

var library = ffi.New("carminium_audio", manifest)

// NativePath exposes the resolved path for diagnostics without loading symbols.
func NativePath() (string, error) { return library.Path() }
