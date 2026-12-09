//go:build windows

package win

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// VolumeInfo is one enumerable volume. Space is queried separately (with a
// per-volume timeout) so one hung drive cannot stall the inventory.
type VolumeInfo struct {
	Path string
	Type string
}

// Volumes lists the drive-letter volumes Windows currently knows about,
// including removable and mapped network drives. It is a cheap registry
// read: no directory is walked, no network path is probed deeply.
func Volumes() ([]VolumeInfo, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, fmt.Errorf("GetLogicalDrives: %w", err)
	}
	var out []VolumeInfo
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		root := fmt.Sprintf("%c:\\", 'A'+i)
		p, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		var typ string
		switch windows.GetDriveType(p) {
		case windows.DRIVE_FIXED:
			typ = VolumeFixed
		case windows.DRIVE_REMOVABLE:
			typ = VolumeRemovable
		case windows.DRIVE_REMOTE:
			typ = VolumeNetwork
		default:
			typ = VolumeOther
		}
		out = append(out, VolumeInfo{Path: root, Type: typ})
	}
	return out, nil
}
