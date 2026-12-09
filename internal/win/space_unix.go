//go:build unix

package win

import "golang.org/x/sys/unix"

// DiskSpace is the POSIX twin of GetDiskFreeSpaceEx: f_bavail x f_frsize
// (available to the caller) and f_blocks x f_frsize (total), exactly as the
// envelope contract specifies.
func DiskSpace(path string) (free, total int64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), int64(st.Blocks) * int64(st.Bsize), nil
}
