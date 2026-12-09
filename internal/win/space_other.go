//go:build !windows && !unix

package win

// DiskSpace is unavailable on this platform; callers omit the envelope keys
// rather than fabricating zeros.
func DiskSpace(_ string) (free, total int64, err error) { return 0, 0, ErrNotSupported }
