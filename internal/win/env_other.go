//go:build !windows

package win

// LongPathsPolicy has no Windows registry meaning on this platform.
func LongPathsPolicy() string { return "n/a" }

// HasConsole is true on POSIX: there is no secured-desktop UAC gate.
func HasConsole() bool { return true }
