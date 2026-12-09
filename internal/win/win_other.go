//go:build !windows

// Package win isolates the OS-specific helpers (elevation, admin check,
// fixed-drive discovery). Non-Windows builds provide inert stubs so the
// tool still builds and runs cross-platform; the scan core is portable.
package win

import (
	"errors"
	"os"
)

// ErrNotSupported marks Windows-only capabilities.
var ErrNotSupported = errors.New("not supported on this platform")

// IsAdmin follows the legacy convention: root is administrator.
func IsAdmin() bool { return os.Geteuid() == 0 }

// Elevate always fails on non-Windows platforms.
func Elevate(_ string, _ []string) error { return ErrNotSupported }

// ElevateWait has no POSIX twin in this product; callers fall back to the
// honest exit-3 guidance.
func ElevateWait(_ string, _ []string) (int, error) { return 0, ErrNotSupported }

// CanElevate stays true on POSIX so --elevate reaches the honest
// ErrNotSupported message instead of the headless-UAC guidance text.
func CanElevate() bool { return true }

// FixedDrives returns the single POSIX root volume.
func FixedDrives() ([]string, error) { return []string{"/"}, nil }
