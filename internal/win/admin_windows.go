//go:build windows

package win

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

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

// shellExecuteErr maps the UAC "No" click to a readable message.
func shellExecuteErr(err error) error {
	var errno windows.Errno
	if errors.As(err, &errno) && int(errno) == 1223 /* ERROR_CANCELLED */ {
		return errors.New("declined at the UAC prompt")
	}
	return err
}
