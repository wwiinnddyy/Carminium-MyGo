package audio

import "fmt"

var (
	ErrNotInitialized        = fmt.Errorf("audio output is not initialized")
	ErrAlreadyInitialized    = fmt.Errorf("audio output is already initialized")
	ErrGenerationInvalidated = fmt.Errorf("audio PCM generation invalidated")
	ErrPCMTooLarge           = fmt.Errorf("audio PCM buffer exceeds native uint32 length")
	ErrDSPUnavailable        = fmt.Errorf("native DSP is unavailable")
	ErrDSPClosed             = fmt.Errorf("native DSP is closed")
)

type NativeError struct {
	Function string
	Code     int32
}

func (e NativeError) Error() string {
	return fmt.Sprintf("%s failed with native code %d", e.Function, e.Code)
}
func nativeCode(fn string, code int32) error { return NativeError{Function: fn, Code: code} }
