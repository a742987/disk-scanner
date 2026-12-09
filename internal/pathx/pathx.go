// Package pathx provides the scanner's path invariants:
//
//   - Normalize turns a user-supplied path into an absolute form that is safe
//     for filesystem calls past MAX_PATH (on Windows this means the extended
//     length prefix "\\?\" or "\\?\UNC\", which bypasses the system-wide
//     LongPathsEnabled policy requirement).
//   - Display strips that prefix again for every user-facing output, so the
//     internal prefix must never leak into logs or reports.
//   - Kind classifies directory entries without ever following a reparse
//     point (junction / symlink / mount), because following them would
//     double-count sizes and can loop forever.
package pathx

import (
	"io/fs"
	"strings"
)

// EntryKind is the scan-relevant classification of a directory entry.
type EntryKind int

const (
	// KindDir is a real child directory to recurse into.
	KindDir EntryKind = iota
	// KindFile is a regular file; its FileInfo is provided for the size.
	KindFile
	// KindSkip is anything the scanner must ignore: reparse points,
	// symlinks, sockets, fifos, devices. A nil error means "skip silently";
	// a non-nil error means the entry could not be examined and should be
	// counted as inaccessible.
	KindSkip
)

const (
	volPrefix = `\\?\`
	uncPrefix = `\\?\UNC\`
)

// Normalize returns the absolute, extended-length (on Windows) form of p.
func Normalize(p string) string { return normalize(p) }

// Display strips the extended-length prefix for user-facing output.
func Display(p string) string {
	if strings.HasPrefix(p, uncPrefix) {
		return `\\` + p[len(uncPrefix):]
	}
	if strings.HasPrefix(p, volPrefix) {
		return p[len(volPrefix):]
	}
	return p
}

// Join appends a bare entry name to a normalized parent directory path.
func Join(parent, name string) string {
	trimmed := strings.TrimRight(parent, `\/`)
	if trimmed == "" {
		return "/" + name // parent was the POSIX root
	}
	return trimmed + separator + name
}

// Kind classifies a directory entry without following reparse points.
// It returns the kind and, for KindFile, the entry's FileInfo (used for the
// size). For KindSkip a non-nil error means the entry is inaccessible.
func Kind(e fs.DirEntry) (EntryKind, fs.FileInfo, error) {
	kind, fi, _, err := KindEx(e)
	return kind, fi, err
}

// KindEx is Kind plus a reparse flag: true when the skip is a junction,
// symlink or reparse point (as opposed to a socket/device). The scanner uses
// it to count cloud placeholders while still never entering them.
func KindEx(e fs.DirEntry) (kind EntryKind, fi fs.FileInfo, reparse bool, err error) {
	typ := e.Type()
	if typ != 0 {
		if typ&fs.ModeSymlink != 0 {
			return KindSkip, nil, true, nil
		}
		if !typ.IsDir() && !typ.IsRegular() {
			// ModeIrregular covers cloud placeholders and dedup stubs on
			// Windows: reparse-backed but not ModeSymlink. Ask the metadata
			// once so cloud counting can see them.
			fi, err := e.Info()
			if err != nil {
				return KindSkip, nil, false, nil
			}
			rep, rerr := isReparseInfo(fi)
			return KindSkip, nil, rerr == nil && rep, nil
		}
	} else {
		// Unknown d_type (rare network filesystems): resolve once via lstat.
		fi, err := e.Info()
		if err != nil {
			return KindSkip, nil, false, err
		}
		typ = fi.Mode()
		if typ&fs.ModeSymlink != 0 {
			return KindSkip, nil, true, nil
		}
		if !typ.IsDir() && !typ.IsRegular() {
			return KindSkip, nil, false, nil
		}
	}

	if typ.IsDir() {
		rep, err := isReparseEntry(e)
		if err != nil {
			return KindSkip, nil, false, err
		}
		if rep {
			return KindSkip, nil, true, nil
		}
		return KindDir, nil, false, nil
	}

	fi, err = e.Info() // Windows: cached attributes, free. Unix: stat call.
	if err != nil {
		return KindSkip, nil, false, err
	}
	rep, err := isReparseInfo(fi)
	if err != nil {
		return KindSkip, nil, false, err
	}
	if rep {
		return KindSkip, nil, true, nil
	}
	return KindFile, fi, false, nil
}
