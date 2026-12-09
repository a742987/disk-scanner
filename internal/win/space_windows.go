//go:build windows

package win

import (
	"math"

	"golang.org/x/sys/windows"
)

// DiskSpace reports the bytes available to the calling user and the total
// size of the volume holding path. This is GetDiskFreeSpaceExW's two
// contract fields, NOT Explorer's displayed numbers: quotas, deduplication
// and VSS snapshots can make the GUI disagree.
func DiskSpace(path string) (free, total int64, err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	var freeToCaller, totalBytes, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &freeToCaller, &totalBytes, &totalFree); err != nil {
		return 0, 0, err
	}
	return clampInt64(freeToCaller), clampInt64(totalBytes), nil
}

func clampInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}
