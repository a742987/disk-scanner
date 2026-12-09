//go:build !windows

package pathx

// CloudPlaceholder does not exist outside Windows; the scanner never counts
// a skipped entry as cloud-managed there.
func CloudPlaceholder(_ string) bool { return false }
