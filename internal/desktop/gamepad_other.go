//go:build !windows

package desktop

const (
	GamepadDPadUp    uint16 = 0x0001
	GamepadDPadDown  uint16 = 0x0002
	GamepadDPadLeft  uint16 = 0x0004
	GamepadDPadRight uint16 = 0x0008
	GamepadStart     uint16 = 0x0010
	GamepadBack      uint16 = 0x0020
	GamepadLB        uint16 = 0x0100
	GamepadRB        uint16 = 0x0200
	GamepadA         uint16 = 0x1000
	GamepadB         uint16 = 0x2000
	GamepadX         uint16 = 0x4000
	GamepadY         uint16 = 0x8000
)

func PollGamepad() (uint16, bool) { return 0, false }
