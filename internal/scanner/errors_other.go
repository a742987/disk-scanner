//go:build !windows

package scanner

import (
	"errors"
	"fmt"
	"syscall"
)

func describeErr(err error) string {
	var no syscall.Errno
	if errors.As(err, &no) {
		return fmt.Sprintf("[Errno %d] %s", int(no), no.Error())
	}
	return err.Error()
}
