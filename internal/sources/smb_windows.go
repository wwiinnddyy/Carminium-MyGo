//go:build windows

package sources

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	resTypeDisk          = 0x00000001
	errAlreadyAssigned   = 85
	errSessionCredential = 1219
)

type netResourceW struct {
	Scope       uint32
	Type        uint32
	DisplayType uint32
	Usage       uint32
	LocalName   *uint16
	RemoteName  *uint16
	Comment     *uint16
	Provider    *uint16
}

var (
	modMPR                = syscall.NewLazyDLL("mpr.dll")
	procWNetAddConnection = modMPR.NewProc("WNetAddConnection2W")
	procWNetCancelConn    = modMPR.NewProc("WNetCancelConnection2W")
)

func wnetConnect(remote, user, password string) error {
	rPtr, err := syscall.UTF16PtrFromString(remote)
	if err != nil {
		return err
	}
	var uPtr, pPtr *uint16
	if user != "" {
		uPtr, err = syscall.UTF16PtrFromString(user)
		if err != nil {
			return err
		}
	}
	if password != "" {
		pPtr, err = syscall.UTF16PtrFromString(password)
		if err != nil {
			return err
		}
	}
	nr := netResourceW{Type: resTypeDisk, RemoteName: rPtr}
	code, _, _ := procWNetAddConnection.Call(
		uintptr(unsafe.Pointer(&nr)),
		uintptr(unsafe.Pointer(pPtr)),
		uintptr(unsafe.Pointer(uPtr)),
		0,
	)
	if code == 0 || code == errAlreadyAssigned || code == errSessionCredential {
		return nil
	}
	return fmt.Errorf("WNetAddConnection2W failed (code %d)", code)
}

func wnetDisconnect(remote string) error {
	rPtr, err := syscall.UTF16PtrFromString(remote)
	if err != nil {
		return err
	}
	_, _, _ = procWNetCancelConn.Call(uintptr(unsafe.Pointer(rPtr)), 0, 1)
	return nil
}
