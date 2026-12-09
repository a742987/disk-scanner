//go:build windows

package win

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// parentDir is the working directory for the elevated child: the exe's own
// directory. It lives on the Windows side because only Elevate uses it —
// keeping it in shared quote.go would leave it unused on non-Windows
// builds (staticcheck U1000).
func parentDir(p string) string {
	if d := filepath.Dir(p); d != "" {
		return d
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

// IsAdmin reports whether the current process runs elevated (the legacy
// shell32!IsUserAnAdmin check, expressed via the token elevation flag).
func IsAdmin() bool {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer token.Close()
	return token.IsElevated()
}

// Elevate relaunches the current executable with full argv through the
// "runas" verb (UAC prompt), mirroring the legacy self-elevation step of
// scan_all_drives.ps1. The caller must exit right after success.
func Elevate(exePath string, args []string) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	params, err := windows.UTF16PtrFromString(CommandLine(args))
	if err != nil {
		return err
	}
	dir, err := windows.UTF16PtrFromString(parentDir(exePath))
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, params, dir, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("elevation failed: %w", shellExecuteErr(err))
	}
	return nil
}

var procGetConsoleWindow = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")

// CanElevate reports whether a UAC prompt could actually reach a human:
// a process without a console (service, detached agent/CI runner) cannot
// show the secure-desktop dialog, so --elevate must fail fast rather than
// strand an invisible elevated child nobody can collect output from.
func CanElevate() bool {
	hwnd, _, _ := procGetConsoleWindow.Call()
	return hwnd != 0
}

// shellExecuteInfo mirrors SHELLEXECUTEINFOW (amd64/arm64: 112 bytes).
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         windows.HWND
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     unsafe.Pointer
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     windows.Handle
}

var (
	procShellExecuteExW = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	procCoInitializeEx  = windows.NewLazySystemDLL("ole32.dll").NewProc("CoInitializeEx")
	procCoUninitialize  = windows.NewLazySystemDLL("ole32.dll").NewProc("CoUninitialize")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	swShowNormal          = 1
	waitObject0           = 0
	infinite              = 0xFFFFFFFF
	coinitApartmentThread = 0x2
)

// ElevateWait is the agent-facing elevation path: it starts the current
// executable through the "runas" verb, waits for the elevated child, and
// returns its exit code. The caller relays a temporary --report artifact.
// A declined UAC prompt is an error; the headless guard lives in the CLI.
func ElevateWait(exePath string, args []string) (int, error) {
	// ShellExecuteEx requires COM; best-effort init, ignore changed-mode.
	if r, _, _ := procCoInitializeEx.Call(0, coinitApartmentThread); r == 0 || r == 1 {
		defer procCoUninitialize.Call()
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, err
	}
	file, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return 0, err
	}
	params, err := windows.UTF16PtrFromString(CommandLine(args))
	if err != nil {
		return 0, err
	}
	dir, err := windows.UTF16PtrFromString(parentDir(exePath))
	if err != nil {
		return 0, err
	}
	info := shellExecuteInfo{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfo{})),
		fMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: params,
		lpDirectory:  dir,
		nShow:        swShowNormal,
	}
	r, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return 0, fmt.Errorf("elevation failed: %w", shellExecuteErr(callErr))
	}
	if info.hProcess == 0 {
		return 0, errors.New("elevation started without a process handle")
	}
	defer windows.CloseHandle(info.hProcess)
	event, err := windows.WaitForSingleObject(info.hProcess, infinite)
	if err != nil {
		return 0, fmt.Errorf("waiting for elevated process: %w", err)
	}
	if event != waitObject0 {
		return 0, fmt.Errorf("waiting for elevated process: event %#x", event)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.hProcess, &code); err != nil {
		return 0, fmt.Errorf("reading elevated exit code: %w", err)
	}
	return int(code), nil
}

// shellExecuteErr maps the UAC "No" click to a readable message.
func shellExecuteErr(err error) error {
	var errno windows.Errno
	if errors.As(err, &errno) && int(errno) == 1223 /* ERROR_CANCELLED */ {
		return errors.New("declined at the UAC prompt")
	}
	return err
}
