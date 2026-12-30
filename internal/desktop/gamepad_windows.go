//go:build windows

package desktop

import (
	"sync"
	"syscall"
	"unsafe"
)

// GamepadButtons bitmask matching Windows XINPUT_GAMEPAD constants.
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

type xinputGamepad struct {
	Buttons      uint16
	LeftTrigger  uint8
	RightTrigger uint8
	ThumbLX      int16
	ThumbLY      int16
	ThumbRX      int16
	ThumbRY      int16
}

type xinputState struct {
	PacketNumber uint32
	Gamepad      xinputGamepad
}

var (
	xinputOnce sync.Once
	xinputProc *syscall.LazyProc
)

func xinputGetStateProc() *syscall.LazyProc {
	xinputOnce.Do(func() {
		for _, dllName := range []string{"xinput1_4.dll", "xinput9_1_0.dll"} {
			dll := syscall.NewLazyDLL(dllName)
			if err := dll.Load(); err == nil {
				proc := dll.NewProc("XInputGetState")
				if proc.Find() == nil {
					xinputProc = proc
					return
				}
			}
		}
	})
	return xinputProc
}

// PollGamepad reads the first connected Windows XInput controller button bitmask.
func PollGamepad() (buttons uint16, connected bool) {
	proc := xinputGetStateProc()
	if proc == nil {
		return 0, false
	}
	var st xinputState
	for idx := uintptr(0); idx < 4; idx++ {
		r, _, _ := proc.Call(idx, uintptr(unsafe.Pointer(&st)))
		if r == 0 {
			return st.Gamepad.Buttons, true
		}
	}
	return 0, false
}
