//go:build windows

package scanner

import (
	"errors"
	"fmt"
	"syscall"
)

// describeErr renders a filesystem error the way the legacy access log
// does: "[WinError 5] Access is denied: 'C:\path'". Note Go resolves
// WinError texts via the OS message table; on localized systems the
// legacy Python log showed Chinese messages — the format, path form and
// prefix-stripping invariant are what compatibility pins down.
func describeErr(err error) string {
	var no syscall.Errno
	if errors.As(err, &no) {
		return fmt.Sprintf("[WinError %d] %s", int(uintptr(no)), no.Error())
	}
	return err.Error()
}
