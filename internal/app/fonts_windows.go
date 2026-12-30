package app

import (
	"os"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

// MyGo and DirectWrite retain registered font bytes for the entire process.
// A file-backed view lets Windows page out cold glyph tables without keeping
// a second private copy in the Go heap. The view outlives both handles.
func registerFontFile(path, family string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	if size <= 0 || int64(int(size)) != size {
		return os.ErrInvalid
	}
	mapping, err := windows.CreateFileMapping(windows.Handle(file.Fd()), nil, windows.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(mapping)
	addr, err := windows.MapViewOfFile(mapping, windows.FILE_MAP_READ, 0, 0, uintptr(size))
	if err != nil {
		return err
	}
	data := unsafe.Slice((*byte)(unsafe.Pointer(addr)), int(size))
	if err := ui.RegisterFont(data, family); err != nil {
		windows.UnmapViewOfFile(addr)
		return err
	}
	// DirectWrite can still use these bytes after the final window closes.
	// As with the registered family, the mapping ends at process exit.
	return nil
}
