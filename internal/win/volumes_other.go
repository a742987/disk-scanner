//go:build !windows && !unix

package win

// VolumeInfo is one enumerable mount point (see volumes_windows.go).
type VolumeInfo struct {
	Path string
	Type string
}

// Volumes has no inventory on this platform.
func Volumes() ([]VolumeInfo, error) { return nil, ErrNotSupported }
