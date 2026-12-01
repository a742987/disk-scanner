//go:build !windows

package pathx

import (
	"io/fs"
	"path/filepath"
)

const separator = "/"

func normalize(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	return filepath.Clean(abs)
}

// isReparseEntry: symlinks are already caught via the ModeSymlink bit
// (from d_type or lstat); nothing else is a scan-loop hazard here.
func isReparseEntry(_ fs.DirEntry) (bool, error) { return false, nil }

func isReparseInfo(_ fs.FileInfo) (bool, error) { return false, nil }
