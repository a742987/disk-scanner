//go:build windows

package win

import "errors"

// ErrNotSupported marks capabilities unavailable on this platform.
// (The package is designed around a single helper surface shared by all
// OSes; on Windows every helper is implemented.)
var ErrNotSupported = errors.New("not supported on this platform")
