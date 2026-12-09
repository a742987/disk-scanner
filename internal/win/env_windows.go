//go:build windows

package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procRegGetValueW = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegGetValueW")
)

const (
	hkeyLocalMachine = 0x80000002
	rrfRTRegDword    = 0x00000010
	errorSuccess     = 0
)

// LongPathsPolicy reports the machine-wide LongPathsEnabled setting. The
// scanner itself never needs it (pathx always uses \\?\ prefixes); agents use
// it to explain why other tools may fail on deep trees.
func LongPathsPolicy() string {
	key, err := windows.UTF16PtrFromString(`SYSTEM\CurrentControlSet\Control\FileSystem`)
	if err != nil {
		return "unknown"
	}
	value, err := windows.UTF16PtrFromString("LongPathsEnabled")
	if err != nil {
		return "unknown"
	}
	var data, typ uint32
	size := uint32(unsafe.Sizeof(data))
	r, _, _ := procRegGetValueW.Call(
		hkeyLocalMachine,
		uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(value)),
		rrfRTRegDword, // dwFlags: only accept a REG_DWORD
		uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&data)),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != errorSuccess {
		return "unknown"
	}
	if data != 0 {
		return "enabled"
	}
	return "disabled"
}

// HasConsole reports whether this process has a console window — the same
// test the elevation guard uses.
func HasConsole() bool { return CanElevate() }
