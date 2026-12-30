//go:build windows

package desktop

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var (
	procFindWindowW      = user32DLL.NewProc("FindWindowW")
	procFindWindowExW    = user32DLL.NewProc("FindWindowExW")
	procGetWindowRect    = user32DLL.NewProc("GetWindowRect")
	procGetDpiForWindow  = user32DLL.NewProc("GetDpiForWindow")
	kernel32DLL          = syscall.NewLazyDLL("kernel32.dll")
	procRtlGetVersion    = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

// TaskbarRegion describes the available taskbar bounds in logical DIP coordinates.
type TaskbarRegion struct {
	X, Y, Width, Height int
}

// TaskbarIsLightTheme reads HKCU Personalize SystemUsesLightTheme (defaults false/dark).
func TaskbarIsLightTheme() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("SystemUsesLightTheme")
	if err != nil {
		return false
	}
	return v != 0
}

// SupportsAcrylic reports whether Windows is 11 22H2+ (build >= 22621).
func SupportsAcrylic() bool {
	type osVersionInfoW struct {
		OSVersionInfoSize uint32
		MajorVersion      uint32
		MinorVersion      uint32
		BuildNumber       uint32
		PlatformID        uint32
		CSDVersion        [128]uint16
	}
	var info osVersionInfoW
	info.OSVersionInfoSize = uint32(unsafe.Sizeof(info))
	if r, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&info))); r != 0 {
		return false
	}
	return info.BuildNumber >= 22621
}

// ProbeTaskbarRegion probes the Windows Shell_TrayWnd and TrayNotifyWnd rects
// and scales them by GetDpiForWindow into logical DIPs matching mygo.WindowOptions.
func ProbeTaskbarRegion(position string, maxW, leftMargin, rightMargin int) (TaskbarRegion, bool) {
	className, _ := syscall.UTF16PtrFromString("Shell_TrayWnd")
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(className)), 0)
	if hwnd == 0 {
		return TaskbarRegion{}, false
	}
	var bar winRect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&bar))); r == 0 {
		return TaskbarRegion{}, false
	}
	scale := 1.0
	if procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi > 0 {
			scale = float64(dpi) / 96.0
		}
	}
	toDIP := func(px int32) int { return int(float64(px)/scale + 0.5) }
	barL, barT, barR, barB := toDIP(bar.Left), toDIP(bar.Top), toDIP(bar.Right), toDIP(bar.Bottom)
	barW := barR - barL
	barH := barB - barT
	if barW <= 0 || barH <= 0 || barH > barW {
		// Reject vertical/invalid taskbar orientation.
		return TaskbarRegion{}, false
	}
	if maxW <= 0 {
		maxW = 360
	}
	trayW := 220
	trayClass, _ := syscall.UTF16PtrFromString("TrayNotifyWnd")
	if trayHwnd, _, _ := procFindWindowExW.Call(hwnd, 0, uintptr(unsafe.Pointer(trayClass)), 0); trayHwnd != 0 {
		var tr winRect
		if r, _, _ := procGetWindowRect.Call(trayHwnd, uintptr(unsafe.Pointer(&tr))); r != 0 {
			if w := toDIP(tr.Right - tr.Left); w > 0 {
				trayW = w + 16
			}
		}
	}
	w := maxW
	if avail := barW - trayW - 160; avail > 0 && w > avail {
		w = max(160, avail)
	}
	x := barR - trayW - w - rightMargin
	if position == "left" {
		x = barL + 120 + leftMargin
	}
	if x < barL+8 {
		x = barL + 8
	}
	return TaskbarRegion{
		X:      x,
		Y:      barT,
		Width:  w,
		Height: barH,
	}, true
}

var _ = kernel32DLL
