package cli

import (
	"fmt"
	"runtime"
)

// Injected via -ldflags at release time (see .github/workflows/release.yml).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// Version returns the short build stamp ("dev" for local builds); it is
// embedded in the v2 report envelope.
func Version() string { return version }

// VersionString renders --version output.
func VersionString() string {
	return fmt.Sprintf("disk-scanner %s (commit %s, built %s, %s, %s/%s)",
		version, commit, date, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
