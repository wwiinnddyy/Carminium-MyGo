//go:build windows

package desktop

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	user32DLL             = syscall.NewLazyDLL("user32.dll")
	procSystemParamsInfoW = user32DLL.NewProc("SystemParametersInfoW")
)

const spiGetDeskWallpaper = 0x0073

// ReadSystemWallpaper reads the current Windows desktop wallpaper file bytes for Monet color extraction.
func ReadSystemWallpaper() ([]byte, error) {
	buf := make([]uint16, 520)
	r, _, _ := procSystemParamsInfoW.Call(
		uintptr(spiGetDeskWallpaper),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&buf[0])),
		0,
	)
	if r != 0 {
		p := syscall.UTF16ToString(buf)
		if p != "" {
			if data, err := os.ReadFile(p); err == nil && len(data) > 0 {
				return data, nil
			}
		}
	}
	// Fallback to Windows TranscodedWallpaper
	if appData := os.Getenv("APPDATA"); appData != "" {
		tc := filepath.Join(appData, "Microsoft", "Windows", "Themes", "TranscodedWallpaper")
		if data, err := os.ReadFile(tc); err == nil && len(data) > 0 {
			return data, nil
		}
	}
	return nil, os.ErrNotExist
}
