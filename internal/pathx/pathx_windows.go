//go:build windows

package pathx

import (
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

const separator = `\`

// normalize prefixes absolute Windows paths with "\\?\" ("\\?\UNC\" for UNC)
// so filesystem calls work past MAX_PATH even when the system-wide
// LongPathsEnabled policy is off.
func normalize(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	abs = filepath.Clean(abs)
	switch {
	case strings.HasPrefix(abs, volPrefix):
		return abs
	case strings.HasPrefix(abs, `\\`):
		return uncPrefix + abs[2:]
	default:
		return volPrefix + abs
	}
}

// isReparseEntry detects junctions and symlinks via the cached
// FindFirstFile attributes; Info() on a Windows DirEntry costs no syscall.
func isReparseEntry(e fs.DirEntry) (bool, error) {
	fi, err := e.Info()
	if err != nil {
		return false, err
	}
	return isReparseInfo(fi)
}

// isReparseInfo checks the raw reparse attribute from entry metadata.
// os.FileInfo.Sys() carries the stdlib syscall.Win32FileAttributeData, not
// the x/sys twin; checking only the latter silently missed junctions and
// cloud placeholders (both surface as ModeIrregular in Go 1.27).
func isReparseInfo(fi fs.FileInfo) (bool, error) {
	if fi == nil {
		return false, nil
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return true, nil
	}
	switch d := fi.Sys().(type) {
	case *syscall.Win32FileAttributeData:
		return d.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
	case *windows.Win32FileAttributeData:
		return d.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
	}
	return false, nil
}
