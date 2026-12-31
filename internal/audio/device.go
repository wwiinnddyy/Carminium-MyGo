package audio

// Device is a playback device reported by the native backend.
type Device struct {
	Name  string `json:"name"`
	Index int    `json:"index"`
}
