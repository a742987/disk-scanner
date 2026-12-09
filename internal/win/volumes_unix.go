//go:build unix

package win

import (
	"os"
	"path/filepath"
	"strings"
)

// VolumeInfo is one enumerable mount point (see volumes_windows.go).
type VolumeInfo struct {
	Path string
	Type string
}

// Volumes mirrors the Windows inventory on POSIX: the root plus the
// conventional mount directories. Entries are not probed (no network mount
// traversal); the disks command queries space per volume under a timeout.
func Volumes() ([]VolumeInfo, error) {
	seen := map[string]bool{}
	var out []VolumeInfo
	add := func(path, typ string) {
		if seen[path] {
			return
		}
		seen[path] = true
		out = append(out, VolumeInfo{Path: path, Type: typ})
	}
	add("/", VolumeFixed)
	for _, spec := range []struct {
		root  string
		typ   string
		depth int
	}{
		{"/mnt", VolumeRemovable, 1},
		{"/media", VolumeRemovable, 2}, // /media/<user>/<mount>
		{"/Volumes", VolumeOther, 1},
	} {
		entries, err := os.ReadDir(spec.root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(spec.root, e.Name())
			if spec.depth == 1 {
				add(p, spec.typ)
				continue
			}
			subs, err := os.ReadDir(p)
			if err != nil {
				continue
			}
			for _, s := range subs {
				if s.IsDir() && !strings.HasPrefix(s.Name(), ".") {
					add(filepath.Join(p, s.Name()), spec.typ)
				}
			}
		}
	}
	return out, nil
}
